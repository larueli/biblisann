package providers

import (
	"context"
	"testing"
)

func TestParsePrice(t *testing.T) {
	cases := map[string]Price{
		"8,70 EUR":         {870, "EUR"},
		"19.90 EUR":        {1990, "EUR"},
		"22 €":             {2200, "EUR"},
		"8,5 EUR (France)": {850, "EUR"},
		"95 F":             {9500, "FRF"},
		"32 FF":            {3200, "FRF"},
		"14,50 CHF":        {1450, "CHF"},
		"Gratuit":          {},
		"12":               {},
		"$ 9.99":           {},
		"prix non indiqué": {},
		"999999999999 EUR": {},
	}
	for in, want := range cases {
		if got := ParsePrice(in); got != want {
			t.Errorf("ParsePrice(%q) = %+v, want %+v", in, got, want)
		}
	}
}

// A record can describe two bindings: the price is the one of the ISBN that was asked for.
func TestBnFTakesThePriceOfTheAskedISBN(t *testing.T) {
	body := `<searchRetrieveResponse><records><record><recordData><record>
	  <datafield tag="010"><subfield code="a">978-2-07-000000-1</subfield><subfield code="d">25 EUR</subfield></datafield>
	  <datafield tag="010"><subfield code="a">978-0-306-40615-7</subfield><subfield code="d">8,70 EUR</subfield></datafield>
	  <datafield tag="200"><subfield code="a">The Glass Orchard</subfield></datafield>
	</record></recordData></record></records></searchRetrieveResponse>`
	b := BnF{Fetcher: &fakeFetcher{status: 200, body: body}}
	for isbn, want := range map[string]Price{"9780306406157": {870, "EUR"}, "9782070612758": {}} {
		r, err := b.Lookup(context.Background(), isbn)
		if err != nil || r == nil {
			t.Fatal(r, err)
		}
		if r.ListPrice != want {
			t.Errorf("%s: %+v, want %+v", isbn, r.ListPrice, want)
		}
	}
}
