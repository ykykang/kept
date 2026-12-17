// Package sqlite is the persistence adapter of the Ledger context: the implementation of
// repository of the domain on top of database/sql.
package sqlite

import (
	"context"
	"database/sql"
	"math"
	"strings"

	"kept/internal/ledger/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// base carries the DB handle and picks the connection from the context (the active transaction if any).
type base struct{ db *sql.DB }

func (b base) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, b.db) }

func affected(r sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

func conflictOr(err error) error {
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return kernel.Conflict("id already exists")
	}
	return err
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// ---- accounts ----

type Accounts struct{ base }

func NewAccounts(db *sql.DB) *Accounts { return &Accounts{base{db}} }

var _ domain.AccountRepository = (*Accounts)(nil)

func (r *Accounts) Insert(ctx context.Context, owner string, a domain.Account) error {
	_, err := r.q(ctx).Exec(`INSERT INTO accounts(user_id,id,name,type,opening,market,market_base,market_date,due,note,currency) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		owner, a.ID, a.Name, a.Type, a.Opening, a.Market, a.MarketBase, a.MarketDate, a.Due, a.Note, a.Currency)
	return conflictOr(err)
}

func (r *Accounts) Update(ctx context.Context, owner string, a domain.Account) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE accounts SET name=?,type=?,opening=?,market=?,market_base=?,market_date=?,due=?,note=?,currency=? WHERE user_id=? AND id=?`,
		a.Name, a.Type, a.Opening, a.Market, a.MarketBase, a.MarketDate, a.Due, a.Note, a.Currency, owner, a.ID)
	return affected(res, err)
}

func (r *Accounts) Delete(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM accounts WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Accounts) List(ctx context.Context, owner string) ([]domain.Account, error) {
	rows, err := r.q(ctx).Query(`SELECT id,name,type,opening,market,market_base,market_date,due,note,currency FROM accounts WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Account{}
	for rows.Next() {
		var a domain.Account
		var m, mb sql.NullFloat64
		var md sql.NullString
		if err := rows.Scan(&a.ID, &a.Name, &a.Type, &a.Opening, &m, &mb, &md, &a.Due, &a.Note, &a.Currency); err != nil {
			return nil, err
		}
		if m.Valid {
			a.Market = &m.Float64
		}
		if mb.Valid {
			a.MarketBase = &mb.Float64
		}
		if md.Valid {
			a.MarketDate = &md.String
		}
		out = append(out, a)
	}
	return out, rows.Err()
}

func exists(q dbtx.Execer, owner, table, id string) bool {
	var n int
	q.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE user_id=? AND id=?`, owner, id).Scan(&n)
	return n > 0
}

func (r *Accounts) Exists(ctx context.Context, owner, id string) bool {
	return exists(r.q(ctx), owner, "accounts", id)
}

func (r *Accounts) Currency(ctx context.Context, owner, id string) string {
	c := "IDR"
	r.q(ctx).QueryRow(`SELECT currency FROM accounts WHERE user_id=? AND id=?`, owner, id).Scan(&c)
	return c
}

func (r *Accounts) InUse(ctx context.Context, owner, id string) (bool, error) {
	var n int
	err := r.q(ctx).QueryRow(`SELECT (SELECT COUNT(*) FROM transactions WHERE user_id=?2 AND (acc=?1 OR to_acc=?1))+(SELECT COUNT(*) FROM recurring WHERE user_id=?2 AND (acc=?1 OR to_acc=?1))`, id, owner).Scan(&n)
	return n > 0, err
}

func (r *Accounts) Balance(ctx context.Context, owner, id string) (float64, error) {
	var b float64
	err := r.q(ctx).QueryRow(`SELECT (SELECT opening FROM accounts WHERE user_id=?1 AND id=?2)
	 + COALESCE((SELECT SUM(CASE WHEN type='income' AND acc=?2 THEN amount
	     WHEN type='expense' AND acc=?2 THEN -amount
	     WHEN type='transfer' AND acc=?2 THEN -amount
	     WHEN type='transfer' AND to_acc=?2 THEN (CASE WHEN to_amt>0 THEN to_amt ELSE amount END) ELSE 0 END)
	   FROM transactions WHERE user_id=?1),0)`, owner, id).Scan(&b)
	return b, err
}

// ---- transactions ----

type Transactions struct{ base }

func NewTransactions(db *sql.DB) *Transactions { return &Transactions{base{db}} }

var _ domain.TransactionRepository = (*Transactions)(nil)

func (r *Transactions) Insert(ctx context.Context, owner string, t domain.Transaction) error {
	_, err := r.q(ctx).Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,to_acc,cat,itype,note,rid,to_amt,orig_amt,orig_cur) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		owner, t.ID, t.Type, t.Date, t.Amount, t.Acc, nullStr(t.To), nullStr(t.Cat), t.Itype, t.Note, t.Rid, t.ToAmount, t.OrigAmount, t.OrigCur)
	return conflictOr(err)
}

func (r *Transactions) Update(ctx context.Context, owner string, t domain.Transaction) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE transactions SET type=?,date=?,amount=?,acc=?,to_acc=?,cat=?,itype=?,note=?,rid=?,to_amt=?,orig_amt=?,orig_cur=? WHERE user_id=? AND id=?`,
		t.Type, t.Date, t.Amount, t.Acc, nullStr(t.To), nullStr(t.Cat), t.Itype, t.Note, t.Rid, t.ToAmount, t.OrigAmount, t.OrigCur, owner, t.ID)
	return affected(res, err)
}

func (r *Transactions) Delete(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM transactions WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Transactions) List(ctx context.Context, owner string) ([]domain.Transaction, error) {
	rows, err := r.q(ctx).Query(`SELECT id,type,date,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,rid,to_amt,orig_amt,orig_cur FROM transactions WHERE user_id=? ORDER BY date, rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Transaction{}
	for rows.Next() {
		var t domain.Transaction
		if err := rows.Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.Acc, &t.To, &t.Cat, &t.Itype, &t.Note, &t.Rid, &t.ToAmount, &t.OrigAmount, &t.OrigCur); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// ---- recurring ----

type Recurrings struct{ base }

func NewRecurrings(db *sql.DB) *Recurrings { return &Recurrings{base{db}} }

var _ domain.RecurringRepository = (*Recurrings)(nil)

func (r *Recurrings) Insert(ctx context.Context, owner string, x domain.Recurring) error {
	_, err := r.q(ctx).Exec(`INSERT INTO recurring(user_id,id,type,amount,acc,to_acc,cat,itype,note,freq,next,day,active) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		owner, x.ID, x.Type, x.Amount, x.Acc, nullStr(x.To), nullStr(x.Cat), x.Itype, x.Note, x.Freq, x.Next, x.Day, x.Active)
	return conflictOr(err)
}

func (r *Recurrings) Update(ctx context.Context, owner string, x domain.Recurring) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE recurring SET type=?,amount=?,acc=?,to_acc=?,cat=?,itype=?,note=?,freq=?,next=?,day=?,active=? WHERE user_id=? AND id=?`,
		x.Type, x.Amount, x.Acc, nullStr(x.To), nullStr(x.Cat), x.Itype, x.Note, x.Freq, x.Next, x.Day, x.Active, owner, x.ID)
	return affected(res, err)
}

func (r *Recurrings) Delete(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM recurring WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Recurrings) SaveNext(ctx context.Context, owner, id, next string) error {
	_, err := r.q(ctx).Exec(`UPDATE recurring SET next=? WHERE user_id=? AND id=?`, next, owner, id)
	return err
}

func (r *Recurrings) List(ctx context.Context, owner string) ([]domain.Recurring, error) {
	rows, err := r.q(ctx).Query(`SELECT id,type,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,freq,next,day,active FROM recurring WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Recurring{}
	for rows.Next() {
		var x domain.Recurring
		if err := rows.Scan(&x.ID, &x.Type, &x.Amount, &x.Acc, &x.To, &x.Cat, &x.Itype, &x.Note, &x.Freq, &x.Next, &x.Day, &x.Active); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// ---- budget ----

type Budget struct{ base }

func NewBudget(db *sql.DB) *Budget { return &Budget{base{db}} }

var _ domain.BudgetRepository = (*Budget)(nil)

func (r *Budget) InsertBucket(ctx context.Context, owner string, b domain.Bucket) error {
	_, err := r.q(ctx).Exec(`INSERT INTO buckets(user_id,id,name,pct) VALUES(?,?,?,?)`, owner, b.ID, b.Name, b.Pct)
	return conflictOr(err)
}

func (r *Budget) UpdateBucket(ctx context.Context, owner string, b domain.Bucket) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE buckets SET name=?,pct=? WHERE user_id=? AND id=?`, b.Name, b.Pct, owner, b.ID)
	return affected(res, err)
}

func (r *Budget) DeleteBucket(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM buckets WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Budget) ListBuckets(ctx context.Context, owner string) ([]domain.Bucket, error) {
	rows, err := r.q(ctx).Query(`SELECT id,name,pct FROM buckets WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Bucket{}
	for rows.Next() {
		var b domain.Bucket
		if err := rows.Scan(&b.ID, &b.Name, &b.Pct); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func (r *Budget) BucketExists(ctx context.Context, owner, id string) bool {
	return exists(r.q(ctx), owner, "buckets", id)
}

func (r *Budget) BucketHasCategories(ctx context.Context, owner, id string) bool {
	var n int
	r.q(ctx).QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id=? AND bucket_id=?`, owner, id).Scan(&n)
	return n > 0
}

func (r *Budget) InsertCategory(ctx context.Context, owner string, c domain.Category) error {
	_, err := r.q(ctx).Exec(`INSERT INTO categories(user_id,id,name,bucket_id,limit_amt) VALUES(?,?,?,?,?)`, owner, c.ID, c.Name, c.Bucket, c.Limit)
	return conflictOr(err)
}

func (r *Budget) UpdateCategory(ctx context.Context, owner string, c domain.Category) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE categories SET name=?,bucket_id=?,limit_amt=? WHERE user_id=? AND id=?`, c.Name, c.Bucket, c.Limit, owner, c.ID)
	return affected(res, err)
}

func (r *Budget) DeleteCategory(ctx context.Context, owner, id string) (bool, error) {
	q := r.q(ctx)
	if !exists(q, owner, "categories", id) {
		return false, nil
	}
	for _, tb := range []string{"transactions", "recurring"} {
		if _, err := q.Exec(`UPDATE `+tb+` SET cat=NULL WHERE user_id=? AND cat=?`, owner, id); err != nil {
			return false, err
		}
	}
	_, err := q.Exec(`DELETE FROM categories WHERE user_id=? AND id=?`, owner, id)
	return err == nil, err
}

func (r *Budget) ListCategories(ctx context.Context, owner string) ([]domain.Category, error) {
	rows, err := r.q(ctx).Query(`SELECT id,name,bucket_id,limit_amt FROM categories WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Category{}
	for rows.Next() {
		var c domain.Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Bucket, &c.Limit); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

func (r *Budget) CategoryExists(ctx context.Context, owner, id string) bool {
	return exists(r.q(ctx), owner, "categories", id)
}

func (r *Budget) ReplaceIncomeTypes(ctx context.Context, owner string, names []string) error {
	q := r.q(ctx)
	if _, err := q.Exec(`DELETE FROM income_types WHERE user_id=?`, owner); err != nil {
		return err
	}
	for _, n := range names {
		if _, err := q.Exec(`INSERT INTO income_types(user_id,name) VALUES(?,?)`, owner, n); err != nil {
			return err
		}
	}
	return nil
}

func (r *Budget) ListIncomeTypes(ctx context.Context, owner string) ([]string, error) {
	rows, err := r.q(ctx).Query(`SELECT name FROM income_types WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Budget) SetBudgetBase(ctx context.Context, owner, month string, amount float64) error {
	_, err := r.q(ctx).Exec(`INSERT INTO budget_base(user_id,month,amount) VALUES(?,?,?) ON CONFLICT(user_id,month) DO UPDATE SET amount=excluded.amount`, owner, month, amount)
	return err
}

func (r *Budget) DeleteBudgetBase(ctx context.Context, owner, month string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM budget_base WHERE user_id=? AND month=?`, owner, month)
	return err
}

func (r *Budget) ListBudgetBase(ctx context.Context, owner string) (map[string]float64, error) {
	rows, err := r.q(ctx).Query(`SELECT month,amount FROM budget_base WHERE user_id=?`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var m string
		var a float64
		if err := rows.Scan(&m, &a); err != nil {
			return nil, err
		}
		out[m] = a
	}
	return out, rows.Err()
}

func (r *Budget) Rescale(ctx context.Context, owner string, factor float64, decimals int) error {
	dec := math.Pow(10, float64(decimals))
	q := r.q(ctx)
	if _, err := q.Exec(`UPDATE categories SET limit_amt=ROUND(limit_amt*?*?)/? WHERE user_id=?`, factor, dec, dec, owner); err != nil {
		return err
	}
	_, err := q.Exec(`UPDATE budget_base SET amount=ROUND(amount*?*?)/? WHERE user_id=?`, factor, dec, dec, owner)
	return err
}

func (r *Accounts) Get(ctx context.Context, owner, id string) (domain.Account, bool) {
	list, err := r.List(ctx, owner)
	if err != nil {
		return domain.Account{}, false
	}
	for _, a := range list {
		if a.ID == id {
			return a, true
		}
	}
	return domain.Account{}, false
}
