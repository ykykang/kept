// Package domain is the core of the Currency context: which currencies the
// app supports, how exchange rates are combined, and what changing a user's
// base currency means.
//
// It does not import database/sql, net/http, or other contexts.
package domain

import (
	"math"
	"sort"

	"kept/internal/platform/kernel"
)

// info describes one supported currency. fallback is the rate (units per
// 1 USD) used when live rates have never been fetched; decimals is the number
// of decimals used for display and rounding.
type info struct {
	fallback float64
	decimals int
}

var catalog = map[string]info{
	"IDR": {16300, 0}, "USD": {1, 2}, "EUR": {0.92, 2}, "SGD": {1.35, 2}, "MYR": {4.5, 2},
	"JPY": {150, 0}, "GBP": {0.79, 2}, "AUD": {1.52, 2}, "SAR": {3.75, 2}, "CNY": {7.2, 2},
	"KRW": {1350, 0}, "THB": {35, 2}, "AED": {3.67, 2}, "HKD": {7.8, 2}, "INR": {83, 2},
	"CHF": {0.88, 2}, "CAD": {1.37, 2}, "NZD": {1.65, 2}, "PHP": {57, 2}, "VND": {25000, 0},
}

// Default is the base currency of a new user.
const Default = "IDR"

// Valid reports whether code is a supported currency.
func Valid(code string) bool { _, ok := catalog[code]; return ok }

// Codes lists all supported currency codes.
func Codes() []string {
	out := make([]string, 0, len(catalog))
	for c := range catalog {
		out = append(out, c)
	}
	sort.Strings(out)
	return out
}

// Decimals is the number of decimals used for code (0 for unknown codes).
func Decimals(code string) int { return catalog[code].decimals }

// Round rounds v to the decimals of code.
func Round(v float64, code string) float64 {
	p := math.Pow(10, float64(Decimals(code)))
	return math.Round(v*p) / p
}

// Stored is one persisted rate row of a user: automatic rates hold units per
// 1 USD; manual rates hold units of the user's base currency per 1 unit.
type Stored struct {
	Cur     string
	PerUSD  float64
	Manual  bool
	Updated string
}

// Rates is a value object: the effective rate per 1 USD for every supported
// currency, which of them were set manually, and when automatic rates were
// last refreshed.
type Rates struct {
	Rates   map[string]float64
	Manual  []string
	Updated string
}

// BuildRates merges built-in fallbacks, stored automatic rates, and the
// user's manual rates. Manual rates are expressed against the base currency,
// so they stay intact when automatic rates change.
func BuildRates(stored []Stored, base string) Rates {
	r := Rates{Rates: map[string]float64{}, Manual: []string{}}
	for c, v := range catalog {
		r.Rates[c] = v.fallback
	}
	manual := map[string]float64{}
	for _, s := range stored {
		if !Valid(s.Cur) || s.PerUSD <= 0 {
			continue
		}
		if s.Manual {
			manual[s.Cur] = s.PerUSD
			continue
		}
		r.Rates[s.Cur] = s.PerUSD
		if s.Updated > r.Updated {
			r.Updated = s.Updated
		}
	}
	for c, rate := range manual {
		if c != base {
			r.Rates[c] = r.Rates[base] / rate
			r.Manual = append(r.Manual, c)
		}
	}
	sort.Strings(r.Manual)
	return r
}

// Convert converts amount between currencies via USD, rounded to the target currency.
func (r Rates) Convert(amount float64, from, to string) float64 {
	if from == to || amount == 0 {
		return amount
	}
	return Round(amount/r.Rates[from]*r.Rates[to], to)
}

// ValidateManualRate checks a manual rate for cur. rate is base currency per
// 1 unit of cur; 0 means "remove the manual rate".
func ValidateManualRate(base, cur string, rate float64) error {
	if !Valid(cur) {
		return kernel.WithCode(kernel.Invalid("unsupported currency"), "unsupported_currency")
	}
	if rate < 0 || rate > 1e12 {
		return kernel.Invalid("invalid exchange rate")
	}
	if cur == base {
		return kernel.Invalid("base currency rate is always 1")
	}
	return nil
}

// BaseChange is the domain event raised when a user's base currency changes.
// Contexts that store standalone amounts (budgets, goals, loans) rescale them
// with Factor and Decimals; account balances stay in their own currency.
type BaseChange struct {
	Owner    string
	Old, New string
	Factor   float64 // multiply old-currency amounts by this
	Decimals int     // decimals of the new currency
}

// NewBaseChange builds the event for switching from old to new at the given rates.
func NewBaseChange(owner, old, new string, r Rates) (BaseChange, error) {
	if !Valid(new) {
		return BaseChange{}, kernel.WithCode(kernel.Invalid("unsupported currency"), "unsupported_currency")
	}
	return BaseChange{Owner: owner, Old: old, New: new, Factor: r.Rates[new] / r.Rates[old], Decimals: Decimals(new)}, nil
}

// Scale applies the change to an amount (the same arithmetic the SQL rescaling uses).
func (c BaseChange) Scale(v float64) float64 {
	p := math.Pow(10, float64(c.Decimals))
	return math.Round(v*c.Factor*p) / p
}
