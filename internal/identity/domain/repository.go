package domain

import (
	"context"
	"time"
)

// Repository is the persistence port of the Identity context.
//
// Deleting a user removes all of their personal data. The tables owned by
// other contexts are listed in the sqlite adapter, because the single
// database enforces them with foreign keys.
type Repository interface {
	// CreateUser returns kernel.Conflict when the email is taken.
	CreateUser(ctx context.Context, u User, passwordHash string, at time.Time) error
	// UserByEmail returns the user and the stored password hash.
	UserByEmail(ctx context.Context, email string) (u User, passwordHash string, found bool, err error)
	PasswordHash(ctx context.Context, userID string) (string, error)
	SetName(ctx context.Context, userID, name string) error
	SetPassword(ctx context.Context, userID, hash string) error
	MarkVerified(ctx context.Context, userID string, at time.Time) error
	DeleteUser(ctx context.Context, userID string) error

	CreateSession(ctx context.Context, tokenHash, userID string, expires, created time.Time) error
	// SessionUser returns the session's user if the session exists and has not expired.
	SessionUser(ctx context.Context, tokenHash string, now time.Time) (User, bool, error)
	DeleteSession(ctx context.Context, tokenHash string) error
	// DeleteOtherSessions signs a user out everywhere except one session.
	DeleteOtherSessions(ctx context.Context, userID, keepTokenHash string) error
	DeleteSessions(ctx context.Context, userID string) error
	PurgeSessions(ctx context.Context, now time.Time) error

	// IssueToken stores a single-use token (and forgets the user's spent or
	// expired ones of the same purpose).
	IssueToken(ctx context.Context, p Purpose, tokenHash, userID string, expires, now time.Time) error
	// RedeemToken marks a valid token as used and returns its user. For a
	// password reset every outstanding reset token of that user is spent.
	RedeemToken(ctx context.Context, p Purpose, tokenHash string, now time.Time) (userID string, ok bool, err error)

	// Usage counts what the user has stored, for plan information.
	Usage(ctx context.Context, userID, monthStart, monthEnd string) (accounts, transactions int, err error)
}
