package account_test

import (
	"archive/tar"
	"bytes"
	"errors"
	"io"
	"slices"
	"testing"

	"github.com/larueli/biblisann/internal/account"
	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/labels"
	"github.com/larueli/biblisann/internal/library"
)

// Shared labels travel with their library, private ones with the account (ADR 0034).
func TestExportsCarryLabels(t *testing.T) {
	e := newEnv(t)
	a, aid := e.user(t, "a@example.org", false)
	tags := labels.NewService(e.pool, e.lib)

	lib, _ := e.lib.CreateLibrary(a, "Home")
	shelf, _ := e.lib.CreatePlace(a, lib.ID, library.PlaceInput{Name: "Shelf"})
	ed, _, err := e.cat.Create(a, aid, catalog.EditionInput{Title: "Harbour", Authors: []string{"Marlowe Quintrell"}, Series: "Tides"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.lib.AddInstance(a, lib.ID, library.InstanceInput{EditionID: ed.ID}, ""); err != nil {
		t.Fatal(err)
	}
	libList, _ := e.lists.Create(a, "Later", &lib.ID)
	ownList, _ := e.lists.Create(a, "Mine", nil)
	var author, series [16]byte
	if err := e.pool.QueryRow(a, "SELECT a.id, s.id FROM authors a, series s").Scan(&author, &series); err != nil {
		t.Fatal(err)
	}
	shared, _ := tags.Create(a, "Signed", "red", &lib.ID)
	private, _ := tags.Create(a, "Favourite", "teal", nil)
	targets := map[labels.Kind][16]byte{labels.Works: ed.WorkID, labels.Authors: author, labels.Series: series, labels.Places: shelf.ID, labels.Lists: libList.ID}
	for kind, id := range targets {
		for _, label := range []labels.Label{shared, private} {
			if err := tags.Apply(a, label.ID, kind, id); err != nil {
				t.Fatalf("%s: %v", kind, err)
			}
		}
	}
	if err := tags.Apply(a, private.ID, labels.Lists, ownList.ID); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	if err := e.acc.ExportAccount(a, &buf); err != nil {
		t.Fatal(err)
	}
	b, _ := e.user(t, "b@example.org", false)
	rep, err := e.acc.ImportAccount(b, bytes.NewReader(buf.Bytes()))
	if err != nil {
		t.Fatal(err)
	}
	if rep.Labels != 2 {
		t.Errorf("labels restored: %d", rep.Labels)
	}

	// Every label is on the importer's copy of each thing: the new places and lists, and the book,
	// author and series.
	found := func(query string, args ...any) []string {
		t.Helper()
		var out []string
		rows, err := e.pool.Query(b, query, args...)
		if err != nil {
			t.Fatal(err)
		}
		defer rows.Close()
		for rows.Next() {
			var s string
			if err := rows.Scan(&s); err != nil {
				t.Fatal(err)
			}
			out = append(out, s)
		}
		return out
	}
	got := found(`SELECT l.name || ' ' || CASE WHEN k.work_id IS NOT NULL THEN 'work' WHEN k.author_id IS NOT NULL THEN 'author'
			WHEN k.series_id IS NOT NULL THEN 'series' WHEN k.place_id IS NOT NULL THEN 'place' ELSE 'list' END
		FROM label_links k JOIN labels l ON l.id = k.label_id
		WHERE (l.library_id = $1 OR l.owner_id = (SELECT user_id FROM library_members WHERE library_id = $1))
		  AND (k.place_id IS NULL OR k.place_id IN (SELECT id FROM places WHERE library_id = $1))
		  AND (k.list_id IS NULL OR k.list_id IN (SELECT id FROM lists WHERE library_id = $1 OR owner_id = l.owner_id))
		ORDER BY 1`, rep.LibraryIDs[0])
	want := []string{"Favourite author", "Favourite list", "Favourite list", "Favourite place", "Favourite series", "Favourite work",
		"Signed author", "Signed list", "Signed place", "Signed series", "Signed work"}
	if !slices.Equal(got, want) {
		t.Errorf("restored %q", got)
	}

	// Importing again into the same account reuses the private label of that name.
	if _, err := e.acc.ImportAccount(b, bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatalf("second import: %v", err)
	}
	if n := found("SELECT name FROM labels WHERE owner_id IS NOT NULL AND name = 'Favourite'"); len(n) != 2 {
		t.Errorf("private labels of both users: %q", n)
	}
}

// rewrite returns the archive with old replaced by replacement in every entry.
func rewrite(t *testing.T, archive []byte, old, replacement string) []byte {
	t.Helper()
	in := tar.NewReader(bytes.NewReader(archive))
	var buf bytes.Buffer
	out := tar.NewWriter(&buf)
	for {
		h, err := in.Next()
		if errors.Is(err, io.EOF) {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(in)
		if err != nil {
			t.Fatal(err)
		}
		data = bytes.ReplaceAll(data, []byte(old), []byte(replacement))
		h.Size = int64(len(data))
		if err := out.WriteHeader(h); err != nil {
			t.Fatal(err)
		}
		if _, err := out.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := out.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func TestImportingLabelsAddsNothingToTheCatalog(t *testing.T) {
	e := newEnv(t)
	a, aid := e.user(t, "a@example.org", false)
	tags := labels.NewService(e.pool, e.lib)
	lib, _ := e.lib.CreateLibrary(a, "Home")
	ed, _, err := e.cat.Create(a, aid, catalog.EditionInput{Title: "Harbour", Authors: []string{"Marlowe Quintrell"}, Publisher: "Tide Press"}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.lib.AddInstance(a, lib.ID, library.InstanceInput{EditionID: ed.ID}, ""); err != nil {
		t.Fatal(err)
	}
	private, _ := tags.Create(a, "Favourite", "teal", nil)
	if err := tags.Apply(a, private.ID, labels.Works, ed.WorkID); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := e.acc.ExportAccount(a, &buf); err != nil {
		t.Fatal(err)
	}
	// A name that is the same once cleaned joins the label it names.
	untidy := rewrite(t, buf.Bytes(), `"name":"Favourite"`, `"name":"  Favourite "`)
	if _, err := e.acc.ImportAccount(a, bytes.NewReader(untidy)); err != nil {
		t.Fatalf("untidy label name: %v", err)
	}
	var editions int
	if err := e.pool.QueryRow(a, "SELECT count(*) FROM editions").Scan(&editions); err != nil || editions != 1 {
		t.Errorf("editions: %d %v", editions, err)
	}
	bad := rewrite(t, buf.Bytes(), `"name":"Favourite"`, `"name":"a\u0000b"`)
	if _, err := e.acc.ImportAccount(a, bytes.NewReader(bad)); !errors.Is(err, account.ErrArchive) {
		t.Errorf("NUL in a label name: %v", err)
	}
}

func TestLibraryExportNamesOnlyWhatTheLibraryHolds(t *testing.T) {
	e := newEnv(t)
	a, aid := e.user(t, "a@example.org", false)
	tags := labels.NewService(e.pool, e.lib)
	lib, _ := e.lib.CreateLibrary(a, "Home")
	ed, _, err := e.cat.Create(a, aid, catalog.EditionInput{Title: "Harbour", Authors: []string{"Marlowe Quintrell"}}, "", nil)
	if err != nil {
		t.Fatal(err)
	}
	inst, err := e.lib.AddInstance(a, lib.ID, library.InstanceInput{EditionID: ed.ID}, "")
	if err != nil {
		t.Fatal(err)
	}
	var author [16]byte
	if err := e.pool.QueryRow(a, "SELECT id FROM authors").Scan(&author); err != nil {
		t.Fatal(err)
	}
	shared, _ := tags.Create(a, "Signed", "red", &lib.ID)
	for kind, id := range map[labels.Kind][16]byte{labels.Works: ed.WorkID, labels.Authors: author} {
		if err := tags.Apply(a, shared.ID, kind, id); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := e.pool.Exec(a, "UPDATE instances SET deleted_at = now() WHERE id = $1", inst.ID); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := e.acc.ExportLibrary(a, lib.ID, &buf); err != nil {
		t.Fatal(err)
	}
	for _, name := range []string{"Harbour", "Quintrell"} {
		if bytes.Contains(buf.Bytes(), []byte(name)) {
			t.Errorf("the export names %q", name)
		}
	}
}
