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

// Sync brings the stored snapshots up to date and returns them: it fills in missing
// past months (at most 36) and refreshes the current month. It reads first and only
// opens a write transaction when something actually changed, so the common case (a
// read with no new data) costs no write and no commit.
func (s *Service) Sync(ctx context.Context, owner string, in Inputs) ([]SnapshotView, error) {
	cur := in.Today[:7]
	stored, err := s.repo.List(ctx, owner)
	if err != nil {
		return nil, err
	}
	have := make(map[string]domain.Snapshot, len(stored))
	for _, sn := range stored {
		have[sn.Month] = sn
	}
	var missing []domain.Snapshot
	for _, sn := range domain.Backfill(in.Movements, cur, func(month, end string, bal map[string]float64) domain.Snapshot {
		book := in.Holdings(end, false)
		return domain.Build(month, in.Accounts, bal, book, book, in.Receivable(end), in.Convert, in.Base)
	}) {
		if _, ok := have[sn.Month]; !ok {
			missing = append(missing, sn)
		}
	}
	const farFuture = "9999-12-31"
	now := domain.Build(cur, in.Accounts, domain.Balances(in.Movements),
		in.Holdings(farFuture, false), in.Holdings(farFuture, true), in.Receivable(farFuture), in.Convert, in.Base)
	if old, ok := have[cur]; ok && old == now && len(missing) == 0 {
		return views(stored), nil
	}
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		for _, sn := range missing {
			if err := s.repo.InsertIfMissing(ctx, owner, sn); err != nil {
				return err
			}
		}
		return s.repo.Upsert(ctx, owner, now)
	})
	if err != nil {
		return nil, err
	}
	return s.List(ctx, owner)
}

func views(l []domain.Snapshot) []SnapshotView {
	out := make([]SnapshotView, len(l))
	for i, sn := range l {
		out[i] = view(sn)
	}
	return out
}

func (s *Service) List(ctx context.Context, owner string) ([]SnapshotView, error) {
	l, err := s.repo.List(ctx, owner)
	return views(l), err
}

// Reset drops all snapshots so they are rebuilt in the new currency (wired to
// the Currency context's base-changed event).
func (s *Service) Reset(ctx context.Context, owner string) error { return s.repo.DeleteAll(ctx, owner) }
