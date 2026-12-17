// Package sqlite is the persistence adapter of the Telegram context.
package sqlite

import (
	"context"
	"database/sql"
	"time"

	"kept/internal/platform/dbtx"
	"kept/internal/telegram/domain"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

func (r *Repository) SaveCode(ctx context.Context, owner, code string, expires time.Time) error {
	_, err := r.q(ctx).Exec(`INSERT INTO telegram_links(user_id,link_code,code_expires_at) VALUES(?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET link_code=excluded.link_code, code_expires_at=excluded.code_expires_at`,
		owner, code, expires.UTC().Format(time.RFC3339))
	return err
}

func (r *Repository) Linked(ctx context.Context, owner string) (bool, error) {
	var chat sql.NullString
	err := r.q(ctx).QueryRow(`SELECT chat_id FROM telegram_links WHERE user_id=?`, owner).Scan(&chat)
	if err != nil && err != sql.ErrNoRows {
		return false, err
	}
	return chat.Valid, nil
}

func (r *Repository) Unlink(ctx context.Context, owner string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM telegram_links WHERE user_id=?`, owner)
	return err
}

func (r *Repository) OwnerOfChat(ctx context.Context, chat string) (string, bool, error) {
	var owner string
	err := r.q(ctx).QueryRow(`SELECT user_id FROM telegram_links WHERE chat_id=?`, chat).Scan(&owner)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	return owner, err == nil, err
}

func (r *Repository) ClaimCode(ctx context.Context, code, chat string, now time.Time) (string, bool, error) {
	var owner, exp string
	err := r.q(ctx).QueryRow(`SELECT user_id,code_expires_at FROM telegram_links WHERE link_code=?`, code).Scan(&owner, &exp)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if t, err := time.Parse(time.RFC3339, exp); err != nil || now.After(t) {
		return "", false, nil
	}
	if _, err := r.q(ctx).Exec(`DELETE FROM telegram_links WHERE chat_id=? AND user_id<>?`, chat, owner); err != nil {
		return "", false, err
	}
	_, err = r.q(ctx).Exec(`UPDATE telegram_links SET chat_id=?, linked_at=?, link_code=NULL, code_expires_at=NULL WHERE user_id=?`,
		chat, now.UTC().Format(time.RFC3339), owner)
	return owner, err == nil, err
}

func (r *Repository) LogTx(ctx context.Context, owner, txID string) error {
	_, err := r.q(ctx).Exec(`INSERT INTO telegram_tx(user_id,tx_id) VALUES(?,?)`, owner, txID)
	return err
}

func (r *Repository) PopTx(ctx context.Context, owner string) (string, bool, error) {
	var seq int64
	var txID string
	err := r.q(ctx).QueryRow(`SELECT seq,tx_id FROM telegram_tx WHERE user_id=? ORDER BY seq DESC LIMIT 1`, owner).Scan(&seq, &txID)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	_, err = r.q(ctx).Exec(`DELETE FROM telegram_tx WHERE seq=?`, seq)
	return txID, err == nil, err
}

func (r *Repository) Targets(ctx context.Context) ([]domain.Target, error) {
	rows, err := r.q(ctx).Query(`SELECT user_id,chat_id FROM telegram_links WHERE chat_id IS NOT NULL AND chat_id<>''`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []domain.Target
	for rows.Next() {
		var t domain.Target
		if err := rows.Scan(&t.Owner, &t.Chat); err == nil {
			out = append(out, t)
		}
	}
	return out, rows.Err()
}

func (r *Repository) ReminderSent(ctx context.Context, owner, day string) bool {
	var n int
	r.q(ctx).QueryRow(`SELECT COUNT(*) FROM reminders_sent WHERE user_id=? AND day=?`, owner, day).Scan(&n)
	return n > 0
}

func (r *Repository) MarkReminderSent(ctx context.Context, owner, day string) error {
	_, err := r.q(ctx).Exec(`INSERT OR IGNORE INTO reminders_sent(user_id,day) VALUES(?,?)`, owner, day)
	return err
}
