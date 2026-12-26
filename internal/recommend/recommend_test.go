package recommend_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/reading"
	"github.com/larueli/biblisann/internal/recommend"
)

func TestSuggestionsAndTheirReasons(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	accounts, _ := auth.NewService(pool, auth.RegistrationOpen)
	lib := library.NewService(pool)
	cat := catalog.NewService(pool, catalog.Config{})
	read := reading.NewService(pool)
	svc := recommend.NewService(pool, lib)
	signIn := func(email string) (context.Context, uuid.UUID) {
		u, err := accounts.Register(ctx, email, "tulips in the garden", "Someone")
		if err != nil {
			t.Fatal(err)
		}
		return authz.With(ctx, &authz.Principal{UserID: u.ID, Via: "session"}), u.ID
	}
	me, uid := signIn("me@example.org")
	home, _ := lib.CreateLibrary(me, "Home")
	add := func(title, author, series string, volume float64, acquired *time.Time) uuid.UUID {
		t.Helper()
		var pos *float64
		if series != "" {
			pos = &volume
		}
		ed, _, err := cat.Create(ctx, uid, catalog.EditionInput{Title: title, Authors: []string{author}, Series: series, SeriesPos: pos}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lib.AddInstance(me, home.ID, library.InstanceInput{EditionID: ed.ID, AcquiredOn: acquired}, ""); err != nil {
			t.Fatal(err)
		}
		return ed.WorkID
	}
	old := time.Now().AddDate(-2, 0, 0)
	one := add("Tide one", "Ada Ames", "Tides", 1, nil)
	add("Tide two", "Ada Ames", "Tides", 2, nil)
	add("Tide three", "Ada Ames", "Tides", 3, nil)
	loved := add("A loved book", "Bo Brand", "", 0, nil)
	add("Same author", "Bo Brand", "", 0, nil)
	wanted := add("Wanted", "Cyd Cole", "", 0, nil)
	add("Dusty", "Dee Dunn", "", 0, &old)
	add("Nothing to say", "Eli Eden", "", 0, nil)
	dropped := add("Given up", "Bo Brand", "", 0, nil)
	for work, status := range map[uuid.UUID]string{one: "read", loved: "read", wanted: "to_read", dropped: "abandoned"} {
		if _, err := read.SetStatus(me, work, status, nil, nil); err != nil {
			t.Fatal(err)
		}
	}
	grade := 9
	if _, err := read.SetGrade(me, loved, &grade, ""); err != nil {
		t.Fatal(err)
	}

	got, err := svc.Next(me, 10)
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, s := range got {
		line := s.Title
		for _, r := range s.Reasons {
			line += " | " + r.Kind + " " + r.Name
		}
		lines = append(lines, line)
	}
	want := []string{
		"Tide two | next_in_series Tides",
		"Wanted | to_read ",
		"Same author | liked_author Bo Brand",
		"Dusty | long_on_shelf ",
	}
	if !slices.Equal(lines, want) {
		t.Errorf("suggestions:\n%q\nwant\n%q", lines, want)
	}
	if short, _ := svc.Next(me, 1); len(short) != 1 || short[0].InstanceID == uuid.Nil {
		t.Errorf("limit: %v", short)
	}

	// Someone with no access to the library is offered nothing from it.
	other, _ := signIn("other@example.org")
	if theirs, err := svc.Next(other, 10); err != nil || len(theirs) != 0 {
		t.Errorf("another user: %v %v", theirs, err)
	}
}
