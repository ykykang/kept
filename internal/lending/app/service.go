// Package app holds the Lending context's use cases. This layer orchestrates
// aggregates, repositories, and other contexts (through ports), but contains no
// business rules: those live in the domain package.
package app

import (
	"context"

	"kept/internal/lending/domain"
	"kept/internal/platform/kernel"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// Entry is a ledger record (Ledger context) arising from
// a loan or a payment.
type Entry struct {
	ID      string
	Flow    domain.Flow
	Date    string
	Amount  float64
	Account string
	Note    string
}

// Ledger is the port to the Ledger context (anti-corruption layer). Lending only
// knows what it needs; how Ledger stores it is the adapter's business.
type Ledger interface {
	AccountExists(ctx context.Context, owner, accountID string) bool
	Record(ctx context.Context, owner string, e Entry) error
	// Amend changes an existing entry; found=false when the entry no longer exists.
	Amend(ctx context.Context, owner, entryID string, e Entry) (found bool, err error)
	// Remove deletes an entry; an empty entryID is ignored.
	Remove(ctx context.Context, owner, entryID string) error
}

type Service struct {
	uow    UnitOfWork
	loans  domain.Repository
	ledger Ledger
	newID  func() string
	today  func() string
}

func NewService(uow UnitOfWork, loans domain.Repository, ledger Ledger, newID, today func() string) *Service {
	return &Service{uow: uow, loans: loans, ledger: ledger, newID: newID, today: today}
}

func (s *Service) exists(ctx context.Context, owner string) domain.AccountExists {
	return func(id string) bool { return s.ledger.AccountExists(ctx, owner, id) }
}

// ---- command ----

func (s *Service) Create(ctx context.Context, owner string, in LoanInput) (LoanView, error) {
	var out LoanView
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		d := in.draft()
		if d.ID == "" {
			d.ID = s.newID()
		}
		if d.Account != "" {
			d.EntryID = s.newID()
		}
		l, err := domain.NewLoan(d, s.today(), s.exists(ctx, owner))
		if err != nil {
			return err
		}
		if err := s.loans.Insert(ctx, owner, l); err != nil {
			return err
		}
		if l.Account() != "" {
			if err := s.ledger.Record(ctx, owner, openingEntry(l)); err != nil {
				return err
			}
		}
		out = viewOf(l)
		return nil
	})
	return out, err
}

func (s *Service) Update(ctx context.Context, owner, id string, in LoanInput) (LoanView, error) {
	var out LoanView
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		l, err := s.loans.Get(ctx, owner, id)
		if err != nil {
			return err
		}
		oldEntry := l.EntryID()
		if err := l.Amend(in.draft(), s.today(), s.exists(ctx, owner)); err != nil {
			return err
		}
		switch {
		case l.Account() == "": // account detached: the entry is deleted too
			if err := s.ledger.Remove(ctx, owner, oldEntry); err != nil {
				return err
			}
			l.LinkEntry("")
		case oldEntry != "":
			e := openingEntry(l)
			e.ID = oldEntry
			found, err := s.ledger.Amend(ctx, owner, oldEntry, e)
			if err != nil {
				return err
			}
			if !found { // entry was deleted manually: recreate it
				if err := s.ledger.Record(ctx, owner, e); err != nil {
					return err
				}
			}
		default:
			l.LinkEntry(s.newID())
			if err := s.ledger.Record(ctx, owner, openingEntry(l)); err != nil {
				return err
			}
		}
		if err := s.loans.Update(ctx, owner, l); err != nil {
			return err
		}
		out = viewOf(l)
		return nil
	})
	return out, err
}

func (s *Service) Delete(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		l, err := s.loans.Get(ctx, owner, id)
		if err != nil {
			return err
		}
		if err := s.ledger.Remove(ctx, owner, l.EntryID()); err != nil {
			return err
		}
		for _, p := range l.Payments() {
			if err := s.ledger.Remove(ctx, owner, p.EntryID); err != nil {
				return err
			}
		}
		return s.loans.Delete(ctx, owner, id)
	})
}

func (s *Service) AddPayment(ctx context.Context, owner, loanID string, in PaymentInput) (LoanView, error) {
	var out LoanView
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		l, err := s.loans.Get(ctx, owner, loanID)
		if err != nil {
			return err
		}
		d := in.draft()
		if d.ID == "" {
			d.ID = s.newID()
		}
		if d.Account != "" {
			d.EntryID = s.newID()
		}
		p, err := l.RecordPayment(d, s.today(), s.exists(ctx, owner))
		if err != nil {
			return err
		}
		if err := s.loans.Update(ctx, owner, l); err != nil {
			return err
		}
		if p.Account != "" {
			e := Entry{ID: p.EntryID, Flow: l.PaymentFlow(), Date: p.Date, Amount: p.Amount, Account: p.Account, Note: l.PaymentNote()}
			if err := s.ledger.Record(ctx, owner, e); err != nil {
				return err
			}
		}
		out = viewOf(l)
		return nil
	})
	return out, err
}

func (s *Service) DeletePayment(ctx context.Context, owner, loanID, paymentID string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		l, err := s.loans.Get(ctx, owner, loanID)
		if err != nil {
			return err
		}
		p, err := l.RemovePayment(paymentID)
		if err != nil {
			return err
		}
		if err := s.ledger.Remove(ctx, owner, p.EntryID); err != nil {
			return err
		}
		return s.loans.Update(ctx, owner, l)
	})
}

// Import stores loans from a state import. seen holds the ids already
// used in the same import. Creates no ledger entries: the related entries come
// with the imported transaction list.
func (s *Service) Import(ctx context.Context, owner string, in []LoanView, seen map[string]bool) error {
	for _, v := range in {
		if v.ID == "" {
			v.ID = s.newID()
		}
		if seen[v.ID] {
			return kernel.Invalid("duplicate id: %s", v.ID)
		}
		seen[v.ID] = true
		pays := make([]domain.PaymentDraft, 0, len(v.Payments))
		for _, p := range v.Payments {
			if p.ID == "" {
				p.ID = s.newID()
			}
			if seen["p\x00"+p.ID] {
				return kernel.Invalid("duplicate payment id: %s", p.ID)
			}
			seen["p\x00"+p.ID] = true
			pays = append(pays, domain.PaymentDraft{ID: p.ID, Date: p.Date, Amount: p.Amount, Account: p.Account, Note: p.Note})
		}
		l, err := domain.ImportLoan(LoanInput{ID: v.ID, Person: v.Person, Dir: v.Dir, Amount: v.Amount,
			Date: v.Date, Due: v.Due, Note: v.Note, Account: v.Account}.draft(), pays, s.today(), s.exists(ctx, owner))
		if err != nil {
			return err
		}
		if err := s.loans.Insert(ctx, owner, l); err != nil {
			return err
		}
	}
	return nil
}

// ---- query ----

func (s *Service) List(ctx context.Context, owner string) ([]LoanView, error) {
	ls, err := s.loans.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]LoanView, 0, len(ls))
	for _, l := range ls {
		out = append(out, viewOf(l))
	}
	return out, nil
}

func openingEntry(l *domain.Loan) Entry {
	return Entry{ID: l.EntryID(), Flow: l.OpeningFlow(), Date: l.Date(), Amount: l.Amount(), Account: l.Account(), Note: l.OpeningNote()}
}

// RescaleAmounts rescales loan amounts after the user's base currency changed
// (wired to the Currency context's base-changed event).
func (s *Service) RescaleAmounts(ctx context.Context, owner string, factor float64, decimals int) error {
	return s.loans.Rescale(ctx, owner, factor, decimals)
}
