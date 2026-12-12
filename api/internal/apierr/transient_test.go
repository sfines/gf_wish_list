package apierr

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"testing"
)

func TestTransient(t *testing.T) {
	cause := errors.New("boom")
	for _, status := range []int{502, 503, 504, 520, 522, 524} {
		var u *UnavailableError
		if err := Transient(status, cause); !errors.As(err, &u) || u.RetryAfter != UnavailableRetrySeconds || !errors.Is(err, cause) {
			t.Errorf("status %d: %#v", status, err)
		}
	}
	var r *RateLimitedError
	if err := Transient(429, cause); !errors.As(err, &r) || r.RetryAfter != RateLimitedRetrySeconds {
		t.Errorf("429: %#v", err)
	}
	for _, status := range []int{200, 400, 401, 403, 404, 409, 422, 500, 501, 505, 519, 525} {
		if err := Transient(status, cause); err != nil {
			t.Errorf("status %d must not be transient, got %#v", status, err)
		}
	}
}

func TestTransport(t *testing.T) {
	unavailable := []error{
		&url.Error{Op: "Get", URL: "http://x", Err: errors.New("connection refused")},
		fmt.Errorf("wrapped: %w", &net.OpError{Op: "dial"}),
		context.DeadlineExceeded,
		io.ErrUnexpectedEOF,
		io.EOF,
	}
	for _, err := range unavailable {
		var u *UnavailableError
		if got := Transport(err); !errors.As(got, &u) || u.RetryAfter != UnavailableRetrySeconds {
			t.Errorf("%v: %#v", err, got)
		}
	}
	for _, err := range []error{nil, context.Canceled, errors.New("something else"), fmt.Errorf("x: %w", context.Canceled)} {
		if got := Transport(err); got != nil {
			t.Errorf("%v must not be unavailability, got %#v", err, got)
		}
	}
}
