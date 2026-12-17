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
}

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
		return nil
	})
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
	out := make([]GoalView, len(l))
	for i, g := range l {
		out[i] = view(g)
	}
	return out, err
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
