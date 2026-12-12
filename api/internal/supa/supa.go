// Package supa constructs the one Supabase SDK client the service uses.
package supa

import (
	supabase "github.com/supabase/supabase-go"
	"github.com/supabase/supabase-go/core/configuration"
)

// New returns a Supabase client for projectURL holding only the public key. It
// serves everything the service needs: verifying tokens and registering users
// (Auth) and querying the database as a given user (PostgREST).
//
// The SDK's automatic retries are turned off. By default it retries GETs
// that hit a 503 with 1s, 2s and 4s backoff, so a dependency outage would hold
// every read for many seconds and then stack on the retry policy the web client
// already applies from our Retry-After. Failing fast hands the decision to one
// place: the response says "retry after N seconds" and the client honors it.
func New(projectURL, publicKey string, options ...configuration.Option) (*supabase.Client, error) {
	options = append([]configuration.Option{configuration.WithRetry(false)}, options...)
	return supabase.New(projectURL, publicKey, options...)
}
