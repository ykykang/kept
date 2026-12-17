package domain

import "context"

// Repository is the persistence port of the Networth read model.
type Repository interface {
	// InsertIfMissing stores a past-month snapshot unless one already exists.
	InsertIfMissing(ctx context.Context, owner string, s Snapshot) error
	// Upsert stores the current-month snapshot, replacing any earlier one.
	Upsert(ctx context.Context, owner string, s Snapshot) error
	List(ctx context.Context, owner string) ([]Snapshot, error)
	// DeleteAll drops every snapshot (they are rebuilt on the next read).
	DeleteAll(ctx context.Context, owner string) error
}
