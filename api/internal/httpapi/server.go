// Package httpapi is the HTTP layer: routing, request validation, response
// conventions (status codes, problem details, CORS) and authentication. It
// holds no SQL; data access goes through store.Store.
package httpapi

import (
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"sort"
	"strings"

	"github.com/sfines/gf_wish_list/api/internal/auth"
	"github.com/sfines/gf_wish_list/api/internal/problem"
	"github.com/sfines/gf_wish_list/api/internal/store"
)

// TokenVerifier validates a bearer token.
type TokenVerifier interface {
	Verify(ctx context.Context, token string) (auth.Claims, error)
}

// Signer creates accounts (Supabase Auth).
type Signer interface {
	SignUp(ctx context.Context, email, password, name string) ([]byte, error)
}

// Server wires the dependencies of the API.
type Server struct {
	Store    store.Store
	Verifier TokenVerifier
	Signer   Signer
	Log      *slog.Logger
}

type params map[string]string

type handler func(w http.ResponseWriter, r *http.Request, p params, c *store.Caller)

// route is one method on one path. user routes need a verified user token;
// the others are public and run as an anonymous visitor.
type route struct {
	h    handler
	user bool
}

type methods map[string]route

const (
	allowedMethods = "GET, POST, PUT, PATCH, DELETE, OPTIONS"
	allowedHeaders = "authorization, x-client-info, apikey, content-type"
	exposedHeaders = "Retry-After, Location"
)

// Handler returns the full HTTP handler with middleware applied.
func (s *Server) Handler() http.Handler {
	return s.recoverer(s.withRequest(http.HandlerFunc(s.serve)))
}

// segments splits /a/b/c into [a b c]. Any empty segment (a trailing or double
// slash) makes the path match nothing, so URLs are canonical.
func segments(path string) []string {
	if path == "/" || path == "" {
		return nil
	}
	return strings.Split(strings.TrimPrefix(path, "/"), "/")
}

// match maps a path to its methods and path parameters. A hand-written
// matcher instead of http.ServeMux because /wishlists/shared/{token} and
// /wishlists/{id}/items overlap on /wishlists/shared/items, which ServeMux
// refuses to register.
func (s *Server) match(segs []string) (methods, params) {
	n := len(segs)
	switch {
	case n == 1 && segs[0] == "healthz":
		return methods{"GET": {h: s.healthz}}, nil
	case n == 1 && segs[0] == "signup":
		return methods{"POST": {h: s.signUp}}, nil
	case n == 1 && segs[0] == "wishlists":
		return methods{"GET": {h: s.listWishlists, user: true}, "POST": {h: s.createWishlist, user: true}}, nil
	case n == 3 && segs[0] == "wishlists" && segs[1] == "shared":
		return methods{"GET": {h: s.getShared}}, params{"token": segs[2]}
	case n == 2 && segs[0] == "wishlists":
		return methods{
			"GET":    {h: s.getWishlist, user: true},
			"PATCH":  {h: s.updateWishlist, user: true},
			"DELETE": {h: s.deleteWishlist, user: true},
		}, params{"id": segs[1]}
	case n == 3 && segs[0] == "wishlists" && segs[2] == "items":
		return methods{"POST": {h: s.addItem, user: true}}, params{"id": segs[1]}
	case n == 3 && segs[0] == "wishlists" && segs[2] == "follow":
		return methods{
			"GET":    {h: s.followStatus, user: true},
			"PUT":    {h: s.follow, user: true},
			"DELETE": {h: s.unfollow, user: true},
		}, params{"id": segs[1]}
	case n == 4 && segs[0] == "wishlists" && segs[2] == "items":
		return methods{
			"PATCH":  {h: s.updateItem, user: true},
			"DELETE": {h: s.deleteItem, user: true},
		}, params{"id": segs[1], "itemId": segs[3]}
	case n == 5 && segs[0] == "wishlists" && segs[2] == "items" && segs[4] == "claim":
		return methods{
			"PUT":    {h: s.claim(true)},
			"DELETE": {h: s.claim(false)},
		}, params{"id": segs[1], "itemId": segs[3]}
	}
	return nil, nil
}

func (s *Server) serve(w http.ResponseWriter, r *http.Request) {
	m, p := s.match(segments(r.URL.Path))
	if m == nil {
		s.problem(w, r, http.StatusNotFound, "The requested path does not exist.")
		return
	}
	rt, ok := m[r.Method]
	if !ok {
		allow := make([]string, 0, len(m))
		for method := range m {
			allow = append(allow, method)
		}
		sort.Strings(allow)
		w.Header().Set("Allow", strings.Join(allow, ", "))
		s.problem(w, r, http.StatusMethodNotAllowed, fmt.Sprintf("%s is not supported here; use %s.", r.Method, strings.Join(allow, ", ")))
		return
	}
	var caller *store.Caller
	if rt.user {
		c, ok := s.authenticate(w, r)
		if !ok {
			return
		}
		caller = &c
	}
	rt.h(w, r, p, caller)
}

// authenticate verifies the bearer token and requires a signed-in user (not
// the anonymous key, which carries the anon role and no subject).
func (s *Server) authenticate(w http.ResponseWriter, r *http.Request) (store.Caller, bool) {
	fail := func(detail string) (store.Caller, bool) {
		w.Header().Set("WWW-Authenticate", `Bearer realm="wishlist"`)
		s.problem(w, r, http.StatusUnauthorized, detail)
		return store.Caller{}, false
	}
	scheme, token, found := strings.Cut(r.Header.Get("Authorization"), " ")
	if !found || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(token) == "" {
		return fail("Authentication is required.")
	}
	claims, err := s.Verifier.Verify(r.Context(), strings.TrimSpace(token))
	if err != nil {
		s.Log.Info("token rejected", "request_id", requestID(r.Context()), "error", err)
		return fail("The access token is invalid or has expired.")
	}
	if claims.Sub == "" || claims.Role != "authenticated" {
		return fail("A signed-in user is required.")
	}
	return store.Caller{ID: claims.Sub, Claims: claims.Raw}, true
}

// ---- request context and middleware ------------------------------------------

type ctxKey struct{}

func requestID(ctx context.Context) string { id, _ := ctx.Value(ctxKey{}).(string); return id }

func newUUID() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

type statusRecorder struct {
	http.ResponseWriter
	status int
}

func (r *statusRecorder) WriteHeader(code int) { r.status = code; r.ResponseWriter.WriteHeader(code) }

// withRequest assigns the request id (the problem `instance`), applies CORS and
// cache headers, answers preflights and logs each request.
func (s *Server) withRequest(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := newUUID()
		r = r.WithContext(context.WithValue(r.Context(), ctxKey{}, id))
		h := w.Header()
		h.Set("X-Request-Id", id)
		h.Set("Access-Control-Allow-Origin", "*")
		h.Set("Access-Control-Allow-Methods", allowedMethods)
		h.Set("Access-Control-Allow-Headers", allowedHeaders)
		h.Set("Access-Control-Expose-Headers", exposedHeaders)
		if r.Method == http.MethodOptions {
			h.Set("Access-Control-Max-Age", "86400")
			w.WriteHeader(http.StatusNoContent)
			return
		}
		h.Set("Cache-Control", "no-store")
		rec := &statusRecorder{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(rec, r)
		s.Log.Info("request", "request_id", id, "method", r.Method, "path", r.URL.Path, "status", rec.status)
	})
}

func (s *Server) recoverer(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		defer func() {
			if v := recover(); v != nil {
				s.Log.Error("panic", "request_id", requestID(r.Context()), "panic", fmt.Sprint(v))
				// Headers may already be sent; this is best effort.
				s.problem(w, r, http.StatusInternalServerError, "An unexpected error occurred.")
			}
		}()
		next.ServeHTTP(w, r)
	})
}

// ---- error responses -------------------------------------------------------------

func (s *Server) problem(w http.ResponseWriter, r *http.Request, status int, detail string) {
	problem.Write(w, problem.Problem{Status: status, Detail: detail, Instance: "urn:uuid:" + requestID(r.Context())})
}

func (s *Server) retryProblem(w http.ResponseWriter, r *http.Request, status int, typ, detail string, retryAfter int) {
	problem.Write(w, problem.Problem{Type: typ, Status: status, Detail: detail,
		Instance: "urn:uuid:" + requestID(r.Context()), RetryAfter: retryAfter})
}

// fail maps a store error to a response. Anything unrecognised is logged with
// the request id (the problem's `instance`) and returned as a generic 500, so
// internal text never reaches the client.
func (s *Server) fail(w http.ResponseWriter, r *http.Request, err error) {
	var invalid *store.InvalidError
	var unavailable *store.UnavailableError
	switch {
	case errors.Is(err, store.ErrNotFound):
		s.problem(w, r, http.StatusNotFound, "The requested resource was not found.")
	case errors.Is(err, store.ErrForbidden):
		s.problem(w, r, http.StatusForbidden, "You do not have permission to change this resource.")
	case errors.Is(err, store.ErrConflict):
		s.problem(w, r, http.StatusConflict, "The request conflicts with the current state of the resource.")
	case errors.As(err, &invalid):
		s.problem(w, r, http.StatusUnprocessableEntity, "The request contains a value that is not allowed.")
	case errors.As(err, &unavailable):
		s.Log.Warn("data layer unavailable", "request_id", requestID(r.Context()), "error", unavailable.Err)
		s.retryProblem(w, r, http.StatusServiceUnavailable, problem.TypeUnavailable,
			"The service is temporarily unavailable. Please try again shortly.", unavailable.RetryAfter)
	case errors.Is(err, context.Canceled):
		// The client went away; there is nobody to answer.
	default:
		s.Log.Error("internal error", "request_id", requestID(r.Context()), "error", err)
		s.problem(w, r, http.StatusInternalServerError, "An unexpected error occurred.")
	}
}
