package catalog_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/larueli/biblisann/internal/authz"
	"github.com/larueli/biblisann/internal/catalog"
)

type dupEnv struct {
	t    *testing.T
	svc  *catalog.Service
	pool *pgxpool.Pool
	user uuid.UUID
	ctx  context.Context // an administrator's browser session
}

func newDupEnv(t *testing.T) dupEnv {
	t.Helper()
	svc, pool, user := namesEnv(t)
	ctx := authz.With(context.Background(), &authz.Principal{UserID: user, IsAdmin: true, Via: "session"})
	return dupEnv{t: t, svc: svc, pool: pool, user: user, ctx: ctx}
}

func (e dupEnv) add(title, series string, authors ...string) uuid.UUID {
	e.t.Helper()
	ed, _, err := e.svc.Create(context.Background(), e.user,
		catalog.EditionInput{Title: title, Authors: authors, Series: series}, "", nil)
	if err != nil {
		e.t.Fatal(err)
	}
	return ed.ID
}

func (e dupEnv) id(table, name string) (id uuid.UUID) {
	e.t.Helper()
	if err := e.pool.QueryRow(context.Background(), "SELECT id FROM "+table+" WHERE name = $1", name).Scan(&id); err != nil {
		e.t.Fatalf("%s %q: %v", table, name, err)
	}
	return id
}

// pairs lists the suggested duplicates as "A | B", each pair and the list sorted.
func (e dupEnv) pairs(kind catalog.NameKind) []string {
	e.t.Helper()
	found, err := e.svc.Duplicates(e.ctx, kind)
	if err != nil {
		e.t.Fatal(err)
	}
	out := []string{}
	for _, p := range found {
		a, b := p.A.Name, p.B.Name
		if b < a {
			a, b = b, a
		}
		out = append(out, a+" | "+b)
	}
	slices.Sort(out)
	return out
}

func TestSimilarAuthors(t *testing.T) {
	for _, tc := range []struct {
		name, a, b string
		similar    bool
	}{
		{"a typo", "Marlowe Quintrell", "Marlowe Quintrel", true},
		{"words in another order", "Imogen Vasquez", "Vasquez Imogen", true},
		{"an initial", "J. Harrowgate", "Jane Harrowgate", true},
		{"initials of two words", "A. B. Thistlewood", "Ada Beatrix Thistlewood", true},
		{"another first name", "Jane Harrowgate", "Joan Harrowgate", false},
		{"a shared surname", "Peregrine Ashcombe", "Rowan Ashcombe", false},
		{"nothing in common", "Peregrine Ashcombe", "Tobias Underhill", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newDupEnv(t)
			e.add("One", "", tc.a)
			e.add("Two", "", tc.b)
			if got := e.pairs(catalog.Authors); (len(got) == 1) != tc.similar {
				t.Errorf("%q and %q: pairs %v, want similar %v", tc.a, tc.b, got, tc.similar)
			}
		})
	}
}

func TestSimilarSeries(t *testing.T) {
	e := newDupEnv(t)
	e.add("One", "The Lantern Cycle")
	e.add("Two", "The Lantern Cycles")
	e.add("Three", "T. Lantern Cycle") // an initial means nothing in a series name
	e.add("Four", "Salt Roads")
	got := e.pairs(catalog.Series)
	if !slices.Contains(got, "The Lantern Cycle | The Lantern Cycles") {
		t.Errorf("pairs %v", got)
	}
	for _, p := range got {
		if p == "Salt Roads | The Lantern Cycle" {
			t.Errorf("unrelated series suggested: %v", got)
		}
	}
}

func TestDuplicatesShowBooksAndForgetDismissedPairs(t *testing.T) {
	e := newDupEnv(t)
	e.add("Harbour", "", "Marlowe Quintrell")
	e.add("Estuary", "The Lantern Cycle", "Marlowe Quintrell")
	e.add("Delta", "", "Marlowe Quintrel")

	found, err := e.svc.Duplicates(e.ctx, catalog.Authors)
	if err != nil || len(found) != 1 {
		t.Fatalf("pairs %v: %v", found, err)
	}
	// The record with more books comes first: it is the one to keep.
	if a, b := found[0].A, found[0].B; a.Books != 2 || !slices.Equal(a.Titles, []string{"Estuary", "Harbour"}) || b.Books != 1 {
		t.Errorf("pair %+v", found[0])
	}

	if err := e.svc.Dismiss(e.ctx, catalog.Authors, found[0].B.ID, found[0].A.ID); err != nil {
		t.Fatal(err)
	}
	if got := e.pairs(catalog.Authors); len(got) != 0 {
		t.Errorf("a dismissed pair came back: %v", got)
	}
}

func TestMergeAuthors(t *testing.T) {
	e := newDupEnv(t)
	e.add("Harbour", "", "Marlowe Quintrell")
	other := e.add("Delta", "", "Marlowe Quintrel", "Imogen Vasquez")
	both := e.add("Anthology", "", "Marlowe Quintrel", "Marlowe Quintrell")
	keep, from := e.id("authors", "Marlowe Quintrell"), e.id("authors", "Marlowe Quintrel")

	// A copy in a library, a list entry: their names follow, and offline clients are told.
	var library uuid.UUID
	scan := func(dst any, query string, args ...any) {
		t.Helper()
		if err := e.pool.QueryRow(context.Background(), query, args...).Scan(dst); err != nil {
			t.Fatal(err)
		}
	}
	scan(&library, "INSERT INTO libraries (name) VALUES ('Home') RETURNING id")
	var instance, list uuid.UUID
	scan(&instance, "INSERT INTO instances (library_id, edition_id) VALUES ($1, $2) RETURNING id", library, other)
	scan(&list, "INSERT INTO lists (library_id, name) VALUES ($1, 'Later') RETURNING id", library)
	var item uuid.UUID
	scan(&item, "INSERT INTO list_items (list_id, title, authors) VALUES ($1, 'Wished', '{Marlowe Quintrel}') RETURNING id", list)
	before := count(t, e.pool, "SELECT count(*) FROM changes WHERE entity_id = $1", instance)

	if err := e.svc.Merge(e.ctx, catalog.Authors, keep, from); err != nil {
		t.Fatal(err)
	}

	var authors []string
	scan(&authors, "SELECT authors FROM editions WHERE id = $1", other)
	if !slices.Equal(authors, []string{"Marlowe Quintrell", "Imogen Vasquez"}) {
		t.Errorf("edition authors %q", authors)
	}
	scan(&authors, "SELECT authors FROM editions WHERE id = $1", both)
	if !slices.Equal(authors, []string{"Marlowe Quintrell"}) {
		t.Errorf("one author once: %q", authors)
	}
	scan(&authors, "SELECT w.authors FROM works w JOIN editions e ON e.work_id = w.id WHERE e.id = $1", other)
	if !slices.Equal(authors, []string{"Marlowe Quintrell", "Imogen Vasquez"}) {
		t.Errorf("work authors %q", authors)
	}
	scan(&authors, "SELECT authors FROM list_items WHERE id = $1", item)
	if !slices.Equal(authors, []string{"Marlowe Quintrell"}) {
		t.Errorf("list authors %q", authors)
	}
	if n := count(t, e.pool, "SELECT count(*) FROM authors WHERE id = $1", from); n != 0 {
		t.Error("the merged record is still there")
	}
	if after := count(t, e.pool, "SELECT count(*) FROM changes WHERE entity_id = $1", instance); after <= before {
		t.Error("no change recorded for the offline index")
	}
	// The old spelling now lands on the record kept.
	later := e.add("Later", "", "marlowe quintrel")
	scan(&authors, "SELECT authors FROM editions WHERE id = $1", later)
	if !slices.Equal(authors, []string{"Marlowe Quintrell"}) {
		t.Errorf("old spelling: %q", authors)
	}
}

func TestMergeSeriesKeepsDismissals(t *testing.T) {
	e := newDupEnv(t)
	a := e.add("One", "The Lantern Cycle")
	e.add("Two", "The Lantern Cycles")
	e.add("Three", "The Lantern Cycled")
	keep, from, third := e.id("series", "The Lantern Cycle"), e.id("series", "The Lantern Cycles"), e.id("series", "The Lantern Cycled")
	if err := e.svc.Dismiss(e.ctx, catalog.Series, from, third); err != nil {
		t.Fatal(err)
	}
	if err := e.svc.Merge(e.ctx, catalog.Series, keep, from); err != nil {
		t.Fatal(err)
	}
	var series string
	if err := e.pool.QueryRow(context.Background(), "SELECT series_name FROM editions WHERE id = $1", a).Scan(&series); err != nil || series != "The Lantern Cycle" {
		t.Errorf("series %q: %v", series, err)
	}
	if n := count(t, e.pool, "SELECT count(*) FROM editions WHERE series_id = $1", keep); n != 2 {
		t.Errorf("books in the kept series: %d", n)
	}
	if got := e.pairs(catalog.Series); len(got) != 0 {
		t.Errorf("'not the same' was lost in the merge: %v", got)
	}
}

func TestRename(t *testing.T) {
	e := newDupEnv(t)
	book := e.add("Harbour", "", "marlowe QUINTRELL")
	e.add("Delta", "", "Imogen Vasquez")
	id := e.id("authors", "marlowe QUINTRELL")

	authorsOf := func(edition uuid.UUID) (a []string) {
		t.Helper()
		if err := e.pool.QueryRow(context.Background(), "SELECT authors FROM editions WHERE id = $1", edition).Scan(&a); err != nil {
			t.Fatal(err)
		}
		return a
	}
	// A badly spelled first occurrence is corrected.
	if err := e.svc.Rename(e.ctx, catalog.Authors, id, "Quintrell, Marlowe"); err != nil {
		t.Fatal(err)
	}
	if got := authorsOf(book); !slices.Equal(got, []string{"Marlowe Quintrell"}) {
		t.Errorf("after rename: %q", got)
	}
	// Another name altogether: the old one still leads to this record.
	if err := e.svc.Rename(e.ctx, catalog.Authors, id, "M. Q. Penhallow"); err != nil {
		t.Fatal(err)
	}
	if got := authorsOf(e.add("Later", "", "Marlowe Quintrell")); !slices.Equal(got, []string{"M. Q. Penhallow"}) {
		t.Errorf("old name: %q", got)
	}
	record, err := e.svc.NameRecord(e.ctx, catalog.Authors, id)
	if err != nil || record.Name != "M. Q. Penhallow" || record.Books != 2 || len(record.Spellings) != 2 {
		t.Errorf("record %+v: %v", record, err)
	}
	// The name in use cannot be removed; an old one can, and then stands on its own again.
	if err := e.svc.RemoveSpelling(e.ctx, catalog.Authors, id, "M. Q. Penhallow"); !errors.Is(err, catalog.ErrCurrentName) {
		t.Errorf("removing the current name: %v", err)
	}
	if err := e.svc.RemoveSpelling(e.ctx, catalog.Authors, id, "Quintrell, Marlowe"); err != nil {
		t.Fatal(err)
	}
	if got := authorsOf(e.add("Latest", "", "Marlowe Quintrell")); !slices.Equal(got, []string{"Marlowe Quintrell"}) {
		t.Errorf("removed spelling: %q", got)
	}
	if got := authorsOf(book); !slices.Equal(got, []string{"M. Q. Penhallow"}) {
		t.Errorf("removing a spelling changed a book: %q", got)
	}

	// Refused: somebody else's name, nothing, too long, a record that does not exist.
	if err := e.svc.Rename(e.ctx, catalog.Authors, id, "imogen vasquez"); !errors.Is(err, catalog.ErrNameTaken) {
		t.Errorf("a taken name: %v", err)
	}
	for _, bad := range []string{"", "  \u200b ", string(make([]byte, 301))} {
		if err := e.svc.Rename(e.ctx, catalog.Authors, id, bad); !errors.Is(err, catalog.ErrInvalidEdition) {
			t.Errorf("name %q: %v", bad, err)
		}
	}
	if err := e.svc.Rename(e.ctx, catalog.Authors, uuid.New(), "Somebody"); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("unknown record: %v", err)
	}
	if err := e.svc.Merge(e.ctx, catalog.Authors, id, id); !errors.Is(err, catalog.ErrInvalidEdition) {
		t.Errorf("merging a record into itself: %v", err)
	}
	if err := e.svc.Merge(e.ctx, catalog.Authors, id, uuid.New()); !errors.Is(err, catalog.ErrNotFound) {
		t.Errorf("merging an unknown record: %v", err)
	}
}

// The catalog is shared by every library: only an administrator's browser session changes it.
func TestNamesAreAdministratorsOnly(t *testing.T) {
	e := newDupEnv(t)
	e.add("Harbour", "", "Marlowe Quintrell")
	e.add("Delta", "", "Marlowe Quintrel")
	a, b := e.id("authors", "Marlowe Quintrell"), e.id("authors", "Marlowe Quintrel")
	for name, p := range map[string]*authz.Principal{
		"a member":               {UserID: e.user, Via: "session"},
		"an administrator token": {UserID: e.user, IsAdmin: true, Via: "token"},
	} {
		ctx := authz.With(context.Background(), p)
		_, listErr := e.svc.Duplicates(ctx, catalog.Authors)
		_, readErr := e.svc.NameRecord(ctx, catalog.Authors, a)
		for op, err := range map[string]error{
			"duplicates": listErr, "record": readErr,
			"rename":  e.svc.Rename(ctx, catalog.Authors, a, "Other"),
			"merge":   e.svc.Merge(ctx, catalog.Authors, a, b),
			"dismiss": e.svc.Dismiss(ctx, catalog.Authors, a, b),
			"remove":  e.svc.RemoveSpelling(ctx, catalog.Authors, a, "Marlowe Quintrell"),
		} {
			if !errors.Is(err, authz.ErrNotFound) {
				t.Errorf("%s may %s: %v", name, op, err)
			}
		}
	}
}

func TestSimilarNewNames(t *testing.T) {
	e := newDupEnv(t)
	first := e.add("Harbour", "The Lantern Cycle", "Marlowe Quintrell")
	new := e.add("Delta", "The Lantern Cycles", "Marlowe Quintrel", "Imogen Vasquez")
	got, err := e.svc.SimilarNewNames(context.Background(), new)
	if err != nil || !slices.Equal(got, []string{"Marlowe Quintrel", "The Lantern Cycles"}) {
		t.Errorf("new names %q: %v", got, err)
	}
	e.add("Estuary", "The Lantern Cycle", "Marlowe Quintrell")
	if got, _ := e.svc.SimilarNewNames(context.Background(), first); len(got) != 0 {
		t.Errorf("names that are not new: %q", got)
	}
}

// A merged record's labels move to the one kept, once each.
func TestMergeMovesLabels(t *testing.T) {
	for _, kind := range []catalog.NameKind{catalog.Authors, catalog.Series} {
		t.Run(string(kind), func(t *testing.T) {
			e := newDupEnv(t)
			e.add("Harbour", "The Lantern Cycle", "Marlowe Quintrell")
			e.add("Delta", "The Lantern Cycles", "Marlowe Quintrel")
			table, column, names := "authors", "author_id", [2]string{"Marlowe Quintrell", "Marlowe Quintrel"}
			if kind == catalog.Series {
				table, column, names = "series", "series_id", [2]string{"The Lantern Cycle", "The Lantern Cycles"}
			}
			keep, other := e.id(table, names[0]), e.id(table, names[1])
			for _, q := range []string{
				"INSERT INTO labels (owner_id, name, color) VALUES ($1, 'Both', 'red'), ($1, 'Other only', 'red')",
				"INSERT INTO label_links (label_id, " + column + ") SELECT id, '" + keep.String() + "' FROM labels WHERE name = 'Both' AND owner_id = $1",
				"INSERT INTO label_links (label_id, " + column + ") SELECT id, '" + other.String() + "' FROM labels WHERE owner_id = $1",
			} {
				if _, err := e.pool.Exec(context.Background(), q, e.user); err != nil {
					t.Fatal(err)
				}
			}
			if err := e.svc.Merge(e.ctx, kind, keep, other); err != nil {
				t.Fatal(err)
			}
			if n := count(t, e.pool, "SELECT count(*) FROM label_links WHERE "+column+" = $1", keep); n != 2 {
				t.Errorf("labels on the record kept: %d", n)
			}
		})
	}
}
