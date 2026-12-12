// Package store is the data layer. Postgrest implements it with the Supabase Go
// SDK's database client, sending every request with the caller's access token
// so Postgres runs it as that user and the row-level security policies in
// supabase/migrations decide what the caller may see and change.
package store

import (
	"context"
	"encoding/json"
)

// Caller is an authenticated user: their id and the verified access token the
// database will act on their behalf with. The zero value is not a caller; pass
// no caller (or use the anonymous methods) for visitors.
type Caller struct {
	ID    string
	Token string
}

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

// Patch holds the columns to change; a nil value stores NULL. The keys are
// checked against a whitelist by the HTTP layer.
type Patch map[string]any

// Store is everything the HTTP layer needs. Methods return ready-to-send JSON
// so each response shape is defined once, next to the query that produces it.
// Failures are reported with the kinds in package apierr.
type Store interface {
	ListWishlists(ctx context.Context, c Caller) (json.RawMessage, error)
	CreateWishlist(ctx context.Context, c Caller, in NewWishlist) (json.RawMessage, error)
	GetWishlist(ctx context.Context, c Caller, id string) (json.RawMessage, error)
	GetSharedWishlist(ctx context.Context, token string) (json.RawMessage, error)
	UpdateWishlist(ctx context.Context, c Caller, id string, p Patch) (json.RawMessage, error)
	DeleteWishlist(ctx context.Context, c Caller, id string) error
	EnsureShareToken(ctx context.Context, c Caller, id, token string) (json.RawMessage, error)

	AddItem(ctx context.Context, c Caller, wishlistID string, in NewItem) (json.RawMessage, error)
	UpdateItem(ctx context.Context, c Caller, wishlistID, itemID string, p Patch) (json.RawMessage, error)
	DeleteItem(ctx context.Context, c Caller, wishlistID, itemID string) error
	SetClaimed(ctx context.Context, wishlistID, itemID string, claimed bool) (json.RawMessage, error)

	Follow(ctx context.Context, c Caller, wishlistID string) error
	Unfollow(ctx context.Context, c Caller, wishlistID string) error
	IsFollowing(ctx context.Context, c Caller, wishlistID string) (bool, error)
}
