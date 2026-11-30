// Package apierr defines the failure kinds shared by the data layer, the auth
// adapter and the HTTP layer, so each can report what went wrong without
// importing the others.
//
// None of these carry text meant for clients unless it was set with Detail:
// the HTTP layer logs the underlying error and answers with a fixed sentence.
package apierr

import (
	"errors"
	"fmt"
)

// Sentinel kinds. Wrap them with Detail to attach a client-safe sentence.
var (
	ErrNotFound     = errors.New("not found")
	ErrForbidden    = errors.New("forbidden")
	ErrConflict     = errors.New("conflict")
	ErrUnauthorized = errors.New("unauthorized")
	// ErrInvalid is a value the backing service rejected as invalid input.
	ErrInvalid = errors.New("invalid input")
)

// UnavailableError means a backing service is temporarily unreachable or
// failing; clients should retry after RetryAfter seconds.
type UnavailableError struct {
	RetryAfter int
	Err        error
}

func (e *UnavailableError) Error() string { return fmt.Sprintf("unavailable: %v", e.Err) }
func (e *UnavailableError) Unwrap() error { return e.Err }

// RateLimitedError means a backing service is rate limiting this caller.
type RateLimitedError struct {
	RetryAfter int
	Err        error
}

func (e *RateLimitedError) Error() string { return fmt.Sprintf("rate limited: %v", e.Err) }
func (e *RateLimitedError) Unwrap() error { return e.Err }

// detailed attaches a client-safe sentence to a kind.
type detailed struct {
	kind   error
	detail string
	cause  error
}

func (d *detailed) Error() string {
	if d.cause != nil {
		return fmt.Sprintf("%v: %s (%v)", d.kind, d.detail, d.cause)
	}
	return fmt.Sprintf("%v: %s", d.kind, d.detail)
}

func (d *detailed) Unwrap() []error {
	if d.cause != nil {
		return []error{d.kind, d.cause}
	}
	return []error{d.kind}
}

// Detail returns kind carrying detail, a sentence that is safe to show to a
// client, and the underlying cause (which is only ever logged). errors.Is
// matches both kind and cause.
func Detail(kind error, detail string, cause error) error {
	return &detailed{kind: kind, detail: detail, cause: cause}
}

// DetailOf returns the client-safe sentence attached by Detail, or "".
func DetailOf(err error) string {
	var d *detailed
	if errors.As(err, &d) {
		return d.detail
	}
	return ""
}
