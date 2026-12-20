// Package domain is the core of the Ledger context: the user's money ledger.
//
// It holds accounts, transactions, recurring transactions, and the budget (buckets, categories).
// This is the application's core domain, so most business rules live here.
// This package does not import database/sql, net/http, or other contexts.
package domain

import (
	"time"

	"kept/internal/platform/kernel"
)

const dateFmt = "2006-01-02"

// ValidDate checks the YYYY-MM-DD date format.
func ValidDate(s string) bool {
	_, err := time.Parse(dateFmt, s)
	return err == nil
}

// Account is an entity: it has an identity (ID) and its own validation rules.
// Fields are left exported because Account has no invariant involving other
// objects; its rules are fully covered by Validate.
type Account struct {
	ID         string
	Name       string
	Type       string
	Opening    float64
	Market     *float64
	MarketBase *float64
	MarketDate *string
	Due        string
	Note       string
	Currency   string
}

// Validate checks and tidies the account. The "receivable" type (legacy receivable account)
// is only accepted when importing old data (allowReceivable), because receivables now
// are managed by the Lending context.
func (a *Account) Validate(validCurrency func(string) bool, allowReceivable bool) error {
	if a.Type == "receivable" && !allowReceivable {
		return kernel.Invalid("use the Loans menu")
	}
	switch a.Type {
	case "bank", "cash", "ewallet", "investment", "receivable":
	default:
		return kernel.Invalid("invalid account type")
	}
	if a.Name == "" {
		return kernel.Invalid("account name is required")
	}
	if a.Currency == "" {
		a.Currency = "IDR"
	}
	if !validCurrency(a.Currency) {
		return kernel.WithCode(kernel.Invalid("unsupported currency"), "unsupported_currency")
	}
	if a.Due != "" && !ValidDate(a.Due) {
		return kernel.Invalid("due must be empty or in YYYY-MM-DD format")
	}
	return nil
}

// CanChangeCurrencyTo: an account's currency cannot change once it is in use,
// because the recorded amounts would not be converted along with it.
func (a Account) CanChangeCurrencyTo(newCurrency string, inUse bool) error {
	if a.Currency != newCurrency && inUse {
		return kernel.Invalid("account currency cannot be changed because it already has transactions")
	}
	return nil
}
