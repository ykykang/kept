// Package app holds the Networth read model's use cases.
package app

import (
	"context"

	"kept/internal/networth/domain"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// SnapshotView is the shape of a snapshot sent to clients.
type SnapshotView struct {
	Month  string  `json:"month"`
	Book   float64 `json:"book"`
	Actual float64 `json:"actual"`
	Cash   float64 `json:"cash"`
	Invest float64 `json:"invest"`
	Recv   float64 `json:"recv"`
}

func view(s domain.Snapshot) SnapshotView {
	return SnapshotView{Month: s.Month, Book: s.Book, Actual: s.Actual, Cash: s.Cash, Invest: s.Invest, Recv: s.Recv}
}

// Inputs is everything a sync needs from the other contexts. The composition
// root fills it, so this package never imports them.
type Inputs struct {
	Today      string // YYYY-MM-DD
	Base       string
	Convert    domain.Convert
	Accounts   []domain.Account
	Movements  []domain.Movement // sorted by date
	Holdings   func(end string, market bool) map[string]float64
	Receivable func(end string) float64
}

type Service struct {
	uow  UnitOfWork
	repo domain.Repository
}

func NewService(uow UnitOfWork, repo domain.Repository) *Service { return &Service{uow, repo} }

// Sync fills in missing past-month snapshots (at most 36 months), upserts the
// current month, and returns all snapshots. Past snapshots are never
// overwritten, so history stays stable even when rates change later.
func (s *Service) Sync(ctx context.Context, owner string, in Inputs) ([]SnapshotView, error) {
	cur := in.Today[:7]
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		past := domain.Backfill(in.Movements, cur, func(month, end string, bal map[string]float64) domain.Snapshot {
			book := in.Holdings(end, false)
			return domain.Build(month, in.Accounts, bal, book, book, in.Receivable(end), in.Convert, in.Base)
		})
		for _, sn := range past {
			if err := s.repo.InsertIfMissing(ctx, owner, sn); err != nil {
				return err
			}
		}
		const farFuture = "9999-12-31"
		now := domain.Build(cur, in.Accounts, domain.Balances(in.Movements),
			in.Holdings(farFuture, false), in.Holdings(farFuture, true), in.Receivable(farFuture), in.Convert, in.Base)
		return s.repo.Upsert(ctx, owner, now)
	})
	if err != nil {
		return nil, err
	}
	return s.List(ctx, owner)
}

func (s *Service) List(ctx context.Context, owner string) ([]SnapshotView, error) {
	l, err := s.repo.List(ctx, owner)
	out := make([]SnapshotView, len(l))
	for i, sn := range l {
		out[i] = view(sn)
	}
	return out, err
}

// Reset drops all snapshots so they are rebuilt in the new currency (wired to
// the Currency context's base-changed event).
func (s *Service) Reset(ctx context.Context, owner string) error { return s.repo.DeleteAll(ctx, owner) }
