package database

import "database/sql"

const extraSchema = `
CREATE TABLE IF NOT EXISTS password_resets (
  token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL, used_at INTEGER);
CREATE INDEX IF NOT EXISTS idx_pwreset_user ON password_resets(user_id);
CREATE TABLE IF NOT EXISTS email_verifications (
  token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  expires_at INTEGER NOT NULL, used_at INTEGER);
CREATE INDEX IF NOT EXISTS idx_emailver_user ON email_verifications(user_id);
CREATE TABLE IF NOT EXISTS telegram_links (
  user_id TEXT PRIMARY KEY REFERENCES users(id) ON DELETE CASCADE,
  chat_id TEXT UNIQUE, link_code TEXT UNIQUE, code_expires_at TEXT, linked_at TEXT);
CREATE TABLE IF NOT EXISTS telegram_tx (
  seq INTEGER PRIMARY KEY AUTOINCREMENT, user_id TEXT NOT NULL, tx_id TEXT NOT NULL,
  FOREIGN KEY (user_id, tx_id) REFERENCES transactions(user_id, id) ON DELETE CASCADE);
CREATE INDEX IF NOT EXISTS idx_tgtx_user ON telegram_tx(user_id, seq);
`

// migrateExtra: additional idempotent migrations (ALTER TABLE ... ADD COLUMN, CREATE TABLE IF NOT EXISTS).
// Called after the main schema. Covers users (verification, plan), password resets, and Telegram.
func migrateExtra(db *sql.DB) error {
	for _, c := range []struct{ name, ddl string }{
		{"verified_at", `ALTER TABLE users ADD COLUMN verified_at TEXT`},
		{"plan", `ALTER TABLE users ADD COLUMN plan TEXT NOT NULL DEFAULT 'free'`},
	} {
		var n int
		if err := db.QueryRow(`SELECT COUNT(*) FROM pragma_table_info('users') WHERE name=?`, c.name).Scan(&n); err != nil {
			return err
		}
		if n == 0 {
			if _, err := db.Exec(c.ddl); err != nil {
				return err
			}
		}
	}
	_, err := db.Exec(extraSchema)
	return err
}
