// Package app holds the Currency context's use cases.
package app

import (
	"context"

	"kept/internal/currency/domain"
	"kept/internal/platform/kernel"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// RateProvider fetches the latest rates (units per 1 USD). It is a port so a
// different provider can be plugged in and faked in tests.
type RateProvider func(ctx context.Context) (map[string]float64, error)

// BaseChangeListener reacts to a user's base currency changing. Contexts that
// store standalone amounts (Ledger budgets, Lending, Goals) implement it so
// Currency does not need to know their tables. It runs synchronously inside
// the same transaction as the change.
type BaseChangeListener func(ctx context.Context, ev domain.BaseChange) error

// RatesView is the shape of the effective exchange rates sent to clients.
type RatesView struct {
	Rates   map[string]float64 `json:"rates"`
	Manual  []string           `json:"manual"`
	Updated string             `json:"updated"`
}

type Service struct {
	uow       UnitOfWork
	repo      domain.Repository
	provider  RateProvider
	today     func() string
	listeners []BaseChangeListener
}

func NewService(uow UnitOfWork, repo domain.Repository, provider RateProvider, today func() string) *Service {
	return &Service{uow: uow, repo: repo, provider: provider, today: today}
}

// UseProvider swaps the rate provider (alternative provider, tests).
func (s *Service) UseProvider(p RateProvider) { s.provider = p }

// OnBaseChanged registers a listener for base currency changes.
func (s *Service) OnBaseChanged(l BaseChangeListener) { s.listeners = append(s.listeners, l) }

// Valid reports whether code is a supported currency.
func (s *Service) Valid(code string) bool { return domain.Valid(code) }

// Base returns the user's base currency.
func (s *Service) Base(ctx context.Context, owner string) string {
	return s.repo.BaseCurrency(ctx, owner)
}

func (s *Service) rates(ctx context.Context, owner string) (domain.Rates, error) {
	stored, err := s.repo.Stored(ctx, owner)
	if err != nil {
		return domain.Rates{}, err
	}
	return domain.BuildRates(stored, s.repo.BaseCurrency(ctx, owner)), nil
}

// Rates returns the effective rates of a user.
func (s *Service) Rates(ctx context.Context, owner string) (RatesView, error) {
	r, err := s.rates(ctx, owner)
	return RatesView{Rates: r.Rates, Manual: r.Manual, Updated: r.Updated}, err
}

// Convert converts amount between currencies using the user's effective rates.
func (s *Service) Convert(ctx context.Context, owner string, amount float64, from, to string) (float64, error) {
	r, err := s.rates(ctx, owner)
	if err != nil {
		return 0, err
	}
	return r.Convert(amount, from, to), nil
}

// ImportBase sets the base currency from an imported state: no rescaling,
// because the imported amounts are already in that currency. Unsupported
// codes are ignored.
func (s *Service) ImportBase(ctx context.Context, owner, code string) error {
	if !domain.Valid(code) {
		return nil
	}
	return s.repo.SetBaseCurrency(ctx, owner, code)
}

// SetBase changes the base currency. Standalone amounts are rescaled by the
// registered listeners; manual rates (relative to the old base) are dropped.
func (s *Service) SetBase(ctx context.Context, owner, code string) error {
	if !domain.Valid(code) {
		return kernel.WithCode(kernel.Invalid("unsupported currency"), "unsupported_currency")
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		old := s.repo.BaseCurrency(ctx, owner)
		if old == code {
			return nil
		}
		r, err := s.rates(ctx, owner)
		if err != nil {
			return err
		}
		ev, err := domain.NewBaseChange(owner, old, code, r)
		if err != nil {
			return err
		}
		for _, l := range s.listeners {
			if err := l(ctx, ev); err != nil {
				return err
			}
		}
		if err := s.repo.DeleteManual(ctx, owner); err != nil {
			return err
		}
		return s.repo.SetBaseCurrency(ctx, owner, code)
	})
}

// SetManualRate sets (or with rate 0 removes) a manual rate: base currency per 1 unit of cur.
func (s *Service) SetManualRate(ctx context.Context, owner, cur string, rate float64) error {
	if !domain.Valid(cur) {
		return kernel.WithCode(kernel.Invalid("unsupported currency"), "unsupported_currency")
	}
	if rate < 0 || rate > 1e12 {
		return kernel.Invalid("invalid exchange rate")
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if err := domain.ValidateManualRate(s.repo.BaseCurrency(ctx, owner), cur, rate); err != nil {
			return err
		}
		if rate == 0 {
			return s.repo.Delete(ctx, owner, cur)
		}
		return s.repo.SaveManual(ctx, owner, cur, rate, s.today())
	})
}

// Refresh pulls the latest rates from the provider; returns how many were stored.
func (s *Service) Refresh(ctx context.Context, owner string) (int, error) {
	fetched, err := s.provider(ctx)
	if err != nil {
		return 0, kernel.Unavailable("failed to fetch latest exchange rates")
	}
	n := 0
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		for _, c := range domain.Codes() {
			p := fetched[c]
			if p <= 0 {
				continue
			}
			if err := s.repo.SaveAutomatic(ctx, owner, c, p, s.today()); err != nil {
				return err
			}
			n++
		}
		return nil
	})
	return n, err
}
