// Package sqlite is the persistence adapter of the Identity context.
package sqlite

import (
	"context"
	"database/sql"
	"strings"
	"time"

	"kept/internal/identity/domain"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

// ---- users ----

func (r *Repository) CreateUser(ctx context.Context, u domain.User, hash string, at time.Time) error {
	_, err := r.q(ctx).Exec(`INSERT INTO users(id,email,name,password_hash,created_at) VALUES(?,?,?,?,?)`,
		u.ID, u.Email, u.Name, hash, at.UTC().Format(time.RFC3339))
	if err != nil && strings.Contains(err.Error(), "UNIQUE") {
		return kernel.Conflict("email already registered")
	}
	return err
}

func (r *Repository) UserByEmail(ctx context.Context, email string) (domain.User, string, bool, error) {
	var u domain.User
	var hash string
	var ver sql.NullString
	err := r.q(ctx).QueryRow(`SELECT id,email,name,password_hash,verified_at,plan FROM users WHERE email=?`, email).
		Scan(&u.ID, &u.Email, &u.Name, &hash, &ver, &u.Plan)
	if err == sql.ErrNoRows {
		return domain.User{}, "", false, nil
	}
	u.Verified = ver.Valid
	return u, hash, err == nil, err
}

func (r *Repository) PasswordHash(ctx context.Context, userID string) (string, error) {
	var hash string
	err := r.q(ctx).QueryRow(`SELECT password_hash FROM users WHERE id=?`, userID).Scan(&hash)
	return hash, err
}

func (r *Repository) SetName(ctx context.Context, userID, name string) error {
	_, err := r.q(ctx).Exec(`UPDATE users SET name=? WHERE id=?`, name, userID)
	return err
}

func (r *Repository) SetPassword(ctx context.Context, userID, hash string) error {
	_, err := r.q(ctx).Exec(`UPDATE users SET password_hash=? WHERE id=?`, hash, userID)
	return err
}

func (r *Repository) MarkVerified(ctx context.Context, userID string, at time.Time) error {
	_, err := r.q(ctx).Exec(`UPDATE users SET verified_at=? WHERE id=? AND verified_at IS NULL`,
		at.UTC().Format(time.RFC3339), userID)
	return err
}

// userTables are the tables of other contexts that must be emptied before the
// user row can go (composite foreign keys without cascade). Everything else
// cascades from users.
var userTables = []string{"transactions", "recurring", "categories", "buckets", "accounts",
	"income_types", "budget_base", "user_prefs", "sessions"}

func (r *Repository) DeleteUser(ctx context.Context, userID string) error {
	for _, t := range userTables {
		if _, err := r.q(ctx).Exec(`DELETE FROM `+t+` WHERE user_id=?`, userID); err != nil {
			return err
		}
	}
	_, err := r.q(ctx).Exec(`DELETE FROM users WHERE id=?`, userID)
	return err
}

// ---- sessions ----

func (r *Repository) CreateSession(ctx context.Context, tokenHash, userID string, expires, created time.Time) error {
	_, err := r.q(ctx).Exec(`INSERT INTO sessions(token_hash,user_id,expires_at,created_at) VALUES(?,?,?,?)`,
		tokenHash, userID, expires.Unix(), created.Unix())
	return err
}

func (r *Repository) SessionUser(ctx context.Context, tokenHash string, now time.Time) (domain.User, bool, error) {
	var u domain.User
	var exp int64
	var ver sql.NullString
	err := r.q(ctx).QueryRow(`SELECT u.id,u.email,u.name,u.verified_at,u.plan,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, tokenHash).
		Scan(&u.ID, &u.Email, &u.Name, &ver, &u.Plan, &exp)
	if err == sql.ErrNoRows || (err == nil && exp <= now.Unix()) {
		return domain.User{}, false, nil
	}
	if err != nil {
		return domain.User{}, false, err
	}
	u.Verified = ver.Valid
	return u, true, nil
}

func (r *Repository) DeleteSession(ctx context.Context, tokenHash string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM sessions WHERE token_hash=?`, tokenHash)
	return err
}

func (r *Repository) DeleteOtherSessions(ctx context.Context, userID, keep string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, userID, keep)
	return err
}

func (r *Repository) DeleteSessions(ctx context.Context, userID string) error {
	_, err := r.q(ctx).Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
	return err
}

func (r *Repository) PurgeSessions(ctx context.Context, now time.Time) error {
	_, err := r.q(ctx).Exec(`DELETE FROM sessions WHERE expires_at<=?`, now.Unix())
	return err
}

// ---- single-use tokens ----

func table(p domain.Purpose) string {
	if p == domain.PasswordReset {
		return "password_resets"
	}
	return "email_verifications"
}

func (r *Repository) IssueToken(ctx context.Context, p domain.Purpose, tokenHash, userID string, expires, now time.Time) error {
	t := table(p)
	// Housekeeping only: a failure to forget old tokens must not block the new one.
	r.q(ctx).Exec(`DELETE FROM `+t+` WHERE user_id=? AND (expires_at<=? OR used_at IS NOT NULL)`, userID, now.Unix())
	_, err := r.q(ctx).Exec(`INSERT INTO `+t+`(token_hash,user_id,expires_at) VALUES(?,?,?)`, tokenHash, userID, expires.Unix())
	return err
}

func (r *Repository) RedeemToken(ctx context.Context, p domain.Purpose, tokenHash string, now time.Time) (string, bool, error) {
	t := table(p)
	var userID string
	err := r.q(ctx).QueryRow(`SELECT user_id FROM `+t+` WHERE token_hash=? AND used_at IS NULL AND expires_at>?`, tokenHash, now.Unix()).Scan(&userID)
	if err == sql.ErrNoRows {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	if p == domain.PasswordReset { // spend every outstanding link of this user
		_, err = r.q(ctx).Exec(`UPDATE `+t+` SET used_at=? WHERE user_id=? AND used_at IS NULL`, now.Unix(), userID)
	} else {
		_, err = r.q(ctx).Exec(`UPDATE `+t+` SET used_at=? WHERE token_hash=?`, now.Unix(), tokenHash)
	}
	return userID, err == nil, err
}

// ---- usage ----

func (r *Repository) Usage(ctx context.Context, userID, monthStart, monthEnd string) (int, int, error) {
	var accs, txs int
	if err := r.q(ctx).QueryRow(`SELECT COUNT(*) FROM accounts WHERE user_id=?`, userID).Scan(&accs); err != nil {
		return 0, 0, err
	}
	err := r.q(ctx).QueryRow(`SELECT COUNT(*) FROM transactions WHERE user_id=? AND date>=? AND date<?`, userID, monthStart, monthEnd).Scan(&txs)
	return accs, txs, err
}
