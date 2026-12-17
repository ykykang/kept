// Package sqlite is the persistence adapter of the Investing context.
package sqlite

import (
	"context"
	"database/sql"

	"kept/internal/investing/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

const eventCols = `id,kind,acc,ticker,date,qty,price,fee,amount,note,tx_id`

func scanEvent(row interface{ Scan(...any) error }) (domain.Event, error) {
	var e domain.Event
	var kind string
	err := row.Scan(&e.ID, &kind, &e.Acc, &e.Ticker, &e.Date, &e.Qty, &e.Price, &e.Fee, &e.Amount, &e.Note, &e.TxID)
	e.Kind = domain.Kind(kind)
	return e, err
}

func (r *Repository) GetEvent(ctx context.Context, owner, id string) (domain.Event, error) {
	e, err := scanEvent(r.q(ctx).QueryRow(`SELECT `+eventCols+` FROM inv_events WHERE user_id=? AND id=?`, owner, id))
	if err != nil {
		return domain.Event{}, kernel.NotFound("not found")
	}
	return e, nil
}

func (r *Repository) InsertEvent(ctx context.Context, owner string, e domain.Event) error {
	_, err := r.q(ctx).Exec(`INSERT INTO inv_events(user_id,`+eventCols+`) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		owner, e.ID, string(e.Kind), e.Acc, e.Ticker, e.Date, e.Qty, e.Price, e.Fee, e.Amount, e.Note, e.TxID)
	return err
}

func (r *Repository) DeleteEvent(ctx context.Context, owner, id string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM inv_events WHERE user_id=? AND id=?`, owner, id)
	return err
}

func (r *Repository) ListEvents(ctx context.Context, owner string) ([]domain.Event, error) {
	rows, err := r.q(ctx).Query(`SELECT `+eventCols+` FROM inv_events WHERE user_id=? ORDER BY date, rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Event
	for rows.Next() {
		e, err := scanEvent(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func (r *Repository) Held(ctx context.Context, owner, acc, ticker, skipID string) float64 {
	var n float64
	r.q(ctx).QueryRow(`SELECT COALESCE(SUM(CASE kind WHEN 'buy' THEN qty WHEN 'sell' THEN -qty ELSE 0 END),0)
		FROM inv_events WHERE user_id=? AND acc=? AND ticker=? AND id<>?`, owner, acc, ticker, skipID).Scan(&n)
	return n
}

func (r *Repository) HeldTickers(ctx context.Context, owner string) ([]string, error) {
	rows, err := r.q(ctx).Query(`SELECT ticker FROM inv_events WHERE user_id=? AND kind<>'dividend'
		GROUP BY acc, ticker HAVING SUM(CASE kind WHEN 'buy' THEN qty ELSE -qty END) > 0.000001`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	seen := map[string]bool{}
	var out []string
	for rows.Next() {
		var t string
		if err := rows.Scan(&t); err != nil {
			return nil, err
		}
		if !seen[t] {
			seen[t] = true
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (r *Repository) ManagesTx(ctx context.Context, owner, txID string) bool {
	var n int
	r.q(ctx).QueryRow(`SELECT COUNT(*) FROM inv_events WHERE user_id=? AND tx_id=?`, owner, txID).Scan(&n)
	return n > 0
}

func (r *Repository) UsesAccount(ctx context.Context, owner, acc string) bool {
	var n int
	r.q(ctx).QueryRow(`SELECT COUNT(*) FROM inv_events WHERE user_id=? AND acc=?`, owner, acc).Scan(&n)
	return n > 0
}

func (r *Repository) UpsertPrice(ctx context.Context, owner string, p domain.Price) error {
	_, err := r.q(ctx).Exec(`INSERT INTO inv_prices(user_id,ticker,price,date) VALUES(?,?,?,?)
		ON CONFLICT(user_id,ticker) DO UPDATE SET price=excluded.price,date=excluded.date`, owner, p.Ticker, p.Price, p.Date)
	return err
}

func (r *Repository) DeletePrice(ctx context.Context, owner, ticker string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM inv_prices WHERE user_id=? AND ticker=?`, owner, ticker)
	return err
}

func (r *Repository) ListPrices(ctx context.Context, owner string) ([]domain.Price, error) {
	rows, err := r.q(ctx).Query(`SELECT ticker,price,date FROM inv_prices WHERE user_id=? ORDER BY ticker`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Price
	for rows.Next() {
		var p domain.Price
		if err := rows.Scan(&p.Ticker, &p.Price, &p.Date); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
