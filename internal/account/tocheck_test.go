package account_test

import (
	"bytes"
	"testing"

	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/library"
)

func TestExportKeepsCopiesToCheck(t *testing.T) {
	e := newEnv(t)
	a, aid := e.user(t, "a@example.org", true)
	b, _ := e.user(t, "b@example.org", false)
	lib, _ := e.lib.CreateLibrary(a, "Home")
	ed, _, _ := e.cat.Create(a, aid, catalog.EditionInput{Title: "The Glass Orchard", Authors: []string{"Ada Invented"}}, "", nil)
	yes := true
	if _, err := e.lib.AddInstance(a, lib.ID, library.InstanceInput{EditionID: ed.ID, ToCheck: &yes}, ""); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := e.acc.ExportAccount(a, &buf); err != nil {
		t.Fatal(err)
	}
	if _, err := e.acc.ImportAccount(b, bytes.NewReader(buf.Bytes())); err != nil {
		t.Fatal(err)
	}
	libs, _ := e.lib.ListLibraries(b)
	if len(libs) != 1 {
		t.Fatalf("libraries: %d", len(libs))
	}
	page, err := e.lib.ListInstances(b, libs[0].ID, "", 10)
	if err != nil || len(page.Items) != 1 || !page.Items[0].ToCheck {
		t.Fatalf("copy: %v %+v", err, page.Items)
	}
}
