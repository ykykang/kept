// Package app holds the Ledger context's use cases. This layer orchestrates
// repositories and other contexts through ports; business rules live in the domain package.
package app

import (
	"context"
	"encoding/base64"
	"sort"
	"strconv"
	"strings"

	"kept/internal/ledger/domain"
	"kept/internal/platform/kernel"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// ---- ports to other contexts ----

// Currencies is the port to the Currency context (rates and supported currencies).
type Currencies interface {
	Valid(code string) bool
	Convert(ctx context.Context, owner string, amount float64, from, to string) (float64, error)
	// Base is the owner's base currency.
	Base(ctx context.Context, owner string) string
}

// Investments is the port to the Investing context: Ledger needs to know which
// transactions are managed by the stock feature so they are not edited manually.
type Investments interface {
	ManagesTx(ctx context.Context, owner, txID string) bool
	UsesAccount(ctx context.Context, owner, accountID string) bool
}

// AccountRemovalListener is told that an account was deleted (a domain event
// dispatched synchronously inside the same transaction). Other contexts, e.g. Goals,
// use it to drop their references to that account.
type AccountRemovalListener interface {
	AccountRemoved(ctx context.Context, owner, accountID string) error
}

// Goals is the port to the Goals context: Ledger only needs to know a tagged goal exists.
type Goals interface {
	Exists(ctx context.Context, owner, id string) bool
}

type Service struct {
	uow       UnitOfWork
	accounts  domain.AccountRepository
	txs       domain.TransactionRepository
	recurring domain.RecurringRepository
	budget    domain.BudgetRepository
	cur       Currencies
	inv       Investments
	goals     Goals
	listeners []AccountRemovalListener
	newID     func() string
	today     func() string
}

func NewService(uow UnitOfWork, accounts domain.AccountRepository, txs domain.TransactionRepository,
	recurring domain.RecurringRepository, budget domain.BudgetRepository,
	cur Currencies, inv Investments, newID, today func() string) *Service {
	if inv == nil {
		inv = noInvestments{}
	}
	return &Service{uow: uow, accounts: accounts, txs: txs, recurring: recurring, budget: budget,
		cur: cur, inv: inv, newID: newID, today: today}
}

// UseInvestments plugs in the Investing context. Ledger and Investing depend on
// each other through ports, so one of them has to be wired after construction.
func (s *Service) UseInvestments(inv Investments) { s.inv = inv }

// UseGoals plugs in the Goals context. Like Investing it depends on Ledger too, so it is wired after construction.
func (s *Service) UseGoals(g Goals) { s.goals = g }

// GoalRemoved implements Goals' removal listener: transactions tagged with the deleted goal keep
// existing but no longer count toward anything.
func (s *Service) GoalRemoved(ctx context.Context, owner, goalID string) error {
	if err := s.txs.ClearGoal(ctx, owner, goalID); err != nil {
		return err
	}
	return s.recurring.ClearGoal(ctx, owner, goalID)
}

// BalanceInBase is an account's balance converted to the owner's base currency.
func (s *Service) BalanceInBase(ctx context.Context, owner, id string) (float64, bool) {
	a, ok := s.Account(ctx, owner, id)
	if !ok {
		return 0, false
	}
	bal, err := s.accounts.Balance(ctx, owner, id)
	if err != nil {
		return 0, false
	}
	v, err := s.cur.Convert(ctx, owner, bal, a.Currency, s.cur.Base(ctx, owner))
	if err != nil {
		return 0, false
	}
	return v, true
}

// noInvestments is used until the Investing context is plugged in.
type noInvestments struct{}

func (noInvestments) ManagesTx(context.Context, string, string) bool   { return false }
func (noInvestments) UsesAccount(context.Context, string, string) bool { return false }

// OnAccountRemoved registers a listener for the account-deleted event.
func (s *Service) OnAccountRemoved(l AccountRemovalListener) { s.listeners = append(s.listeners, l) }

// refs supplies the answers for domain.References within one request.
type refs struct {
	ctx   context.Context
	owner string
	s     *Service
}

func (s *Service) refs(ctx context.Context, owner string) domain.References {
	return refs{ctx, owner, s}
}

func (r refs) AccountExists(id string) bool  { return r.s.accounts.Exists(r.ctx, r.owner, id) }
func (r refs) CategoryExists(id string) bool { return r.s.budget.CategoryExists(r.ctx, r.owner, id) }
func (r refs) AccountCurrency(id string) string {
	return r.s.accounts.Currency(r.ctx, r.owner, id)
}
func (r refs) ValidCurrency(code string) bool { return r.s.cur.Valid(code) }
func (r refs) Convert(amount float64, from, to string) (float64, error) {
	return r.s.cur.Convert(r.ctx, r.owner, amount, from, to)
}
func (r refs) GoalExists(id string) bool {
	return r.s.goals != nil && r.s.goals.Exists(r.ctx, r.owner, id)
}
func (r refs) ManagedByInvestments(txID string) bool { return r.s.inv.ManagesTx(r.ctx, r.owner, txID) }

func (s *Service) id(v string) string {
	if v == "" {
		return s.newID()
	}
	return v
}

// ---- accounts ----

func (s *Service) CreateAccount(ctx context.Context, owner string, in AccountDTO) (AccountDTO, error) {
	return s.saveAccount(ctx, owner, in, false)
}

// ImportAccount is like CreateAccount, but also accepts legacy receivable accounts.
func (s *Service) ImportAccount(ctx context.Context, owner string, in AccountDTO) (AccountDTO, error) {
	return s.saveAccount(ctx, owner, in, true)
}

func (s *Service) saveAccount(ctx context.Context, owner string, in AccountDTO, allowReceivable bool) (AccountDTO, error) {
	in.ID = s.id(in.ID)
	a := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := a.Validate(s.cur.Valid, allowReceivable); err != nil {
			return err
		}
		return s.accounts.Insert(ctx, owner, a)
	})
	return accountDTO(a), err
}

func (s *Service) UpdateAccount(ctx context.Context, owner, id string, in AccountDTO) (AccountDTO, error) {
	in.ID = id
	a := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := a.Validate(s.cur.Valid, false); err != nil {
			return err
		}
		if old := s.accounts.Currency(ctx, owner, id); old != a.Currency {
			inUse, err := s.accounts.InUse(ctx, owner, id)
			if err != nil {
				return err
			}
			inUse = inUse || s.inv.UsesAccount(ctx, owner, id)
			if err := (domain.Account{Currency: old}).CanChangeCurrencyTo(a.Currency, inUse); err != nil {
				return err
			}
		}
		ok, err := s.accounts.Update(ctx, owner, a)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
	return accountDTO(a), err
}

func (s *Service) DeleteAccount(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		inUse, err := s.accounts.InUse(ctx, owner, id)
		if err != nil {
			return err
		}
		if inUse {
			return kernel.WithCode(kernel.Conflict("account is still used by transactions or recurring items"), "account_in_use")
		}
		ok, err := s.accounts.Delete(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.WithCode(kernel.NotFound("account not found"), "account_not_found")
		}
		for _, l := range s.listeners {
			if err := l.AccountRemoved(ctx, owner, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// AdjustResult is the result of a balance correction.
type AdjustResult struct {
	Adjusted bool
	Tx       TxDTO
}

// AdjustBalance creates a correction transaction so the account balance equals balance.
func (s *Service) AdjustBalance(ctx context.Context, owner, accountID string, balance float64, date, note string) (AdjustResult, error) {
	if date == "" {
		date = s.today()
	}
	var out AdjustResult
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if !s.accounts.Exists(ctx, owner, accountID) {
			return kernel.WithCode(kernel.NotFound("account not found"), "account_not_found")
		}
		cur, err := s.accounts.Balance(ctx, owner, accountID)
		if err != nil {
			return err
		}
		t, ok := domain.NewAdjustment(s.newID(), accountID, date, note, cur, balance)
		if !ok {
			return nil
		}
		if err := t.Validate(s.refs(ctx, owner)); err != nil {
			return err
		}
		if err := s.txs.Insert(ctx, owner, t); err != nil {
			return err
		}
		out = AdjustResult{Adjusted: true, Tx: txDTO(t)}
		return nil
	})
	return out, err
}

// ---- transactions ----

// Record records a transaction from the system or an import (any itype is accepted).
// Used by other contexts (Lending, Investing, bot) through their own ports.
func (s *Service) Record(ctx context.Context, owner string, in TxDTO) (TxDTO, error) {
	return s.saveTx(ctx, owner, in, false)
}

// CreateManual records a transaction from user input (reserved itypes are rejected).
func (s *Service) CreateManual(ctx context.Context, owner string, in TxDTO) (TxDTO, error) {
	return s.saveTx(ctx, owner, in, true)
}

func (s *Service) saveTx(ctx context.Context, owner string, in TxDTO, manual bool) (TxDTO, error) {
	in.ID = s.id(in.ID)
	t := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		ref := s.refs(ctx, owner)
		var err error
		if manual {
			err = t.ValidateManual(ref)
		} else {
			err = t.Validate(ref)
		}
		if err != nil {
			return err
		}
		return s.txs.Insert(ctx, owner, t)
	})
	return txDTO(t), err
}

func (s *Service) UpdateManual(ctx context.Context, owner, id string, in TxDTO) (TxDTO, error) {
	in.ID = id
	t := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := t.ValidateManual(s.refs(ctx, owner)); err != nil {
			return err
		}
		ok, err := s.txs.Update(ctx, owner, t)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
	return txDTO(t), err
}

func (s *Service) DeleteManual(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if s.inv.ManagesTx(ctx, owner, id) {
			return kernel.Conflict("stock transactions are managed in the Investments feature")
		}
		ok, err := s.txs.Delete(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
}

const maxBulk = 5000

// BulkCreate records many transactions at once (CSV import); one failure fails all.
func (s *Service) BulkCreate(ctx context.Context, owner string, items []TxDTO) (int, error) {
	if len(items) > maxBulk {
		return 0, kernel.Invalid("at most %d transactions per request", maxBulk)
	}
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		ref := s.refs(ctx, owner)
		for i, in := range items {
			in.ID = s.newID()
			t := in.domain()
			if err := t.ValidateManual(ref); err != nil {
				return kernel.Invalid("row %d: %s", i+1, err.Error())
			}
			if err := s.txs.Insert(ctx, owner, t); err != nil {
				return kernel.Invalid("row %d: %s", i+1, err.Error())
			}
		}
		return nil
	})
	if err != nil {
		return 0, err
	}
	return len(items), nil
}

// ---- recurring transactions ----

func (s *Service) CreateRecurring(ctx context.Context, owner string, in RecurringDTO) (RecurringDTO, error) {
	in.ID = s.id(in.ID)
	r := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := r.Validate(s.refs(ctx, owner)); err != nil {
			return err
		}
		return s.recurring.Insert(ctx, owner, r)
	})
	return recurringDTO(r), err
}

func (s *Service) UpdateRecurring(ctx context.Context, owner, id string, in RecurringDTO) (RecurringDTO, error) {
	in.ID = id
	r := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := r.Validate(s.refs(ctx, owner)); err != nil {
			return err
		}
		ok, err := s.recurring.Update(ctx, owner, r)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
	return recurringDTO(r), err
}

func (s *Service) DeleteRecurring(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		ok, err := s.recurring.Delete(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
}

// ProcessDue creates transactions for every schedule that is due.
func (s *Service) ProcessDue(ctx context.Context, owner string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		list, err := s.recurring.List(ctx, owner)
		if err != nil {
			return err
		}
		today := s.today()
		for _, r := range list {
			txs, err := r.Materialize(today, s.newID)
			if err != nil {
				return err
			}
			if len(txs) == 0 {
				continue
			}
			for _, t := range txs {
				if err := s.txs.Insert(ctx, owner, t); err != nil {
					return err
				}
			}
			if err := s.recurring.SaveNext(ctx, owner, r.ID, r.Next); err != nil {
				return err
			}
		}
		return nil
	})
}

// ---- budget ----

func (s *Service) CreateBucket(ctx context.Context, owner string, in BucketDTO) (BucketDTO, error) {
	in.ID = s.id(in.ID)
	b := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := b.Validate(); err != nil {
			return err
		}
		return s.budget.InsertBucket(ctx, owner, b)
	})
	return bucketDTO(b), err
}

func (s *Service) UpdateBucket(ctx context.Context, owner, id string, in BucketDTO) (BucketDTO, error) {
	in.ID = id
	b := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := b.Validate(); err != nil {
			return err
		}
		ok, err := s.budget.UpdateBucket(ctx, owner, b)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
	return bucketDTO(b), err
}

func (s *Service) DeleteBucket(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if s.budget.BucketHasCategories(ctx, owner, id) {
			return kernel.WithCode(kernel.Conflict("bucket still has categories"), "bucket_not_empty")
		}
		ok, err := s.budget.DeleteBucket(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.WithCode(kernel.NotFound("bucket not found"), "bucket_not_found")
		}
		return nil
	})
}

func (s *Service) CreateCategory(ctx context.Context, owner string, in CategoryDTO) (CategoryDTO, error) {
	in.ID = s.id(in.ID)
	c := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := c.Validate(func(id string) bool { return s.budget.BucketExists(ctx, owner, id) }); err != nil {
			return err
		}
		return s.budget.InsertCategory(ctx, owner, c)
	})
	return categoryDTO(c), err
}

func (s *Service) UpdateCategory(ctx context.Context, owner, id string, in CategoryDTO) (CategoryDTO, error) {
	in.ID = id
	c := in.domain()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := c.Validate(func(id string) bool { return s.budget.BucketExists(ctx, owner, id) }); err != nil {
			return err
		}
		ok, err := s.budget.UpdateCategory(ctx, owner, c)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
	return categoryDTO(c), err
}

func (s *Service) DeleteCategory(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		ok, err := s.budget.DeleteCategory(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
}

func (s *Service) SetIncomeTypes(ctx context.Context, owner string, names []string) error {
	clean, err := domain.NormalizeIncomeTypes(names)
	if err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		return s.budget.ReplaceIncomeTypes(ctx, owner, clean)
	})
}

// SetBudgetBase sets a month's budget base; amount <= 0 removes it.
func (s *Service) SetBudgetBase(ctx context.Context, owner, month string, amount float64) error {
	if !domain.ValidMonth(month) {
		return kernel.WithCode(kernel.Invalid("month must be in YYYY-MM format"), "invalid_month")
	}
	if amount <= 0 {
		return s.budget.DeleteBudgetBase(ctx, owner, month)
	}
	return s.budget.SetBudgetBase(ctx, owner, month, amount)
}

func (s *Service) DeleteBudgetBase(ctx context.Context, owner, month string) error {
	if !domain.ValidMonth(month) {
		return kernel.WithCode(kernel.Invalid("month must be in YYYY-MM format"), "invalid_month")
	}
	return s.budget.DeleteBudgetBase(ctx, owner, month)
}

// ImportBudgetBase is used by state import: invalid months are rejected, values <= 0 are skipped.
func (s *Service) ImportBudgetBase(ctx context.Context, owner string, base map[string]float64) error {
	for m, a := range base {
		if !domain.ValidMonth(m) {
			return kernel.Invalid("invalid budgetBase month: %s", m)
		}
		if a <= 0 {
			continue
		}
		if err := s.budget.SetBudgetBase(ctx, owner, m, a); err != nil {
			return err
		}
	}
	return nil
}

// SeedDefaults creates the starting budget (50/20/10/20 buckets, categories, income types)
// for a new user.
func (s *Service) SeedDefaults(ctx context.Context, owner string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		for _, b := range domain.DefaultBuckets() {
			if err := s.budget.InsertBucket(ctx, owner, b); err != nil {
				return err
			}
		}
		for _, c := range domain.DefaultCategories() {
			if err := s.budget.InsertCategory(ctx, owner, c); err != nil {
				return err
			}
		}
		return s.budget.ReplaceIncomeTypes(ctx, owner, domain.DefaultIncomeTypes())
	})
}

// ---- query ----

func (s *Service) Accounts(ctx context.Context, owner string) ([]AccountDTO, error) {
	l, err := s.accounts.List(ctx, owner)
	return mapSlice(l, accountDTO), err
}

func (s *Service) Transactions(ctx context.Context, owner string) ([]TxDTO, error) {
	l, err := s.txs.List(ctx, owner)
	return mapSlice(l, txDTO), err
}

func (s *Service) Recurrings(ctx context.Context, owner string) ([]RecurringDTO, error) {
	l, err := s.recurring.List(ctx, owner)
	return mapSlice(l, recurringDTO), err
}

func (s *Service) Buckets(ctx context.Context, owner string) ([]BucketDTO, error) {
	l, err := s.budget.ListBuckets(ctx, owner)
	return mapSlice(l, bucketDTO), err
}

func (s *Service) Categories(ctx context.Context, owner string) ([]CategoryDTO, error) {
	l, err := s.budget.ListCategories(ctx, owner)
	return mapSlice(l, categoryDTO), err
}

func (s *Service) IncomeTypes(ctx context.Context, owner string) ([]string, error) {
	return s.budget.ListIncomeTypes(ctx, owner)
}

func (s *Service) BudgetBase(ctx context.Context, owner string) (map[string]float64, error) {
	return s.budget.ListBudgetBase(ctx, owner)
}

// RescaleAmounts rescales standalone budget amounts after the user's base
// currency changed (wired to the Currency context's base-changed event).
func (s *Service) RescaleAmounts(ctx context.Context, owner string, factor float64, decimals int) error {
	return s.budget.Rescale(ctx, owner, factor, decimals)
}

// AccountCurrency returns the currency of an account ("IDR" when it does not exist).
func (s *Service) AccountCurrency(ctx context.Context, owner, id string) string {
	return s.accounts.Currency(ctx, owner, id)
}

// Account returns one account, or ok=false when it does not exist.
func (s *Service) Account(ctx context.Context, owner, id string) (AccountDTO, bool) {
	a, ok := s.accounts.Get(ctx, owner, id)
	return accountDTO(a), ok
}

// RemoveEntry deletes a transaction created by the system on behalf of another
// context (loan payment, stock trade). An unknown or empty id is ignored.
func (s *Service) RemoveEntry(ctx context.Context, owner, id string) error {
	if id == "" {
		return nil
	}
	_, err := s.txs.Delete(ctx, owner, id)
	return err
}

// AmendEntry changes the date, amount, account and note of a transaction
// created by the system on behalf of another context (loan or installment),
// keeping everything else as is. It reports false when the entry is gone.
func (s *Service) AmendEntry(ctx context.Context, owner, id, date string, amount float64, acc, note string) (bool, error) {
	all, err := s.txs.List(ctx, owner)
	if err != nil {
		return false, err
	}
	for _, t := range all {
		if t.ID == id {
			t.Date, t.Amount, t.Acc, t.Note = date, amount, acc, note
			return s.txs.Update(ctx, owner, t)
		}
	}
	return false, nil
}

// ---- paged reads ----

const (
	DefaultTxPage = 50
	MaxTxPage     = 200
)

// AccountsWithBalance lists the accounts with their server-computed balance and usage.
func (s *Service) AccountsWithBalance(ctx context.Context, owner string) ([]AccountView, error) {
	list, err := s.accounts.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	bal, err := s.accounts.Balances(ctx, owner)
	if err != nil {
		return nil, err
	}
	used, err := s.accounts.UsedIDs(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]AccountView, len(list))
	for i, a := range list {
		// the same test an update applies before it lets the currency change
		out[i] = AccountView{AccountDTO: accountDTO(a), Balance: bal[a.ID], InUse: used[a.ID] || s.inv.UsesAccount(ctx, owner, a.ID)}
	}
	return out, nil
}

// query validates a filter and turns it into a repository query (without paging).
func (f TxFilter) query() (domain.TxQuery, error) {
	q := domain.TxQuery{From: f.From, To: f.To, Account: f.Account, Category: f.Category, Type: f.Type, Text: strings.TrimSpace(f.Text)}
	for _, d := range []string{f.From, f.To} {
		if d != "" && !kernel.ValidDate(d) {
			return q, kernel.WithCode(kernel.Invalid("date must be in YYYY-MM-DD format"), "invalid_date")
		}
	}
	switch f.Type {
	case "", "income", "expense", "transfer":
	default:
		return q, kernel.WithCode(kernel.Invalid("type must be income, expense, or transfer"), "invalid_type")
	}
	return q, nil
}

// Transaction returns one of the owner's transactions.
func (s *Service) Transaction(ctx context.Context, owner, id string) (TxDTO, error) {
	t, ok, err := s.txs.Get(ctx, owner, id)
	if err != nil {
		return TxDTO{}, err
	}
	if !ok {
		return TxDTO{}, kernel.NotFound("not found")
	}
	return txDTO(t), nil
}

// TransactionCount is how many transactions the owner has in all.
func (s *Service) TransactionCount(ctx context.Context, owner string) (int, error) {
	return s.txs.Count(ctx, owner, domain.TxQuery{})
}

// TransactionPage returns one page of transactions, newest first, with a cursor for the next.
func (s *Service) TransactionPage(ctx context.Context, owner string, f TxFilter) (TxPage, error) {
	q, err := f.query()
	if err != nil {
		return TxPage{}, err
	}
	if f.Cursor != "" {
		c, ok := decodeCursor(f.Cursor)
		if !ok {
			return TxPage{}, kernel.WithCode(kernel.Invalid("invalid cursor"), "invalid_cursor")
		}
		q.After = &c
	}
	limit := f.Limit
	if limit <= 0 {
		limit = DefaultTxPage
	}
	limit = min(limit, MaxTxPage)
	q.Limit = limit + 1 // one extra row proves there is a next page
	rows, err := s.txs.Page(ctx, owner, q)
	if err != nil {
		return TxPage{}, err
	}
	page := TxPage{}
	if len(rows) > limit {
		rows = rows[:limit]
		last := rows[len(rows)-1]
		page.NextCursor = encodeCursor(domain.TxCursor{Date: last.Date, Seq: last.Seq})
	}
	page.Items = mapSlice(rows, txDTO)
	return page, nil
}

// TransactionSummary totals what the filter matches: income and expense in the owner's base
// currency (balance corrections, loan movements and stock trades are not income or expense),
// how many transactions match, and how many the owner has in all.
func (s *Service) TransactionSummary(ctx context.Context, owner string, f TxFilter) (TxSummary, error) {
	q, err := f.query()
	if err != nil {
		return TxSummary{}, err
	}
	flows, err := s.txs.Flows(ctx, owner, q)
	if err != nil {
		return TxSummary{}, err
	}
	base := s.cur.Base(ctx, owner)
	var sum TxSummary
	for _, fl := range flows {
		amt, err := s.cur.Convert(ctx, owner, fl.Amount, fl.Currency, base)
		if err != nil {
			return TxSummary{}, err
		}
		if fl.Type == "income" {
			sum.Income += amt
		} else {
			sum.Expense += amt
		}
	}
	if sum.Count, err = s.txs.Count(ctx, owner, q); err != nil {
		return TxSummary{}, err
	}
	if sum.Total, err = s.txs.Count(ctx, owner, domain.TxQuery{}); err != nil {
		return TxSummary{}, err
	}
	return sum, nil
}

// MonthlyFlow is the total of the transactions of one type between one pair of accounts in one month.
type MonthlyFlow struct {
	Month, Type, Acc, To string
	Amount, Received     float64
}

// MonthlyFlows lists the owner's money movements grouped by month, oldest first (for net-worth history).
func (s *Service) MonthlyFlows(ctx context.Context, owner string) ([]MonthlyFlow, error) {
	l, err := s.txs.MonthlyFlows(ctx, owner)
	out := make([]MonthlyFlow, len(l))
	for i, f := range l {
		out[i] = MonthlyFlow(f)
	}
	return out, err
}

// GoalRef is what Ledger needs to know about a goal to total its money.
type GoalRef struct {
	ID    string
	Acc   string  // account that keeps the goal's money ("" = none)
	Saved float64 // starting amount, in the base currency
}

// GoalTotal is how much a goal has collected (base currency, never below zero) and how many transactions carry its tag.
type GoalTotal struct {
	Progress float64
	Deposits int
}

// GoalProgress totals every goal in one pass over the tagged transactions. A goal holds its starting
// amount plus every tagged transaction: income and transfers add, an expense takes away, and a transfer
// out of the goal's own account (a withdrawal) takes away too. All of it is converted to the base currency.
func (s *Service) GoalProgress(ctx context.Context, owner string, goals []GoalRef) (map[string]GoalTotal, error) {
	flows, err := s.txs.GoalFlows(ctx, owner)
	if err != nil {
		return nil, err
	}
	byID := make(map[string]GoalRef, len(goals))
	value := make(map[string]float64, len(goals))
	out := make(map[string]GoalTotal, len(goals))
	for _, g := range goals {
		byID[g.ID] = g
		value[g.ID] = g.Saved
	}
	base := s.cur.Base(ctx, owner)
	conv := func(amount float64, from string) (float64, error) {
		if from == "" {
			from = base
		}
		return s.cur.Convert(ctx, owner, amount, from, base)
	}
	counts := map[string]int{}
	for _, f := range flows {
		g, ok := byID[f.Goal]
		if !ok {
			continue
		}
		counts[f.Goal] += f.Count
		switch {
		case f.Type == "income":
			v, err := conv(f.Amount, f.AccCurrency)
			if err != nil {
				return nil, err
			}
			value[g.ID] += v
		case f.Type == "expense":
			v, err := conv(f.Amount, f.AccCurrency)
			if err != nil {
				return nil, err
			}
			value[g.ID] -= v
		case g.Acc != "" && f.Acc == g.Acc && f.To != g.Acc: // transfer out of the goal's own account
			v, err := conv(f.Amount, f.AccCurrency)
			if err != nil {
				return nil, err
			}
			value[g.ID] -= v
		default: // transfer in
			v, err := conv(f.Received, f.ToCurrency)
			if err != nil {
				return nil, err
			}
			value[g.ID] += v
		}
	}
	for _, g := range goals {
		out[g.ID] = GoalTotal{Progress: max(value[g.ID], 0), Deposits: counts[g.ID]}
	}
	return out, nil
}

// DefaultLargest is how many biggest expenses a period summary lists, MaxLargest the most it can be asked for.
const (
	DefaultLargest = 3
	MaxLargest     = 20
)

// PeriodSummary aggregates a period (the filter's from/to/account) in the owner's base currency.
// The database groups by currency, type, category and day; the currency conversion happens here,
// once per group, so the work depends on the length of the period and not on the number of transactions.
func (s *Service) PeriodSummary(ctx context.Context, owner string, f TxFilter, largest int) (PeriodSummary, error) {
	if largest <= 0 {
		largest = DefaultLargest
	}
	largest = min(largest, MaxLargest)
	q, err := f.query()
	if err != nil {
		return PeriodSummary{}, err
	}
	slices, err := s.txs.Breakdown(ctx, owner, q)
	if err != nil {
		return PeriodSummary{}, err
	}
	base := s.cur.Base(ctx, owner)
	out := PeriodSummary{IncomeByType: map[string]float64{}, SpentByCategory: map[string]float64{}, ExpenseByCategory: map[string]float64{}, ExpenseByDay: map[string]float64{}, Largest: []TxDTO{}, ActiveDays: []string{}}
	days := map[string]bool{}
	for _, sl := range slices {
		days[sl.Date] = true
		amt, err := s.cur.Convert(ctx, owner, sl.Amount, sl.Currency, base)
		if err != nil {
			return PeriodSummary{}, err
		}
		switch sl.Type {
		case "income":
			out.Income += amt
			out.IncomeByType[sl.Itype] += amt
			if strings.ToLower(strings.TrimSpace(sl.Itype)) != "dividen" { // dividends are investment returns, not the salary a budget is based on
				out.BudgetIncome += amt
			}
		case "expense":
			out.Expense += amt
			out.ExpenseByCategory[sl.Cat] += amt
			out.ExpenseByDay[sl.Date] += amt
			if sl.Cat != "" {
				out.SpentByCategory[sl.Cat] += amt
			}
		case "transfer":
			if sl.Cat != "" {
				out.SpentByCategory[sl.Cat] += amt
			}
		}
	}
	for d := range days {
		out.ActiveDays = append(out.ActiveDays, d)
	}
	sort.Strings(out.ActiveDays)
	if out.Count, err = s.txs.Count(ctx, owner, q); err != nil {
		return PeriodSummary{}, err
	}
	top, err := s.txs.Largest(ctx, owner, q, largest)
	if err != nil {
		return PeriodSummary{}, err
	}
	type scored struct {
		tx  domain.Transaction
		amt float64
	}
	ranked := make([]scored, 0, len(top))
	for _, r := range top {
		amt, err := s.cur.Convert(ctx, owner, r.Amount, r.Currency, base)
		if err != nil {
			return PeriodSummary{}, err
		}
		ranked = append(ranked, scored{r.Transaction, amt})
	}
	sort.SliceStable(ranked, func(i, j int) bool { return ranked[i].amt > ranked[j].amt })
	for i := 0; i < len(ranked) && i < largest; i++ {
		out.Largest = append(out.Largest, txDTO(ranked[i].tx))
	}
	return out, nil
}

func encodeCursor(c domain.TxCursor) string {
	return base64.RawURLEncoding.EncodeToString([]byte(c.Date + "|" + strconv.FormatInt(c.Seq, 10)))
}

func decodeCursor(s string) (domain.TxCursor, bool) {
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return domain.TxCursor{}, false
	}
	date, seq, ok := strings.Cut(string(b), "|")
	n, err := strconv.ParseInt(seq, 10, 64)
	if !ok || err != nil || !kernel.ValidDate(date) {
		return domain.TxCursor{}, false
	}
	return domain.TxCursor{Date: date, Seq: n}, true
}
