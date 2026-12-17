package domain

import "context"

// Repository is the persistence port of the Currency context. owner is the
// data owner (tenant); every operation is scoped to one owner.
type Repository interface {
	// BaseCurrency returns the user's base currency (Default when unset or unsupported).
	BaseCurrency(ctx context.Context, owner string) string
	SetBaseCurrency(ctx context.Context, owner, code string) error
	Stored(ctx context.Context, owner string) ([]Stored, error)
	// SaveManual stores a manual rate (base currency per 1 unit of cur).
	SaveManual(ctx context.Context, owner, cur string, rate float64, date string) error
	// SaveAutomatic stores a refreshed rate; manual rates are never overwritten.
	SaveAutomatic(ctx context.Context, owner, cur string, perUSD float64, date string) error
	Delete(ctx context.Context, owner, cur string) error
	// DeleteManual drops all manual rates (they are relative to the old base currency).
	DeleteManual(ctx context.Context, owner string) error
}
