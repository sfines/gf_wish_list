// Package store is the data layer. PgStore talks to Supabase Postgres directly
// and runs every request as the caller's database role with their JWT claims
// set, so the row-level security policies in supabase/migrations decide what a
// caller may see and change.
package store

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
)

// Caller is an authenticated user. A nil *Caller means an anonymous visitor.
type Caller struct {
	ID     string
	Claims []byte // verified JWT claims as JSON
}

// Sentinel errors the HTTP layer maps to status codes.
var (
	ErrNotFound  = errors.New("not found")
	ErrForbidden = errors.New("forbidden")
	ErrConflict  = errors.New("conflict")
)

// InvalidError is a value the database rejected as invalid input.
type InvalidError struct{ Msg string }

func (e *InvalidError) Error() string { return "invalid input: " + e.Msg }

// UnavailableError means the data layer is temporarily unreachable; clients
// should retry after RetryAfter seconds.
type UnavailableError struct {
	RetryAfter int
	Err        error
}

func (e *UnavailableError) Error() string { return fmt.Sprintf("unavailable: %v", e.Err) }
func (e *UnavailableError) Unwrap() error { return e.Err }

// NewWishlist is the input to CreateWishlist.
type NewWishlist struct {
	Name        string
	Description *string
	ShareToken  string
}

// NewItem is the input to AddItem.
type NewItem struct {
	Title       string
	URL         *string
	Description *string
	ImageURL    *string
	ImageURLs   []string
}

// Patch holds the columns to change. Keys are checked against a whitelist in
// the store as well as in the HTTP layer; a nil value stores NULL.
type Patch map[string]any

// Store is everything the HTTP layer needs. Methods return ready-to-send JSON
// so the response shapes are defined once, in SQL.
type Store interface {
	ListWishlists(ctx context.Context, c Caller) (json.RawMessage, error)
	CreateWishlist(ctx context.Context, c Caller, in NewWishlist) (json.RawMessage, error)
	GetWishlist(ctx context.Context, c Caller, id string) (json.RawMessage, error)
	GetSharedWishlist(ctx context.Context, token string) (json.RawMessage, error)
	UpdateWishlist(ctx context.Context, c Caller, id string, p Patch) (json.RawMessage, error)
	DeleteWishlist(ctx context.Context, c Caller, id string) error

	AddItem(ctx context.Context, c Caller, wishlistID string, in NewItem) (json.RawMessage, error)
	UpdateItem(ctx context.Context, c Caller, wishlistID, itemID string, p Patch) (json.RawMessage, error)
	DeleteItem(ctx context.Context, c Caller, wishlistID, itemID string) error
	SetClaimed(ctx context.Context, wishlistID, itemID string, claimed bool) (json.RawMessage, error)

	Follow(ctx context.Context, c Caller, wishlistID string) error
	Unfollow(ctx context.Context, c Caller, wishlistID string) error
	IsFollowing(ctx context.Context, c Caller, wishlistID string) (bool, error)
}
