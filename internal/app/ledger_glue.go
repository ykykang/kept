package app

import (
	"database/sql"

	ledgerapp "kept/internal/ledger/app"
	ledgersqlite "kept/internal/ledger/sqlite"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// newLedgerService assembles the Ledger context with its concrete adapters.
func newLedgerService(db *sql.DB, cur ledgerapp.Currencies) *ledgerapp.Service {
	svc := ledgerapp.NewService(dbtx.UnitOfWork{DB: db},
		ledgersqlite.NewAccounts(db), ledgersqlite.NewTransactions(db),
		ledgersqlite.NewRecurrings(db), ledgersqlite.NewBudget(db),
		cur, nil, kernel.NewID, kernel.Today)
	return svc
}
