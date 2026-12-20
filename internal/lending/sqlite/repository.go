// Package sqlite is the persistence adapter of the Lending context: the implementation of
// domain.Repository on top of database/sql. Concrete (SQLite), with no extra
// abstraction beneath it.
package sqlite

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"kept/internal/lending/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db: db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) conn(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

func isUnique(err error) bool { return err != nil && strings.Contains(err.Error(), "UNIQUE") }

const loanCols = `id,person,dir,amount,date,due,note,acc,tx_id`

func scanLoan(rows *sql.Rows) (domain.Snapshot, error) {
	var s domain.Snapshot
	var dir string
	err := rows.Scan(&s.ID, &s.Person, &dir, &s.Amount, &s.Date, &s.Due, &s.Note, &s.Account, &s.EntryID)
	s.Dir = domain.Direction(dir)
	s.Payments = []domain.Payment{}
	return s, err
}

// load loads loans owned by owner (empty id = all), newest date first.
func (r *Repository) load(ctx context.Context, owner, id string) ([]*domain.Loan, error) {
	q := r.conn(ctx)
	query := `SELECT ` + loanCols + ` FROM loans WHERE user_id=?`
	args := []any{owner}
	if id != "" {
		query += ` AND id=?`
		args = append(args, id)
	}
	rows, err := q.Query(query+` ORDER BY date DESC, rowid DESC`, args...)
	if err != nil {
		return nil, err
	}
	var snaps []domain.Snapshot
	for rows.Next() {
		s, err := scanLoan(rows)
		if err != nil {
			rows.Close()
			return nil, err
		}
		snaps = append(snaps, s)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, s := range snaps {
		idx[s.ID] = i
	}
	prow, err := q.Query(`SELECT loan_id,id,date,amount,acc,note,tx_id FROM loan_payments WHERE user_id=? ORDER BY date, rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer prow.Close()
	for prow.Next() {
		var lid string
		var p domain.Payment
		if err := prow.Scan(&lid, &p.ID, &p.Date, &p.Amount, &p.Account, &p.Note, &p.EntryID); err != nil {
			return nil, err
		}
		if i, ok := idx[lid]; ok {
			snaps[i].Payments = append(snaps[i].Payments, p)
		}
	}
	if err := prow.Err(); err != nil {
		return nil, err
	}
	out := make([]*domain.Loan, 0, len(snaps))
	for _, s := range snaps {
		out = append(out, domain.Restore(s))
	}
	return out, nil
}

func (r *Repository) List(ctx context.Context, owner string) ([]*domain.Loan, error) {
	return r.load(ctx, owner, "")
}

func (r *Repository) Get(ctx context.Context, owner, id string) (*domain.Loan, error) {
	ls, err := r.load(ctx, owner, id)
	if err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return nil, kernel.WithCode(kernel.NotFound("loan not found"), "loan_not_found")
	}
	return ls[0], nil
}

func (r *Repository) Insert(ctx context.Context, owner string, l *domain.Loan) error {
	s := l.Snapshot()
	if _, err := r.conn(ctx).Exec(`INSERT INTO loans(user_id,`+loanCols+`) VALUES(?,?,?,?,?,?,?,?,?,?)`,
		owner, s.ID, s.Person, string(s.Dir), s.Amount, s.Date, s.Due, s.Note, s.Account, s.EntryID); err != nil {
		if isUnique(err) {
			return kernel.WithCode(kernel.Conflict("id already exists"), "id_exists")
		}
		return err
	}
	return r.insertPayments(ctx, owner, s)
}

func (r *Repository) Update(ctx context.Context, owner string, l *domain.Loan) error {
	s := l.Snapshot()
	q := r.conn(ctx)
	if _, err := q.Exec(`UPDATE loans SET person=?,amount=?,date=?,due=?,note=?,acc=?,tx_id=? WHERE user_id=? AND id=?`,
		s.Person, s.Amount, s.Date, s.Due, s.Note, s.Account, s.EntryID, owner, s.ID); err != nil {
		return err
	}
	if _, err := q.Exec(`DELETE FROM loan_payments WHERE user_id=? AND loan_id=?`, owner, s.ID); err != nil {
		return err
	}
	return r.insertPayments(ctx, owner, s)
}

func (r *Repository) insertPayments(ctx context.Context, owner string, s domain.Snapshot) error {
	for _, p := range s.Payments {
		if _, err := r.conn(ctx).Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount,acc,note,tx_id) VALUES(?,?,?,?,?,?,?,?)`,
			owner, p.ID, s.ID, p.Date, p.Amount, p.Account, p.Note, p.EntryID); err != nil {
			if isUnique(err) {
				return kernel.WithCode(kernel.Conflict("id already exists"), "id_exists")
			}
			return err
		}
	}
	return nil
}

func (r *Repository) Delete(ctx context.Context, owner, id string) error {
	q := r.conn(ctx)
	if _, err := q.Exec(`DELETE FROM loan_payments WHERE user_id=? AND loan_id=?`, owner, id); err != nil {
		return err
	}
	_, err := q.Exec(`DELETE FROM loans WHERE user_id=? AND id=?`, owner, id)
	return err
}

func (r *Repository) Rescale(ctx context.Context, owner string, factor float64, decimals int) error {
	dec := math.Pow(10, float64(decimals))
	q := r.conn(ctx)
	for _, t := range []string{"loans", "loan_payments"} {
		if _, err := q.Exec(`UPDATE `+t+` SET amount=ROUND(amount*?*?)/? WHERE user_id=?`, factor, dec, dec, owner); err != nil {
			return err
		}
	}
	return nil
}
