// Package kernel is the shared kernel: small concepts used by all bounded
// contexts. Its content is deliberately minimal so contexts stay decoupled.
package kernel

import "fmt"

// Kind classifies a failure semantically (not as HTTP). The transport layer
// decides which status code each kind becomes.
type Kind int

const (
	KindInvalid      Kind = iota + 1 // input violates a business rule
	KindNotFound                     // the object does not exist (or is not owned by the user)
	KindConflict                     // conflicts with existing data
	KindUnavailable                  // an external dependency failed
	KindUnauthorized                 // the caller is not authenticated
	KindForbidden                    // authenticated but not allowed (e.g. wrong password)
	KindRateLimited                  // too many attempts
)

// Error is a domain/application error. Msg is shown to the user as-is.
type Error struct {
	Kind       Kind
	Msg        string
	RetryAfter int // seconds; only for KindRateLimited
}

func (e *Error) Error() string { return e.Msg }

func Invalid(format string, a ...any) error {
	return &Error{Kind: KindInvalid, Msg: fmt.Sprintf(format, a...)}
}

func NotFound(format string, a ...any) error {
	return &Error{Kind: KindNotFound, Msg: fmt.Sprintf(format, a...)}
}

func Conflict(format string, a ...any) error {
	return &Error{Kind: KindConflict, Msg: fmt.Sprintf(format, a...)}
}

func Unavailable(format string, a ...any) error {
	return &Error{Kind: KindUnavailable, Msg: fmt.Sprintf(format, a...)}
}

func Unauthorized(format string, a ...any) error {
	return &Error{Kind: KindUnauthorized, Msg: fmt.Sprintf(format, a...)}
}

func Forbidden(format string, a ...any) error {
	return &Error{Kind: KindForbidden, Msg: fmt.Sprintf(format, a...)}
}

// RateLimited reports too many attempts; the caller may retry after
// retryAfter seconds.
func RateLimited(retryAfter int) error {
	return &Error{Kind: KindRateLimited, Msg: "too many attempts, try again later", RetryAfter: retryAfter}
}
