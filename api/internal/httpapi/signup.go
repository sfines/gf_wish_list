package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/sfines/gf_wish_list/api/internal/problem"
	"github.com/sfines/gf_wish_list/api/internal/store"
)

const (
	defaultRateLimitRetry = 60
	unavailableRetry      = 30
)

// UpstreamError is Supabase Auth refusing or failing a sign-up.
type UpstreamError struct {
	Status     int    // HTTP status from Supabase Auth
	Code       string // its error_code, e.g. user_already_exists
	RetryAfter int    // seconds, from its Retry-After header if present
}

func (e *UpstreamError) Error() string { return fmt.Sprintf("auth upstream %d %s", e.Status, e.Code) }

// SupabaseAuth creates users through the Supabase Auth REST API.
type SupabaseAuth struct {
	BaseURL string
	AnonKey string
	Client  *http.Client
}

// SignUp registers a user and returns Supabase's response body.
func (a *SupabaseAuth) SignUp(ctx context.Context, email, password, name string) ([]byte, error) {
	body, _ := json.Marshal(map[string]any{"email": email, "password": password, "data": map[string]string{"full_name": name}})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, strings.TrimRight(a.BaseURL, "/")+"/auth/v1/signup", bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("apikey", a.AnonKey)
	client := a.Client
	if client == nil {
		client = &http.Client{Timeout: 10 * time.Second}
	}
	res, err := client.Do(req)
	if err != nil {
		return nil, &store.UnavailableError{RetryAfter: unavailableRetry, Err: err}
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(res.Body, 1<<20))
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return raw, nil
	}
	var e struct {
		ErrorCode string `json:"error_code"`
	}
	_ = json.Unmarshal(raw, &e)
	retry, _ := strconv.Atoi(res.Header.Get("Retry-After"))
	return nil, &UpstreamError{Status: res.StatusCode, Code: e.ErrorCode, RetryAfter: retry}
}

func (s *Server) signUp(w http.ResponseWriter, r *http.Request, _ params, _ *store.Caller) {
	obj, e := readObject(w, r)
	if e == nil {
		e = onlyFields(obj, "email", "password", "name")
	}
	var email, password string
	var name *string
	if e == nil {
		email, e = requiredName(obj, "email", 320)
	}
	if e == nil {
		password, e = requiredName(obj, "password", 1024)
	}
	if e == nil {
		name, _, e = stringField(obj, "name", maxName, true)
	}
	if e != nil {
		s.reject(w, r, e)
		return
	}
	out, err := s.Signer.SignUp(r.Context(), email, password, deref2(name))
	if err == nil {
		writeJSON(w, http.StatusCreated, out)
		return
	}
	var up *UpstreamError
	if !errors.As(err, &up) {
		s.fail(w, r, err)
		return
	}
	s.upstream(w, r, up)
}

func deref2(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// upstream maps a Supabase Auth failure to our own status and wording; its
// message text is never forwarded.
func (s *Server) upstream(w http.ResponseWriter, r *http.Request, up *UpstreamError) {
	switch {
	case up.Status == http.StatusTooManyRequests:
		retry := up.RetryAfter
		if retry <= 0 {
			retry = defaultRateLimitRetry
		}
		s.retryProblem(w, r, http.StatusTooManyRequests, problem.TypeRateLimited,
			"Too many sign-up attempts. Please try again later.", retry)
	case up.Code == "user_already_exists" || up.Code == "email_exists":
		s.problem(w, r, http.StatusConflict, "An account with this email address already exists.")
	case up.Code == "weak_password":
		s.problem(w, r, http.StatusUnprocessableEntity, "The password does not meet the requirements.")
	case up.Code == "validation_failed" || up.Code == "email_address_invalid":
		s.problem(w, r, http.StatusUnprocessableEntity, "The email address is not valid.")
	case up.Status >= 500:
		s.Log.Warn("auth upstream failure", "request_id", requestID(r.Context()), "status", up.Status, "code", up.Code)
		s.retryProblem(w, r, http.StatusServiceUnavailable, problem.TypeUnavailable,
			"The service is temporarily unavailable. Please try again shortly.", unavailableRetry)
	case up.Status >= 400:
		s.problem(w, r, http.StatusUnprocessableEntity, "The sign-up details were rejected.")
	default:
		s.fail(w, r, up)
	}
}
