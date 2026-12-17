// Package sqlite is the persistence adapter of the Currency context.
package sqlite

import (
	"context"
	"database/sql"

	"kept/internal/currency/domain"
	"kept/internal/platform/dbtx"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

// BaseCurrency reads users.currency. That column belongs to Identity; sharing
// the table is a conscious compromise of the single-database deployment.
func (r *Repository) BaseCurrency(ctx context.Context, owner string) string {
	c := domain.Default
	r.q(ctx).QueryRow(`SELECT currency FROM users WHERE id=?`, owner).Scan(&c)
	if !domain.Valid(c) {
		return domain.Default
	}
	return c
}

func (r *Repository) SetBaseCurrency(ctx context.Context, owner, code string) error {
	_, err := r.q(ctx).Exec(`UPDATE users SET currency=? WHERE id=?`, code, owner)
	return err
}

func (r *Repository) Stored(ctx context.Context, owner string) ([]domain.Stored, error) {
	rows, err := r.q(ctx).Query(`SELECT cur,per_usd,manual,updated FROM fx_rates WHERE user_id=?`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Stored
	for rows.Next() {
		var s domain.Stored
		if err := rows.Scan(&s.Cur, &s.PerUSD, &s.Manual, &s.Updated); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Repository) SaveManual(ctx context.Context, owner, cur string, rate float64, date string) error {
	_, err := r.q(ctx).Exec(`INSERT INTO fx_rates(user_id,cur,per_usd,manual,updated) VALUES(?,?,?,1,?)
		ON CONFLICT(user_id,cur) DO UPDATE SET per_usd=excluded.per_usd,manual=1,updated=excluded.updated`,
		owner, cur, rate, date)
	return err
}

func (r *Repository) SaveAutomatic(ctx context.Context, owner, cur string, perUSD float64, date string) error {
	_, err := r.q(ctx).Exec(`INSERT INTO fx_rates(user_id,cur,per_usd,manual,updated) VALUES(?,?,?,0,?)
		ON CONFLICT(user_id,cur) DO UPDATE SET per_usd=excluded.per_usd,updated=excluded.updated WHERE manual=0`,
		owner, cur, perUSD, date)
	return err
}

func (r *Repository) Delete(ctx context.Context, owner, cur string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM fx_rates WHERE user_id=? AND cur=?`, owner, cur)
	return err
}

func (r *Repository) DeleteManual(ctx context.Context, owner string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM fx_rates WHERE user_id=? AND manual=1`, owner)
	return err
}
