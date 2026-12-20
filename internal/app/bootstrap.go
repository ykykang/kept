package app

import (
	"context"
	"net/http"

	goalsapp "kept/internal/goals/app"
	ledgerapp "kept/internal/ledger/app"
	lendingapp "kept/internal/lending/app"
	"kept/internal/platform/httpx"
)

// Bootstrap is the data every screen needs, and nothing that grows with history: no
// transactions, no investment events, no net-worth snapshots. Everything in it is bounded
// by what a person sets up by hand (accounts, categories, goals, ...), so it stays small
// however long the ledger gets. Account balances are computed here, so a client no longer
// has to sum the whole transaction list to show them.
//
// It is what the app loads at start and after every change: everything that does not grow with history.
type Bootstrap struct {
	Accounts    []ledgerapp.AccountView `json:"accounts"`
	Recurring   []Recurring             `json:"recurring"`
	Buckets     []Bucket                `json:"buckets"`
	Categories  []Category              `json:"categories"`
	IncomeTypes []string                `json:"incomeTypes"`
	BudgetBase  map[string]float64      `json:"budgetBase"`
	Goals       []goalsapp.GoalView     `json:"goals"`
	Loans       []lendingapp.LoanView   `json:"loans"`
	Currency    string                  `json:"currency"`
	Fx          map[string]float64      `json:"fx"`
	FxManual    []string                `json:"fxManual"`
	FxUpdated   string                  `json:"fxUpdated"`
	// TransactionCount is how many transactions the user has in all (the list itself is paged: /api/v1/transactions).
	TransactionCount int `json:"transactionCount"`
}

// loadBootstrap reads the bootstrap data. Call it inside a read snapshot so every part
// comes from the same moment.
func (srv *server) loadBootstrap(ctx context.Context, uid string) (*Bootstrap, error) {
	b := &Bootstrap{}
	var err error
	if b.Accounts, err = srv.ledger.AccountsWithBalance(ctx, uid); err != nil {
		return nil, err
	}
	if b.Recurring, err = srv.ledger.Recurrings(ctx, uid); err != nil {
		return nil, err
	}
	if b.Buckets, err = srv.ledger.Buckets(ctx, uid); err != nil {
		return nil, err
	}
	if b.Categories, err = srv.ledger.Categories(ctx, uid); err != nil {
		return nil, err
	}
	if b.IncomeTypes, err = srv.ledger.IncomeTypes(ctx, uid); err != nil {
		return nil, err
	}
	if b.BudgetBase, err = srv.ledger.BudgetBase(ctx, uid); err != nil {
		return nil, err
	}
	if b.Goals, err = srv.goals.List(ctx, uid); err != nil {
		return nil, err
	}
	if b.Loans, err = srv.lending.List(ctx, uid); err != nil {
		return nil, err
	}
	if b.TransactionCount, err = srv.ledger.TransactionCount(ctx, uid); err != nil {
		return nil, err
	}
	b.Currency = srv.currency.Base(ctx, uid)
	fx, err := srv.currency.Rates(ctx, uid)
	if err != nil {
		return nil, err
	}
	b.Fx, b.FxManual, b.FxUpdated = fx.Rates, fx.Manual, fx.Updated
	b.normalize()
	return b, nil
}

// normalize makes every collection a JSON array/object, never null (the v1 contract).
func (b *Bootstrap) normalize() {
	b.Accounts = orEmpty(b.Accounts)
	b.Recurring = orEmpty(b.Recurring)
	b.Buckets = orEmpty(b.Buckets)
	b.Categories = orEmpty(b.Categories)
	b.IncomeTypes = orEmpty(b.IncomeTypes)
	b.Goals = orEmpty(b.Goals)
	b.Loans = orEmpty(b.Loans)
	b.FxManual = orEmpty(b.FxManual)
	if b.BudgetBase == nil {
		b.BudgetBase = map[string]float64{}
	}
	if b.Fx == nil {
		b.Fx = map[string]float64{}
	}
}

func orEmpty[T any](s []T) []T {
	if s == nil {
		return []T{}
	}
	return s
}

// GET /api/v1/bootstrap. Runs in the read snapshot opened by apiGuard; due recurring
// transactions are materialised before it (see dueSensitive), so balances include them.
func (s *server) getBootstrap(w http.ResponseWriter, r *http.Request) {
	b, err := s.loadBootstrap(r.Context(), uid(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, b)
}
