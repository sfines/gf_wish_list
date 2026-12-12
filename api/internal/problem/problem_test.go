package problem

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
)

func decode(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("body is not JSON: %v", err)
	}
	return m
}

func TestWrite_DefaultsToAboutBlankAndStatusPhrase(t *testing.T) {
	rec := httptest.NewRecorder()
	Write(rec, Problem{Status: http.StatusNotFound, Detail: "nope", Instance: "urn:uuid:1"})

	if got := rec.Header().Get("Content-Type"); got != "application/problem+json" {
		t.Fatalf("Content-Type = %q", got)
	}
	if rec.Code != 404 {
		t.Fatalf("status = %d", rec.Code)
	}
	m := decode(t, rec)
	if m["type"] != "about:blank" || m["title"] != "Not Found" || m["status"] != float64(404) ||
		m["detail"] != "nope" || m["instance"] != "urn:uuid:1" {
		t.Fatalf("unexpected body: %v", m)
	}
	if _, ok := m["retry_after"]; ok {
		t.Fatal("retry_after must be omitted when zero")
	}
	if rec.Header().Get("Retry-After") != "" {
		t.Fatal("Retry-After header must be omitted when zero")
	}
}

func TestWrite_RetryAfterIsHeaderAndBodyMember(t *testing.T) {
	rec := httptest.NewRecorder()
	Write(rec, Problem{Status: 503, Type: TypeUnavailable, Detail: "later", Instance: "urn:uuid:2", RetryAfter: 30})

	if got := rec.Header().Get("Retry-After"); got != "30" {
		t.Fatalf("Retry-After = %q, want 30", got)
	}
	m := decode(t, rec)
	if m["retry_after"] != float64(30) || m["type"] != TypeUnavailable {
		t.Fatalf("unexpected body: %v", m)
	}
}
