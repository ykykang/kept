package app

import (
	"context"
	"database/sql"
	"log"
	"strings"
	"time"
	_ "time/tzdata"

	currencyapp "kept/internal/currency/app"
	currencydomain "kept/internal/currency/domain"
	ledgerapp "kept/internal/ledger/app"
	lendingapp "kept/internal/lending/app"
	lendingdomain "kept/internal/lending/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
	telegramapp "kept/internal/telegram/app"
	telegrambot "kept/internal/telegram/bot"
	telegramdomain "kept/internal/telegram/domain"
	telegramrest "kept/internal/telegram/rest"
	telegramsqlite "kept/internal/telegram/sqlite"
)

// telegramLedger is the anti-corruption layer between Telegram and Ledger.
type telegramLedger struct{ ledger *ledgerapp.Service }

func (g telegramLedger) Accounts(ctx context.Context, owner string) ([]telegramapp.Account, error) {
	accs, err := g.ledger.Accounts(ctx, owner)
	out := make([]telegramapp.Account, len(accs))
	for i, a := range accs {
		out[i] = telegramapp.Account{ID: a.ID, Name: a.Name, Currency: a.Currency, Opening: a.Opening}
	}
	return out, err
}

func (g telegramLedger) Categories(ctx context.Context, owner string) ([]telegramdomain.Category, error) {
	cats, err := g.ledger.Categories(ctx, owner)
	out := make([]telegramdomain.Category, len(cats))
	for i, c := range cats {
		out[i] = telegramdomain.Category{ID: c.ID, Name: c.Name}
	}
	return out, err
}

func (g telegramLedger) IncomeTypes(ctx context.Context, owner string) ([]string, error) {
	return g.ledger.IncomeTypes(ctx, owner)
}

func (g telegramLedger) LastAccount(ctx context.Context, owner string) string {
	txs, _ := g.ledger.Transactions(ctx, owner)
	if len(txs) == 0 {
		return ""
	}
	return txs[len(txs)-1].Acc
}

func (g telegramLedger) CategoryFor(ctx context.Context, owner, keyword string) string {
	txs, _ := g.ledger.Transactions(ctx, owner)
	for i := len(txs) - 1; i >= 0; i-- {
		if t := txs[i]; t.Type == "expense" && t.Cat != "" && strings.Contains(strings.ToLower(t.Note), keyword) {
			return t.Cat
		}
	}
	return ""
}

func (g telegramLedger) Record(ctx context.Context, owner string, e telegramapp.Entry) (telegramapp.Entry, error) {
	t, err := g.ledger.Record(ctx, owner, Tx{ID: e.ID, Type: e.Type, Date: e.Date, Amount: e.Amount,
		Acc: e.Acc, To: e.To, Cat: e.Cat, Itype: e.Itype, Note: e.Note})
	if err != nil {
		return e, err
	}
	e.ID = t.ID
	return e, nil
}

func (g telegramLedger) Remove(ctx context.Context, owner, txID string) error {
	return g.ledger.RemoveEntry(ctx, owner, txID)
}

func (g telegramLedger) Movements(ctx context.Context, owner string) ([]telegramapp.Movement, error) {
	txs, err := g.ledger.Transactions(ctx, owner)
	out := make([]telegramapp.Movement, len(txs))
	for i, t := range txs {
		out[i] = telegramapp.Movement{Type: t.Type, Acc: t.Acc, To: t.To, Amount: t.Amount, Received: t.ReceivedAmount()}
	}
	return out, err
}

func (g telegramLedger) Scheduled(ctx context.Context, owner string) ([]telegramdomain.Scheduled, error) {
	recs, err := g.ledger.Recurrings(ctx, owner)
	var out []telegramdomain.Scheduled
	for _, r := range recs {
		if r.Active {
			out = append(out, telegramdomain.Scheduled{Type: r.Type, Note: r.Note, Amount: r.Amount,
				Currency: g.ledger.AccountCurrency(ctx, owner, r.Acc), Next: r.Next})
		}
	}
	return out, err
}

// telegramLending lists loans with a due date, in the user's base currency.
type telegramLending struct {
	lending  *lendingapp.Service
	currency *currencyapp.Service
}

func (g telegramLending) Dues(ctx context.Context, owner string) ([]telegramdomain.Due, error) {
	loans, err := g.lending.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	base := g.currency.Base(ctx, owner)
	var out []telegramdomain.Due
	for _, l := range loans {
		if rem := l.Amount - l.Paid; rem > lendingdomain.Epsilon && l.Due != "" {
			out = append(out, telegramdomain.Due{Dir: l.Dir, Person: l.Person, Remaining: rem, Currency: base, Date: l.Due})
		}
	}
	return out, nil
}

type telegramCurrencies struct{ currency *currencyapp.Service }

func (g telegramCurrencies) Base(ctx context.Context, owner string) string {
	return g.currency.Base(ctx, owner)
}

func (telegramCurrencies) Decimals(cur string) int { return currencydomain.Decimals(cur) }

func (g telegramCurrencies) Convert(ctx context.Context, owner string, amt float64, from, to string) float64 {
	v, err := g.currency.Convert(ctx, owner, amt, from, to)
	if err != nil {
		return amt
	}
	return v
}

// newTelegramService assembles the Telegram context with its concrete adapters.
func newTelegramService(db *sql.DB, ledger *ledgerapp.Service, lending *lendingapp.Service, cur *currencyapp.Service) *telegramapp.Service {
	return telegramapp.NewService(dbtx.UnitOfWork{DB: db}, telegramsqlite.NewRepository(db),
		telegramLedger{ledger}, telegramLending{lending, cur}, telegramCurrencies{cur}, telegrambot.API{},
		telegramapp.Config{
			Token:    func() string { return env("TELEGRAM_BOT_TOKEN", "") },
			Secret:   func() string { return env("TELEGRAM_WEBHOOK_SECRET", "") },
			Username: func() string { return env("TELEGRAM_BOT_USERNAME", "") },
		}, kernel.NewID, kernel.Today)
}

func newTelegramHandler(svc *telegramapp.Service) *telegramrest.Handler {
	return telegramrest.NewHandler(svc)
}

// reminderLoc is the time zone that decides when "08:00" is.
func reminderLoc() *time.Location {
	name := env("REMINDER_TZ", "Asia/Jakarta")
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Printf("REMINDER_TZ %q is invalid (%v), using UTC+7", name, err)
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}
