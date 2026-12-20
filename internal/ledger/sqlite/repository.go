// Package sqlite is the persistence adapter of the Ledger context: the implementation of
// repository of the domain on top of database/sql.
package sqlite

import (
	"context"
	"database/sql"
	"errors"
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
		return kernel.WithCode(kernel.Conflict("id already exists"), "id_exists")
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

// UsedIDs finds every referenced account with index-only scans (idx_tx_acc, idx_tx_to).
func (r *Accounts) UsedIDs(ctx context.Context, owner string) (map[string]bool, error) {
	rows, err := r.q(ctx).Query(`SELECT acc FROM transactions WHERE user_id=?1
	 UNION SELECT to_acc FROM transactions WHERE user_id=?1 AND to_acc IS NOT NULL
	 UNION SELECT acc FROM recurring WHERE user_id=?1
	 UNION SELECT to_acc FROM recurring WHERE user_id=?1 AND to_acc IS NOT NULL`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]bool{}
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		out[id] = true
	}
	return out, rows.Err()
}

// Balances matches Balance (opening + income - expense - transfers out + transfers in)
// for every account in a single pass over the transactions.
func (r *Accounts) Balances(ctx context.Context, owner string) (map[string]float64, error) {
	rows, err := r.q(ctx).Query(`SELECT a.id, a.opening + COALESCE(d.delta,0) FROM accounts a
	 LEFT JOIN (SELECT id, SUM(delta) AS delta FROM (
	   SELECT acc AS id, CASE type WHEN 'income' THEN amount ELSE -amount END AS delta
	     FROM transactions WHERE user_id=?1 AND type IN ('income','expense','transfer')
	   UNION ALL
	   SELECT to_acc, CASE WHEN to_amt>0 THEN to_amt ELSE amount END
	     FROM transactions WHERE user_id=?1 AND type='transfer' AND to_acc IS NOT NULL
	 ) GROUP BY id) d ON d.id=a.id
	 WHERE a.user_id=?1`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := map[string]float64{}
	for rows.Next() {
		var id string
		var b float64
		if err := rows.Scan(&id, &b); err != nil {
			return nil, err
		}
		out[id] = b
	}
	return out, rows.Err()
}

// ---- transactions ----

type Transactions struct{ base }

func NewTransactions(db *sql.DB) *Transactions { return &Transactions{base{db}} }

var _ domain.TransactionRepository = (*Transactions)(nil)

func (r *Transactions) Insert(ctx context.Context, owner string, t domain.Transaction) error {
	_, err := r.q(ctx).Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,to_acc,cat,itype,note,rid,goal,to_amt,orig_amt,orig_cur) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		owner, t.ID, t.Type, t.Date, t.Amount, t.Acc, nullStr(t.To), nullStr(t.Cat), t.Itype, t.Note, t.Rid, t.Goal, t.ToAmount, t.OrigAmount, t.OrigCur)
	return conflictOr(err)
}

func (r *Transactions) Update(ctx context.Context, owner string, t domain.Transaction) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE transactions SET type=?,date=?,amount=?,acc=?,to_acc=?,cat=?,itype=?,note=?,rid=?,goal=?,to_amt=?,orig_amt=?,orig_cur=? WHERE user_id=? AND id=?`,
		t.Type, t.Date, t.Amount, t.Acc, nullStr(t.To), nullStr(t.Cat), t.Itype, t.Note, t.Rid, t.Goal, t.ToAmount, t.OrigAmount, t.OrigCur, owner, t.ID)
	return affected(res, err)
}

// ClearGoal removes the goal tag from every transaction that carries it.
func (r *Transactions) ClearGoal(ctx context.Context, owner, goal string) error {
	_, err := r.q(ctx).Exec(`UPDATE transactions SET goal='' WHERE user_id=? AND goal=?`, owner, goal)
	return err
}

func (r *Transactions) Delete(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM transactions WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Transactions) List(ctx context.Context, owner string) ([]domain.Transaction, error) {
	rows, err := r.q(ctx).Query(`SELECT id,type,date,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,rid,goal,to_amt,orig_amt,orig_cur FROM transactions WHERE user_id=? ORDER BY date, rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Transaction{}
	for rows.Next() {
		var t domain.Transaction
		if err := rows.Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.Acc, &t.To, &t.Cat, &t.Itype, &t.Note, &t.Rid, &t.Goal, &t.ToAmount, &t.OrigAmount, &t.OrigCur); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

// txFrom and txWhere build the shared part of the listing queries. Names are only
// joined in when the free-text search needs them.
func txFrom(q domain.TxQuery) string {
	from := "transactions t"
	if q.Text != "" {
		from += ` LEFT JOIN categories c ON c.user_id=t.user_id AND c.id=t.cat
		 LEFT JOIN accounts a ON a.user_id=t.user_id AND a.id=t.acc
		 LEFT JOIN accounts b ON b.user_id=t.user_id AND b.id=t.to_acc`
	}
	return from
}

func txWhere(owner string, q domain.TxQuery) (string, []any) {
	where, args := []string{"t.user_id=?"}, []any{owner}
	add := func(cond string, a ...any) { where = append(where, cond); args = append(args, a...) }
	if q.From != "" {
		add("t.date>=?", q.From)
	}
	if q.To != "" {
		add("t.date<=?", q.To)
	}
	if q.Account != "" {
		add("(t.acc=? OR t.to_acc=?)", q.Account, q.Account)
	}
	if q.Category != "" {
		add("t.cat=?", q.Category)
	}
	if q.Type != "" {
		add("t.type=?", q.Type)
	}
	if q.Text != "" {
		like := "%" + likeEscape(q.Text) + "%"
		add(`(t.note LIKE ? ESCAPE '\' OR t.itype LIKE ? ESCAPE '\' OR c.name LIKE ? ESCAPE '\' OR a.name LIKE ? ESCAPE '\' OR b.name LIKE ? ESCAPE '\')`,
			like, like, like, like, like)
	}
	if q.After != nil {
		add("(t.date<? OR (t.date=? AND t.rowid<?))", q.After.Date, q.After.Date, q.After.Seq)
	}
	return strings.Join(where, " AND "), args
}

func (r *Transactions) Get(ctx context.Context, owner, id string) (domain.Transaction, bool, error) {
	var t domain.Transaction
	err := r.q(ctx).QueryRow(`SELECT id,type,date,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,rid,goal,to_amt,orig_amt,orig_cur,rowid FROM transactions WHERE user_id=? AND id=?`, owner, id).
		Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.Acc, &t.To, &t.Cat, &t.Itype, &t.Note, &t.Rid, &t.Goal, &t.ToAmount, &t.OrigAmount, &t.OrigCur, &t.Seq)
	if errors.Is(err, sql.ErrNoRows) {
		return t, false, nil
	}
	return t, err == nil, err
}

// Page implements keyset pagination over (date desc, rowid desc); idx_tx_date (which ends in the rowid) serves it.
func (r *Transactions) Page(ctx context.Context, owner string, q domain.TxQuery) ([]domain.Transaction, error) {
	where, args := txWhere(owner, q)
	rows, err := r.q(ctx).Query(`SELECT t.id,t.type,t.date,t.amount,t.acc,COALESCE(t.to_acc,''),COALESCE(t.cat,''),t.itype,t.note,t.rid,t.goal,t.to_amt,t.orig_amt,t.orig_cur,t.rowid FROM `+
		txFrom(q)+` WHERE `+where+` ORDER BY t.date DESC, t.rowid DESC LIMIT ?`, append(args, q.Limit)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Transaction{}
	for rows.Next() {
		var t domain.Transaction
		if err := rows.Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.Acc, &t.To, &t.Cat, &t.Itype, &t.Note, &t.Rid, &t.Goal, &t.ToAmount, &t.OrigAmount, &t.OrigCur, &t.Seq); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func (r *Transactions) Flows(ctx context.Context, owner string, q domain.TxQuery) ([]domain.Flow, error) {
	q.After = nil
	where, args := txWhere(owner, q)
	// the account join here is for the currency, so it is always present (aliased "cur")
	rows, err := r.q(ctx).Query(`SELECT cur.currency, t.type, SUM(t.amount) FROM `+txFrom(q)+
		` JOIN accounts cur ON cur.user_id=t.user_id AND cur.id=t.acc WHERE `+where+
		` AND t.type IN ('income','expense') AND t.itype NOT IN (?,?,?,?) GROUP BY cur.currency, t.type`,
		append(args, domain.ItypeAdjustment, domain.ItypeLoan, domain.ItypeBuy, domain.ItypeSell)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Flow
	for rows.Next() {
		var f domain.Flow
		if err := rows.Scan(&f.Currency, &f.Type, &f.Amount); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Transactions) Count(ctx context.Context, owner string, q domain.TxQuery) (int, error) {
	q.After = nil
	where, args := txWhere(owner, q)
	var n int
	err := r.q(ctx).QueryRow(`SELECT COUNT(*) FROM `+txFrom(q)+` WHERE `+where, args...).Scan(&n)
	return n, err
}

func (r *Transactions) MonthlyFlows(ctx context.Context, owner string) ([]domain.MonthlyFlow, error) {
	rows, err := r.q(ctx).Query(`SELECT substr(date,1,7), type, acc, COALESCE(to_acc,''), SUM(amount), SUM(CASE WHEN to_amt>0 THEN to_amt ELSE amount END)
		FROM transactions WHERE user_id=? GROUP BY 1,2,3,4 ORDER BY 1`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.MonthlyFlow{}
	for rows.Next() {
		var f domain.MonthlyFlow
		if err := rows.Scan(&f.Month, &f.Type, &f.Acc, &f.To, &f.Amount, &f.Received); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

func (r *Transactions) GoalFlows(ctx context.Context, owner string) ([]domain.GoalFlow, error) {
	rows, err := r.q(ctx).Query(`SELECT t.goal, t.type, t.acc, COALESCE(t.to_acc,''), src.currency, COALESCE(dst.currency,''),
		SUM(t.amount), SUM(CASE WHEN t.to_amt>0 THEN t.to_amt ELSE t.amount END), COUNT(*)
		FROM transactions t JOIN accounts src ON src.user_id=t.user_id AND src.id=t.acc
		LEFT JOIN accounts dst ON dst.user_id=t.user_id AND dst.id=t.to_acc
		WHERE t.user_id=? AND t.goal<>'' GROUP BY t.goal, t.type, t.acc, t.to_acc, src.currency, dst.currency`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.GoalFlow{}
	for rows.Next() {
		var f domain.GoalFlow
		if err := rows.Scan(&f.Goal, &f.Type, &f.Acc, &f.To, &f.AccCurrency, &f.ToCurrency, &f.Amount, &f.Received, &f.Count); err != nil {
			return nil, err
		}
		out = append(out, f)
	}
	return out, rows.Err()
}

// Breakdown is one grouped query; its size is bounded by days x categories x currencies.
func (r *Transactions) Breakdown(ctx context.Context, owner string, q domain.TxQuery) ([]domain.Slice, error) {
	q.After = nil
	where, args := txWhere(owner, q)
	rows, err := r.q(ctx).Query(`SELECT cur.currency, t.type, COALESCE(t.cat,''), t.date, t.itype, SUM(t.amount) FROM `+txFrom(q)+
		` JOIN accounts cur ON cur.user_id=t.user_id AND cur.id=t.acc WHERE `+where+
		` AND t.itype NOT IN (?,?,?,?) GROUP BY cur.currency, t.type, COALESCE(t.cat,''), t.date, t.itype`,
		append(args, domain.ItypeAdjustment, domain.ItypeLoan, domain.ItypeBuy, domain.ItypeSell)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Slice{}
	for rows.Next() {
		var s domain.Slice
		if err := rows.Scan(&s.Currency, &s.Type, &s.Cat, &s.Date, &s.Itype, &s.Amount); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func (r *Transactions) Largest(ctx context.Context, owner string, q domain.TxQuery, n int) ([]domain.Ranked, error) {
	q.After = nil
	q.Type = "expense"
	where, args := txWhere(owner, q)
	rows, err := r.q(ctx).Query(`SELECT id,type,date,amount,acc,to_acc,cat,itype,note,rid,goal,to_amt,orig_amt,orig_cur,rowid,currency FROM (
		SELECT t.id,t.type,t.date,t.amount,t.acc,COALESCE(t.to_acc,'') AS to_acc,COALESCE(t.cat,'') AS cat,t.itype,t.note,t.rid,t.goal,t.to_amt,t.orig_amt,t.orig_cur,t.rowid AS rowid,cur.currency AS currency,
		ROW_NUMBER() OVER (PARTITION BY cur.currency ORDER BY t.amount DESC, t.date DESC, t.rowid DESC) AS rn FROM `+txFrom(q)+
		` JOIN accounts cur ON cur.user_id=t.user_id AND cur.id=t.acc WHERE `+where+
		` AND t.itype NOT IN (?,?,?,?)) WHERE rn<=?`,
		append(args, domain.ItypeAdjustment, domain.ItypeLoan, domain.ItypeBuy, domain.ItypeSell, n)...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Ranked{}
	for rows.Next() {
		var x domain.Ranked
		t := &x.Transaction
		if err := rows.Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.Acc, &t.To, &t.Cat, &t.Itype, &t.Note, &t.Rid, &t.Goal, &t.ToAmount, &t.OrigAmount, &t.OrigCur, &t.Seq, &x.Currency); err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}

// ---- recurring ----

type Recurrings struct{ base }

func NewRecurrings(db *sql.DB) *Recurrings { return &Recurrings{base{db}} }

var _ domain.RecurringRepository = (*Recurrings)(nil)

func (r *Recurrings) Insert(ctx context.Context, owner string, x domain.Recurring) error {
	_, err := r.q(ctx).Exec(`INSERT INTO recurring(user_id,id,type,amount,acc,to_acc,cat,itype,note,goal,freq,next,day,active) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		owner, x.ID, x.Type, x.Amount, x.Acc, nullStr(x.To), nullStr(x.Cat), x.Itype, x.Note, x.Goal, x.Freq, x.Next, x.Day, x.Active)
	return conflictOr(err)
}

func (r *Recurrings) Update(ctx context.Context, owner string, x domain.Recurring) (bool, error) {
	res, err := r.q(ctx).Exec(`UPDATE recurring SET type=?,amount=?,acc=?,to_acc=?,cat=?,itype=?,note=?,goal=?,freq=?,next=?,day=?,active=? WHERE user_id=? AND id=?`,
		x.Type, x.Amount, x.Acc, nullStr(x.To), nullStr(x.Cat), x.Itype, x.Note, x.Goal, x.Freq, x.Next, x.Day, x.Active, owner, x.ID)
	return affected(res, err)
}

func (r *Recurrings) Delete(ctx context.Context, owner, id string) (bool, error) {
	res, err := r.q(ctx).Exec(`DELETE FROM recurring WHERE user_id=? AND id=?`, owner, id)
	return affected(res, err)
}

func (r *Recurrings) ClearGoal(ctx context.Context, owner, goal string) error {
	_, err := r.q(ctx).Exec(`UPDATE recurring SET goal='' WHERE user_id=? AND goal=?`, owner, goal)
	return err
}

func (r *Recurrings) SaveNext(ctx context.Context, owner, id, next string) error {
	_, err := r.q(ctx).Exec(`UPDATE recurring SET next=? WHERE user_id=? AND id=?`, next, owner, id)
	return err
}

func (r *Recurrings) List(ctx context.Context, owner string) ([]domain.Recurring, error) {
	rows, err := r.q(ctx).Query(`SELECT id,type,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,goal,freq,next,day,active FROM recurring WHERE user_id=? ORDER BY rowid`, owner)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []domain.Recurring{}
	for rows.Next() {
		var x domain.Recurring
		if err := rows.Scan(&x.ID, &x.Type, &x.Amount, &x.Acc, &x.To, &x.Cat, &x.Itype, &x.Note, &x.Goal, &x.Freq, &x.Next, &x.Day, &x.Active); err != nil {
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
