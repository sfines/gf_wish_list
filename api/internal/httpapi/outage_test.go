package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sfines/gf_wish_list/api/internal/store"
)

// A real store pointed at a port nothing listens on: the service must answer a
// retryable 503, not hang and not a 500 (spec: "Database unreachable"). This
// needs no database, so it always runs.
func TestUnreachableDatabaseIsARetryable503(t *testing.T) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	pg, err := store.NewPgStore(ctx, "postgresql://postgres:postgres@127.0.0.1:1/postgres?connect_timeout=2")
	if err != nil {
		t.Fatal(err)
	}
	defer pg.Close()

	logs := &bytes.Buffer{}
	srv := &Server{Store: pg, Verifier: fakeVerifier{}, Signer: fakeSigner{}, Log: slog.New(slog.NewTextHandler(logs, nil))}

	req := httptest.NewRequest(http.MethodGet, "/wishlists", nil)
	req.Header.Set("Authorization", "Bearer user")
	rec := httptest.NewRecorder()
	srv.Handler().ServeHTTP(rec, req)

	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status = %d, want 503: %s", rec.Code, rec.Body)
	}
	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Fatalf("Retry-After = %q, want 30", got)
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["retry_after"] != float64(30) || m["status"] != float64(503) ||
		m["type"] != "https://wishlist.goodandfine.com/problems/unavailable" {
		t.Fatalf("body = %v", m)
	}
	if strings.Contains(rec.Body.String(), "127.0.0.1") || strings.Contains(rec.Body.String(), "refused") {
		t.Fatalf("connection details leaked: %s", rec.Body)
	}
	if !strings.Contains(logs.String(), "data layer unavailable") {
		t.Fatalf("the underlying error was not logged: %s", logs)
	}
}
