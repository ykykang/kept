// Package domain is the core of the Goals context: savings goals with a
// target amount, an optional deadline, and an optional linked account.
//
// It does not import database/sql, net/http, or other contexts.
package domain

import (
	"strings"
	"time"

	"kept/internal/platform/kernel"
)

// Goal is an entity: a named savings target. Progress is Saved (the amount already
// set aside when the goal was created) plus the transactions tagged with the goal, which
// the Ledger context owns. Acc is where the money is kept: the account that tagged
// transfers go to by default.
type Goal struct {
	ID       string
	Name     string
	Target   float64
	Deadline string // YYYY-MM-DD or ""
	Acc      string // account that holds the money, or ""
	Saved    float64
	Note     string
}

// Validate checks the goal. accountExists answers whether an account belongs to
// the goal's owner (accounts are not part of this context).
func (g Goal) Validate(accountExists func(id string) bool) error {
	if strings.TrimSpace(g.Name) == "" {
		return kernel.Invalid("goal name is required")
	}
	if !(g.Target > 0) {
		return kernel.Invalid("target must be > 0")
	}
	if g.Saved < 0 {
		return kernel.Invalid("saved cannot be negative")
	}
	if g.Deadline != "" {
		if _, err := time.Parse("2006-01-02", g.Deadline); err != nil {
			return kernel.Invalid("deadline must be empty or in YYYY-MM-DD format")
		}
	}
	if g.Acc != "" && !accountExists(g.Acc) {
		return kernel.WithCode(kernel.Invalid("account not found"), "account_not_found")
	}
	return nil
}
