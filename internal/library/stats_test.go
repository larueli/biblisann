package library_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	dbsqlc "github.com/larueli/biblisann/internal/db/sqlc"
	"github.com/larueli/biblisann/internal/library"
)

func TestLibraryStats(t *testing.T) {
	e := newEnv(t)
	owner, uid := e.user(t, "owner@example.org")
	other, otherID := e.user(t, "other@example.org")
	lib, err := e.lib.CreateLibrary(owner, "Home")
	if err != nil {
		t.Fatal(err)
	}
	add := func(title, publisher, series string, cents int64, currency string) dbsqlc.Edition {
		t.Helper()
		ed, _, err := e.cat.Create(context.Background(), uid, catalog.EditionInput{Title: title,
			Authors: []string{"Ada Invented"}, Publisher: publisher, Series: series}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		in := library.InstanceInput{EditionID: ed.ID}
		if currency != "" {
			in.Price = &library.Money{Cents: cents, Currency: currency}
		}
		if _, err := e.lib.AddInstance(owner, lib.ID, in, ""); err != nil {
			t.Fatal(err)
		}
		return ed
	}
	first := add("Orchard one", "Glass Press", "Orchard", 800, "EUR")
	add("Orchard two", "Glass Press", "Orchard", 250, "EUR")
	add("Alone", "", "", 1000, "CHF")
	add("Free", "", "", 0, "")

	// A label of the library, and one that only another member may see.
	q := dbsqlc.New(e.pool)
	label := func(name string, libraryID, ownerID *uuid.UUID) {
		t.Helper()
		l, err := q.CreateLabel(context.Background(), dbsqlc.CreateLabelParams{Name: name, Color: "red", LibraryID: libraryID, OwnerID: ownerID})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := q.LinkLabel(context.Background(), dbsqlc.LinkLabelParams{LabelID: l.ID, Kind: "works", Target: first.WorkID}); err != nil {
			t.Fatal(err)
		}
	}
	label("Signed", &lib.ID, nil)
	label("Secret", nil, &otherID)

	got, err := e.lib.Stats(owner, lib.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.Copies != 4 || got.Unpriced != 1 {
		t.Errorf("copies %d, unpriced %d", got.Copies, got.Unpriced)
	}
	if want := []library.Value{{Currency: "CHF", Cents: 1000, Copies: 1}, {Currency: "EUR", Cents: 1050, Copies: 2}}; !slices.Equal(got.Values, want) {
		t.Errorf("values %+v", got.Values)
	}
	names := func(counts []library.Count) (out []string) {
		for _, c := range counts {
			out = append(out, c.Name)
			if c.Name == "Ada Invented" && c.Copies != 4 {
				t.Errorf("author copies %d", c.Copies)
			}
		}
		return out
	}
	for what, c := range map[string]struct{ got, want []string }{
		"authors":    {names(got.Authors), []string{"Ada Invented"}},
		"publishers": {names(got.Publishers), []string{"Glass Press"}},
		"series":     {names(got.Series), []string{"Orchard"}},
		"labels":     {names(got.Labels), []string{"Signed"}},
	} {
		if !slices.Equal(c.got, c.want) {
			t.Errorf("%s: %v", what, c.got)
		}
	}
	if _, err := e.lib.Stats(other, lib.ID); !errors.Is(err, authz.ErrNotFound) {
		t.Errorf("non-member: %v", err)
	}
}
