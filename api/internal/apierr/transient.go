package apierr

import (
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/url"
)

// Retry intervals, in seconds, announced to clients. The Supabase SDK does not
// expose an upstream Retry-After value, so these are fixed.
const (
	UnavailableRetrySeconds = 30
	RateLimitedRetrySeconds = 60
)

// Transient classifies a backing service's HTTP status that means "try again
// later": 429 is rate limiting; 502, 503, 504 and Cloudflare's 520 to 524 are
// unavailability. It returns nil for any other status.
func Transient(status int, cause error) error {
	switch {
	case status == http.StatusTooManyRequests:
		return &RateLimitedError{RetryAfter: RateLimitedRetrySeconds, Err: cause}
	case status == http.StatusBadGateway, status == http.StatusServiceUnavailable, status == http.StatusGatewayTimeout,
		status >= 520 && status <= 524:
		return &UnavailableError{RetryAfter: UnavailableRetrySeconds, Err: cause}
	}
	return nil
}

// Transport classifies a failure to reach a backing service at all (connection
// refused, DNS, timeout, truncated response) as unavailability. It returns nil
// for anything else, including a cancelled context: a caller that went away is
// not an outage.
func Transport(err error) error {
	if err == nil || errors.Is(err, context.Canceled) {
		return nil
	}
	var urlErr *url.Error
	var netErr net.Error
	if errors.As(err, &urlErr) || errors.As(err, &netErr) ||
		errors.Is(err, context.DeadlineExceeded) || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) {
		return &UnavailableError{RetryAfter: UnavailableRetrySeconds, Err: err}
	}
	return nil
}
