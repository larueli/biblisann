package library_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"

	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/reading"
)

func TestFindFiltersAndSorts(t *testing.T) {
	e := newEnv(t)
	ctx, uid := e.user(t, "a@example.org")
	lib, _ := e.lib.CreateLibrary(ctx, "L")
	shelf, _ := e.lib.CreatePlace(ctx, lib.ID, library.PlaceInput{Name: "Shelf"})
	two := 2.0
	one := 1.0
	books := map[string]uuid.UUID{}
	for _, b := range []struct {
		title, author, series string
		pos                   *float64
		place                 *uuid.UUID
	}{
		{title: "Cedar", author: "Ada Ames"},
		{title: "alder", author: "Cyd Cole", series: "Trees", pos: &two, place: &shelf.ID},
		{title: "Birch", author: "Bo Brand", series: "Trees", pos: &one, place: &shelf.ID},
	} {
		ed, _, err := e.cat.Create(ctx, uid, catalog.EditionInput{Title: b.title, Authors: []string{b.author}, Series: b.series, SeriesPos: b.pos}, "", nil)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := e.lib.AddInstance(ctx, lib.ID, library.InstanceInput{EditionID: ed.ID, PlaceID: b.place}, ""); err != nil {
			t.Fatal(err)
		}
		books[b.title] = ed.WorkID
	}
	if _, err := reading.NewService(e.pool).SetStatus(ctx, books["Cedar"], "read", nil, nil); err != nil {
		t.Fatal(err)
	}
	titles := func(q library.Query) []string {
		t.Helper()
		var out []string
		for {
			page, err := e.lib.Find(ctx, lib.ID, q)
			if err != nil {
				t.Fatal(err)
			}
			for _, r := range page.Items {
				out = append(out, r.Title)
			}
			if page.NextCursor == "" {
				return out
			}
			q.Cursor = page.NextCursor
		}
	}
	check := func(name string, q library.Query, want ...string) {
		t.Helper()
		q.Limit = 2 // every case also pages
		if got := titles(q); !slices.Equal(got, want) {
			t.Errorf("%s: %v, want %v", name, got, want)
		}
	}
	check("newest first", library.Query{}, "Birch", "alder", "Cedar")
	check("by title, whatever the case", library.Query{Sort: "title"}, "alder", "Birch", "Cedar")
	check("by author as written", library.Query{Sort: "author"}, "Cedar", "Birch", "alder")
	check("by series and volume", library.Query{Sort: "series"}, "Cedar", "Birch", "alder")
	check("read", library.Query{Status: "read"}, "Cedar")
	check("no status", library.Query{Status: "none"}, "Birch", "alder")
	check("on the shelf, in shelf order", library.Query{Place: &shelf.ID}, "Birch", "alder")
	check("on the shelf, by title", library.Query{Place: &shelf.ID, Sort: "title"}, "alder", "Birch")
	check("search within a place", library.Query{Place: &shelf.ID, Text: "alder"}, "alder")
	check("unplaced", library.Query{Unplaced: true}, "Cedar")
	page, err := e.lib.Find(ctx, lib.ID, library.Query{Text: "cedar"})
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("search: %v %v", page.Items, err)
	}
	var author uuid.UUID
	if err := e.pool.QueryRow(ctx, "SELECT author_id FROM edition_authors WHERE edition_id = $1", page.Items[0].EditionID).Scan(&author); err != nil {
		t.Fatal(err)
	}
	check("by one author", library.Query{Author: &author}, "Cedar")
	for _, bad := range []library.Query{{Sort: "colour"}, {Status: "lost"}} {
		if _, err := e.lib.Find(ctx, lib.ID, bad); !errors.Is(err, library.ErrInvalid) {
			t.Errorf("%+v: %v", bad, err)
		}
	}
}
