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
	"time"

	"github.com/sfines/gf_wish_list/api/internal/apierr"
	"github.com/sfines/gf_wish_list/api/internal/auth"
	"github.com/sfines/gf_wish_list/api/internal/store"
)

const (
	wid = "11111111-1111-4111-8111-111111111111"
	iid = "22222222-2222-4222-8222-222222222222"
)

// fakeStore returns canned results; err, when set, is returned by every method.
type fakeStore struct {
	err          error
	last         string // name of the last method called
	patch        store.Patch
	caller       store.Caller // the caller of the last method that takes one
	image        store.ItemImage
	setPath      *string
	claimedPaths []string
	setErr       error // returned by SetItemImage only
	deleteErr    error // returned by DeleteWishlist only
}

func (f *fakeStore) js(name string) (json.RawMessage, error) {
	f.last = name
	if f.err != nil {
		return nil, f.err
	}
	return json.RawMessage(`{"id":"` + wid + `","name":"x","items":[]}`), nil
}
func (f *fakeStore) ListWishlists(_ context.Context, c store.Caller) (json.RawMessage, error) {
	f.caller = c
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
	if err == nil {
		err = f.deleteErr
	}
	return err
}
func (f *fakeStore) EnsureShareToken(context.Context, store.Caller, string, string) (json.RawMessage, error) {
	return f.js("Share")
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
func (f *fakeStore) ItemImage(context.Context, store.Caller, string, string) (store.ItemImage, error) {
	f.last = "ItemImage"
	if f.err != nil {
		return store.ItemImage{}, f.err
	}
	return f.image, nil
}
func (f *fakeStore) SetItemImage(_ context.Context, _ store.Caller, _, _ string, path *string) (json.RawMessage, error) {
	f.last = "SetItemImage"
	f.setPath = path
	if f.setErr != nil {
		return nil, f.setErr
	}
	if f.err != nil {
		return nil, f.err
	}
	return f.itemJSON(path), nil
}
func (f *fakeStore) WishlistImagePaths(context.Context, store.Caller, string) ([]string, error) {
	f.last = "WishlistImagePaths"
	return f.claimedPaths, f.err
}

// itemJSON is an item as the database returns it: image_path included.
func (f *fakeStore) itemJSON(path *string) json.RawMessage {
	p := "null"
	if path != nil {
		p = `"` + *path + `"`
	}
	return json.RawMessage(`{"id":"` + iid + `","wishlist_id":"` + wid + `","title":"t","image_url":null,"image_path":` + p + `,"claimed":false,"created_at":"2026"}`)
}

type fakeVerifier struct{}

func (fakeVerifier) Verify(_ context.Context, tok string) (auth.Identity, error) {
	switch tok {
	case "user":
		return auth.Identity{Subject: "u-1", Role: "authenticated"}, nil
	case "anon-key":
		return auth.Identity{Role: "anon"}, nil
	case "auth-down":
		return auth.Identity{}, &apierr.UnavailableError{RetryAfter: 30, Err: errors.New("dial tcp 10.0.0.1:443: refused")}
	case "auth-limited":
		return auth.Identity{}, &apierr.RateLimitedError{RetryAfter: 60, Err: errors.New("429 from upstream")}
	case "auth-broken":
		return auth.Identity{}, errors.New("unexpected: panic-worthy internals")
	}
	return auth.Identity{}, apierr.Detail(apierr.ErrUnauthorized, "The access token is invalid or has expired.",
		errors.New("bad token with secret details"))
}

type fakeSigner struct {
	err error
}

func (f fakeSigner) SignUp(context.Context, string, string, string) (auth.NewUser, error) {
	if f.err != nil {
		return auth.NewUser{}, f.err
	}
	return auth.NewUser{ID: "u-new", Email: "a@b.c"}, nil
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
		{"share is 200 with the wishlist", "PUT", "/wishlists/" + wid + "/share", "user", "", 200, ""},
		{"follow is 204", "PUT", "/wishlists/" + wid + "/follow", "user", "", 204, ""},
		{"unfollow is 204", "DELETE", "/wishlists/" + wid + "/follow", "user", "", 204, ""},
		{"claim is 200", "PUT", "/wishlists/" + wid + "/items/" + iid + "/claim", "", "", 200, ""},
		{"release is 200", "DELETE", "/wishlists/" + wid + "/items/" + iid + "/claim", "", "", 200, ""},
		{"shared read needs no token", "GET", "/wishlists/shared/anything", "", "", 200, ""},
		{"list", "GET", "/wishlists", "user", "", 200, ""},
		{"version needs no token", "GET", "/version", "", "", 200, ""},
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

// The version is public: a visitor with no account (and no session) can see which
// release the API is running. It reports the build the service was stamped with.
func TestVersionReportsTheBuild(t *testing.T) {
	h := newHarness(fakeSigner{})
	h.srv.Build = Build{Version: "1.2.3", Commit: "0123456789abcdef0123456789abcdef01234567"}
	rec := h.do("GET", "/version", "", "", "")
	if rec.Code != 200 || !strings.HasPrefix(rec.Header().Get("Content-Type"), "application/json") {
		t.Fatalf("status %d, Content-Type %q: %s", rec.Code, rec.Header().Get("Content-Type"), rec.Body)
	}
	var got map[string]string
	if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
		t.Fatalf("not a JSON object: %s", rec.Body)
	}
	if len(got) != 2 || got["version"] != "1.2.3" || got["commit"] != "0123456789abcdef0123456789abcdef01234567" {
		t.Fatalf("body = %v, want exactly version and commit", got)
	}
	if h.st.last != "" {
		t.Fatalf("the version must not touch the database (%s)", h.st.last)
	}
	rec = h.do("POST", "/version", "", jsonCT, "{}")
	problemOf(t, rec)
	if rec.Code != 405 || rec.Header().Get("Allow") != "GET" {
		t.Fatalf("status %d Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
}

// A binary built without stamping still answers, with placeholders, rather than
// an empty object a client could mistake for a real release.
func TestVersionOfAnUnstampedBuild(t *testing.T) {
	h := newHarness(fakeSigner{})
	rec := h.do("GET", "/version", "", "", "")
	var got map[string]string
	_ = json.Unmarshal(rec.Body.Bytes(), &got)
	if got["version"] != "dev" || got["commit"] != "unknown" {
		t.Fatalf("body = %v, want dev / unknown", got)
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

func TestAuthenticationTroubleIsNotABadToken(t *testing.T) {
	for token, want := range map[string]int{"auth-down": 503, "auth-limited": 429, "auth-broken": 500} {
		h := newHarness(fakeSigner{})
		rec := h.do("GET", "/wishlists", token, "", "")
		problemOf(t, rec)
		if rec.Code != want {
			t.Errorf("%s: status %d, want %d", token, rec.Code, want)
		}
		if rec.Header().Get("WWW-Authenticate") != "" {
			t.Errorf("%s: only a bad token earns a WWW-Authenticate challenge", token)
		}
		if strings.Contains(rec.Body.String(), "10.0.0.1") || strings.Contains(rec.Body.String(), "internals") {
			t.Errorf("%s: internal text leaked: %s", token, rec.Body)
		}
		if h.st.last != "" {
			t.Errorf("%s: store reached", token)
		}
	}
	h := newHarness(fakeSigner{})
	if rec := h.do("GET", "/wishlists", "auth-down", "", ""); rec.Header().Get("Retry-After") != "30" {
		t.Errorf("Retry-After = %q", rec.Header().Get("Retry-After"))
	}
}

func TestSharingNeedsASignedInUserAndOnlyAcceptsPut(t *testing.T) {
	h := newHarness(fakeSigner{})
	rec := h.do("PUT", "/wishlists/"+wid+"/share", "", "", "")
	problemOf(t, rec)
	if rec.Code != 401 || h.st.last != "" {
		t.Fatalf("status %d, store reached: %q", rec.Code, h.st.last)
	}
	rec = h.do("GET", "/wishlists/"+wid+"/share", "user", "", "")
	problemOf(t, rec)
	if rec.Code != 405 || rec.Header().Get("Allow") != "PUT" {
		t.Fatalf("status %d Allow %q", rec.Code, rec.Header().Get("Allow"))
	}
	if rec := h.do("PUT", "/wishlists/not-a-uuid/share", "user", "", ""); rec.Code != 404 {
		t.Fatalf("malformed id: status %d, want 404", rec.Code)
	}
	if h.st.last != "" {
		t.Fatalf("store reached (%s)", h.st.last)
	}
}

func TestTheVerifiedTokenReachesTheStore(t *testing.T) {
	h := newHarness(fakeSigner{})
	if rec := h.do("GET", "/wishlists", "user", "", ""); rec.Code != 200 {
		t.Fatalf("status %d", rec.Code)
	}
	if h.st.caller.ID != "u-1" || h.st.caller.Token != "user" {
		t.Fatalf("caller = %+v: the database acts as the user only if it gets their token", h.st.caller)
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
	rec := h.do("PATCH", "/wishlists/"+wid+"/items/"+iid, "user", jsonCT, `{"title":"T","image_url":null,"image_urls":["https://example.com/a.png"]}`)
	if rec.Code != 200 {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if len(h.st.patch) != 3 || h.st.patch["title"] != "T" || h.st.patch["image_url"] != nil {
		t.Fatalf("patch = %#v", h.st.patch)
	}
}

func TestFailuresMapToProblems(t *testing.T) {
	tests := []struct {
		name   string
		err    error
		want   int
		retry  string
		detail string // exact detail expected, if any
	}{
		{"not found", apierr.ErrNotFound, 404, "", ""},
		{"forbidden", apierr.ErrForbidden, 403, "", ""},
		{"conflict", apierr.ErrConflict, 409, "", ""},
		{"invalid", apierr.ErrInvalid, 422, "", ""},
		{"token refused by the database", apierr.ErrUnauthorized, 401, "", ""},
		{"a safe sentence is used", apierr.Detail(apierr.ErrConflict, "That name is taken.", errors.New("duplicate key 23505")), 409, "", "That name is taken."},
		{"unavailable", &apierr.UnavailableError{RetryAfter: 30, Err: errors.New("dial tcp 10.0.0.1:5432: refused")}, 503, "30", ""},
		{"rate limited", &apierr.RateLimitedError{RetryAfter: 60, Err: errors.New("upstream 429")}, 429, "60", ""},
		{"deadline", context.DeadlineExceeded, 503, "30", ""},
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
			if tt.retry != "" && m["retry_after"] != mustFloat(tt.retry) {
				t.Fatalf("body must mirror Retry-After as retry_after: %v", m)
			}
			if tt.detail != "" && m["detail"] != tt.detail {
				t.Fatalf("detail = %v, want %q", m["detail"], tt.detail)
			}
			for _, leak := range []string{"dial tcp", "10.0.0.1", "23505", "upstream 429"} {
				if strings.Contains(rec.Body.String(), leak) {
					t.Fatalf("internal text %q leaked: %s", leak, rec.Body)
				}
			}
		})
	}
}

func mustFloat(s string) float64 {
	var f float64
	_ = json.Unmarshal([]byte(s), &f)
	return f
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
	const body = `{"email":"a@b.c","password":"pw","name":"Ada"}`
	tests := []struct {
		name   string
		err    error
		body   string
		want   int
		retry  string
		detail string
	}{
		{"success", nil, body, 201, "", ""},
		{"duplicate", apierr.Detail(apierr.ErrConflict, "An account with this email address already exists.", errors.New("user_already_exists")), body, 409, "", "An account with this email address already exists."},
		{"weak password", apierr.Detail(apierr.ErrInvalid, "The password does not meet the requirements.", errors.New("weak_password")), body, 422, "", "The password does not meet the requirements."},
		{"signups disabled", apierr.Detail(apierr.ErrForbidden, "Sign-ups are currently disabled.", nil), body, 403, "", "Sign-ups are currently disabled."},
		{"rate limited", &apierr.RateLimitedError{RetryAfter: 60, Err: errors.New("over_request_rate_limit")}, body, 429, "60", ""},
		{"auth down", &apierr.UnavailableError{RetryAfter: 30, Err: errors.New("503")}, body, 503, "30", ""},
		{"unexpected failure", errors.New("auth: boom"), body, 500, "", ""},
		{"missing email", nil, `{"password":"pw"}`, 422, "", ""},
		{"missing password", nil, `{"email":"a@b.c"}`, 422, "", ""},
		{"unknown field", nil, `{"email":"a@b.c","password":"pw","role":"admin"}`, 422, "", ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			h := newHarness(fakeSigner{err: tt.err})
			rec := h.do("POST", "/signup", "", jsonCT, tt.body)
			if rec.Code != tt.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, tt.want, rec.Body)
			}
			if got := rec.Header().Get("Retry-After"); got != tt.retry {
				t.Fatalf("Retry-After %q, want %q", got, tt.retry)
			}
			if tt.want >= 400 {
				m := problemOf(t, rec)
				if tt.detail != "" && m["detail"] != tt.detail {
					t.Fatalf("detail = %v, want %q", m["detail"], tt.detail)
				}
				return
			}
			var got map[string]any
			if err := json.Unmarshal(rec.Body.Bytes(), &got); err != nil {
				t.Fatal(err)
			}
			if len(got) != 2 || got["id"] != "u-new" || got["email"] != "a@b.c" {
				t.Fatalf("the answer is the new user's id and email and nothing else (no tokens): %s", rec.Body)
			}
		})
	}
}

// blockingStore never answers until its context ends, like a dependency that
// accepted the connection and then went silent.
type blockingStore struct{ fakeStore }

func (blockingStore) ListWishlists(ctx context.Context, _ store.Caller) (json.RawMessage, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestHungDependencyBecomesARetryable503(t *testing.T) {
	h := newHarness(fakeSigner{})
	h.srv.Store = &blockingStore{}
	h.srv.Timeout = 50 * time.Millisecond

	start := time.Now()
	rec := h.do("GET", "/wishlists", "user", "", "")
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatalf("took %v: the request timeout did not apply", elapsed)
	}
	m := problemOf(t, rec)
	if rec.Code != 503 || rec.Header().Get("Retry-After") != "30" || m["retry_after"] != float64(30) {
		t.Fatalf("status %d, Retry-After %q, body %v", rec.Code, rec.Header().Get("Retry-After"), m)
	}
}

// A share token is a bearer capability: anyone holding it can read the wishlist.
// It must never reach the logs, which more people can read than the wishlist.
func TestRequestLogNeverContainsCapabilitiesOrRawPaths(t *testing.T) {
	h := newHarness(fakeSigner{})
	const secret = "s3cr3t-share-token-abc123"
	const junk = "attacker-chosen-path-segment"

	h.do("GET", "/wishlists/shared/"+secret, "", "", "")
	h.do("GET", "/wishlists/11111111-1111-1111-1111-111111111111/items/22222222-2222-2222-2222-222222222222", "user", "", "")
	h.do("GET", "/no/such/"+junk, "", "", "")
	h.do("GET", "/wishlists/not-a-uuid-"+junk, "user", "", "")

	logged := h.log.String()
	for _, leaked := range []string{secret, junk} {
		if strings.Contains(logged, leaked) {
			t.Errorf("the log contains %q:\n%s", leaked, logged)
		}
	}
	for _, want := range []string{`path=/wishlists/shared/{token}`, `path=/wishlists/{id}/items/{itemId}`, `path=unmatched`} {
		if !strings.Contains(logged, want) {
			t.Errorf("the log lacks %q:\n%s", want, logged)
		}
	}
}

// Responses carry user-supplied text, so no response may be sniffed as HTML.
func TestResponsesAreNeverSniffed(t *testing.T) {
	h := newHarness(fakeSigner{})
	for name, rec := range map[string]*httptest.ResponseRecorder{
		"200 json":    h.do("GET", "/wishlists", "user", "", ""),
		"401 problem": h.do("GET", "/wishlists", "", "", ""),
		"404 problem": h.do("GET", "/nope", "", "", ""),
		"405 problem": h.do("PUT", "/wishlists", "user", "", ""),
		"preflight":   h.do("OPTIONS", "/wishlists", "", "", ""),
		"204":         h.do("DELETE", "/wishlists/11111111-1111-1111-1111-111111111111", "user", "", ""),
	} {
		if got := rec.Header().Get("X-Content-Type-Options"); got != "nosniff" {
			t.Errorf("%s (status %d): X-Content-Type-Options = %q, want nosniff", name, rec.Code, got)
		}
	}
}

// Item URLs are rendered as links and images for every visitor of a shared
// wishlist, so only web URLs may be stored: a `javascript:` link would run in
// the visitor's session when clicked.
func TestItemURLsMustBeWebURLs(t *testing.T) {
	const wl = "11111111-1111-1111-1111-111111111111"
	const item = "22222222-2222-2222-2222-222222222222"

	bad := []string{
		"javascript:alert(1)", "JaVaScRiPt:alert(1)", " javascript:alert(1)", "\tjavascript:alert(1)",
		"data:text/html,<script>alert(1)</script>", "vbscript:x", "file:///etc/passwd", "ftp://example.com/x",
		"//example.com/x", "/relative/path", "example.com/x", "https:///nohost", "https://", "http://exa mple.com",
	}
	good := []string{"https://example.com/p?id=1&x=2#frag", "http://example.com", "HTTPS://Example.com/Ä"}

	for _, field := range []string{"url", "image_url"} {
		for _, v := range bad {
			for _, call := range []struct{ method, path string }{
				{"POST", "/wishlists/" + wl + "/items"},
				{"PATCH", "/wishlists/" + wl + "/items/" + item},
			} {
				h := newHarness(fakeSigner{})
				body, _ := json.Marshal(map[string]any{field: v})
				if rec := h.do(call.method, call.path, "user", "application/json", string(body)); rec.Code != 422 {
					t.Errorf("%s %s %q: status %d, want 422", call.method, field, v, rec.Code)
				}
			}
		}
		for _, v := range good {
			h := newHarness(fakeSigner{})
			body, _ := json.Marshal(map[string]any{field: v})
			if rec := h.do("POST", "/wishlists/"+wl+"/items", "user", "application/json", string(body)); rec.Code != 201 {
				t.Errorf("POST %s %q: status %d, want 201 (%s)", field, v, rec.Code, rec.Body.String())
			}
		}
		// Clearing a field is allowed.
		for _, v := range []any{nil, ""} {
			h := newHarness(fakeSigner{})
			body, _ := json.Marshal(map[string]any{field: v})
			if rec := h.do("PATCH", "/wishlists/"+wl+"/items/"+item, "user", "application/json", string(body)); rec.Code != 200 {
				t.Errorf("PATCH %s=%v: status %d, want 200 (%s)", field, v, rec.Code, rec.Body.String())
			}
		}
	}

	// image_urls is a list; one bad entry rejects the whole request.
	for _, call := range []struct{ method, path string }{
		{"POST", "/wishlists/" + wl + "/items"}, {"PATCH", "/wishlists/" + wl + "/items/" + item},
	} {
		h := newHarness(fakeSigner{})
		body := `{"image_urls":["https://example.com/a.png","javascript:alert(1)"]}`
		if rec := h.do(call.method, call.path, "user", "application/json", body); rec.Code != 422 {
			t.Errorf("%s image_urls with a bad entry: status %d, want 422", call.method, rec.Code)
		}
	}
	h := newHarness(fakeSigner{})
	if rec := h.do("POST", "/wishlists/"+wl+"/items", "user", "application/json", `{"image_urls":["https://example.com/a.png"]}`); rec.Code != 201 {
		t.Errorf("good image_urls: status %d, want 201", rec.Code)
	}
}
