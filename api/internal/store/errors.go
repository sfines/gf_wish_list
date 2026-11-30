package store

import (
	"context"
	"errors"
	"io"
	"net"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
)

// retryAfterSeconds is how long clients are told to wait when the database is
// temporarily unavailable.
const retryAfterSeconds = 30

// mapErr turns a database error into one of the package's errors. Unknown
// errors are returned unchanged and become a generic 500 at the HTTP layer;
// their text is only ever logged.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if errors.Is(err, context.Canceled) {
		return err
	}
	var pe *pgconn.PgError
	if errors.As(err, &pe) {
		switch {
		case pe.Code == "42501": // insufficient_privilege, includes RLS violations
			return ErrForbidden
		case pe.Code == "23505": // unique_violation
			return ErrConflict
		case pe.Code == "23503", pe.Code == "22P02": // foreign_key_violation, bad uuid text
			return ErrNotFound
		case pe.Code == "23502", pe.Code == "23514", pe.Code == "22001": // not null, check, too long
			return &InvalidError{Msg: pe.ColumnName}
		case strings.HasPrefix(pe.Code, "08"), // connection exception
			pe.Code == "57P03", // cannot_connect_now
			pe.Code == "53300", // too_many_connections
			pe.Code == "40001", // serialization_failure
			pe.Code == "40P01": // deadlock_detected
			return &UnavailableError{RetryAfter: retryAfterSeconds, Err: err}
		}
		return err
	}
	var ne net.Error
	var ce *pgconn.ConnectError
	if errors.As(err, &ce) || errors.As(err, &ne) || errors.Is(err, context.DeadlineExceeded) ||
		errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF) || pgconn.Timeout(err) {
		return &UnavailableError{RetryAfter: retryAfterSeconds, Err: err}
	}
	return err
}
