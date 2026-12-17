package domain

import "context"

// Repository is the persistence port of the Investing context. owner is the
// data owner (tenant); every operation is scoped to one owner.
type Repository interface {
	// GetEvent returns kernel.NotFound when the event does not exist.
	GetEvent(ctx context.Context, owner, id string) (Event, error)
	InsertEvent(ctx context.Context, owner string, e Event) error
	DeleteEvent(ctx context.Context, owner, id string) error
	// ListEvents orders by date.
	ListEvents(ctx context.Context, owner string) ([]Event, error)
	// Held is buys minus sells in account+ticker, optionally excluding one event.
	Held(ctx context.Context, owner, acc, ticker, skipID string) float64
	// HeldTickers lists tickers with a positive position in any account.
	HeldTickers(ctx context.Context, owner string) ([]string, error)
	// ManagesTx: a ledger transaction was created by an event.
	ManagesTx(ctx context.Context, owner, txID string) bool
	// UsesAccount: some event references the account.
	UsesAccount(ctx context.Context, owner, acc string) bool

	UpsertPrice(ctx context.Context, owner string, p Price) error
	DeletePrice(ctx context.Context, owner, ticker string) error
	ListPrices(ctx context.Context, owner string) ([]Price, error)
}
