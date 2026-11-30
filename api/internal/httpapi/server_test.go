package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/sfines/gf_wish_list/api/internal/auth"
	"github.com/sfines/gf_wish_list/api/internal/store"
)

const (
	wid = "11111111-1111-4111-8111-111111111111"
	iid = "22222222-2222-4222-8222-222222222222"
)

// fakeStore returns canned results; err, when set, is returned by every method.
type fakeStore struct {
	err   error
	last  string // name of the last method called
	patch store.Patch
}

func (f *fakeStore) js(name string) (json.RawMessage, error) {
	f.last = name
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(`{"id":"` + wid + `","name":"x","items":[]}`), nil
}
func (f *fakeStore) ListWishlists(context.Context, store.Caller) (json.RawMessage, error) {
	return f.js("List")
}
func (f *fakeStore) CreateWishlist(context.Context, store.Caller, store.NewWishlist) (json.RawMessage, error) {
	return f.js("Create")
}
func (f *fakeStore) GetWishlist(context.Context, store.Caller, string) (json.RawMessage, error) {
	return f.js("Get")
}
func (f *fakeStore) GetSharedWishlist(context.Context, string) (json.RawMessage, error) {
	return f.js("Shared")
}
func (f *fakeStore) UpdateWishlist(_ context.Context, _ store.Caller, _ string, p store.Patch) (json.RawMessage, error) {
	f.patch = p
	return f.js("Update")
}
func (f *fakeStore) DeleteWishlist(context.Context, store.Caller, string) error {
	_, err := f.js("Delete")
	return err
}
func (f *fakeStore) AddItem(context.Context, store.Caller, string, store.NewItem) (json.RawMessage, error) {
	return f.js("AddItem")
}
func (f *fakeStore) UpdateItem(_ context.Context, _ store.Caller, _, _ string, p store.Patch) (json.RawMessage, error) {
	f.patch = p
	return f.js("UpdateItem")
}
func (f *fakeStore) DeleteItem(context.Context, store.Caller, string, string) error {
	_, err := f.js("DeleteItem")
	return err
}
func (f *fakeStore) SetClaimed(context.Context, string, string, bool) (json.RawMessage, error) {
	return f.js("Claim")
}
func (f *fakeStore) Follow(context.Context, store.Caller, string) error {
	_, err := f.js("Follow")
	return err
}
func (f *fakeStore) Unfollow(context.Context, store.Caller, string) error {
	_, err := f.js("Unfollow")
	return err
}
func (f *fakeStore) IsFollowing(context.Context, store.Caller, string) (bool, error) {
	_, err := f.js("IsFollowing")
	return true, err
}

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, tok string) (auth.Claims, error) {
	switch tok {
	case "user":
		return auth.Claims{Sub: "u-1", Role: "authenticated", Raw: []byte(`{"sub":"u-1","role":"authenticated"}`)}, nil
	case "anon-key":
		return auth.Claims{Role: "anon", Raw: []byte(`{"role":"anon"}`)}, nil
	}
	return auth.Claims{}, errors.New("bad token with secret details")
}

type fakeSigner struct {
	err error
}

func (f fakeSigner) SignUp(context.Context, string, string, string) ([]byte, error) {
	if f.err != nil {
		return nil, f.err
	}
	return []byte(`{"user":{"id":"u"}}`), nil
}

type harness struct {
	st  *fakeStore
	log *bytes.Buffer
	srv *Server
}

func newHarness(signer fakeSigner) *harness {
	h := &harness{st: &fakeStore{}, log: &bytes.Buffer{}}
	h.srv = &Server{Store: h.st, Verifier: fakeVerifier{}, Signer: signer,
		Log: slog.New(slog.NewTextHandler(h.log, nil))}
	return h
}

func (h *harness) do(method, path, token, contentType, body string) *httptest.ResponseRecorder {
	var rdr io.Reader = http.NoBody
	if body != "" {
		rdr = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, path, rdr)
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if contentType != "" {
		req.Header.Set("Content-Type", contentType)
	}
	rec := httptest.NewRecorder()
	h.srv.Handler().ServeHTTP(rec, req)
	return rec
}

func problemOf(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	if ct := rec.Header().Get("Content-Type"); ct != "application/problem+json" {
		t.Fatalf("Content-Type = %q (status %d, body %s)", ct, rec.Code, rec.Body)
	}
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatal(err)
	}
	if m["status"] != float64(rec.Code) {
		t.Fatalf("body status %v != %d", m["status"], rec.Code)
	}
	return m
}

const jsonCT = "application/json"

func TestStatusCodesAndHeaders(t *testing.T) {
	tests := []struct {
		name, method, path, token, body string
		want                            int
		location                        string
	}{
		{"create is 201 with Location", "POST", "/wishlists", "user", `{"name":"x"}`, 201, "/wishlists/" + wid},
		{"add item is 201 with Location", "POST", "/wishlists/" + wid + "/items", "user", `{}`, 201, "/wishlists/" + wid + "/items/" + wid},
		{"delete wishlist is 204", "DELETE", "/wishlists/" + wid, "user", "", 204, ""},
		{"delete item is 204", "DELETE", "/wishlists/" + wid + "/items/" + iid, "user", "", 204, ""},
		{"follow is 204", "PUT", "/wishlists/" + wid + "/follow", "user", "", 204, ""},
		{"unfollow is 204", "DELETE", "/wishlists/" + wid + "/follow", "user", "", 204, ""},
		{"claim is 200", "PUT", "/wishlists/" + wid + "/items/" + iid + "/claim", "", "", 200, ""},
		{"release is 200", "DELETE", "/wishlists/" + wid + "/items/" + iid + "/claim", "", "", 200, ""},
		{"shared read needs no token", "GET", "/wishlists/shared/anything", "", "", 200, ""},
		{"list", "GET", "/wishlists", "user", "", 200, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(fakeSigner{})
			rec := h.do(tt.method, tt.path, tt.token, jsonCT, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.location != "" && rec.Header().Get("Location") != tt.location {
				t.Fatalf("Location = %q, want %q", rec.Header().Get("Location"), tt.location)
			}
			if tt.want == 204 && rec.Body.Len() != 0 {
				t.Fatalf("204 has a body: %q", rec.Body)
			}
			if rec.Header().Get("Cache-Control") != "no-store" {
				t.Fatalf("Cache-Control = %q", rec.Header().Get("Cache-Control"))
			}
		})
	}
}

func TestAuthentication(t *testing.T) {
	h := newHarness(fakeSigner{})
	for name, token := range map[string]string{"missing": "", "invalid": "garbage", "anon key is not a user": "anon-key"} {
		rec := h.do("GET", "/wishlists", token, "", "")
		problemOf(t, rec)
		if rec.Code != 401 || rec.Header().Get("WWW-Authenticate") == "" {
			t.Fatalf("%s: status %d, WWW-Authenticate %q", name, rec.Code, rec.Header().Get("WWW-Authenticate"))
		}
		if strings.Contains(rec.Body.String(), "secret") {
			t.Fatalf("%s: verifier detail leaked: %s", name, rec.Body)
		}
	}
	if h.st.last != "" {
		t.Fatalf("store reached without authentication (%s)", h.st.last)
	}
}

func TestMethodsAndRoutes(t *testing.T) {
	h := newHarness(fakeSigner{})
	rec := h.do("POST", "/wishlists/"+wid+"/follow", "user", jsonCT, "{}")
	problemOf(t, rec)
	if rec.Code != 405 || rec.Header().Get("Allow") != "DELETE, GET, PUT" {
		t.Fatalf("status %d Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	for _, path := range []string{"/nope", "/wishlists/", "/wishlists/" + wid + "/items/" + iid + "/claim/x", "//wishlists"} {
		if rec := h.do("GET", path, "user", "", ""); rec.Code != 404 {
			t.Errorf("GET %s = %d, want 404", path, rec.Code)
		} else {
			problemOf(t, rec)
		}
	}
	// "shared" must not be mistaken for a wishlist id, and malformed ids are 404.
	for _, path := range []string{"/wishlists/shared", "/wishlists/not-a-uuid", "/wishlists/" + wid + "/items/xyz"} {
		method := "GET"
		if strings.Contains(path, "/items/") {
			method = "DELETE"
		}
		if rec := h.do(method, path, "user", "", ""); rec.Code != 404 {
			t.Errorf("%s %s = %d, want 404", method, path, rec.Code)
		}
	}
	if h.st.last != "" {
		t.Fatalf("store reached for a malformed id (%s)", h.st.last)
	}
}

func TestValidation(t *testing.T) {
	long := strings.Repeat("x", maxName+1)
	tests := []struct {
		name, method, path, ct, body string
		want                         int
		detailHas                    string
	}{
		{"malformed JSON", "POST", "/wishlists", jsonCT, `{`, 400, ""},
		{"array is not an object", "POST", "/wishlists", jsonCT, `[]`, 400, ""},
		{"no body", "POST", "/wishlists", jsonCT, ``, 400, ""},
		{"wrong media type", "POST", "/wishlists", "text/plain", `{"name":"x"}`, 415, ""},
		{"charset parameter is fine", "POST", "/wishlists", "application/json; charset=utf-8", `{"name":"x"}`, 201, ""},
		{"missing name", "POST", "/wishlists", jsonCT, `{}`, 422, "name"},
		{"blank name", "POST", "/wishlists", jsonCT, `{"name":"   "}`, 422, "name"},
		{"name wrong type", "POST", "/wishlists", jsonCT, `{"name":5}`, 422, "name"},
		{"name too long", "POST", "/wishlists", jsonCT, `{"name":"` + long + `"}`, 422, "name"},
		{"unknown field on create", "POST", "/wishlists", jsonCT, `{"name":"x","user_id":"u"}`, 422, "user_id"},
		{"update: read-only field", "PATCH", "/wishlists/" + wid, jsonCT, `{"share_token":"x"}`, 422, "share_token"},
		{"update: id field", "PATCH", "/wishlists/" + wid, jsonCT, `{"id":"x"}`, 422, "id"},
		{"update: empty", "PATCH", "/wishlists/" + wid, jsonCT, `{}`, 422, "required"},
		{"update: null name", "PATCH", "/wishlists/" + wid, jsonCT, `{"name":null}`, 422, "name"},
		{"update: description may be null", "PATCH", "/wishlists/" + wid, jsonCT, `{"description":null}`, 200, ""},
		{"item: unknown field", "PATCH", "/wishlists/" + wid + "/items/" + iid, jsonCT, `{"wishlist_id":"x"}`, 422, "wishlist_id"},
		{"item: old ogImageUrl is gone", "POST", "/wishlists/" + wid + "/items", jsonCT, `{"ogImageUrl":"x"}`, 422, "ogImageUrl"},
		{"item: image_urls wrong type", "POST", "/wishlists/" + wid + "/items", jsonCT, `{"image_urls":"x"}`, 422, "image_urls"},
		{"item: blank title on update", "PATCH", "/wishlists/" + wid + "/items/" + iid, jsonCT, `{"title":""}`, 422, "title"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(fakeSigner{})
			rec := h.do(tt.method, tt.path, "user", tt.ct, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("status = %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want >= 400 {
				m := problemOf(t, rec)
				if d, _ := m["detail"].(string); !strings.Contains(d, tt.detailHas) {
					t.Fatalf("detail %q should mention %q", d, tt.detailHas)
				}
				if h.st.last != "" {
					t.Fatalf("invalid request reached the store (%s)", h.st.last)
				}
			}
		})
	}
}

func TestPatchOnlyPassesWhitelistedFields(t *testing.T) {
	h := newHarness(fakeSigner{})
	rec := h.do("PATCH", "/wishlists/"+wid+"/items/"+iid, "user", jsonCT, `{"title":"T","image_url":null,"image_urls":["a"]}`)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if len(h.st.patch) != 3 || h.st.patch["title"] != "T" || h.st.patch["image_url"] != nil {
		t.Fatalf("patch = %#v", h.st.patch)
	}
}

func TestStoreErrorsMapToProblems(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		want  int
		retry string
	}{
		{"not found", store.ErrNotFound, 404, ""},
		{"forbidden", store.ErrForbidden, 403, ""},
		{"conflict", store.ErrConflict, 409, ""},
		{"invalid", &store.InvalidError{Msg: "title"}, 422, ""},
		{"unavailable", &store.UnavailableError{RetryAfter: 30, Err: errors.New("dial tcp 10.0.0.1:5432: refused")}, 503, "30"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(fakeSigner{})
			h.st.err = tt.err
			rec := h.do("GET", "/wishlists", "user", "", "")
			m := problemOf(t, rec)
			if rec.Code != tt.want {
				t.Fatalf("status %d, want %d", rec.Code, tt.want)
			}
			if got := rec.Header().Get("Retry-After"); got != tt.retry {
				t.Fatalf("Retry-After = %q, want %q", got, tt.retry)
			}
			if tt.retry != "" {
				if m["retry_after"] != float64(30) || !strings.HasSuffix(m["type"].(string), "/problems/unavailable") {
					t.Fatalf("unavailable body = %v", m)
				}
			}
			if strings.Contains(rec.Body.String(), "dial tcp") {
				t.Fatalf("internal text leaked: %s", rec.Body)
			}
		})
	}
}

func TestInternalErrorIsGenericAndLoggedWithInstance(t *testing.T) {
	h := newHarness(fakeSigner{})
	h.st.err = errors.New(`pq: relation "secret_table" violates something SQLSTATE 23505`)
	rec := h.do("GET", "/wishlists", "user", "", "")
	m := problemOf(t, rec)
	if rec.Code != 500 {
		t.Fatalf("status %d", rec.Code)
	}
	for _, leak := range []string{"secret_table", "SQLSTATE", "violates", "pq:"} {
		if strings.Contains(rec.Body.String(), leak) {
			t.Fatalf("leaked %q: %s", leak, rec.Body)
		}
	}
	id := strings.TrimPrefix(m["instance"].(string), "urn:uuid:")
	logged := h.log.String()
	if !strings.Contains(logged, id) || !strings.Contains(logged, "secret_table") {
		t.Fatalf("log must hold the instance id and the real error:\n%s", logged)
	}
	if rec.Header().Get("X-Request-Id") != id {
		t.Fatalf("X-Request-Id %q != instance %q", rec.Header().Get("X-Request-Id"), id)
	}
}

func TestPanicBecomes500(t *testing.T) {
	h := newHarness(fakeSigner{})
	h.srv.Store = nil // any store call will panic
	rec := h.do("GET", "/wishlists", "user", "", "")
	problemOf(t, rec)
	if rec.Code != 500 {
		t.Fatalf("status %d", rec.Code)
	}
}

func TestCORS(t *testing.T) {
	h := newHarness(fakeSigner{})
	rec := h.do("OPTIONS", "/wishlists/"+wid, "", "", "")
	if rec.Code != 204 {
		t.Fatalf("preflight status %d", rec.Code)
	}
	for k, want := range map[string]string{
		"Access-Control-Allow-Origin":   "*",
		"Access-Control-Allow-Methods":  "PATCH",
		"Access-Control-Allow-Headers":  "authorization",
		"Access-Control-Expose-Headers": "Retry-After",
	} {
		if !strings.Contains(rec.Header().Get(k), want) {
			t.Errorf("%s = %q, want it to contain %q", k, rec.Header().Get(k), want)
		}
	}
	if rec.Header().Get("Cache-Control") != "" {
		t.Error("preflight must not carry Cache-Control: no-store")
	}
	// Errors carry CORS headers too, or the browser could not read them.
	rec = h.do("GET", "/wishlists", "", "", "")
	if rec.Header().Get("Access-Control-Expose-Headers") == "" {
		t.Error("error response lacks CORS headers")
	}
}

func TestSignUp(t *testing.T) {
	tests := []struct {
		name  string
		err   error
		body  string
		want  int
		retry string
	}{
		{"success", nil, `{"email":"a@b.c","password":"pw","name":"Ada"}`, 201, ""},
		{"duplicate", &UpstreamError{Status: 422, Code: "user_already_exists"}, `{"email":"a@b.c","password":"pw"}`, 409, ""},
		{"weak password", &UpstreamError{Status: 422, Code: "weak_password"}, `{"email":"a@b.c","password":"pw"}`, 422, ""},
		{"bad email", &UpstreamError{Status: 400, Code: "validation_failed"}, `{"email":"a@b.c","password":"pw"}`, 422, ""},
		{"rate limited with interval", &UpstreamError{Status: 429, RetryAfter: 17}, `{"email":"a@b.c","password":"pw"}`, 429, "17"},
		{"rate limited without interval", &UpstreamError{Status: 429}, `{"email":"a@b.c","password":"pw"}`, 429, "60"},
		{"upstream down", &UpstreamError{Status: 502}, `{"email":"a@b.c","password":"pw"}`, 503, "30"},
		{"unreachable", &store.UnavailableError{RetryAfter: 30, Err: errors.New("dial")}, `{"email":"a@b.c","password":"pw"}`, 503, "30"},
		{"missing email", nil, `{"password":"pw"}`, 422, ""},
		{"missing password", nil, `{"email":"a@b.c"}`, 422, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(fakeSigner{err: tt.err})
			rec := h.do("POST", "/signup", "", jsonCT, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if tt.want >= 400 {
				problemOf(t, rec)
			}
			if got := rec.Header().Get("Retry-After"); got != tt.retry {
				t.Fatalf("Retry-After %q, want %q", got, tt.retry)
			}
			if tt.retry != "" && !strings.Contains(rec.Body.String(), `"retry_after":`+tt.retry) {
				t.Fatalf("body must mirror Retry-After as retry_after %s: %s", tt.retry, rec.Body)
			}
		})
	}
}
