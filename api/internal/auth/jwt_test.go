package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"crypto/rand"
	"encoding/base64"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

const secret = "test-secret-with-at-least-32-characters!!"

func hsToken(t *testing.T, key string, claims jwt.MapClaims) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString([]byte(key))
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func valid() jwt.MapClaims {
	return jwt.MapClaims{"sub": "u-1", "role": "authenticated", "exp": time.Now().Add(time.Hour).Unix()}
}

func TestVerify_ValidHS256(t *testing.T) {
	c, err := NewVerifier(secret, "").Verify(context.Background(), hsToken(t, secret, valid()))
	if err != nil {
		t.Fatal(err)
	}
	if c.Sub != "u-1" || c.Role != "authenticated" {
		t.Fatalf("claims = %+v", c)
	}
	var raw map[string]any
	if err := json.Unmarshal(c.Raw, &raw); err != nil || raw["sub"] != "u-1" {
		t.Fatalf("Raw claims not usable as request.jwt.claims: %s (%v)", c.Raw, err)
	}
}

func TestVerify_Rejects(t *testing.T) {
	expired := valid()
	expired["exp"] = time.Now().Add(-time.Hour).Unix()
	noExp := jwt.MapClaims{"sub": "u-1", "role": "authenticated"}

	tests := map[string]string{
		"expired":   hsToken(t, secret, expired),
		"forged":    hsToken(t, "another-secret-with-32-characters!!!!", valid()),
		"no expiry": hsToken(t, secret, noExp),
		"garbage":   "not-a-jwt",
		"empty":     "",
		"alg none":  mustNone(t),
	}
	v := NewVerifier(secret, "")
	for name, tok := range tests {
		if _, err := v.Verify(context.Background(), tok); err == nil {
			t.Errorf("%s: token was accepted", name)
		}
	}
}

func mustNone(t *testing.T) string {
	t.Helper()
	s, err := jwt.NewWithClaims(jwt.SigningMethodNone, valid()).SignedString(jwt.UnsafeAllowNoneSignatureType)
	if err != nil {
		t.Fatal(err)
	}
	return s
}

func TestVerify_ES256ViaJWKS(t *testing.T) {
	priv, err := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	enc := func(b []byte) string { return base64.RawURLEncoding.EncodeToString(b) }
	fetches := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		fetches++
		_ = json.NewEncoder(w).Encode(map[string]any{"keys": []map[string]string{{
			"kty": "EC", "crv": "P-256", "kid": "k1", "x": enc(priv.X.Bytes()), "y": enc(priv.Y.Bytes()),
		}}})
	}))
	defer srv.Close()

	tok := jwt.NewWithClaims(jwt.SigningMethodES256, valid())
	tok.Header["kid"] = "k1"
	signed, err := tok.SignedString(priv)
	if err != nil {
		t.Fatal(err)
	}
	v := NewVerifier("", srv.URL)
	for i := 0; i < 3; i++ {
		if c, err := v.Verify(context.Background(), signed); err != nil || c.Sub != "u-1" {
			t.Fatalf("verify #%d: %v %+v", i, err, c)
		}
	}
	if fetches != 1 {
		t.Fatalf("JWKS fetched %d times, want 1 (cached)", fetches)
	}

	other, _ := ecdsa.GenerateKey(elliptic.P256(), rand.Reader)
	bad := jwt.NewWithClaims(jwt.SigningMethodES256, valid())
	bad.Header["kid"] = "k1"
	forged, _ := bad.SignedString(other)
	if _, err := v.Verify(context.Background(), forged); err == nil {
		t.Fatal("token signed by a different key was accepted")
	}
	// An ES256 token must not verify when only a shared secret is configured.
	if _, err := NewVerifier(secret, "").Verify(context.Background(), signed); err == nil {
		t.Fatal("ES256 token accepted without a JWKS")
	}
}
