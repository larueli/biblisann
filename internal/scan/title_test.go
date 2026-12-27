package scan_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/auth"
	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/dbtest"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/scan"
)

func TestAddByTitle(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	a, err := auth.NewService(pool, auth.RegistrationOpen)
	if err != nil {
		t.Fatal(err)
	}
	u, err := a.Register(ctx, "me@example.org", "tulips in the garden", "Me")
	if err != nil {
		t.Fatal(err)
	}
	ctx = authz.With(ctx, &authz.Principal{UserID: u.ID, Via: "session"})
	lib := library.NewService(pool)
	l, err := lib.CreateLibrary(ctx, "Home")
	if err != nil {
		t.Fatal(err)
	}
	svc := scan.New(catalog.NewService(pool, catalog.Config{}), lib)
	in := scan.TitleInput{LibraryID: l.ID, Title: "The Glass Orchard", Authors: []string{"Ada Invented"}, IdempotencyKey: "request-0001"}

	first, err := svc.AddByTitle(ctx, in)
	if err != nil || first.Status != scan.Added || first.Instance == nil || !first.Instance.ToCheck {
		t.Fatalf("add: %v %+v", err, first)
	}
	// The same request again returns the same copy.
	again, err := svc.AddByTitle(ctx, in)
	if err != nil || again.Status != scan.Added || again.Instance.ID != first.Instance.ID {
		t.Fatalf("replay: %v %+v", err, again)
	}
	// The same key for another book is refused.
	other := in
	other.Title = "Another Title"
	if _, err := svc.AddByTitle(ctx, other); !errors.Is(err, library.ErrIdempotencyConflict) {
		t.Fatalf("reused key: %v", err)
	}
	// A new request for a book already on the shelves adds nothing, whatever the case and accents.
	dup := in
	dup.Title, dup.IdempotencyKey = "the glass orchard", "request-0002"
	res, err := svc.AddByTitle(ctx, dup)
	if err != nil || res.Status != scan.AlreadyOwned || len(res.Owned) != 1 {
		t.Fatalf("duplicate: %v %+v", err, res)
	}
	dup.AllowDuplicate, dup.IdempotencyKey = true, "request-0003"
	if res, err = svc.AddByTitle(ctx, dup); err != nil || res.Status != scan.Added {
		t.Fatalf("second copy: %v %+v", err, res)
	}
	// A replay still works after an administrator corrects the entry.
	if _, err := pool.Exec(ctx, "UPDATE works SET title = 'The Glass Orchard, Book One'"); err != nil {
		t.Fatal(err)
	}
	if again, err = svc.AddByTitle(ctx, in); err != nil || again.Instance.ID != first.Instance.ID {
		t.Fatalf("replay after a correction: %v %+v", err, again)
	}
	// A request that is refused leaves nothing in the shared catalogue.
	works := func() (n int) {
		if err := pool.QueryRow(ctx, "SELECT count(*) FROM works").Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before, nowhere := works(), uuid.New()
	refused := []scan.TitleInput{
		{LibraryID: l.ID, Title: "Reused Key", Authors: []string{"Ada Invented"}, IdempotencyKey: "request-0001"},
		{LibraryID: l.ID, Title: "Short Key", Authors: []string{"Ada Invented"}, IdempotencyKey: "short"},
		{LibraryID: l.ID, Title: "No Key", Authors: []string{"Ada Invented"}},
		{LibraryID: l.ID, Title: "No Such Place", Authors: []string{"Ada Invented"}, PlaceID: &nowhere, IdempotencyKey: "request-0009"},
		// Invisible characters are removed from names, so this is no author at all.
		{LibraryID: l.ID, Title: "Invisible", Authors: []string{"\u200b\ufeff"}, IdempotencyKey: "request-0010"},
		{LibraryID: l.ID, Title: "Nul\x00", Authors: []string{"Ada Invented"}, IdempotencyKey: "request-0011"},
	}
	for _, bad := range refused {
		if _, err := svc.AddByTitle(ctx, bad); err == nil {
			t.Errorf("accepted: %+v", bad)
		}
	}
	if after := works(); after != before {
		t.Errorf("refused requests left %d works", after-before)
	}
	// Title and author are both needed: a title alone would match unrelated books.
	for _, bad := range []scan.TitleInput{
		{LibraryID: l.ID, Title: "  ", Authors: []string{"Ada Invented"}, IdempotencyKey: "request-0004"},
		{LibraryID: l.ID, Title: "Alone", Authors: []string{" "}, IdempotencyKey: "request-0005"},
	} {
		if _, err := svc.AddByTitle(ctx, bad); !errors.Is(err, catalog.ErrInvalidEdition) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
	// A replay still returns the copy when its place has been deleted since.
	shelf, err := lib.CreatePlace(ctx, l.ID, library.PlaceInput{Name: "Shelf"})
	if err != nil {
		t.Fatal(err)
	}
	placed := scan.TitleInput{LibraryID: l.ID, Title: "On The Shelf", Authors: []string{"Ada Invented"}, PlaceID: &shelf.ID, IdempotencyKey: "request-0020"}
	onShelf, err := svc.AddByTitle(ctx, placed)
	if err != nil {
		t.Fatal(err)
	}
	if err := lib.DeletePlace(ctx, shelf.ID); err != nil {
		t.Fatal(err)
	}
	if res, err = svc.AddByTitle(ctx, placed); err != nil || res.Instance.ID != onShelf.Instance.ID {
		t.Fatalf("replay after the place went: %v %+v", err, res)
	}
	// Editing a copy keeps the flag; saying it is right clears it.
	kept, err := lib.UpdateInstance(ctx, first.Instance.ID, library.InstanceInput{EditionID: first.Instance.EditionID, Notes: "blue spine"})
	if err != nil || !kept.ToCheck {
		t.Fatalf("edit: %v %+v", err, kept)
	}
	no := false
	done, err := lib.UpdateInstance(ctx, first.Instance.ID, library.InstanceInput{EditionID: first.Instance.EditionID, ToCheck: &no})
	if err != nil || done.ToCheck {
		t.Fatalf("checked: %v %+v", err, done)
	}
}

// A book typed by hand keeps its ISBN, so that scanning it later knows it is owned.
func TestAddByTitleKeepsTheISBN(t *testing.T) {
	ctx := context.Background()
	pool := dbtest.Pool(t)
	a, err := auth.NewService(pool, auth.RegistrationOpen)
	if err != nil {
		t.Fatal(err)
	}
	u, err := a.Register(ctx, "me@example.org", "tulips in the garden", "Me")
	if err != nil {
		t.Fatal(err)
	}
	ctx = authz.With(ctx, &authz.Principal{UserID: u.ID, Via: "session"})
	lib := library.NewService(pool)
	l, err := lib.CreateLibrary(ctx, "Home")
	if err != nil {
		t.Fatal(err)
	}
	cat := catalog.NewService(pool, catalog.Config{})
	svc := scan.New(cat, lib)
	in := scan.TitleInput{LibraryID: l.ID, Title: "The Glass Orchard", Authors: []string{"Ada Invented"},
		ISBN: "978-0-306-40615-7", Checked: true, IdempotencyKey: "request-0001"}

	first, err := svc.AddByTitle(ctx, in)
	if err != nil || first.Status != scan.Added || first.Instance.ToCheck {
		t.Fatalf("add: %v %+v", err, first)
	}
	if first.Edition.Isbn13 == nil || *first.Edition.Isbn13 != "9780306406157" {
		t.Fatalf("isbn not kept: %v", first.Edition.Isbn13)
	}
	// A refresh from providers must not overwrite what was typed.
	for _, field := range []string{`"title"`, `"authors"`} {
		if !strings.Contains(string(first.Edition.Provenance), field) {
			t.Errorf("%s not marked as typed by hand: %s", field, first.Edition.Provenance)
		}
	}
	// The same ISBN under any title is a book already on the shelves.
	other := in
	other.Title, other.IdempotencyKey = "Another Title", "request-0002"
	if res, err := svc.AddByTitle(ctx, other); err != nil || res.Status != scan.AlreadyOwned {
		t.Fatalf("same isbn: %v %+v", err, res)
	}
	// The key of one book cannot be reused for the same words under another ISBN.
	reused := in
	reused.ISBN = "9782070612758"
	if _, err := svc.AddByTitle(ctx, reused); !errors.Is(err, library.ErrIdempotencyConflict) {
		t.Fatalf("reused key: %v", err)
	}
	bad := in
	bad.ISBN, bad.IdempotencyKey = "9780306406158", "request-0003"
	if _, err := svc.AddByTitle(ctx, bad); !errors.Is(err, catalog.ErrInvalidISBN) {
		t.Fatalf("bad isbn: %v", err)
	}
}
