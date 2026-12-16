package main

import (
	"crypto/rand"
	"database/sql"
	"encoding/hex"
	"fmt"
	"log"
	"os"
	"time"

	_ "modernc.org/sqlite"
)

type execer interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

const schema = `
CREATE TABLE IF NOT EXISTS users (
  id TEXT PRIMARY KEY, email TEXT NOT NULL UNIQUE COLLATE NOCASE, name TEXT NOT NULL,
  password_hash TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sessions (
  token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL, created_at INTEGER NOT NULL);
CREATE INDEX IF NOT EXISTS idx_sessions_user ON sessions(user_id);
CREATE INDEX IF NOT EXISTS idx_sessions_exp ON sessions(expires_at);
CREATE TABLE IF NOT EXISTS accounts (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, name TEXT NOT NULL, type TEXT NOT NULL,
  opening REAL NOT NULL DEFAULT 0, market REAL, market_base REAL, market_date TEXT,
  due TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, id));
CREATE TABLE IF NOT EXISTS goals (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, name TEXT NOT NULL, target REAL NOT NULL,
  deadline TEXT NOT NULL DEFAULT '', acc TEXT NOT NULL DEFAULT '',
  saved REAL NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, id));
CREATE TABLE IF NOT EXISTS snapshots (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  month TEXT NOT NULL, book REAL NOT NULL, actual REAL NOT NULL,
  cash REAL NOT NULL, invest REAL NOT NULL, recv REAL NOT NULL,
  PRIMARY KEY (user_id, month));
CREATE TABLE IF NOT EXISTS buckets (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, name TEXT NOT NULL, pct REAL NOT NULL DEFAULT 0,
  PRIMARY KEY (user_id, id));
CREATE TABLE IF NOT EXISTS categories (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, name TEXT NOT NULL, bucket_id TEXT NOT NULL,
  PRIMARY KEY (user_id, id),
  FOREIGN KEY (user_id, bucket_id) REFERENCES buckets(user_id, id));
CREATE TABLE IF NOT EXISTS income_types (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  name TEXT NOT NULL, PRIMARY KEY (user_id, name));
CREATE TABLE IF NOT EXISTS budget_base (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  month TEXT NOT NULL, amount REAL NOT NULL, PRIMARY KEY (user_id, month));
CREATE TABLE IF NOT EXISTS transactions (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, type TEXT NOT NULL, date TEXT NOT NULL, amount REAL NOT NULL,
  acc TEXT NOT NULL, to_acc TEXT, cat TEXT,
  itype TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '', rid TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, id),
  FOREIGN KEY (user_id, acc) REFERENCES accounts(user_id, id),
  FOREIGN KEY (user_id, to_acc) REFERENCES accounts(user_id, id),
  FOREIGN KEY (user_id, cat) REFERENCES categories(user_id, id));
CREATE TABLE IF NOT EXISTS loans (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, person TEXT NOT NULL,
  dir TEXT NOT NULL CHECK (dir IN ('lent','borrowed')),
  amount REAL NOT NULL CHECK (amount > 0), date TEXT NOT NULL,
  due TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '',
  acc TEXT NOT NULL DEFAULT '', tx_id TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, id));
CREATE TABLE IF NOT EXISTS loan_payments (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, loan_id TEXT NOT NULL, date TEXT NOT NULL,
  amount REAL NOT NULL CHECK (amount > 0), acc TEXT NOT NULL DEFAULT '',
  note TEXT NOT NULL DEFAULT '', tx_id TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, id),
  FOREIGN KEY (user_id, loan_id) REFERENCES loans(user_id, id) ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS idx_loanpay_loan ON loan_payments(user_id, loan_id);
CREATE TABLE IF NOT EXISTS inv_events (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, kind TEXT NOT NULL CHECK (kind IN ('buy','sell','dividend')),
  acc TEXT NOT NULL, ticker TEXT NOT NULL, date TEXT NOT NULL,
  qty REAL NOT NULL DEFAULT 0, price REAL NOT NULL DEFAULT 0, fee REAL NOT NULL DEFAULT 0,
  amount REAL NOT NULL DEFAULT 0, note TEXT NOT NULL DEFAULT '', tx_id TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, id),
  FOREIGN KEY (user_id, acc) REFERENCES accounts(user_id, id));
CREATE INDEX IF NOT EXISTS idx_inv_acc ON inv_events(user_id, acc, ticker);
CREATE TABLE IF NOT EXISTS inv_prices (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  ticker TEXT NOT NULL, price REAL NOT NULL, date TEXT NOT NULL,
  PRIMARY KEY (user_id, ticker));
CREATE TABLE IF NOT EXISTS fx_rates (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  cur TEXT NOT NULL, per_usd REAL NOT NULL, manual INTEGER NOT NULL DEFAULT 0,
  updated TEXT NOT NULL DEFAULT '', PRIMARY KEY (user_id, cur));
CREATE TABLE IF NOT EXISTS user_prefs (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  scope TEXT NOT NULL, data TEXT NOT NULL DEFAULT '{}', updated TEXT NOT NULL DEFAULT '',
  PRIMARY KEY (user_id, scope));
CREATE TABLE IF NOT EXISTS reminders_sent (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  day TEXT NOT NULL, PRIMARY KEY (user_id, day));
CREATE INDEX IF NOT EXISTS idx_tx_date ON transactions(user_id, date);
CREATE INDEX IF NOT EXISTS idx_tx_acc ON transactions(user_id, acc);
CREATE TABLE IF NOT EXISTS recurring (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL, type TEXT NOT NULL, amount REAL NOT NULL,
  acc TEXT NOT NULL, to_acc TEXT, cat TEXT,
  itype TEXT NOT NULL DEFAULT '', note TEXT NOT NULL DEFAULT '',
  freq TEXT NOT NULL, next TEXT NOT NULL, day INTEGER NOT NULL DEFAULT 0,
  active INTEGER NOT NULL DEFAULT 1,
  PRIMARY KEY (user_id, id),
  FOREIGN KEY (user_id, acc) REFERENCES accounts(user_id, id),
  FOREIGN KEY (user_id, to_acc) REFERENCES accounts(user_id, id),
  FOREIGN KEY (user_id, cat) REFERENCES categories(user_id, id));
`

// Semua tabel data punya PK komposit (user_id, id) dan FK komposit, sehingga
// database sendiri menolak referensi lintas-user. Seed default memakai id tetap
// per user (aman karena id hanya unik per user).

func dsn(path string) string {
	return "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)"
}

// legacyDB: true jika file DB berisi schema lama single-user (tanpa user_id).
func legacyDB(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return false
	}
	defer db.Close()
	var has, hasUID int
	db.QueryRow(`SELECT COUNT(*) FROM sqlite_master WHERE type='table' AND name='accounts'`).Scan(&has)
	if has == 0 {
		return false
	}
	db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('accounts') WHERE name='user_id'`).Scan(&hasUID)
	return hasUID == 0
}

func openDB(path string) (*sql.DB, error) {
	if path != ":memory:" && legacyDB(path) {
		bak := path + ".bak"
		log.Printf("PERINGATAN: DB lama single-user ditemukan, dipindahkan ke %s dan dibuat DB baru (data lama tidak dimigrasi)", bak)
		if err := os.Rename(path, bak); err != nil {
			return nil, err
		}
		os.Remove(path + "-wal")
		os.Remove(path + "-shm")
	}
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateColumns(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateExtra(db); err != nil {
		db.Close()
		return nil, err
	}
	if err := migrateReceivables(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func seedUser(q execer, uid string) error {
	for _, b := range []Bucket{{"need", "Need", 50}, {"want", "Want", 20}, {"sosial", "Sosial", 10}, {"goal", "Goal", 20}} {
		if err := insertBucket(q, uid, b); err != nil {
			return err
		}
	}
	cats := []Category{
		{"cat_makan", "Makan", "need", 0}, {"cat_transport", "Transport", "need", 0},
		{"cat_tagihan", "Tagihan", "need", 0}, {"cat_tempat", "Tempat tinggal", "need", 0},
		{"cat_hiburan", "Hiburan", "want", 0}, {"cat_belanja", "Belanja", "want", 0},
		{"cat_donasi", "Donasi", "sosial", 0}, {"cat_hadiah", "Hadiah", "sosial", 0},
		{"cat_investasi", "Investasi / Tabungan", "goal", 0}, {"cat_darurat", "Dana darurat", "goal", 0},
	}
	for _, c := range cats {
		if err := insertCategory(q, uid, c); err != nil {
			return err
		}
	}
	for _, n := range []string{"Gaji", "Dividen", "Capital Gain", "Trading", "Lainnya"} {
		if _, err := q.Exec(`INSERT INTO income_types(user_id,name) VALUES(?,?)`, uid, n); err != nil {
			return err
		}
	}
	return nil
}

func newID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func nullStr(s string) any {
	if s == "" {
		return nil
	}
	return s
}

const dateFmt = "2006-01-02"

func today() string { return time.Now().Format(dateFmt) }

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// addMonths adds n months to d, anchoring the day to anchor (clamped to month end).
func addMonths(d time.Time, n, anchor int) time.Time {
	if anchor < 1 || anchor > 31 {
		anchor = d.Day()
	}
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	day := anchor
	if dm := daysIn(first.Year(), first.Month()); day > dm {
		day = dm
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}

func advance(freq, next string, day int) (string, error) {
	d, err := time.Parse(dateFmt, next)
	if err != nil {
		return "", err
	}
	switch freq {
	case "daily":
		d = d.AddDate(0, 0, 1)
	case "weekly":
		d = d.AddDate(0, 0, 7)
	case "monthly":
		d = addMonths(d, 1, day)
	case "yearly":
		d = addMonths(d, 12, day)
	default:
		return "", fmt.Errorf("invalid freq")
	}
	return d.Format(dateFmt), nil
}

func processRecurring(q execer, uid string) error {
	t := today()
	rs, err := listRecurring(q, uid)
	if err != nil {
		return err
	}
	for _, r := range rs {
		if !r.Active {
			continue
		}
		changed := false
		for i := 0; i < 1000 && r.Next <= t; i++ {
			tx := Tx{ID: newID(), Type: r.Type, Date: r.Next, Amount: r.Amount, Acc: r.Acc, To: r.To,
				Cat: r.Cat, Itype: r.Itype, Note: r.Note, Rid: r.ID}
			if err := insertTx(q, uid, tx); err != nil {
				return err
			}
			n, err := advance(r.Freq, r.Next, r.Day)
			if err != nil {
				return err
			}
			r.Next = n
			changed = true
		}
		if changed {
			if _, err := q.Exec(`UPDATE recurring SET next=? WHERE user_id=? AND id=?`, r.Next, uid, r.ID); err != nil {
				return err
			}
		}
	}
	return nil
}

// migrateColumns menambah kolom baru pada DB yang sudah ada (idempotent).
func migrateColumns(db *sql.DB) error {
	for _, c := range []struct{ table, col, ddl string }{
		{"accounts", "due", "TEXT NOT NULL DEFAULT ''"},
		{"accounts", "note", "TEXT NOT NULL DEFAULT ''"},
		{"categories", "limit_amt", "REAL NOT NULL DEFAULT 0"},
		{"accounts", "currency", "TEXT NOT NULL DEFAULT 'IDR'"},
		{"transactions", "to_amt", "REAL NOT NULL DEFAULT 0"},
		{"transactions", "orig_amt", "REAL NOT NULL DEFAULT 0"},
		{"transactions", "orig_cur", "TEXT NOT NULL DEFAULT ''"},
		{"users", "currency", "TEXT NOT NULL DEFAULT 'IDR'"},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info(?) WHERE name=?`, c.table, c.col).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(`ALTER TABLE ` + c.table + ` ADD COLUMN ` + c.col + ` ` + c.ddl); err != nil {
				return err
			}
		}
	}
	return nil
}
