package providers

import (
	"regexp"
	"strconv"
	"strings"
)

// Price is an amount in hundredths of an ISO 4217 currency. The zero value is no price.
type Price struct {
	Cents    int64  `json:"cents,omitempty"`
	Currency string `json:"currency,omitempty"`
}

var currencyRe = regexp.MustCompile(`^[A-Z]{3}$`)

// Valid says whether the price is either absent or an amount with a currency code.
func (p Price) Valid() bool {
	if p.Currency == "" {
		return p.Cents == 0
	}
	return p.Cents >= 0 && currencyRe.MatchString(p.Currency)
}

// An amount followed by its currency, as catalogues write it: "8,70 EUR", "95 F".
var priceRe = regexp.MustCompile(`^(\d{1,9})(?:[.,](\d{1,2}))?\s*(€|[A-Z]{1,3})(?:\s*\(.*)?$`)

// Old French catalogue entries write francs "F" or "FF".
var currencyNames = map[string]string{"€": "EUR", "F": "FRF", "FF": "FRF"}

// ParsePrice reads a catalogue price. Anything whose amount or currency is not certain is no price.
func ParsePrice(s string) Price {
	m := priceRe.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return Price{}
	}
	currency := m[3]
	if code, ok := currencyNames[currency]; ok {
		currency = code
	}
	cents, err := strconv.ParseInt(m[1]+(m[2] + "00")[:2], 10, 64)
	if p := (Price{cents, currency}); err == nil && p.Valid() {
		return p
	}
	return Price{}
}
