// Package app holds the Preferences context's use cases.
package app

import (
	"context"

	"kept/internal/preferences/domain"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// View is one scope as shown to clients.
type View struct {
	Data   domain.Settings `json:"data"`
	Exists bool            `json:"exists"`
}

type Service struct {
	uow  UnitOfWork
	repo domain.Repository
}

func NewService(uow UnitOfWork, repo domain.Repository) *Service { return &Service{uow, repo} }

func (s *Service) Get(ctx context.Context, owner, scope string) (View, error) {
	if err := domain.Validate(scope, nil); err != nil {
		return View{}, err
	}
	m, exists, err := s.repo.Load(ctx, owner, scope)
	return View{domain.Upgrade(scope, m), exists}, err
}

// Update merges the keys sent into the stored scope; a null value deletes a key.
func (s *Service) Update(ctx context.Context, owner, scope string, changes domain.Settings) (View, error) {
	if err := domain.Validate(scope, changes); err != nil {
		return View{}, err
	}
	var out domain.Settings
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		m, _, err := s.repo.Load(ctx, owner, scope)
		if err != nil {
			return err
		}
		out = domain.Merge(domain.Upgrade(scope, m), changes)
		return s.repo.Save(ctx, owner, scope, out)
	})
	return View{out, true}, err
}
