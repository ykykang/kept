package domain

import "context"

// Repository is the persistence port for the Loan aggregate. This interface
// is defined in the domain (the consumer) and implemented in the infrastructure
// (sqlite package). The domain never knows SQL.
//
// owner is the data owner (tenant). Every operation is scoped to one owner.
type Repository interface {
	// Get returns kernel.NotFound when the loan does not exist.
	Get(ctx context.Context, owner, id string) (*Loan, error)
	// List orders from the newest date.
	List(ctx context.Context, owner string) ([]*Loan, error)
	// Insert returns kernel.Conflict when the id is already used.
	Insert(ctx context.Context, owner string, l *Loan) error
	// Update re-saves the whole aggregate (loan + its payments).
	Update(ctx context.Context, owner string, l *Loan) error
	Delete(ctx context.Context, owner, id string) error
	// Rescale multiplies loan and payment amounts by factor, rounded to decimals.
	Rescale(ctx context.Context, owner string, factor float64, decimals int) error
}
