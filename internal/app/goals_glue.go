package app

import (
	"context"
	"database/sql"

	goalsapp "kept/internal/goals/app"
	goalssqlite "kept/internal/goals/sqlite"
	investingapp "kept/internal/investing/app"
	ledgerapp "kept/internal/ledger/app"
	lendingapp "kept/internal/lending/app"
	networthapp "kept/internal/networth/app"
	networthsqlite "kept/internal/networth/sqlite"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// goalsAccounts is the Goals context's port to Ledger.
type goalsAccounts struct{ ledger *ledgerapp.Service }

func (g goalsAccounts) AccountExists(ctx context.Context, owner, id string) bool {
	_, ok := g.ledger.Account(ctx, owner, id)
	return ok
}

func (g goalsAccounts) BalanceInBase(ctx context.Context, owner, id string) (float64, bool) {
	return g.ledger.BalanceInBase(ctx, owner, id)
}

func (g goalsAccounts) Progress(ctx context.Context, owner string, goals []goalsapp.GoalRef) (map[string]goalsapp.GoalTotal, error) {
	refs := make([]ledgerapp.GoalRef, len(goals))
	for i, x := range goals {
		refs[i] = ledgerapp.GoalRef{ID: x.ID, Acc: x.Acc, Saved: x.Saved}
	}
	totals, err := g.ledger.GoalProgress(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	out := make(map[string]goalsapp.GoalTotal, len(totals))
	for id, t := range totals {
		out[id] = goalsapp.GoalTotal{Progress: t.Progress, Deposits: t.Deposits}
	}
	return out, nil
}

// newGoalsService assembles the Goals context with its concrete adapters.
func newGoalsService(db *sql.DB, ledger *ledgerapp.Service) *goalsapp.Service {
	return goalsapp.NewService(dbtx.UnitOfWork{DB: db}, goalssqlite.NewRepository(db), goalsAccounts{ledger}, kernel.NewID)
}

// newNetworthService assembles the Networth read model.
func newNetworthService(db *sql.DB) *networthapp.Service {
	return networthapp.NewService(dbtx.UnitOfWork{DB: db}, networthsqlite.NewRepository(db))
}

// receivable: remaining receivables (lent) minus remaining debts (borrowed) as of date end.
func receivable(loans []lendingapp.LoanView, end string) float64 {
	r := 0.0
	for _, l := range loans {
		if l.Date > end {
			continue
		}
		rem := l.Amount
		for _, p := range l.Payments {
			if p.Date <= end {
				rem -= p.Amount
			}
		}
		if l.Dir == "borrowed" {
			rem = -rem
		}
		r += rem
	}
	return r
}

func priceMap(ps []investingapp.PriceView) map[string]float64 {
	m := make(map[string]float64, len(ps))
	for _, p := range ps {
		m[p.Ticker] = p.Price
	}
	return m
}
