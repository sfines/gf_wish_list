// Package auth adapts the Supabase Go SDK's Auth client to what the API needs:
// verifying a caller's access token and registering users. SDK failures are
// translated to the kinds in package apierr; their text is never forwarded to
// clients.
package auth

import (
	"context"
	"errors"
	"fmt"

	sdk "github.com/supabase/supabase-go/auth"
	"github.com/supabase/supabase-go/auth/signup"

	"github.com/sfines/gf_wish_list/api/internal/apierr"
)

// Identity is who a verified token belongs to.
type Identity struct {
	Subject string // user id; empty for the anonymous key
	Role    string // "authenticated", "anon", ...
}

// NewUser is the account a sign-up created.
type NewUser struct {
	ID    string
	Email string
}

// Service wraps one SDK Auth client. The client caches the project's signing
// keys, so create one Service and share it.
type Service struct{ client *sdk.Client }

// New returns a Service backed by client.
func New(client *sdk.Client) *Service { return &Service{client: client} }

// Verify checks token's signature and expiry. Tokens signed with one of the
// project's asymmetric keys are verified locally against its published JWKS;
// tokens signed with the legacy shared secret are verified by the Auth server,
// which costs a round trip per call. It reports apierr.ErrUnauthorized for a
// token that is not acceptable, and an unavailability error when verification
// could not be completed.
func (s *Service) Verify(ctx context.Context, token string) (Identity, error) {
	result, err := s.client.GetClaims(ctx, token)
	if err != nil {
		return Identity{}, classifyVerify(err)
	}
	claims := result.Claims()
	return Identity{Subject: claims.Subject(), Role: claims.Role()}, nil
}

func classifyVerify(err error) error {
	for _, bad := range []error{
		sdk.ErrMissingJWT, sdk.ErrMalformedJWT, sdk.ErrExpiredJWT, sdk.ErrNotYetValidJWT, sdk.ErrInvalidSignature,
	} {
		if errors.Is(err, bad) {
			return apierr.Detail(apierr.ErrUnauthorized, "The access token is invalid or has expired.", err)
		}
	}
	var rejection *sdk.Error
	if errors.As(err, &rejection) {
		if transient := apierr.Transient(rejection.HTTPStatus, err); transient != nil {
			return transient
		}
		if rejection.HTTPStatus >= 500 {
			return &apierr.UnavailableError{RetryAfter: apierr.UnavailableRetrySeconds, Err: err}
		}
		// The Auth server looked at the token and refused it.
		return apierr.Detail(apierr.ErrUnauthorized, "The access token is invalid or has expired.", err)
	}
	if transport := apierr.Transport(err); transport != nil {
		return transport
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	// Anything else means verification could not be completed (for example the
	// key set could not be fetched). Fail closed, and tell the client to retry.
	return &apierr.UnavailableError{RetryAfter: apierr.UnavailableRetrySeconds, Err: fmt.Errorf("verifying token: %w", err)}
}

// SignUp registers an account with email and password, recording name as the
// user's full name. Supabase decides whether the account needs confirming; no
// session or token is returned to the caller.
func (s *Service) SignUp(ctx context.Context, email, password, name string) (NewUser, error) {
	var options []signup.EmailOption
	if name != "" {
		options = append(options, signup.WithUserMetadata(map[string]any{"full_name": name}))
	}
	result, err := s.client.SignUpByEmail(ctx, email, password, options...)
	if err != nil {
		return NewUser{}, classifySignUp(err)
	}
	user := result.User()
	if user == nil {
		return NewUser{}, errors.New("sign-up returned no user")
	}
	return NewUser{ID: user.ID(), Email: user.Email()}, nil
}

func classifySignUp(err error) error {
	if errors.Is(err, sdk.ErrMissingEmailOrPhone) {
		return apierr.Detail(apierr.ErrInvalid, `"email" is required.`, err)
	}
	var rejection *sdk.Error
	if errors.As(err, &rejection) {
		if transient := apierr.Transient(rejection.HTTPStatus, err); transient != nil {
			return transient
		}
		switch rejection.Code {
		case "user_already_exists", "email_exists":
			return apierr.Detail(apierr.ErrConflict, "An account with this email address already exists.", err)
		case "weak_password":
			return apierr.Detail(apierr.ErrInvalid, "The password does not meet the requirements.", err)
		case "email_address_invalid", "validation_failed":
			return apierr.Detail(apierr.ErrInvalid, "The email address is not valid.", err)
		case "signup_disabled":
			return apierr.Detail(apierr.ErrForbidden, "Sign-ups are currently disabled.", err)
		}
		if rejection.HTTPStatus >= 500 {
			return err // an unexpected failure of the Auth server: logged, answered 500
		}
		return apierr.Detail(apierr.ErrInvalid, "The sign-up details were rejected.", err)
	}
	if transport := apierr.Transport(err); transport != nil {
		return transport
	}
	return err
}
