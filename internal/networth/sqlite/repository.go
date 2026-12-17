// Package sqlite is the persistence adapter of the Networth read model.
package sqlite

import (
	"context"
	"database/sql"

	"kept/internal/networth/domain"
	"kept/internal/platform/dbtx"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

func (r *Repository) InsertIfMissing(ctx context.Context, owner string, s domain.Snapshot) error {
	_, err := r.q(ctx).Exec(`INSERT OR IGNORE INTO snapshots(user_id,month,book,actual,cash,invest,recv) VALUES(?,?,?,?,?,?,?)`,
		owner, s.Month, s.Book, s.Actual, s.Cash, s.Invest, s.Recv)
	return err
}

func (r *Repository) Upsert(ctx context.Context, owner string, s domain.Snapshot) error {
	_, err := r.q(ctx).Exec(`INSERT INTO snapshots(user_id,month,book,actual,cash,invest,recv) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(user_id,month) DO UPDATE SET book=excluded.book,actual=excluded.actual,cash=excluded.cash,invest=excluded.invest,recv=excluded.recv`,
		owner, s.Month, s.Book, s.Actual, s.Cash, s.Invest, s.Recv)
	return err
}

func (r *Repository) List(ctx context.Context, owner string) ([]domain.Snapshot, error) {
	rows, err := r.q(ctx).Query(`SELECT month,book,actual,cash,invest,recv FROM snapshots WHERE user_id=? ORDER BY month`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Snapshot
	for rows.Next() {
		var s domain.Snapshot
		if err := rows.Scan(&s.Month, &s.Book, &s.Actual, &s.Cash, &s.Invest, &s.Recv); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) DeleteAll(ctx context.Context, owner string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM snapshots WHERE user_id=?`, owner)
	return err
}
