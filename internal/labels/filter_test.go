package labels_test

import (
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/labels"
	"github.com/larueli/biblisann/internal/library"
)

// Filtering a library by a label also returns books whose author or series carries it; labels on
// places and lists do not spread to books (ADR 0034).
func TestLibraryFilteredByLabel(t *testing.T) {
	e := newEnv(t)
	lib := library.NewService(e.pool)
	count := func(label uuid.UUID) (listed, searched, unplaced int) {
		t.Helper()
		page, err := lib.Find(e.owner, e.home, library.Query{Label: &label, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		found, err := lib.Find(e.owner, e.home, library.Query{Text: "harbour", Label: &label, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		loose, err := lib.Find(e.owner, e.home, library.Query{Unplaced: true, Label: &label, Limit: 10})
		if err != nil {
			t.Fatal(err)
		}
		return len(page.Items), len(found.Items), len(loose.Items)
	}
	for kind, target := range map[labels.Kind]uuid.UUID{
		labels.Works: e.work, labels.Authors: e.author, labels.Series: e.series,
		labels.Places: e.place, labels.Lists: e.list,
	} {
		l, err := e.svc.Create(e.owner, string(kind), "red", &e.home)
		if err != nil {
			t.Fatal(err)
		}
		if a, b, c := count(l.ID); a+b+c != 0 {
			t.Errorf("%s: an unused label matches %d %d %d", kind, a, b, c)
		}
		if err := e.svc.Apply(e.owner, l.ID, kind, target); err != nil {
			t.Fatal(err)
		}
		want := 1
		if kind == labels.Places || kind == labels.Lists {
			want = 0
		}
		if a, b, c := count(l.ID); a != want || b != want || c != want {
			t.Errorf("%s: %d %d %d, want %d", kind, a, b, c, want)
		}
	}

	// Another user's private label, and another library's, do not exist here.
	private, err := e.svc.Create(e.editor, "Mine", "teal", nil)
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := e.svc.Create(e.stranger, "Theirs", "teal", &e.away)
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range []uuid.UUID{private.ID, foreign.ID, uuid.New()} {
		if _, err := lib.Find(e.owner, e.home, library.Query{Label: &id, Limit: 10}); !errors.Is(err, authz.ErrNotFound) {
			t.Errorf("label %s: %v", id, err)
		}
	}
}
