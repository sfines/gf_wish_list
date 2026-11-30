// Package auth verifies Supabase-issued access tokens.
//
// Supabase signs user tokens with the project's JWT secret (HS256) or, for
// projects using asymmetric signing keys, with an ES256 key published at the
// project's JWKS endpoint. Both are supported so the service works with local
// development stacks and production regardless of which one a project uses.
package auth

import (
	"context"
	"crypto/ecdsa"
	"crypto/elliptic"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"math/big"
	"net/http"
	"sync"
	"time"

	"github.com/golang-jwt/jwt/v5"
)

// Claims are the verified fields the API needs. Raw is the full claims object
// as JSON, handed to Postgres as request.jwt.claims so auth.uid() works.
type Claims struct {
	Sub  string
	Role string
	Raw  []byte
}

// Verifier validates access tokens.
type Verifier struct {
	secret []byte
	keys   *jwksCache
}

// NewVerifier accepts HS256 tokens signed with secret (if non-empty) and ES256
// tokens whose key is published at jwksURL (if non-empty).
func NewVerifier(secret, jwksURL string) *Verifier {
	v := &Verifier{secret: []byte(secret)}
	if jwksURL != "" {
		v.keys = &jwksCache{url: jwksURL, client: &http.Client{Timeout: 5 * time.Second}}
	}
	return v
}

// Verify checks the signature and expiry and returns the claims.
func (v *Verifier) Verify(ctx context.Context, token string) (Claims, error) {
	methods := []string{}
	if len(v.secret) > 0 {
		methods = append(methods, "HS256")
	}
	if v.keys != nil {
		methods = append(methods, "ES256")
	}
	if len(methods) == 0 {
		return Claims{}, errors.New("no verification key configured")
	}
	parsed, err := jwt.Parse(token, func(t *jwt.Token) (any, error) {
		switch t.Method.Alg() {
		case "HS256":
			return v.secret, nil
		case "ES256":
			kid, _ := t.Header["kid"].(string)
			return v.keys.key(ctx, kid)
		}
		return nil, fmt.Errorf("unexpected signing method %q", t.Method.Alg())
	}, jwt.WithValidMethods(methods), jwt.WithExpirationRequired(), jwt.WithLeeway(5*time.Second))
	if err != nil {
		return Claims{}, err
	}
	mc, ok := parsed.Claims.(jwt.MapClaims)
	if !ok {
		return Claims{}, errors.New("unexpected claims type")
	}
	raw, err := json.Marshal(mc)
	if err != nil {
		return Claims{}, err
	}
	sub, _ := mc["sub"].(string)
	role, _ := mc["role"].(string)
	return Claims{Sub: sub, Role: role, Raw: raw}, nil
}

type jwksCache struct {
	url    string
	client *http.Client

	mu        sync.Mutex
	keys      map[string]*ecdsa.PublicKey
	fetchedAt time.Time
}

const (
	jwksTTL        = 10 * time.Minute
	jwksMinRefetch = 30 * time.Second
)

func (c *jwksCache) key(ctx context.Context, kid string) (*ecdsa.PublicKey, error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if k, ok := c.keys[kid]; ok && time.Since(c.fetchedAt) < jwksTTL {
		return k, nil
	}
	// Refetch on a miss or expiry, but never more often than jwksMinRefetch so
	// a flood of tokens with unknown kids cannot hammer the JWKS endpoint.
	if c.keys == nil || time.Since(c.fetchedAt) >= jwksMinRefetch {
		if err := c.fetch(ctx); err != nil {
			return nil, err
		}
	}
	if k, ok := c.keys[kid]; ok {
		return k, nil
	}
	return nil, fmt.Errorf("no signing key with kid %q", kid)
}

func (c *jwksCache) fetch(ctx context.Context) error {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.url, nil)
	if err != nil {
		return err
	}
	res, err := c.client.Do(req)
	if err != nil {
		return fmt.Errorf("fetching JWKS: %w", err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return fmt.Errorf("fetching JWKS: status %d", res.StatusCode)
	}
	var doc struct {
		Keys []struct {
			Kty string `json:"kty"`
			Crv string `json:"crv"`
			Kid string `json:"kid"`
			X   string `json:"x"`
			Y   string `json:"y"`
		} `json:"keys"`
	}
	if err := json.NewDecoder(res.Body).Decode(&doc); err != nil {
		return fmt.Errorf("decoding JWKS: %w", err)
	}
	keys := map[string]*ecdsa.PublicKey{}
	for _, k := range doc.Keys {
		if k.Kty != "EC" || k.Crv != "P-256" {
			continue
		}
		x, err1 := base64.RawURLEncoding.DecodeString(k.X)
		y, err2 := base64.RawURLEncoding.DecodeString(k.Y)
		if err1 != nil || err2 != nil {
			continue
		}
		keys[k.Kid] = &ecdsa.PublicKey{Curve: elliptic.P256(), X: new(big.Int).SetBytes(x), Y: new(big.Int).SetBytes(y)}
	}
	c.keys, c.fetchedAt = keys, time.Now()
	return nil
}
