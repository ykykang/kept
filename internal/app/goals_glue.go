package app

import (
	"context"
	"database/sql"

	currencydomain "kept/internal/currency/domain"
	goalsapp "kept/internal/goals/app"
	goalssqlite "kept/internal/goals/sqlite"
	investingapp "kept/internal/investing/app"
	ledgerapp "kept/internal/ledger/app"
	lendingapp "kept/internal/lending/app"
	networthapp "kept/internal/networth/app"
	networthdomain "kept/internal/networth/domain"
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

// syncSnapshots updates the net-worth snapshots from the state already loaded
// from the other contexts and stores the result in st.Snapshots.
func (s *server) syncSnapshots(ctx context.Context, uid string, st *State) error {
	accounts := make([]networthdomain.Account, len(st.Accounts))
	for i, a := range st.Accounts {
		accounts[i] = networthdomain.Account{ID: a.ID, Type: a.Type, Currency: a.Currency, Opening: a.Opening}
	}
	moves := make([]networthdomain.Movement, len(st.Tx))
	for i, t := range st.Tx {
		moves[i] = networthdomain.Movement{Date: t.Date, Type: t.Type, Acc: t.Acc, To: t.To, Amount: t.Amount, Received: t.ReceivedAmount()}
	}
	prices := priceMap(st.InvPrices)
	rates := currencydomain.Rates{Rates: st.Fx}
	var err error
	st.Snapshots, err = s.networth.Sync(ctx, uid, networthapp.Inputs{
		Today:     kernel.Today(),
		Base:      st.Currency,
		Convert:   rates.Convert,
		Accounts:  accounts,
		Movements: moves,
		Holdings: func(end string, market bool) map[string]float64 {
			if market {
				return investingapp.HoldingValue(st.InvEvents, prices, end, true)
			}
			return investingapp.HoldingValue(st.InvEvents, nil, end, false)
		},
		Receivable: func(end string) float64 { return receivable(st.Loans, end) },
	})
	return err
}
