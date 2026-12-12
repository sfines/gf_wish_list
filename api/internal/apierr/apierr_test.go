package apierr

import (
	"errors"
	"io"
	"testing"
)

func TestDetail(t *testing.T) {
	cause := errors.New("secret upstream text")
	err := Detail(ErrConflict, "An account with this email address already exists.", cause)

	if !errors.Is(err, ErrConflict) {
		t.Fatal("must match its kind")
	}
	if !errors.Is(err, cause) {
		t.Fatal("must match its cause so it can be logged and inspected")
	}
	if errors.Is(err, ErrNotFound) {
		t.Fatal("must not match other kinds")
	}
	if got := DetailOf(err); got != "An account with this email address already exists." {
		t.Fatalf("DetailOf = %q", got)
	}
	if DetailOf(ErrConflict) != "" || DetailOf(io.EOF) != "" {
		t.Fatal("an error without Detail has no detail")
	}
	if Detail(ErrNotFound, "x", nil).Error() == "" {
		t.Fatal("Error() must work without a cause")
	}
}
