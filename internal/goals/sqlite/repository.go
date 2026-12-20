// Package sqlite is the persistence adapter of the Goals context.
package sqlite

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"kept/internal/goals/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

func (r *Repository) Insert(ctx context.Context, owner string, g domain.Goal) error {
	_, err := r.q(ctx).Exec(`INSERT INTO goals(user_id,id,name,target,deadline,acc,saved,note,migrated) VALUES(?,?,?,?,?,?,?,?,1)`,
		owner, g.ID, g.Name, g.Target, g.Deadline, g.Acc, g.Saved, g.Note)
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return kernel.WithCode(kernel.Conflict("id already exists"), "id_exists")
	}
	return err
}

func affected(res sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := res.RowsAffected()
	return n > 0, err
}

func (r *Repository) Update(ctx context.Context, owner string, g domain.Goal) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE goals SET name=?,target=?,deadline=?,acc=?,saved=?,note=?,migrated=1 WHERE user_id=? AND id=?`,
		g.Name, g.Target, g.Deadline, g.Acc, g.Saved, g.Note, owner, g.ID)
	return affected(res, err)
}

func (r *Repository) Delete(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM goals WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Repository) List(ctx context.Context, owner string) ([]domain.Goal, error) {
	rows, err := r.q(ctx).Query(`SELECT id,name,target,deadline,acc,saved,note FROM goals WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Goal
	for rows.Next() {
		var g domain.Goal
		if err := rows.Scan(&g.ID, &g.Name, &g.Target, &g.Deadline, &g.Acc, &g.Saved, &g.Note); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

func (r *Repository) PendingBaselines(ctx context.Context) ([]domain.OwnedGoal, error) {
	rows, err := r.q(ctx).Query(`SELECT user_id,id,name,target,deadline,acc,saved,note FROM goals WHERE migrated=0 AND acc<>'' ORDER BY rowid`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.OwnedGoal
	for rows.Next() {
		var o domain.OwnedGoal
		g := &o.Goal
		if err := rows.Scan(&o.Owner, &g.ID, &g.Name, &g.Target, &g.Deadline, &g.Acc, &g.Saved, &g.Note); err != nil {
			return nil, err
		}
		out = append(out, o)
	}
	return out, rows.Err()
}

func (r *Repository) SetBaseline(ctx context.Context, owner, id string, saved float64) error {
	_, err := r.q(ctx).Exec(`UPDATE goals SET saved=?,migrated=1 WHERE user_id=? AND id=?`, saved, owner, id)
	return err
}

func (r *Repository) SettleUnlinked(ctx context.Context) error {
	_, err := r.q(ctx).Exec(`UPDATE goals SET migrated=1 WHERE migrated=0 AND acc=''`)
	return err
}

func (r *Repository) ClearAccount(ctx context.Context, owner, acc string) error {
	_, err := r.q(ctx).Exec(`UPDATE goals SET acc='' WHERE user_id=? AND acc=?`, owner, acc)
	return err
}

func (r *Repository) Rescale(ctx context.Context, owner string, factor float64, decimals int) error {
	dec := math.Pow(10, float64(decimals))
	_, err := r.q(ctx).Exec(`UPDATE goals SET target=ROUND(target*?*?)/?, saved=ROUND(saved*?*?)/? WHERE user_id=?`,
		factor, dec, dec, factor, dec, dec, owner)
	return err
}
