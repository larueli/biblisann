package account_test

import (
	"bytes"
	"io"
	"slices"
	"sort"
	"testing"

	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/files"
	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/storage"
)

// withFiles gives a test server a file store with the given per-file bound.
func (e *env) withFiles(t *testing.T, maxBytes int64) *files.Service {
	t.Helper()
	store, err := storage.NewLocal(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	svc := files.NewService(e.pool, store, e.lib, files.Limits{MaxBytes: maxBytes})
	e.acc.SetFiles(svc)
	return svc
}

func TestLibraryExportCarriesFiles(t *testing.T) {
	e := newEnv(t)
	source := e.withFiles(t, 1<<20)
	a, aid := e.user(t, "a@example.org", true)
	lib, _ := e.lib.CreateLibrary(a, "Home")
	shelf, _ := e.lib.CreatePlace(a, lib.ID, library.PlaceInput{Name: "Shelf"})
	ed, _, _ := e.cat.Create(a, aid, catalog.EditionInput{Title: "Zine", Authors: []string{"Me"}}, "", nil)
	inst, _ := e.lib.AddInstance(a, lib.ID, library.InstanceInput{EditionID: ed.ID}, "")
	for _, f := range []struct {
		target     files.Target
		role, name string
		data       []byte
	}{
		{files.Target{Instance: inst.ID}, "spine", "side.png", png8()},
		{files.Target{Instance: inst.ID}, "file", "receipt.txt", []byte("paid 8 euros")},
		{files.Target{Place: shelf.ID}, "file", "list.txt", []byte("lent to nobody")},
	} {
		if _, err := source.Add(a, f.target, f.role, f.name, f.data); err != nil {
			t.Fatal(err)
		}
	}
	var buf bytes.Buffer
	if err := e.acc.ExportLibrary(a, lib.ID, &buf); err != nil {
		t.Fatal(err)
	}

	// restoring on another server
	restore := func(maxBytes int64) (got []string, imported, skipped int) {
		t.Helper()
		other := newEnv(t)
		target := other.withFiles(t, maxBytes)
		o, _ := other.user(t, "b@example.org", true)
		rep, err := other.acc.ImportLibrary(o, bytes.NewReader(buf.Bytes()))
		if err != nil {
			t.Fatal(err)
		}
		list := func(at files.Target, where string) {
			fs, err := target.List(o, at)
			if err != nil {
				t.Fatal(err)
			}
			for _, f := range fs {
				_, rc, err := target.Open(o, f.ID)
				if err != nil {
					t.Fatal(err)
				}
				data, _ := io.ReadAll(rc)
				_ = rc.Close()
				if f.Picture {
					data = []byte("(picture)")
				}
				got = append(got, where+" "+f.Role+" "+f.Name+" "+string(data))
			}
		}
		copies, _ := other.lib.ListInstances(o, rep.LibraryIDs[0], "", 10)
		list(files.Target{Instance: copies.Items[0].ID}, "copy")
		places, _ := other.lib.ListPlaces(o, rep.LibraryIDs[0])
		list(files.Target{Place: places[0].ID}, "shelf")
		sort.Strings(got)
		return got, rep.Files, rep.FilesSkipped
	}

	got, imported, skipped := restore(1 << 20)
	want := []string{"copy file receipt.txt paid 8 euros", "copy spine side.jpg (picture)", "shelf file list.txt lent to nobody"}
	if !slices.Equal(got, want) || imported != 3 || skipped != 0 {
		t.Errorf("restored %q (%d imported, %d skipped)", got, imported, skipped)
	}
	// a stricter server keeps what it accepts and says what it left out
	got, imported, skipped = restore(12)
	if imported != 1 || skipped != 2 {
		t.Errorf("small limit: %q (%d imported, %d skipped)", got, imported, skipped)
	}
	// and one with attached files turned off still restores the library
	got, imported, skipped = restore(0)
	if len(got) != 0 || imported != 0 || skipped != 3 {
		t.Errorf("files off: %q (%d imported, %d skipped)", got, imported, skipped)
	}
}
