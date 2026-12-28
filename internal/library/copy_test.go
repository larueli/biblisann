package library_test

import (
	"errors"
	"testing"

	"github.com/larueli/biblisann/internal/library"
)

func TestPriceAndFormatOfACopy(t *testing.T) {
	e := newEnv(t)
	owner, uid := e.user(t, "owner@example.org")
	lib, err := e.lib.CreateLibrary(owner, "Home")
	if err != nil {
		t.Fatal(err)
	}
	ed := e.edition(t, uid, "", "Zine")
	format := func(s string) *string { return &s }
	inst, err := e.lib.AddInstance(owner, lib.ID, library.InstanceInput{EditionID: ed.ID,
		Format: format("pocket"), Price: &library.Money{Cents: 850, Currency: "EUR"}}, "")
	if err != nil {
		t.Fatal(err)
	}
	check := func(step, wantFormat string, wantCents int64, wantCurrency string) {
		t.Helper()
		got, err := e.lib.GetInstance(owner, inst.ID)
		if err != nil {
			t.Fatal(err)
		}
		var cents int64
		var currency string
		if got.PriceCents != nil && got.Currency != nil {
			cents, currency = *got.PriceCents, *got.Currency
		}
		if got.Format != wantFormat || cents != wantCents || currency != wantCurrency {
			t.Errorf("%s: %q %d %q", step, got.Format, cents, currency)
		}
	}
	update := func(in library.InstanceInput) error {
		in.EditionID = ed.ID
		_, err := e.lib.UpdateInstance(owner, inst.ID, in)
		return err
	}
	check("added", "pocket", 850, "EUR")

	// A client that does not know these fields must not erase them.
	if err := update(library.InstanceInput{Notes: "moved"}); err != nil {
		t.Fatal(err)
	}
	check("left out", "pocket", 850, "EUR")

	if err := update(library.InstanceInput{Format: format(""), Price: &library.Money{}}); err != nil {
		t.Fatal(err)
	}
	check("cleared", "", 0, "")

	for name, in := range map[string]library.InstanceInput{
		"format":   {Format: format("scroll")},
		"currency": {Price: &library.Money{Cents: 1, Currency: "euro"}},
		"negative": {Price: &library.Money{Cents: -1, Currency: "EUR"}},
		"no unit":  {Price: &library.Money{Cents: 1}},
	} {
		if err := update(in); !errors.Is(err, library.ErrInvalid) {
			t.Errorf("%s: %v, want invalid", name, err)
		}
	}
}
