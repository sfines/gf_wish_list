package store

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

func TestMapErr(t *testing.T) {
	pg := func(code string) error { return &pgconn.PgError{Code: code} }
	tests := []struct {
		name string
		in   error
		want func(error) bool
	}{
		{"nil", nil, func(e error) bool { return e == nil }},
		{"no rows", pgx.ErrNoRows, func(e error) bool { return errors.Is(e, ErrNotFound) }},
		{"wrapped no rows", fmt.Errorf("x: %w", pgx.ErrNoRows), func(e error) bool { return errors.Is(e, ErrNotFound) }},
		{"rls violation", pg("42501"), func(e error) bool { return errors.Is(e, ErrForbidden) }},
		{"unique violation", pg("23505"), func(e error) bool { return errors.Is(e, ErrConflict) }},
		{"fk violation", pg("23503"), func(e error) bool { return errors.Is(e, ErrNotFound) }},
		{"bad uuid text", pg("22P02"), func(e error) bool { return errors.Is(e, ErrNotFound) }},
		{"not null", pg("23502"), func(e error) bool { var ie *InvalidError; return errors.As(e, &ie) }},
		{"connection exception", pg("08006"), isUnavailable},
		{"cannot connect now", pg("57P03"), isUnavailable},
		{"too many connections", pg("53300"), isUnavailable},
		{"serialization failure", pg("40001"), isUnavailable},
		{"deadlock", pg("40P01"), isUnavailable},
		{"connect error", &pgconn.ConnectError{}, isUnavailable},
		{"net error", &net.OpError{Op: "dial"}, isUnavailable},
		{"deadline", context.DeadlineExceeded, isUnavailable},
		{"unexpected eof", io.ErrUnexpectedEOF, isUnavailable},
		{"canceled is not unavailable", context.Canceled, func(e error) bool { return errors.Is(e, context.Canceled) && !isUnavailable(e) }},
		{"unknown db error is passed through", pg("XX000"), func(e error) bool { var pe *pgconn.PgError; return errors.As(e, &pe) && !isUnavailable(e) }},
		{"unknown error is passed through", errors.New("boom"), func(e error) bool { return e != nil && !isUnavailable(e) && !errors.Is(e, ErrNotFound) }},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := mapErr(tt.in)
			if !tt.want(got) {
				t.Fatalf("mapErr(%v) = %#v", tt.in, got)
			}
		})
	}
}

func isUnavailable(e error) bool {
	var ue *UnavailableError
	return errors.As(e, &ue) && ue.RetryAfter == retryAfterSeconds
}

func TestSetClauseRejectsUnknownAndEmpty(t *testing.T) {
	if _, _, err := setClause(Patch{"share_token": "x"}, wishlistFields, 2); err == nil {
		t.Fatal("share_token must not be updatable")
	}
	if _, _, err := setClause(Patch{}, wishlistFields, 2); err == nil {
		t.Fatal("empty patch must be rejected")
	}
	set, args, err := setClause(Patch{"name": "n", "description": nil}, wishlistFields, 2)
	if err != nil || set != "description = $2, name = $3" || len(args) != 2 || args[0] != nil || args[1] != "n" {
		t.Fatalf("set=%q args=%v err=%v", set, args, err)
	}
}
