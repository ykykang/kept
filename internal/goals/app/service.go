// Package app holds the Goals context's use cases.
package app

import (
	"context"

	"kept/internal/goals/domain"
	"kept/internal/platform/kernel"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// Accounts is the port to the Ledger context.
type Accounts interface {
	AccountExists(ctx context.Context, owner, id string) bool
	// BalanceInBase is the account's balance in the owner's base currency.
	BalanceInBase(ctx context.Context, owner, id string) (float64, bool)
	// Progress totals what each goal has collected from the transactions tagged with it.
	Progress(ctx context.Context, owner string, goals []GoalRef) (map[string]GoalTotal, error)
}

// GoalRef is what the ledger needs to total one goal.
type GoalRef struct {
	ID    string
	Acc   string
	Saved float64
}

// GoalTotal is a goal's collected amount (base currency, never below zero) and its number of tagged transactions.
type GoalTotal struct {
	Progress float64
	Deposits int
}

// GoalRemovalListener is told that a goal was deleted (dispatched inside the same
// transaction). Ledger uses it to drop the goal tag from transactions.
type GoalRemovalListener interface {
	GoalRemoved(ctx context.Context, owner, goalID string) error
}

// GoalView is the shape of a goal going in and out of this context. JSON tags
// preserve the API contract used by the frontend.
type GoalView struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Target   float64 `json:"target"`
	Deadline string  `json:"deadline"`
	Acc      string  `json:"acc"`
	Saved    float64 `json:"saved"`
	Note     string  `json:"note"`
	// Progress and Deposits are computed by the server (read only): the money collected so far, in the
	// base currency, and how many transactions are tagged with the goal. They are ignored on input.
	Progress float64 `json:"progress"`
	Deposits int     `json:"deposits"`
}

func (v GoalView) domain() domain.Goal {
	return domain.Goal{ID: v.ID, Name: v.Name, Target: v.Target, Deadline: v.Deadline, Acc: v.Acc, Saved: v.Saved, Note: v.Note}
}

func view(g domain.Goal) GoalView {
	return GoalView{ID: g.ID, Name: g.Name, Target: g.Target, Deadline: g.Deadline, Acc: g.Acc, Saved: g.Saved, Note: g.Note}
}

type Service struct {
	uow      UnitOfWork
	repo     domain.Repository
	accounts Accounts
	newID    func() string
	removed  []GoalRemovalListener
}

// OnGoalRemoved registers a listener for the goal-deleted event.
func (s *Service) OnGoalRemoved(l GoalRemovalListener) { s.removed = append(s.removed, l) }

func NewService(uow UnitOfWork, repo domain.Repository, accounts Accounts, newID func() string) *Service {
	return &Service{uow: uow, repo: repo, accounts: accounts, newID: newID}
}

func (s *Service) validate(ctx context.Context, owner string, g domain.Goal) error {
	return g.Validate(func(id string) bool { return s.accounts.AccountExists(ctx, owner, id) })
}

func (s *Service) Create(ctx context.Context, owner string, in GoalView) (GoalView, error) {
	g := in.domain()
	if g.ID == "" {
		g.ID = s.newID()
	}
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := s.validate(ctx, owner, g); err != nil {
			return err
		}
		return s.repo.Insert(ctx, owner, g)
	})
	return view(g), err
}

func (s *Service) Update(ctx context.Context, owner, id string, in GoalView) (GoalView, error) {
	g := in.domain()
	g.ID = id
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := s.validate(ctx, owner, g); err != nil {
			return err
		}
		ok, err := s.repo.Update(ctx, owner, g)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		return nil
	})
	return view(g), err
}

func (s *Service) Delete(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		ok, err := s.repo.Delete(ctx, owner, id)
		if err != nil {
			return err
		}
		if !ok {
			return kernel.NotFound("not found")
		}
		for _, l := range s.removed {
			if err := l.GoalRemoved(ctx, owner, id); err != nil {
				return err
			}
		}
		return nil
	})
}

// Exists reports whether the goal belongs to the owner (Ledger's port for validating tags).
func (s *Service) Exists(ctx context.Context, owner, id string) bool {
	gs, err := s.repo.List(ctx, owner)
	if err != nil {
		return false
	}
	for _, g := range gs {
		if g.ID == id {
			return true
		}
	}
	return false
}

// AdoptBalances is a one-time migration. A goal used to show the whole balance of its linked
// account; now progress is a starting amount plus tagged transactions. So each such goal
// keeps what it showed at the moment of the change: the account's balance (never negative)
// becomes its starting amount. It is safe to run on every start: done goals are skipped.
func (s *Service) AdoptBalances(ctx context.Context) error {
	pending, err := s.repo.PendingBaselines(ctx)
	if err != nil {
		return err
	}
	for _, p := range pending {
		bal, ok := s.accounts.BalanceInBase(ctx, p.Owner, p.Goal.Acc)
		if !ok || bal < 0 {
			bal = 0
		}
		if err := s.repo.SetBaseline(ctx, p.Owner, p.Goal.ID, bal); err != nil {
			return err
		}
	}
	return s.repo.SettleUnlinked(ctx)
}

// Import stores goals from a state import. seen holds the ids already used in
// the same import.
func (s *Service) Import(ctx context.Context, owner string, in []GoalView, seen map[string]bool) error {
	for _, v := range in {
		g := v.domain()
		if g.ID == "" {
			g.ID = s.newID()
		}
		if seen[g.ID] {
			return kernel.Invalid("duplicate id: %s", g.ID)
		}
		seen[g.ID] = true
		if err := s.validate(ctx, owner, g); err != nil {
			return err
		}
		if err := s.repo.Insert(ctx, owner, g); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) List(ctx context.Context, owner string) ([]GoalView, error) {
	l, err := s.repo.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	out := make([]GoalView, len(l))
	refs := make([]GoalRef, len(l))
	for i, g := range l {
		out[i] = view(g)
		refs[i] = GoalRef{ID: g.ID, Acc: g.Acc, Saved: g.Saved}
	}
	totals, err := s.accounts.Progress(ctx, owner, refs)
	if err != nil {
		return nil, err
	}
	for i := range out {
		t := totals[out[i].ID]
		out[i].Progress, out[i].Deposits = t.Progress, t.Deposits
	}
	return out, nil
}

// AccountRemoved implements Ledger's account-removal listener: goals linked to
// the deleted account are detached from it.
func (s *Service) AccountRemoved(ctx context.Context, owner, accountID string) error {
	return s.repo.ClearAccount(ctx, owner, accountID)
}

// RescaleAmounts rescales target and saved after the user's base currency
// changed (wired to the Currency context's base-changed event).
func (s *Service) RescaleAmounts(ctx context.Context, owner string, factor float64, decimals int) error {
	return s.repo.Rescale(ctx, owner, factor, decimals)
}
