package domain

import (
	"fmt"
	"math/big"
	"strings"
)

// Money represents an exact monetary amount using rational arithmetic (never float64).
type Money struct {
	Amount   *big.Rat
	Currency string
	Scale    int
}

func CurrencyScale(currency string) (int, error) {
	code := strings.ToUpper(strings.TrimSpace(currency))
	if len(code) != 3 {
		return 0, fmt.Errorf("invalid ISO 4217 currency: %q", currency)
	}
	switch code {
	case "JPY", "KRW", "CLP", "PYG":
		return 0, nil
	case "KWD", "BHD", "OMR":
		return 3, nil
	default:
		return 2, nil
	}
}

func ParseMoney(raw, currency string) (Money, error) {
	scale, err := CurrencyScale(currency)
	if err != nil {
		return Money{}, err
	}
	r, ok := new(big.Rat).SetString(strings.TrimSpace(raw))
	if !ok {
		return Money{}, fmt.Errorf("invalid decimal amount: %q", raw)
	}
	return Money{Amount: r, Currency: strings.ToUpper(strings.TrimSpace(currency)), Scale: scale}, nil
}

func (m Money) String() string {
	return m.Amount.FloatString(m.Scale)
}
