// Package domain is the core of the Identity context: who a user is, how they
// prove it (password, session, single-use tokens) and which plan they are on.
//
// It does not import database/sql, net/http, or other contexts.
package domain

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"regexp"
	"time"

	"kept/internal/platform/kernel"
)

const (
	MinPassword = 8
	MaxPassword = 128
	MaxName     = 100
	MaxEmail    = 254

	// MaxTokenLen bounds raw tokens read from cookies and request bodies.
	MaxTokenLen = 128

	SessionTTL = 30 * 24 * time.Hour
	ResetTTL   = time.Hour
	VerifyTTL  = 24 * time.Hour

	PlanFree = "free"
	PlanPro  = "pro"
)

// User is the account holder. The ID doubles as the owner (tenant) id used by
// every other context.
type User struct {
	ID       string
	Email    string
	Name     string
	Verified bool
	Plan     string
}

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

// ValidateEmail checks the shape of an already trimmed email address.
func ValidateEmail(email string) error {
	if len(email) > MaxEmail || !emailRe.MatchString(email) {
		return kernel.Invalid("invalid email format")
	}
	return nil
}

// ValidateName checks an already trimmed display name.
func ValidateName(name string) error {
	if name == "" || len(name) > MaxName {
		return kernel.Invalid("name is required (max 100 characters)")
	}
	return nil
}

func ValidatePassword(pw string) error {
	if len(pw) < MinPassword {
		return kernel.Invalid("password must be at least 8 characters")
	}
	if len(pw) > MaxPassword {
		return kernel.Invalid("password must be at most 128 characters")
	}
	return nil
}

// NewUserID returns a random 128-bit id.
func NewUserID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// NewToken returns a random secret to hand to the user (session cookie, email link).
func NewToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

// HashToken is what gets stored: the raw token never touches the database.
func HashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

// ValidTokenShape rejects empty or absurdly long tokens before hitting the store.
func ValidTokenShape(tok string) bool { return tok != "" && len(tok) <= MaxTokenLen }

// Limits is the plan's usage ceiling; 0 means unlimited.
type Limits struct {
	Accounts             int
	TransactionsPerMonth int
}

// PlanLimits returns the limits of a plan. Only the free plan is limited;
// freeLimits come from configuration. Informational only, not enforced yet.
func PlanLimits(plan string, freeLimits Limits) Limits {
	if plan == PlanPro {
		return Limits{}
	}
	return freeLimits
}

// Hasher hashes and verifies passwords.
type Hasher interface {
	Hash(password string) (string, error)
	Verify(password, encoded string) bool
}

// Purpose tells apart the single-use tokens sent by email.
type Purpose int

const (
	PasswordReset Purpose = iota + 1
	EmailVerification
)

// TTL is how long a token of this purpose stays valid.
func (p Purpose) TTL() time.Duration {
	if p == PasswordReset {
		return ResetTTL
	}
	return VerifyTTL
}
