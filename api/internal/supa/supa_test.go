package supa

import (
	"context"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"github.com/supabase/supabase-go/postgrest"
)

type row struct {
	ID string `json:"id"`
}

// A dependency outage must be reported once, immediately, not retried by the SDK.
func TestDatabaseOutageFailsFastWithoutRetries(t *testing.T) {
	var requests atomic.Int32
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		requests.Add(1)
		w.Header().Set("Retry-After", "5")
		w.WriteHeader(http.StatusServiceUnavailable)
	}))
	defer srv.Close()

	client, err := New(srv.URL, "public-key")
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now()
	_, _, err = postgrest.Collect(context.Background(), client.Database(), postgrest.From[row]("wishlists"))
	if err == nil {
		t.Fatal("want an error")
	}
	if got := requests.Load(); got != 1 {
		t.Fatalf("the SDK sent %d requests, want exactly 1 (no hidden retries)", got)
	}
	if elapsed := time.Since(start); elapsed > time.Second {
		t.Fatalf("took %v, want an immediate failure", elapsed)
	}
}

func TestRejectsBadConfiguration(t *testing.T) {
	if _, err := New("", "key"); err == nil {
		t.Error("an empty URL must be rejected")
	}
	if _, err := New("http://x", ""); err == nil {
		t.Error("an empty key must be rejected")
	}
}
