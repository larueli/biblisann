package account_test

import (
	"bytes"
	"testing"

	"github.com/larueli/biblisann/internal/catalog"
	"github.com/larueli/biblisann/internal/library"
)

func TestExportKeepsPriceAndFormat(t *testing.T) {
	e := newEnv(t)
	a, aid := e.user(t, "a@example.org", true)
	b, _ := e.user(t, "b@example.org", false)
	lib, _ := e.lib.CreateLibrary(a, "Home")
	ed, _, _ := e.cat.Create(a, aid, catalog.EditionInput{Title: "The Glass Orchard", Authors: []string{"Ada Invented"}}, "", nil)
	format := "hardcover"
	if _, err := e.lib.AddInstance(a, lib.ID, library.InstanceInput{EditionID: ed.ID, Format: &format,
		Price: &library.Money{Cents: 1250, Currency: "CHF"}}, ""); err != nil {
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
	page, err := e.lib.ListInstances(b, libs[0].ID, "", 10)
	if err != nil || len(page.Items) != 1 {
		t.Fatalf("copies: %v %+v", err, page.Items)
	}
	got, err := e.lib.GetInstance(b, page.Items[0].ID)
	if err != nil || got.Format != "hardcover" || got.PriceCents == nil || *got.PriceCents != 1250 || *got.Currency != "CHF" {
		t.Fatalf("copy: %v %+v", err, got)
	}
}
