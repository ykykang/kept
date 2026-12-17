package app

import (
	"database/sql"

	currencyapp "kept/internal/currency/app"
	currencyprovider "kept/internal/currency/provider"
	currencysqlite "kept/internal/currency/sqlite"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// newCurrencyService assembles the Currency context with its concrete adapters.
func newCurrencyService(db *sql.DB) *currencyapp.Service {
	return currencyapp.NewService(dbtx.UnitOfWork{DB: db}, currencysqlite.NewRepository(db),
		currencyprovider.ERAPI, kernel.Today)
}
