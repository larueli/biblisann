package api

import "testing"

func TestPriceAsDecimal(t *testing.T) {
	for _, tc := range []struct {
		amount string
		cents  int64
		out    string
	}{
		{"8", 800, "8.00"},
		{"8.5", 850, "8.50"},
		{"0.05", 5, "0.05"},
		{"1234.56", 123456, "1234.56"},
	} {
		m := (&priceBody{Amount: tc.amount, Currency: "EUR"}).toMoney()
		if m == nil || m.Cents != tc.cents || m.Currency != "EUR" {
			t.Fatalf("%s: %+v", tc.amount, m)
		}
		if got := toPrice(&m.Cents, &m.Currency); got.Amount != tc.out {
			t.Errorf("%s: %s", tc.amount, got.Amount)
		}
	}
	if m := (&priceBody{}).toMoney(); m.Currency != "" || m.Cents != 0 {
		t.Errorf("an empty amount clears the price: %+v", m)
	}
	if (*priceBody)(nil).toMoney() != nil || toPrice(nil, nil) != nil {
		t.Error("no price stays no price")
	}
}
