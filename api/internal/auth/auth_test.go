package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	supabase "github.com/supabase/supabase-go"
	"github.com/supabase/supabase-go/core/configuration"

	"github.com/sfines/gf_wish_list/api/internal/apierr"
)

// fakeAuth is an in-process Supabase Auth server: a JWKS endpoint, the /user
// endpoint the SDK uses to verify tokens it cannot check locally, and /signup.
type fakeAuth struct {
	t   *testing.T
	key *ecdsa.PrivateKey
	kid string

	jwksStatus int // 0 means 200
	userStatus int // status of GET /auth/v1/user; 0 means 200
	userCalls  atomic.Int32
	jwksCalls  atomic.Int32

	signupStatus int // 0 means 200
	signupBody   string
	signupSeen   map[string]any
}

func newFakeAuth(t *testing.T) (*fakeAuth, *Service) {
	t.Helper()
	key, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	f := &fakeAuth{t: t, key: key, kid: "test-key"}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	client, err := supabase.New(srv.URL, "publishable-key", configuration.WithRetry(false))
	if err != nil {
		t.Fatal(err)
	}
	return f, New(client.Auth())
}

func b64(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }

func (f *fakeAuth) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Content-Type", "application/json")
	switch r.URL.Path {
	case "/auth/v1/.well-known/jwks.json":
		f.jwksCalls.Add(1)
		if f.jwksStatus != 0 {
			w.WriteHeader(f.jwksStatus)
			return
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]any{{
			"alg": "ES256", "crv": "P-256", "ext": true, "key_ops": []string{"verify"}, "kid": f.kid, "kty": "EC", "use": "sig",
			"x": b64(f.key.X.FillBytes(make([]byte, 32))), "y": b64(f.key.Y.FillBytes(make([]byte, 32))),
		}}})
	case "/auth/v1/user":
		f.userCalls.Add(1)
		if f.userStatus != 0 {
			w.WriteHeader(f.userStatus)
			_, _ = w.Write([]byte(`{"code":"bad_jwt","message":"invalid JWT"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"11111111-1111-4111-8111-111111111111","aud":"authenticated","role":"authenticated","email":"a@b.c"}`))
	case "/auth/v1/signup":
		f.signupSeen = nil // decoding into a reused map would merge keys across requests
		_ = json.NewDecoder(r.Body).Decode(&f.signupSeen)
		if f.signupStatus != 0 {
			w.WriteHeader(f.signupStatus)
			_, _ = w.Write([]byte(f.signupBody))
			return
		}
		_, _ = w.Write([]byte(`{"id":"22222222-2222-4222-8222-222222222222","aud":"authenticated","role":"authenticated","email":"new@example.test"}`))
	default:
		f.t.Errorf("unexpected request to %s", r.URL.Path)
		w.WriteHeader(http.StatusNotFound)
	}
}

// token signs claims with the fake's ES256 key (kid known to the JWKS).
func (f *fakeAuth) es256(claims map[string]any) string {
	f.t.Helper()
	return f.sign(f.key, f.kid, claims)
}

func (f *fakeAuth) sign(key *ecdsa.PrivateKey, kid string, claims map[string]any) string {
	f.t.Helper()
	header, _ := json.Marshal(map[string]any{"alg": "ES256", "typ": "JWT", "kid": kid})
	body, _ := json.Marshal(claims)
	signing := b64(header) + "." + b64(body)
	digest := sha256.Sum256([]byte(signing))
	r, s, err := ecdsa.Sign(rand.Reader, key, digest[:])
	if err != nil {
		f.t.Fatal(err)
	}
	sig := append(r.FillBytes(make([]byte, 32)), s.FillBytes(make([]byte, 32))...)
	return signing + "." + b64(sig)
}

// hs256 builds a token in the legacy shared-secret style. The SDK cannot check
// it locally, so it must be sent to the Auth server.
func hs256(claims map[string]any) string {
	header, _ := json.Marshal(map[string]any{"alg": "HS256", "typ": "JWT"})
	body, _ := json.Marshal(claims)
	return b64(header) + "." + b64(body) + "." + b64([]byte("not-checked-locally"))
}

func valid(sub, role string) map[string]any {
	return map[string]any{"sub": sub, "role": role, "aud": "authenticated", "exp": time.Now().Add(time.Hour).Unix(), "iat": time.Now().Unix()}
}

func TestVerify_LocalES256(t *testing.T) {
	f, svc := newFakeAuth(t)
	tok := f.es256(valid("u-1", "authenticated"))

	for i := 0; i < 3; i++ {
		id, err := svc.Verify(context.Background(), tok)
		if err != nil {
			t.Fatalf("verify #%d: %v", i, err)
		}
		if id.Subject != "u-1" || id.Role != "authenticated" {
			t.Fatalf("identity = %+v", id)
		}
	}
	if f.userCalls.Load() != 0 {
		t.Fatalf("a token the key set can verify must not cost an Auth round trip (%d calls)", f.userCalls.Load())
	}
	if f.jwksCalls.Load() != 1 {
		t.Fatalf("the key set must be fetched once and cached, got %d fetches", f.jwksCalls.Load())
	}
}

func TestVerify_AnonymousKeyHasNoSubject(t *testing.T) {
	f, svc := newFakeAuth(t)
	id, err := svc.Verify(context.Background(), f.es256(map[string]any{"role": "anon", "exp": time.Now().Add(time.Hour).Unix()}))
	if err != nil {
		t.Fatal(err)
	}
	if id.Subject != "" || id.Role != "anon" {
		t.Fatalf("identity = %+v", id)
	}
}

func TestVerify_LegacySecretTokenIsVerifiedByTheAuthServer(t *testing.T) {
	f, svc := newFakeAuth(t)
	tok := hs256(valid("u-9", "authenticated"))

	id, err := svc.Verify(context.Background(), tok)
	if err != nil {
		t.Fatal(err)
	}
	if id.Subject != "u-9" || f.userCalls.Load() != 1 {
		t.Fatalf("identity %+v, Auth round trips %d (want 1)", id, f.userCalls.Load())
	}

	f.userStatus = 401
	_, err = svc.Verify(context.Background(), tok)
	if !errors.Is(err, apierr.ErrUnauthorized) {
		t.Fatalf("a token the Auth server refuses must be unauthorized, got %v", err)
	}
}

func TestVerify_RejectsUnacceptableTokens(t *testing.T) {
	f, svc := newFakeAuth(t)
	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)

	expired := valid("u-1", "authenticated")
	expired["exp"] = time.Now().Add(-time.Hour).Unix()
	noExp := valid("u-1", "authenticated")
	delete(noExp, "exp")

	tests := map[string]string{
		"empty":             "",
		"garbage":           "not-a-jwt",
		"two segments":      "a.b",
		"expired":           f.es256(expired),
		"no expiry":         f.es256(noExp),
		"signed by someone": f.sign(other, f.kid, valid("u-1", "authenticated")),
	}
	for name, tok := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := svc.Verify(context.Background(), tok)
			if !errors.Is(err, apierr.ErrUnauthorized) {
				t.Fatalf("want unauthorized, got %v", err)
			}
			if apierr.DetailOf(err) == "" || strings.Contains(apierr.DetailOf(err), "signature") {
				t.Fatalf("the client-facing detail must be generic, got %q", apierr.DetailOf(err))
			}
		})
	}
}

func TestVerify_AuthServerTroubleIsRetryableNotUnauthorized(t *testing.T) {
	f, svc := newFakeAuth(t)
	tok := hs256(valid("u-1", "authenticated"))

	for status, wantRateLimited := range map[int]bool{500: false, 502: false, 503: false, 429: true} {
		f.userStatus = status
		_, err := svc.Verify(context.Background(), tok)
		var unavailable *apierr.UnavailableError
		var limited *apierr.RateLimitedError
		switch {
		case wantRateLimited && !errors.As(err, &limited):
			t.Errorf("status %d: want rate limited, got %v", status, err)
		case !wantRateLimited && !errors.As(err, &unavailable):
			t.Errorf("status %d: want unavailable, got %v", status, err)
		}
		if errors.Is(err, apierr.ErrUnauthorized) {
			t.Errorf("status %d must not make a good token look invalid", status)
		}
	}
}

func TestVerify_UnreachableKeySetFailsClosedAsUnavailable(t *testing.T) {
	f, svc := newFakeAuth(t)
	f.jwksStatus = 503
	_, err := svc.Verify(context.Background(), f.es256(valid("u-1", "authenticated")))
	var unavailable *apierr.UnavailableError
	if !errors.As(err, &unavailable) || unavailable.RetryAfter != apierr.UnavailableRetrySeconds {
		t.Fatalf("want unavailable, got %v", err)
	}
}

func TestVerify_CancelledContextIsNotAnOutage(t *testing.T) {
	f, svc := newFakeAuth(t)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := svc.Verify(ctx, hs256(valid("u-1", "authenticated")))
	var unavailable *apierr.UnavailableError
	if err == nil || errors.As(err, &unavailable) {
		t.Fatalf("a cancelled request must not be reported as unavailability, got %v", err)
	}
	_ = f
}

func TestSignUp(t *testing.T) {
	f, svc := newFakeAuth(t)
	user, err := svc.SignUp(context.Background(), "new@example.test", "Passw0rd!", "Ada")
	if err != nil {
		t.Fatal(err)
	}
	if user.ID != "22222222-2222-4222-8222-222222222222" || user.Email != "new@example.test" {
		t.Fatalf("user = %+v", user)
	}
	if f.signupSeen["email"] != "new@example.test" || f.signupSeen["password"] != "Passw0rd!" {
		t.Fatalf("request = %v", f.signupSeen)
	}
	data, _ := f.signupSeen["data"].(map[string]any)
	if data["full_name"] != "Ada" {
		t.Fatalf("name must be stored as full_name user metadata, request = %v", f.signupSeen)
	}

	if _, err := svc.SignUp(context.Background(), "x@example.test", "pw", ""); err != nil {
		t.Fatal(err)
	}
	if _, has := f.signupSeen["data"]; has {
		t.Fatalf("no name, no metadata: %v", f.signupSeen)
	}
}

func TestSignUp_Failures(t *testing.T) {
	body := func(code string) string {
		return `{"code":"` + code + `","message":"upstream text that must not leak"}`
	}
	tests := []struct {
		name   string
		status int
		body   string
		check  func(error) bool
	}{
		{"already registered", 422, body("user_already_exists"), func(e error) bool { return errors.Is(e, apierr.ErrConflict) }},
		{"email exists", 422, body("email_exists"), func(e error) bool { return errors.Is(e, apierr.ErrConflict) }},
		{"weak password", 422, body("weak_password"), func(e error) bool { return errors.Is(e, apierr.ErrInvalid) }},
		{"bad email", 400, body("email_address_invalid"), func(e error) bool { return errors.Is(e, apierr.ErrInvalid) }},
		{"signups off", 422, body("signup_disabled"), func(e error) bool { return errors.Is(e, apierr.ErrForbidden) }},
		{"other rejection", 400, body("something_new"), func(e error) bool { return errors.Is(e, apierr.ErrInvalid) }},
		{"rate limited", 429, body("over_request_rate_limit"), func(e error) bool {
			var r *apierr.RateLimitedError
			return errors.As(e, &r) && r.RetryAfter == apierr.RateLimitedRetrySeconds
		}},
		{"auth down", 503, `{}`, func(e error) bool { var u *apierr.UnavailableError; return errors.As(e, &u) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f, svc := newFakeAuth(t)
			f.signupStatus, f.signupBody = tt.status, tt.body
			_, err := svc.SignUp(context.Background(), "a@b.c", "pw", "")
			if err == nil || !tt.check(err) {
				t.Fatalf("got %#v", err)
			}
			if d := apierr.DetailOf(err); strings.Contains(d, "upstream text") {
				t.Fatalf("upstream message leaked into the client detail: %q", d)
			}
		})
	}
}

func TestSignUp_EmptyEmailIsInvalidWithoutARequest(t *testing.T) {
	f, svc := newFakeAuth(t)
	_, err := svc.SignUp(context.Background(), "", "pw", "")
	if !errors.Is(err, apierr.ErrInvalid) {
		t.Fatalf("got %v", err)
	}
	if f.signupSeen != nil {
		t.Fatal("no request should have been sent")
	}
}
