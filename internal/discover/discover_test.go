package discover_test

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/discover"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/lists"
	"github.com/larueli/biblisann/internal/providers"
	"github.com/larueli/biblisann/internal/reading"
)

type catalogue []providers.Found

func (c catalogue) Search(_ context.Context, title, author string, _ int) ([]providers.Found, error) {
	var out []providers.Found
	for _, f := range c {
		if strings.Contains(f.Title, title) && strings.Contains(strings.Join(f.Authors, " "), author) {
			out = append(out, f)
		}
	}
	return out, nil
}

type model struct {
	answer string
	sent   []string
}

func (m *model) Host() string { return "models.example.org" }

func (m *model) Ask(_ context.Context, _, user string, _ map[string]any, out any) error {
	m.sent = append(m.sent, user)
	return json.Unmarshal([]byte(m.answer), out)
}

func TestDiscover(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	accounts, _ := auth.NewService(pool, auth.RegistrationOpen)
	lib := library.NewService(pool)
	cat := catalog.NewService(pool, catalog.Config{})
	read := reading.NewService(pool)
	u, err := accounts.Register(ctx, "me@example.org", "tulips in the garden", "Private Person")
	if err != nil {
		t.Fatal(err)
	}
	me := authz.With(ctx, &authz.Principal{UserID: u.ID, Via: "session"})
	home, _ := lib.CreateLibrary(me, "Secret Cellar")
	add := func(title, author, series string, volume float64) uuid.UUID {
		t.Helper()
		var pos *float64
		if series != "" {
			pos = &volume
		}
		ed, _, err := cat.Create(ctx, u.ID, catalog.EditionInput{Title: title, Authors: []string{author}, Series: series, SeriesPos: pos}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := lib.AddInstance(me, home.ID, library.InstanceInput{EditionID: ed.ID}, ""); err != nil {
			t.Fatal(err)
		}
		return ed.WorkID
	}
	add("Tide one", "Ada Ames", "Tides", 1)
	add("Tide three", "Ada Ames", "Tides", 3)
	loved := add("A loved book", "Bo Brand", "", 0)
	add("Waiting", "Cyd Cole", "", 0)
	if _, err := read.SetStatus(me, loved, "read", nil, nil); err != nil {
		t.Fatal(err)
	}
	grade := 9
	if _, err := read.SetGrade(me, loved, &grade, "a private note"); err != nil {
		t.Fatal(err)
	}
	known := catalogue{
		{Title: "A loved book", Authors: []string{"Bo Brand"}, ISBN13: "9780000000002"}, // owned
		{Title: "Another by Bo", Authors: []string{"Bo Brand"}, ISBN13: "9780000000019"},
		{Title: "No number", Authors: []string{"Bo Brand"}},
		{Title: "A real find: a novel", Authors: []string{"Dee Dunn"}, ISBN13: "9780000000026"},
	}
	llm := &model{answer: `{"read_next":[{"n":0,"why":"x"},{"n":1,"why":"x"},{"n":2,"why":"x"},{"n":3,"why":"x"},{"n":99,"why":"no such book"}],
		"get":[{"title":"A real find","author":"Dee Dunn","why":"same\u0000 \u202emood"},{"title":"Invented","author":"Dee Dunn","why":"x"}]}`}
	svc := discover.NewService(pool, lib, lists.NewService(pool, lib), known, llm, "https://shop.example.org/?q={isbn}")

	titles := func(r discover.View) (out []string) {
		for _, b := range r.Get {
			out = append(out, b.Source+":"+b.Title)
		}
		return out
	}
	// Without consent the model is not called.
	got, err := svc.Refresh(me)
	if err != nil {
		t.Fatal(err)
	}
	if want := []string{"series:Tides", "author:Another by Bo"}; strings.Join(titles(got), ",") != strings.Join(want, ",") {
		t.Errorf("get: %v", titles(got))
	}
	if len(llm.sent) != 0 || got.Model.Host != "models.example.org" || got.Model.Allowed || got.Get[0].Volume != 2 {
		t.Errorf("before consent: %v %+v", llm.sent, got)
	}
	if got.Get[1].ShopURL != "https://shop.example.org/?q=9780000000019" {
		t.Errorf("shop: %q", got.Get[1].ShopURL)
	}

	if err := svc.Allow(me, true, "elsewhere.example.org"); !errors.Is(err, discover.ErrHostChanged) {
		t.Errorf("another host: %v", err)
	}
	if err := svc.Allow(me, true, "models.example.org"); err != nil {
		t.Fatal(err)
	}
	got, err = svc.Refresh(me)
	if err != nil {
		t.Fatal(err)
	}
	// Only what the catalogue knows is proposed, and only unread shelved books are picked.
	if list := strings.Join(titles(got), ","); !strings.Contains(list, "model:A real find: a novel") || strings.Contains(list, "Invented") {
		t.Errorf("model proposals: %v", list)
	}
	// Book 0 is the graded one, already read.
	if len(got.Read) != 3 || got.Read[0].InstanceID == uuid.Nil {
		t.Errorf("model picks: %+v", got.Read)
	}
	for _, private := range []string{"private note", "Private Person", "me@example.org", "Secret Cellar", home.ID.String()} {
		if strings.Contains(llm.sent[0], private) {
			t.Errorf("sent %q to the model", private)
		}
	}
	// What is shown is kept, without calling anything again.
	kept, err := svc.View(me)
	if err != nil || len(kept.Get) != len(got.Get) || len(llm.sent) != 1 {
		t.Errorf("kept: %v %+v", err, kept)
	}

	for _, b := range got.Get {
		if b.Source == discover.FromModel && b.Why != "same  mood" {
			t.Errorf("why: %q", b.Why)
		}
	}
	// A library no longer readable takes the stored result with it.
	if _, err := pool.Exec(ctx, "DELETE FROM library_members WHERE user_id = $1", u.ID); err != nil {
		t.Fatal(err)
	}
	if gone, err := svc.View(me); err != nil || len(gone.Get)+len(gone.Read) != 0 {
		t.Errorf("after losing access: %v %+v", err, gone)
	}

	for range 8 {
		if _, err := svc.Refresh(me); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Refresh(me); !errors.Is(err, discover.ErrTooMany) {
		t.Errorf("daily limit: %v", err)
	}
}
