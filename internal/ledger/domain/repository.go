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
	// Balances is Balance for every account of the owner, in one query.
	Balances(ctx context.Context, owner string) (map[string]float64, error)
	// UsedIDs is InUse for every account of the owner: the ids of the accounts that
	// transactions or recurring transactions still reference.
	UsedIDs(ctx context.Context, owner string) (map[string]bool, error)
}

type TransactionRepository interface {
	Insert(ctx context.Context, owner string, t Transaction) error
	Update(ctx context.Context, owner string, t Transaction) (bool, error)
	Delete(ctx context.Context, owner, id string) (bool, error)
	List(ctx context.Context, owner string) ([]Transaction, error) // ordered by date
	// Get returns one transaction, with ok=false when the owner has none with that id.
	Get(ctx context.Context, owner, id string) (t Transaction, ok bool, err error)
	// Page returns up to q.Limit transactions matching q, newest first (date, then
	// recording order, both descending), starting strictly after q.After.
	Page(ctx context.Context, owner string, q TxQuery) ([]Transaction, error)
	// Flows sums the income and expense matching q (ignoring q.After and q.Limit), per
	// account currency and type. Only transactions that CountsAsFlow are included.
	Flows(ctx context.Context, owner string, q TxQuery) ([]Flow, error)
	// Count is the number of transactions matching q (ignoring q.After and q.Limit).
	Count(ctx context.Context, owner string, q TxQuery) (int, error)
	// Breakdown groups the income, expense and categorised transfers matching q by currency, type,
	// category and day (ignoring q.After and q.Limit). Only transactions that CountsAsFlow are included.
	// The result is bounded by days x categories x currencies, not by how many transactions there are.
	Breakdown(ctx context.Context, owner string, q TxQuery) ([]Slice, error)
	// Largest returns, per account currency, the n biggest expenses matching q. A caller that wants
	// the biggest overall converts them to one currency and keeps the top n.
	Largest(ctx context.Context, owner string, q TxQuery, n int) ([]Ranked, error)
	// ClearGoal removes the goal tag from every transaction that carries it.
	ClearGoal(ctx context.Context, owner, goal string) error
	// MonthlyFlows totals every transaction per month, type and account pair, oldest month first. It is what
	// balances at a month end are rebuilt from, and is bounded by months x accounts, not by history.
	MonthlyFlows(ctx context.Context, owner string) ([]MonthlyFlow, error)
	// GoalFlows totals the transactions tagged with a goal, grouped so a caller can apply the goal rules
	// without reading each transaction: bounded by goals x account pairs, not by history.
	GoalFlows(ctx context.Context, owner string) ([]GoalFlow, error)
}

// MonthlyFlow is the total of the transactions of one type between one pair of accounts in one month.
type MonthlyFlow struct {
	Month, Type, Acc, To string
	Amount               float64 // sum of amount, in the source account's currency
	Received             float64 // sum of what the destination got (transfers)
}

// GoalFlow is the total of the transactions of one type between one pair of accounts that carry one goal tag.
type GoalFlow struct {
	Goal, Type, Acc, To     string
	AccCurrency, ToCurrency string  // currency of the source account and of the destination ("" for none)
	Amount                  float64 // sum of amount, in the source account's currency
	Received                float64 // sum of what the destination got, in its currency (cross-currency transfers differ)
	Count                   int
}

// Flow is the total of one transaction type in one currency.
type Flow struct {
	Currency string
	Type     string // income or expense
	Amount   float64
}

// Slice is the total of one kind of transaction in one currency, category and day.
type Slice struct {
	Currency string
	Type     string // income, expense or transfer
	Cat      string // "" = uncategorised
	Date     string
	Itype    string // income type as recorded ("" for none)
	Amount   float64
}

// Ranked is a transaction with the currency of the account it was recorded in.
type Ranked struct {
	Transaction
	Currency string
}

// TxQuery selects a page of transactions. Empty fields match everything.
type TxQuery struct {
	From, To string // inclusive dates (YYYY-MM-DD)
	Account  string // the transaction's source or destination account
	Category string
	Type     string
	Text     string // case-insensitive substring of the note
	After    *TxCursor
	Limit    int
}

// TxCursor is a keyset position in the (date desc, recording order desc) order.
type TxCursor struct {
	Date string
	Seq  int64
}

type RecurringRepository interface {
	Insert(ctx context.Context, owner string, r Recurring) error
	Update(ctx context.Context, owner string, r Recurring) (bool, error)
	Delete(ctx context.Context, owner, id string) (bool, error)
	List(ctx context.Context, owner string) ([]Recurring, error)
	// ClearGoal removes the goal from every schedule that carries it.
	ClearGoal(ctx context.Context, owner, goal string) error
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
