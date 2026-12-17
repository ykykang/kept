package app

import (
	"context"
	"database/sql"

	currencyapp "kept/internal/currency/app"
	ledgerapp "kept/internal/ledger/app"
	ledgerdomain "kept/internal/ledger/domain"
	lendingapp "kept/internal/lending/app"
	lendingsqlite "kept/internal/lending/sqlite"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// lendingLedger is the anti-corruption layer between Lending and Ledger: it
// turns a loan entry into a Ledger transaction.
type lendingLedger struct {
	ledger   *ledgerapp.Service
	currency *currencyapp.Service
}

func (g lendingLedger) AccountExists(ctx context.Context, owner, id string) bool {
	_, ok := g.ledger.Account(ctx, owner, id)
	return ok
}

// amountIn converts a loan amount (always in the base currency) into the
// currency of the account the money moves through.
func (g lendingLedger) amountIn(ctx context.Context, owner, acc string, amount float64) float64 {
	ac := g.ledger.AccountCurrency(ctx, owner, acc)
	base := g.currency.Base(ctx, owner)
	if ac == base {
		return amount
	}
	v, err := g.currency.Convert(ctx, owner, amount, base, ac)
	if err != nil {
		return amount
	}
	return v
}

func (g lendingLedger) Record(ctx context.Context, owner string, e lendingapp.Entry) error {
	_, err := g.ledger.Record(ctx, owner, Tx{ID: e.ID, Type: string(e.Flow), Date: e.Date,
		Amount: g.amountIn(ctx, owner, e.Account, e.Amount), Acc: e.Account, Itype: ledgerdomain.ItypeLoan, Note: e.Note})
	return err
}

func (g lendingLedger) Amend(ctx context.Context, owner, entryID string, e lendingapp.Entry) (bool, error) {
	return g.ledger.AmendEntry(ctx, owner, entryID, e.Date, g.amountIn(ctx, owner, e.Account, e.Amount), e.Account, e.Note)
}

func (g lendingLedger) Remove(ctx context.Context, owner, entryID string) error {
	return g.ledger.RemoveEntry(ctx, owner, entryID)
}

// newLendingService assembles the Lending context with its concrete adapters.
func newLendingService(db *sql.DB, ledger *ledgerapp.Service, cur *currencyapp.Service) *lendingapp.Service {
	return lendingapp.NewService(dbtx.UnitOfWork{DB: db}, lendingsqlite.NewRepository(db),
		lendingLedger{ledger, cur}, kernel.NewID, kernel.Today)
}
