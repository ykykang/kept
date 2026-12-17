// Package app holds the Ledger context's use cases. This layer orchestrates
// repositories and other contexts through ports; business rules live in the domain package.
package app

import (
	"context"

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

type Service struct {
	uow       UnitOfWork
	accounts  domain.AccountRepository
	txs       domain.TransactionRepository
	recurring domain.RecurringRepository
	budget    domain.BudgetRepository
	cur       Currencies
	inv       Investments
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
			return kernel.Conflict("account is still used by transactions or recurring items")
		}
		ok, err := s.accounts.Delete(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("account not found")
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
			return kernel.NotFound("account not found")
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
			return kernel.Conflict("bucket still has categories")
		}
		ok, err := s.budget.DeleteBucket(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("bucket not found")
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
		return kernel.Invalid("month must be in YYYY-MM format")
	}
	if amount <= 0 {
		return s.budget.DeleteBudgetBase(ctx, owner, month)
	}
	return s.budget.SetBudgetBase(ctx, owner, month, amount)
}

func (s *Service) DeleteBudgetBase(ctx context.Context, owner, month string) error {
	if !domain.ValidMonth(month) {
		return kernel.Invalid("month must be in YYYY-MM format")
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
