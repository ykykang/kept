package domain

import "context"

// Persistence ports of the Ledger context. Interfaces are defined in the domain, implemented by
// the sqlite package. owner = data owner (tenant); every operation is scoped to one owner.
//
// Convention: Insert returns kernel.Conflict when the id already exists. Update and
// Delete return a "found" bool so that the application layer decides
// pesan not found-nya.

type AccountRepository interface {
	Insert(ctx context.Context, owner string, a Account) error
	Update(ctx context.Context, owner string, a Account) (bool, error)
	Delete(ctx context.Context, owner, id string) (bool, error)
	List(ctx context.Context, owner string) ([]Account, error)
	Exists(ctx context.Context, owner, id string) bool
	// Get returns the account, or ok=false when it does not exist.
	Get(ctx context.Context, owner, id string) (Account, bool)
	// Currency returns the account's currency ("IDR" when the account does not exist).
	Currency(ctx context.Context, owner, id string) string
	// InUse: the account is still referenced by transactions or recurring transactions.
	InUse(ctx context.Context, owner, id string) (bool, error)
	// Balance = opening balance + the effect of all transactions.
	Balance(ctx context.Context, owner, id string) (float64, error)
}

type TransactionRepository interface {
	Insert(ctx context.Context, owner string, t Transaction) error
	Update(ctx context.Context, owner string, t Transaction) (bool, error)
	Delete(ctx context.Context, owner, id string) (bool, error)
	List(ctx context.Context, owner string) ([]Transaction, error) // ordered by date
}

type RecurringRepository interface {
	Insert(ctx context.Context, owner string, r Recurring) error
	Update(ctx context.Context, owner string, r Recurring) (bool, error)
	Delete(ctx context.Context, owner, id string) (bool, error)
	List(ctx context.Context, owner string) ([]Recurring, error)
	// SaveNext persists only the next schedule date (after transactions are created).
	SaveNext(ctx context.Context, owner, id, next string) error
}

type BudgetRepository interface {
	InsertBucket(ctx context.Context, owner string, b Bucket) error
	UpdateBucket(ctx context.Context, owner string, b Bucket) (bool, error)
	DeleteBucket(ctx context.Context, owner, id string) (bool, error)
	ListBuckets(ctx context.Context, owner string) ([]Bucket, error)
	BucketExists(ctx context.Context, owner, id string) bool
	BucketHasCategories(ctx context.Context, owner, id string) bool

	InsertCategory(ctx context.Context, owner string, c Category) error
	UpdateCategory(ctx context.Context, owner string, c Category) (bool, error)
	// DeleteCategory detaches the category from the transactions and schedules that use it.
	DeleteCategory(ctx context.Context, owner, id string) (bool, error)
	ListCategories(ctx context.Context, owner string) ([]Category, error)
	CategoryExists(ctx context.Context, owner, id string) bool

	ReplaceIncomeTypes(ctx context.Context, owner string, names []string) error
	ListIncomeTypes(ctx context.Context, owner string) ([]string, error)

	SetBudgetBase(ctx context.Context, owner, month string, amount float64) error
	DeleteBudgetBase(ctx context.Context, owner, month string) error
	ListBudgetBase(ctx context.Context, owner string) (map[string]float64, error)
	// Rescale multiplies category limits and budget bases by factor, rounded to decimals.
	Rescale(ctx context.Context, owner string, factor float64, decimals int) error
}
