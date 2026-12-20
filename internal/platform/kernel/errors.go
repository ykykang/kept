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
//
// Code is the machine-readable identity of the failure (snake_case, stable: clients
// switch on it, never on Msg). It defaults to the Kind's name; WithCode gives a
// specific one. Params carries the dynamic parts a client needs to render its own
// message (names, amounts, limits).
type Error struct {
	Kind       Kind
	Msg        string
	Code       string
	Params     map[string]any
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

// WithCode attaches a specific machine-readable code (and optional key/value params)
// to a kernel error; any other error is returned unchanged.
//
//	return kernel.WithCode(kernel.Conflict("account is in use"), "account_in_use")
func WithCode(err error, code string, kv ...any) error {
	e, ok := err.(*Error)
	if !ok {
		return err
	}
	e.Code = code
	for i := 0; i+1 < len(kv); i += 2 {
		if k, ok := kv[i].(string); ok {
			if e.Params == nil {
				e.Params = map[string]any{}
			}
			e.Params[k] = kv[i+1]
		}
	}
	return e
}

// DefaultCode is the code of an error that has no specific one.
func (k Kind) DefaultCode() string {
	switch k {
	case KindNotFound:
		return "not_found"
	case KindConflict:
		return "conflict"
	case KindUnavailable:
		return "unavailable"
	case KindUnauthorized:
		return "unauthorized"
	case KindForbidden:
		return "forbidden"
	case KindRateLimited:
		return "rate_limited"
	}
	return "invalid"
}
