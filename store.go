package main

import (
	"database/sql"
	"regexp"
	"strings"
	"time"
)

type Account struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Opening    float64  `json:"opening"`
	Market     *float64 `json:"market"`
	MarketBase *float64 `json:"marketBase"`
	MarketDate *string  `json:"marketDate"`
	Due        string   `json:"due"`
	Note       string   `json:"note"`
	Currency   string   `json:"currency"`
}

type Tx struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	Acc    string  `json:"acc"`
	To     string  `json:"to"`
	Cat    string  `json:"cat"`
	Itype  string  `json:"itype"`
	Note   string  `json:"note"`
	Rid    string  `json:"rid"`
	// ToAmount: jumlah yang diterima akun tujuan (hanya transfer antar mata uang; 0 = sama dengan Amount).
	ToAmount float64 `json:"toAmount"`
	// OrigAmount/OrigCur: nominal asli bila dibayar dalam mata uang lain dari akunnya (Amount sudah dikonversi).
	OrigAmount float64 `json:"origAmount"`
	OrigCur    string  `json:"origCur"`
}

type Recurring struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Amount float64 `json:"amount"`
	Acc    string  `json:"acc"`
	To     string  `json:"to"`
	Cat    string  `json:"cat"`
	Itype  string  `json:"itype"`
	Note   string  `json:"note"`
	Freq   string  `json:"freq"`
	Next   string  `json:"next"`
	Day    int     `json:"day"`
	Active bool    `json:"active"`
}

type Bucket struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
}

type Category struct {
	ID     string `json:"id"`
	Name   string `json:"name"`
	Bucket string `json:"bucket"`
	// Limit = batas pengeluaran bulanan untuk kategori ini (0 = tanpa batas)
	Limit float64 `json:"limit"`
}

type State struct {
	Accounts    []Account          `json:"accounts"`
	Tx          []Tx               `json:"tx"`
	Recurring   []Recurring        `json:"recurring"`
	Buckets     []Bucket           `json:"buckets"`
	Categories  []Category         `json:"categories"`
	IncomeTypes []string           `json:"incomeTypes"`
	BudgetBase  map[string]float64 `json:"budgetBase"`
	Goals       []Goal             `json:"goals"`
	Snapshots   []Snapshot         `json:"snapshots"`
	Loans       []Loan             `json:"loans"`
	InvEvents   []InvEvent         `json:"invEvents"`
	InvPrices   []InvPrice         `json:"invPrices"`
	Currency    string             `json:"currency"`
	Fx          map[string]float64 `json:"fx"`
	FxManual    []string           `json:"fxManual"`
	FxUpdated   string             `json:"fxUpdated"`
}

var monthRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

func validDate(s string) bool {
	_, err := time.Parse(dateFmt, s)
	return err == nil
}

func exists(q execer, uid, table, id string) bool {
	var n int
	q.QueryRow(`SELECT COUNT(*) FROM `+table+` WHERE user_id=? AND id=?`, uid, id).Scan(&n)
	return n > 0
}

// ---- accounts ----

func validateAccount(a *Account) error {
	if a.Type == "receivable" {
		return bad("use the Loans menu")
	}
	return validateAccountAny(a)
}

// validateAccountAny juga menerima 'receivable' (hanya untuk impor state, yang
// dikonversi ke loans oleh migrateReceivablesUser).
func validateAccountAny(a *Account) error {
	switch a.Type {
	case "bank", "cash", "ewallet", "investment", "receivable":
	default:
		return bad("invalid account type")
	}
	if a.Name == "" {
		return bad("account name is required")
	}
	if a.Currency == "" {
		a.Currency = "IDR"
	}
	if !validCurrency(a.Currency) {
		return bad("unsupported currency")
	}
	if a.Due != "" && !validDate(a.Due) {
		return bad("due must be empty or in YYYY-MM-DD format")
	}
	return nil
}

func insertAccount(q execer, uid string, a Account) error {
	_, err := q.Exec(`INSERT INTO accounts(user_id,id,name,type,opening,market,market_base,market_date,due,note,currency) VALUES(?,?,?,?,?,?,?,?,?,?,?)`,
		uid, a.ID, a.Name, a.Type, a.Opening, a.Market, a.MarketBase, a.MarketDate, a.Due, a.Note, a.Currency)
	return err
}

func updateAccount(q execer, uid string, a Account) (bool, error) {
	// mata uang akun tidak bisa diganti bila sudah ada catatan (angkanya tidak ikut dikonversi)
	if old := accCurrency(q, uid, a.ID); old != a.Currency {
		var n int
		q.QueryRow(`SELECT (SELECT COUNT(*) FROM transactions WHERE user_id=?1 AND (acc=?2 OR to_acc=?2))
			+ (SELECT COUNT(*) FROM recurring WHERE user_id=?1 AND (acc=?2 OR to_acc=?2))
			+ (SELECT COUNT(*) FROM inv_events WHERE user_id=?1 AND acc=?2)`, uid, a.ID).Scan(&n)
		if n > 0 {
			return false, bad("account currency cannot be changed because it already has transactions")
		}
	}
	r, err := q.Exec(`UPDATE accounts SET name=?,type=?,opening=?,market=?,market_base=?,market_date=?,due=?,note=?,currency=? WHERE user_id=? AND id=?`,
		a.Name, a.Type, a.Opening, a.Market, a.MarketBase, a.MarketDate, a.Due, a.Note, a.Currency, uid, a.ID)
	return affected(r, err)
}

func listAccounts(q execer, uid string) ([]Account, error) {
	rows, err := q.Query(`SELECT id,name,type,opening,market,market_base,market_date,due,note,currency FROM accounts WHERE user_id=? ORDER BY rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Account{}
	for rows.Next() {
		var a Account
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

func deleteAccount(q execer, uid, id string) error {
	var n int
	q.QueryRow(`SELECT (SELECT COUNT(*) FROM transactions WHERE user_id=?2 AND (acc=?1 OR to_acc=?1))+(SELECT COUNT(*) FROM recurring WHERE user_id=?2 AND (acc=?1 OR to_acc=?1))`, id, uid).Scan(&n)
	if n > 0 {
		return &apiErr{409, "account is still used by transactions or recurring items"}
	}
	r, err := q.Exec(`DELETE FROM accounts WHERE user_id=? AND id=?`, uid, id)
	ok, err := affected(r, err)
	if err != nil {
		return err
	}
	if !ok {
		return &apiErr{404, "account not found"}
	}
	_, err = q.Exec(`UPDATE goals SET acc='' WHERE user_id=? AND acc=?`, uid, id)
	return err
}

// ---- transactions / recurring shared validation ----

func validateMovement(q execer, uid string, typ string, amount float64, acc, to, cat *string) error {
	switch typ {
	case "income", "expense", "transfer":
	default:
		return bad("type must be income, expense, or transfer")
	}
	if !(amount > 0) {
		return bad("amount must be > 0")
	}
	if !exists(q, uid, "accounts", *acc) {
		return bad("source account not found")
	}
	if typ == "transfer" {
		if *to == "" || *to == *acc {
			return bad("transfer needs a destination account different from the source")
		}
		if !exists(q, uid, "accounts", *to) {
			return bad("destination account not found")
		}
	} else {
		*to = ""
	}
	if *cat != "" && !exists(q, uid, "categories", *cat) {
		return bad("category not found")
	}
	return nil
}

// itypeLoan dipakai otomatis oleh modul Hutang & piutang. validateTx
// menerimanya (internal/impor); input manual lewat API ditolak oleh validateTxManual.
const itypeLoan = "Pinjaman"

func validateTx(q execer, uid string, t *Tx) error {
	if !validDate(t.Date) {
		return bad("date must be in YYYY-MM-DD format")
	}
	if err := validateMovement(q, uid, t.Type, t.Amount, &t.Acc, &t.To, &t.Cat); err != nil {
		return err
	}
	return normalizeFx(q, uid, t)
}

func validateTxManual(q execer, uid string, t *Tx) error {
	if t.Itype == itypeLoan {
		return bad("type 'Pinjaman' is reserved for the Loans feature")
	}
	if isTradeItype(t.Itype) || txLinked(q, uid, t.ID) {
		return bad("stock transactions are managed in the Investments feature")
	}
	return validateTx(q, uid, t)
}

func insertTx(q execer, uid string, t Tx) error {
	_, err := q.Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,to_acc,cat,itype,note,rid,to_amt,orig_amt,orig_cur) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		uid, t.ID, t.Type, t.Date, t.Amount, t.Acc, nullStr(t.To), nullStr(t.Cat), t.Itype, t.Note, t.Rid, t.ToAmount, t.OrigAmount, t.OrigCur)
	return err
}

func updateTx(q execer, uid string, t Tx) (bool, error) {
	r, err := q.Exec(`UPDATE transactions SET type=?,date=?,amount=?,acc=?,to_acc=?,cat=?,itype=?,note=?,rid=?,to_amt=?,orig_amt=?,orig_cur=? WHERE user_id=? AND id=?`,
		t.Type, t.Date, t.Amount, t.Acc, nullStr(t.To), nullStr(t.Cat), t.Itype, t.Note, t.Rid, t.ToAmount, t.OrigAmount, t.OrigCur, uid, t.ID)
	return affected(r, err)
}

func listTx(q execer, uid string) ([]Tx, error) {
	rows, err := q.Query(`SELECT id,type,date,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,rid,to_amt,orig_amt,orig_cur FROM transactions WHERE user_id=? ORDER BY date, rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Tx{}
	for rows.Next() {
		var t Tx
		if err := rows.Scan(&t.ID, &t.Type, &t.Date, &t.Amount, &t.Acc, &t.To, &t.Cat, &t.Itype, &t.Note, &t.Rid, &t.ToAmount, &t.OrigAmount, &t.OrigCur); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func validateRecurring(q execer, uid string, r *Recurring) error {
	if r.Itype == itypeLoan {
		return bad("type 'Pinjaman' is reserved for the Loans feature")
	}
	switch r.Freq {
	case "daily", "weekly", "monthly", "yearly":
	default:
		return bad("invalid freq")
	}
	if !validDate(r.Next) {
		return bad("next must be in YYYY-MM-DD format")
	}
	if r.Day < 0 || r.Day > 31 {
		return bad("day must be 0..31")
	}
	if err := validateMovement(q, uid, r.Type, r.Amount, &r.Acc, &r.To, &r.Cat); err != nil {
		return err
	}
	if r.Type == "transfer" && accCurrency(q, uid, r.Acc) != accCurrency(q, uid, r.To) {
		return bad("recurring transfers between different currencies are not supported yet")
	}
	return nil
}

func insertRecurring(q execer, uid string, r Recurring) error {
	_, err := q.Exec(`INSERT INTO recurring(user_id,id,type,amount,acc,to_acc,cat,itype,note,freq,next,day,active) VALUES(?,?,?,?,?,?,?,?,?,?,?,?,?)`,
		uid, r.ID, r.Type, r.Amount, r.Acc, nullStr(r.To), nullStr(r.Cat), r.Itype, r.Note, r.Freq, r.Next, r.Day, r.Active)
	return err
}

func updateRecurring(q execer, uid string, r Recurring) (bool, error) {
	res, err := q.Exec(`UPDATE recurring SET type=?,amount=?,acc=?,to_acc=?,cat=?,itype=?,note=?,freq=?,next=?,day=?,active=? WHERE user_id=? AND id=?`,
		r.Type, r.Amount, r.Acc, nullStr(r.To), nullStr(r.Cat), r.Itype, r.Note, r.Freq, r.Next, r.Day, r.Active, uid, r.ID)
	return affected(res, err)
}

func listRecurring(q execer, uid string) ([]Recurring, error) {
	rows, err := q.Query(`SELECT id,type,amount,acc,COALESCE(to_acc,''),COALESCE(cat,''),itype,note,freq,next,day,active FROM recurring WHERE user_id=? ORDER BY rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Recurring{}
	for rows.Next() {
		var r Recurring
		if err := rows.Scan(&r.ID, &r.Type, &r.Amount, &r.Acc, &r.To, &r.Cat, &r.Itype, &r.Note, &r.Freq, &r.Next, &r.Day, &r.Active); err != nil {
			return nil, err
		}
		out = append(out, r)
	}
	return out, rows.Err()
}

// ---- buckets / categories ----

func validateBucket(b *Bucket) error {
	if b.Name == "" {
		return bad("bucket name is required")
	}
	if b.Pct < 0 {
		return bad("pct cannot be negative")
	}
	return nil
}

func insertBucket(q execer, uid string, b Bucket) error {
	_, err := q.Exec(`INSERT INTO buckets(user_id,id,name,pct) VALUES(?,?,?,?)`, uid, b.ID, b.Name, b.Pct)
	return err
}

func updateBucket(q execer, uid string, b Bucket) (bool, error) {
	r, err := q.Exec(`UPDATE buckets SET name=?,pct=? WHERE user_id=? AND id=?`, b.Name, b.Pct, uid, b.ID)
	return affected(r, err)
}

func listBuckets(q execer, uid string) ([]Bucket, error) {
	rows, err := q.Query(`SELECT id,name,pct FROM buckets WHERE user_id=? ORDER BY rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Bucket{}
	for rows.Next() {
		var b Bucket
		if err := rows.Scan(&b.ID, &b.Name, &b.Pct); err != nil {
			return nil, err
		}
		out = append(out, b)
	}
	return out, rows.Err()
}

func deleteBucket(q execer, uid, id string) error {
	var n int
	q.QueryRow(`SELECT COUNT(*) FROM categories WHERE user_id=? AND bucket_id=?`, uid, id).Scan(&n)
	if n > 0 {
		return &apiErr{409, "bucket still has categories"}
	}
	r, err := q.Exec(`DELETE FROM buckets WHERE user_id=? AND id=?`, uid, id)
	ok, err := affected(r, err)
	if err != nil {
		return err
	}
	if !ok {
		return &apiErr{404, "bucket not found"}
	}
	return nil
}

func validateCategory(q execer, uid string, c *Category) error {
	if c.Name == "" {
		return bad("category name is required")
	}
	if !exists(q, uid, "buckets", c.Bucket) {
		return bad("bucket not found")
	}
	if c.Limit < 0 || c.Limit > 1e13 {
		return bad("invalid category limit")
	}
	return nil
}

func insertCategory(q execer, uid string, c Category) error {
	_, err := q.Exec(`INSERT INTO categories(user_id,id,name,bucket_id,limit_amt) VALUES(?,?,?,?,?)`, uid, c.ID, c.Name, c.Bucket, c.Limit)
	return err
}

func updateCategory(q execer, uid string, c Category) (bool, error) {
	r, err := q.Exec(`UPDATE categories SET name=?,bucket_id=?,limit_amt=? WHERE user_id=? AND id=?`, c.Name, c.Bucket, c.Limit, uid, c.ID)
	return affected(r, err)
}

func listCategories(q execer, uid string) ([]Category, error) {
	rows, err := q.Query(`SELECT id,name,bucket_id,limit_amt FROM categories WHERE user_id=? ORDER BY rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Category{}
	for rows.Next() {
		var c Category
		if err := rows.Scan(&c.ID, &c.Name, &c.Bucket, &c.Limit); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// ---- income types / budget base ----

func setIncomeTypes(q execer, uid string, names []string) error {
	if _, err := q.Exec(`DELETE FROM income_types WHERE user_id=?`, uid); err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, n := range names {
		if n == "" {
			return bad("income type name cannot be empty")
		}
		if reservedIncomeType(n) {
			return bad("income type '%s' is reserved by the system", n)
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		if _, err := q.Exec(`INSERT INTO income_types(user_id,name) VALUES(?,?)`, uid, n); err != nil {
			return err
		}
	}
	return nil
}

func reservedIncomeType(n string) bool {
	n = strings.TrimSpace(n)
	return strings.EqualFold(n, itypeLoan) || strings.EqualFold(n, "Penyesuaian") || strings.EqualFold(n, itypeBuy) || strings.EqualFold(n, itypeSell)
}

func listIncomeTypes(q execer, uid string) ([]string, error) {
	rows, err := q.Query(`SELECT name FROM income_types WHERE user_id=? ORDER BY rowid`, uid)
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

func listBudgetBase(q execer, uid string) (map[string]float64, error) {
	rows, err := q.Query(`SELECT month,amount FROM budget_base WHERE user_id=?`, uid)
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

// ---- full state ----

func loadState(q execer, uid string) (*State, error) {
	s := &State{}
	var err error
	if s.Accounts, err = listAccounts(q, uid); err != nil {
		return nil, err
	}
	if s.Tx, err = listTx(q, uid); err != nil {
		return nil, err
	}
	if s.Recurring, err = listRecurring(q, uid); err != nil {
		return nil, err
	}
	if s.Buckets, err = listBuckets(q, uid); err != nil {
		return nil, err
	}
	if s.Categories, err = listCategories(q, uid); err != nil {
		return nil, err
	}
	if s.IncomeTypes, err = listIncomeTypes(q, uid); err != nil {
		return nil, err
	}
	if s.BudgetBase, err = listBudgetBase(q, uid); err != nil {
		return nil, err
	}
	if s.Goals, err = listGoals(q, uid); err != nil {
		return nil, err
	}
	if s.Snapshots, err = listSnapshots(q, uid); err != nil {
		return nil, err
	}
	if s.Loans, err = listLoans(q, uid); err != nil {
		return nil, err
	}
	if s.InvEvents, err = listInvEvents(q, uid); err != nil {
		return nil, err
	}
	if s.InvPrices, err = listInvPrices(q, uid); err != nil {
		return nil, err
	}
	s.Currency = userCurrency(q, uid)
	fx, err := loadFx(q, uid)
	if err != nil {
		return nil, err
	}
	s.Fx, s.FxManual, s.FxUpdated = fx.Rates, fx.Manual, fx.Updated
	return s, nil
}

// replaceState wipes everything and imports s. Must run inside a transaction.
func replaceState(q execer, uid string, s *State) error {
	for _, t := range []string{"inv_events", "inv_prices", "transactions", "recurring", "categories", "buckets", "accounts", "income_types", "budget_base", "goals", "snapshots", "loan_payments", "loans"} {
		if _, err := q.Exec(`DELETE FROM `+t+` WHERE user_id=?`, uid); err != nil {
			return err
		}
	}
	if validCurrency(s.Currency) {
		if _, err := q.Exec(`UPDATE users SET currency=? WHERE id=?`, s.Currency, uid); err != nil {
			return err
		}
	}
	hasRecv := false
	ids := map[string]map[string]bool{"a": {}, "b": {}, "c": {}, "t": {}, "r": {}, "g": {}, "l": {}}
	chk := func(kind, id string) error {
		if ids[kind][id] {
			return bad("duplicate id: %s", id)
		}
		ids[kind][id] = true
		return nil
	}
	for _, b := range s.Buckets {
		if b.ID == "" {
			b.ID = newID()
		}
		if err := chk("b", b.ID); err != nil {
			return err
		}
		if err := validateBucket(&b); err != nil {
			return err
		}
		if err := insertBucket(q, uid, b); err != nil {
			return err
		}
	}
	for _, c := range s.Categories {
		if c.ID == "" {
			c.ID = newID()
		}
		if err := chk("c", c.ID); err != nil {
			return err
		}
		if err := validateCategory(q, uid, &c); err != nil {
			return err
		}
		if err := insertCategory(q, uid, c); err != nil {
			return err
		}
	}
	for _, a := range s.Accounts {
		if a.ID == "" {
			a.ID = newID()
		}
		if err := chk("a", a.ID); err != nil {
			return err
		}
		if err := validateAccountAny(&a); err != nil {
			return err
		}
		if err := insertAccount(q, uid, a); err != nil {
			return err
		}
		hasRecv = hasRecv || a.Type == "receivable"
	}
	for _, g := range s.Goals {
		if g.ID == "" {
			g.ID = newID()
		}
		if err := chk("g", g.ID); err != nil {
			return err
		}
		if err := validateGoal(q, uid, &g); err != nil {
			return err
		}
		if err := insertGoal(q, uid, g); err != nil {
			return err
		}
	}
	for _, t := range s.Tx {
		if t.ID == "" {
			t.ID = newID()
		}
		if err := chk("t", t.ID); err != nil {
			return err
		}
		if err := validateTx(q, uid, &t); err != nil {
			return err
		}
		if err := insertTx(q, uid, t); err != nil {
			return err
		}
	}
	for _, e := range s.InvEvents {
		if e.ID == "" {
			e.ID = newID()
		}
		if !exists(q, uid, "accounts", e.Acc) || (e.Kind != "buy" && e.Kind != "sell" && e.Kind != "dividend") {
			return bad("invalid investment event")
		}
		if err := insertInvEvent(q, uid, e); err != nil {
			return err
		}
	}
	for _, p := range s.InvPrices {
		if err := upsertInvPrice(q, uid, p); err != nil {
			return err
		}
	}
	for _, r := range s.Recurring {
		if r.ID == "" {
			r.ID = newID()
		}
		if err := chk("r", r.ID); err != nil {
			return err
		}
		if err := validateRecurring(q, uid, &r); err != nil {
			return err
		}
		if err := insertRecurring(q, uid, r); err != nil {
			return err
		}
	}
	for _, l := range s.Loans {
		if err := importLoan(q, uid, l, ids["l"]); err != nil {
			return err
		}
	}
	var its []string
	for _, n := range s.IncomeTypes {
		if !reservedIncomeType(n) { // ekspor lama boleh memuat jenis yang kini dicadangkan
			its = append(its, n)
		}
	}
	if err := setIncomeTypes(q, uid, its); err != nil {
		return err
	}
	if hasRecv {
		// akun piutang lama dikonversi ke loans (saldo akun lain tidak berubah)
		if err := migrateReceivablesUser(q, uid); err != nil {
			return err
		}
	}
	for m, a := range s.BudgetBase {
		if !monthRe.MatchString(m) {
			return bad("invalid budgetBase month: %s", m)
		}
		if a <= 0 {
			continue
		}
		if _, err := q.Exec(`INSERT INTO budget_base(user_id,month,amount) VALUES(?,?,?)`, uid, m, a); err != nil {
			return err
		}
	}
	return nil
}

func affected(r sql.Result, err error) (bool, error) {
	if err != nil {
		return false, err
	}
	n, err := r.RowsAffected()
	return n > 0, err
}

func deleteCategory(q execer, uid, id string) error {
	if !exists(q, uid, "categories", id) {
		return &apiErr{404, "not found"}
	}
	for _, tb := range []string{"transactions", "recurring"} {
		if _, err := q.Exec(`UPDATE `+tb+` SET cat=NULL WHERE user_id=? AND cat=?`, uid, id); err != nil {
			return err
		}
	}
	_, err := q.Exec(`DELETE FROM categories WHERE user_id=? AND id=?`, uid, id)
	return err
}

func simpleDelete(table string) func(q execer, uid, id string) error {
	return func(q execer, uid, id string) error {
		r, err := q.Exec(`DELETE FROM `+table+` WHERE user_id=? AND id=?`, uid, id)
		ok, err := affected(r, err)
		if err != nil {
			return err
		}
		if !ok {
			return &apiErr{404, "not found"}
		}
		return nil
	}
}

// deleteManualTx menolak menghapus transaksi yang dikelola modul investasi.
func deleteManualTx(q execer, uid, id string) error {
	if txLinked(q, uid, id) {
		return &apiErr{409, "stock transactions are managed in the Investments feature"}
	}
	return simpleDelete("transactions")(q, uid, id)
}
