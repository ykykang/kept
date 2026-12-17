package app

import (
	"context"
	"database/sql"

	investingapp "kept/internal/investing/app"
	investingdomain "kept/internal/investing/domain"
	investingquotes "kept/internal/investing/quotes"
	investingsqlite "kept/internal/investing/sqlite"
	ledgerapp "kept/internal/ledger/app"
	ledgerdomain "kept/internal/ledger/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// itypeDividend labels dividend ledger entries. Unlike the trade itypes it is
// not reserved, so it lives here with the adapter rather than in Ledger.
const itypeDividend = "Dividen"

// investingLedger is the anti-corruption layer between Investing and Ledger:
// it translates an Investing entry into a Ledger transaction.
type investingLedger struct{ ledger *ledgerapp.Service }

func (g investingLedger) Account(ctx context.Context, owner, id string) (investingdomain.AccountInfo, bool) {
	a, ok := g.ledger.Account(ctx, owner, id)
	return investingdomain.AccountInfo{Type: a.Type, Currency: a.Currency}, ok
}

func (g investingLedger) Record(ctx context.Context, owner string, e investingapp.Entry) error {
	itype := itypeDividend
	switch e.Kind {
	case investingdomain.Buy:
		itype = ledgerdomain.ItypeBuy
	case investingdomain.Sell:
		itype = ledgerdomain.ItypeSell
	}
	_, err := g.ledger.Record(ctx, owner, Tx{ID: e.ID, Type: string(e.Flow), Date: e.Date, Amount: e.Amount,
		Acc: e.Account, Itype: itype, Note: e.Note})
	return err
}

func (g investingLedger) Remove(ctx context.Context, owner, entryID string) error {
	return g.ledger.RemoveEntry(ctx, owner, entryID)
}

// newInvestingService assembles the Investing context with its concrete adapters.
func newInvestingService(db *sql.DB, ledger *ledgerapp.Service) *investingapp.Service {
	return investingapp.NewService(dbtx.UnitOfWork{DB: db}, investingsqlite.NewRepository(db),
		investingLedger{ledger}, investingquotes.NewCached(investingquotes.Yahoo), kernel.NewID, kernel.Today)
}
