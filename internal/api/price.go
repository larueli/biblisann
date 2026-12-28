package api

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/larueli/biblisann/internal/library"
	"github.com/larueli/biblisann/internal/providers"
)

// priceBody carries an amount as a decimal string, so that no client rounds it through a float.
type priceBody struct {
	Amount   string `json:"amount" pattern:"^([0-9]{1,9}([.][0-9]{1,2})?)?$" example:"8.50" doc:"Empty removes the price."`
	Currency string `json:"currency,omitempty" pattern:"^[A-Z]{3}$" example:"EUR" doc:"ISO 4217 code."`
}

// toMoney expects an amount that passed the pattern above.
func (p *priceBody) toMoney() *library.Money {
	if p == nil {
		return nil
	}
	if p.Amount == "" {
		return &library.Money{}
	}
	units, decimals, _ := strings.Cut(p.Amount, ".")
	cents, err := strconv.ParseInt(units+(decimals + "00")[:2], 10, 64)
	if err != nil {
		cents = -1 // refused by the service
	}
	return &library.Money{Cents: cents, Currency: p.Currency}
}

func toPrice(cents *int64, currency *string) *priceBody {
	if cents == nil || currency == nil {
		return nil
	}
	return &priceBody{Amount: fmt.Sprintf("%d.%02d", *cents/100, *cents%100), Currency: *currency}
}

// toListPrice is the same for the publisher's price of an edition.
func (p *priceBody) toListPrice() providers.Price {
	m := p.toMoney()
	if m == nil {
		return providers.Price{}
	}
	return providers.Price{Cents: m.Cents, Currency: m.Currency}
}
