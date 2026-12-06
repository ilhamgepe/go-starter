// Package errs defines application errors that carry a Kind (not-found, conflict, ...)
// so that business code stays transport-agnostic while the HTTP layer can map
// them to proper status codes.
//
// Rules of thumb:
//   - Return errs.NotFound/Conflict/... for errors the caller (client) should see.
//   - Wrap everything else with fmt.Errorf("op: %w", err); it becomes a 500 and
//     its details are logged, never exposed to the client.
//   - Use errs.ValidationError for per-field input problems.
package errs

import (
	"errors"
	"fmt"
)

// Kind classifies an error. The zero value is KindInternal.
type Kind uint8

const (
	KindInternal Kind = iota
	KindInvalid
	KindNotFound
	KindConflict
	KindUnauthorized
	KindForbidden
)

func (k Kind) String() string {
	switch k {
	case KindInvalid:
		return "invalid"
	case KindNotFound:
		return "not_found"
	case KindConflict:
		return "conflict"
	case KindUnauthorized:
		return "unauthorized"
	case KindForbidden:
		return "forbidden"
	default:
		return "internal"
	}
}

// Error is an application error with a client-safe Message.
type Error struct {
	Kind    Kind
	Message string // safe to show to clients
	Err     error  // optional underlying cause (logged, not shown)
}

func (e *Error) Error() string {
	if e.Err != nil {
		return fmt.Sprintf("%s: %v", e.Message, e.Err)
	}
	return e.Message
}

func (e *Error) Unwrap() error { return e.Err }

func New(kind Kind, msg string) error { return &Error{Kind: kind, Message: msg} }

// Wrap attaches a kind and client-safe message to an underlying error.
func Wrap(kind Kind, msg string, err error) error {
	return &Error{Kind: kind, Message: msg, Err: err}
}

func Invalid(msg string) error      { return New(KindInvalid, msg) }
func NotFound(msg string) error     { return New(KindNotFound, msg) }
func Conflict(msg string) error     { return New(KindConflict, msg) }
func Unauthorized(msg string) error { return New(KindUnauthorized, msg) }
func Forbidden(msg string) error    { return New(KindForbidden, msg) }

// KindOf returns the Kind of the first *Error in err's chain, or KindInternal.
func KindOf(err error) Kind {
	if e, ok := errors.AsType[*Error](err); ok {
		return e.Kind
	}
	return KindInternal
}

// IsKind reports whether err (or anything it wraps) is an *Error of kind k.
func IsKind(err error, k Kind) bool {
	e, ok := errors.AsType[*Error](err)
	return ok && e.Kind == k
}
