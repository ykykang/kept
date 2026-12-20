package domain

import "context"

// Repository is the persistence port of the Goals context. owner is the data
// owner (tenant); every operation is scoped to one owner.
//
// goals.acc intentionally has no foreign key to accounts (SET NULL on a
// composite FK would write NULL into user_id). Integrity is kept by
// Goal.Validate and by ClearAccount when an account is deleted.
type Repository interface {
	// Insert returns kernel.Conflict when the id already exists.
	Insert(ctx context.Context, owner string, g Goal) error
	Update(ctx context.Context, owner string, g Goal) (bool, error)
	Delete(ctx context.Context, owner, id string) (bool, error)
	List(ctx context.Context, owner string) ([]Goal, error)
	// ClearAccount detaches every goal linked to the account.
	ClearAccount(ctx context.Context, owner, acc string) error
	// Rescale multiplies target and saved by factor, rounded to decimals.
	Rescale(ctx context.Context, owner string, factor float64, decimals int) error
	// PendingBaselines lists goals (of every owner) that are linked to an account but still
	// track its whole balance from before goals were funded by tagged transactions.
	PendingBaselines(ctx context.Context) ([]OwnedGoal, error)
	// SetBaseline stores the starting amount of a pending goal and marks it done.
	SetBaseline(ctx context.Context, owner, id string, saved float64) error
	// SettleUnlinked marks goals without an account as done; they had nothing to capture.
	SettleUnlinked(ctx context.Context) error
}

// OwnedGoal is a goal together with its owner.
type OwnedGoal struct {
	Owner string
	Goal  Goal
}
