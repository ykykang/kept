// Package database owns the SQLite database: connection settings, the schema,
// and idempotent migrations. Every data table has a composite primary key
// (user_id, id) and composite foreign keys, so the database itself rejects
// cross-user references.
package database

import (
	"database/sql"
	"log"
	"os"
	"path/filepath"
	"runtime"

	_ "modernc.org/sqlite"
)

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
-- the composite foreign keys (user_id, to_acc / cat) are checked on every parent delete;
-- without these indexes each account/category delete scans all of the user's transactions
CREATE INDEX IF NOT EXISTS idx_tx_to ON transactions(user_id, to_acc);
CREATE INDEX IF NOT EXISTS idx_tx_cat ON transactions(user_id, cat);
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

// Every data table has a composite PK (user_id, id) and composite FKs, so
// the database itself rejects cross-user references. The default seed uses fixed ids
// per user (safe because ids are only unique per user).

// DSN is the connection string for a database file. In WAL mode synchronous=NORMAL
// is safe against corruption (a power cut can lose the last commits, never the file)
// and avoids an fsync on every commit.
func DSN(path string) string {
	return "file:" + path + "?_pragma=foreign_keys(1)&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)" +
		"&_pragma=synchronous(NORMAL)&_pragma=temp_store(MEMORY)&_pragma=cache_size(-16000)"
}

// readerConns is the size of the read-only pool.
func readerConns() int { return min(max(runtime.NumCPU(), 2), 8) }

// OpenReader opens a pool of read-only connections to a database that Open already
// created. WAL lets these readers run in parallel with the single writer, so a heavy
// read never queues behind a write or behind other readers. In-memory databases are
// private to one connection and cannot be shared, so there it returns (nil, nil) and
// callers fall back to the writer pool.
func OpenReader(path string) (*sql.DB, error) {
	if path == ":memory:" {
		return nil, nil
	}
	db, err := sql.Open("sqlite", DSN(path)+"&_pragma=query_only(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(readerConns())
	return db, nil
}

// LegacyDB: true if the DB file holds the old single-user schema (no user_id).
func LegacyDB(path string) bool {
	if _, err := os.Stat(path); err != nil {
		return false
	}
	db, err := sql.Open("sqlite", DSN(path))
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

// Open opens (and migrates) the database. An old single-user database is moved
// aside and replaced by a fresh one.
func Open(path string) (*sql.DB, error) {
	if path != ":memory:" {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			return nil, err
		}
	}
	if path != ":memory:" && LegacyDB(path) {
		bak := path + ".bak"
		log.Printf("WARNING: old single-user DB found, moved to %s and a new DB was created (old data was not migrated)", bak)
		if err := os.Rename(path, bak); err != nil {
			return nil, err
		}
		os.Remove(path + "-wal")
		os.Remove(path + "-shm")
	}
	db, err := sql.Open("sqlite", DSN(path))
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
	if err := MigrateReceivables(db); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

// migrateColumns adds new columns to an existing DB (idempotent).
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
		// the savings goal a transaction counts toward ('' = none)
		{"transactions", "goal", "TEXT NOT NULL DEFAULT ''"},
		// 1 once the goal's starting amount has been captured (see goals.Service.AdoptBalances)
		{"goals", "migrated", "INTEGER NOT NULL DEFAULT 0"},
		{"recurring", "goal", "TEXT NOT NULL DEFAULT ''"},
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
	// deleting a goal clears the tag on its transactions; the partial index keeps that cheap
	_, err := db.Exec(`CREATE INDEX IF NOT EXISTS idx_tx_goal ON transactions(user_id, goal) WHERE goal <> ''`)
	return err
}
