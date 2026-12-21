package store

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"slices"

	"github.com/supabase/supabase-go/postgrest"

	"github.com/sfines/gf_wish_list/api/internal/apierr"
)

// Postgrest implements Store on the Supabase SDK's database client.
type Postgrest struct{ db *postgrest.Client }

// NewPostgrest returns a Store that queries through db. db must hold the
// project's publishable key (never the secret key, which bypasses row-level
// security); per-caller access is layered on with the caller's token.
func NewPostgrest(db *postgrest.Client) *Postgrest { return &Postgrest{db: db} }

var _ Store = (*Postgrest)(nil)

// as derives a client that acts as the caller. It is a cheap copy that shares
// the connection pool.
func (s *Postgrest) as(c Caller) *postgrest.Client {
	return s.db.WithAccessTokenProvider(func(context.Context) (string, error) { return c.Token, nil })
}

// ---- row shapes ---------------------------------------------------------------
//
// These define the JSON the API returns. created_at stays a string so the
// database's own formatting passes through untouched.

type itemRow struct {
	ID          string   `json:"id"`
	WishlistID  string   `json:"wishlist_id"`
	Title       string   `json:"title"`
	Description *string  `json:"description"`
	URL         *string  `json:"url"`
	ImageURL    *string  `json:"image_url"`
	ImageURLs   []string `json:"image_urls"`
	// ImagePath is internal: the httpapi layer replaces it with a signed
	// image_url and never sends it to a client.
	ImagePath *string `json:"image_path"`
	Claimed   bool    `json:"claimed"`
	CreatedAt string  `json:"created_at"`
}

type itemImageRow struct {
	ImagePath *string `json:"image_path"`
	ImageURL  *string `json:"image_url"`
	Claimed   bool    `json:"claimed"`
}

type imagePathRow struct {
	ImagePath *string `json:"image_path"`
}

type wishlistRow struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	Name        string    `json:"name"`
	Description *string   `json:"description"`
	ShareToken  *string   `json:"share_token"`
	CreatedAt   string    `json:"created_at"`
	Items       []itemRow `json:"items"`
}

// tidy makes Items a non-nil, stably ordered list: oldest first.
func (w *wishlistRow) tidy() {
	if w.Items == nil {
		w.Items = []itemRow{}
	}
	slices.SortStableFunc(w.Items, func(a, b itemRow) int {
		return cmp.Or(cmp.Compare(a.CreatedAt, b.CreatedAt), cmp.Compare(a.ID, b.ID))
	})
}

type followedRow struct {
	Wishlist *wishlistRow `json:"wishlists"`
}

type idRow struct {
	ID string `json:"id"`
}

const withItems = "*, items(*)"

func marshal(v any) (json.RawMessage, error) { return json.Marshal(v) }

// ---- error mapping ---------------------------------------------------------------

// mapErr translates an SDK failure to the kinds in package apierr. Postgres
// error codes reach us on *postgrest.Error.Code, either PostgREST's own PGRSTnnn
// or the SQLSTATE of the failing statement.
func mapErr(err error) error {
	if err == nil {
		return nil
	}
	if errors.Is(err, postgrest.ErrNoRows) {
		return apierr.ErrNotFound
	}
	var pe *postgrest.Error
	if errors.As(err, &pe) {
		if transient := apierr.Transient(pe.HTTPStatus, err); transient != nil {
			return transient
		}
		switch {
		case pe.HTTPStatus == 401:
			// PostgREST rejected the token (for example it expired after we verified it).
			return apierr.Detail(apierr.ErrUnauthorized, "The access token is invalid or has expired.", err)
		case pe.Code == "42501", pe.HTTPStatus == 403: // insufficient_privilege: includes row-level security
			return apierr.Detail(apierr.ErrForbidden, "", err)
		case pe.Code == "23505": // unique_violation
			return apierr.Detail(apierr.ErrConflict, "", err)
		case pe.Code == "23503", pe.Code == "22P02": // foreign_key_violation, malformed uuid
			return apierr.Detail(apierr.ErrNotFound, "", err)
		case pe.Code == "23502", pe.Code == "23514", pe.Code == "22001": // not null, check, too long
			return apierr.Detail(apierr.ErrInvalid, "", err)
		}
		return err
	}
	if transport := apierr.Transport(err); transport != nil {
		return transport
	}
	return err
}

// ---- wishlists --------------------------------------------------------------------

func (s *Postgrest) ListWishlists(ctx context.Context, c Caller) (json.RawMessage, error) {
	db := s.as(c)
	owned, _, err := postgrest.Collect(ctx, db,
		postgrest.From[wishlistRow]("wishlists").Select(withItems).Eq("user_id", c.ID).
			Order("created_at").Descending().Order("id"))
	if err != nil {
		return nil, mapErr(err)
	}
	followed, _, err := postgrest.Collect(ctx, db,
		postgrest.From[followedRow]("wishlist_followers").Select("created_at, wishlists("+withItems+")").Eq("user_id", c.ID).
			Order("created_at").Descending().Order("id"))
	if err != nil {
		return nil, mapErr(err)
	}

	out := struct {
		Wishlists []wishlistRow `json:"wishlists"`
		Following []wishlistRow `json:"following"`
	}{Wishlists: owned, Following: []wishlistRow{}}
	if out.Wishlists == nil {
		out.Wishlists = []wishlistRow{}
	}
	for i := range out.Wishlists {
		out.Wishlists[i].tidy()
	}
	for _, f := range followed {
		if f.Wishlist == nil { // no longer visible to this user
			continue
		}
		f.Wishlist.tidy()
		out.Following = append(out.Following, *f.Wishlist)
	}
	return marshal(out)
}

func (s *Postgrest) CreateWishlist(ctx context.Context, c Caller, in NewWishlist) (json.RawMessage, error) {
	payload, err := marshal(map[string]any{
		"user_id": c.ID, "name": in.Name, "description": in.Description, "share_token": in.ShareToken,
	})
	if err != nil {
		return nil, err
	}
	raw, _, err := postgrest.CollectSingle(ctx, s.as(c), postgrest.From[json.RawMessage]("wishlists").Insert(payload))
	if err != nil {
		return nil, mapErr(err)
	}
	var row wishlistRow
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	row.tidy()
	return marshal(row)
}

func (s *Postgrest) GetWishlist(ctx context.Context, c Caller, id string) (json.RawMessage, error) {
	return getWishlist(ctx, s.as(c), "id", id)
}

// GetSharedWishlist reads as an anonymous visitor: the public-read policy lets
// anyone holding a share token see the wishlist and its items.
func (s *Postgrest) GetSharedWishlist(ctx context.Context, token string) (json.RawMessage, error) {
	return getWishlist(ctx, s.db, "share_token", token)
}

func getWishlist(ctx context.Context, db *postgrest.Client, column, value string) (json.RawMessage, error) {
	row, _, err := postgrest.CollectSingle(ctx, db,
		postgrest.From[wishlistRow]("wishlists").Select(withItems).Eq(column, value))
	if err != nil {
		return nil, mapErr(err)
	}
	row.tidy()
	return marshal(row)
}

func (s *Postgrest) UpdateWishlist(ctx context.Context, c Caller, id string, p Patch) (json.RawMessage, error) {
	db := s.as(c)
	row, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[wishlistRow]("wishlists").Select("*").Eq("id", id).Update(map[string]any(p)).Returning(withItems))
	if err != nil {
		return nil, mapErr(err)
	}
	if !found {
		return nil, denyOrMissing(ctx, db, "wishlists", "id", id)
	}
	row.tidy()
	return marshal(row)
}

// EnsureShareToken makes sure the wishlist can be shared and returns it. Wishlists
// created before share tokens existed have none, so their owners had no link to
// give out. The token is created here, when the owner asks to share, rather than
// for every old wishlist at once: a token is what makes a wishlist readable by
// anyone who holds it, so it should exist only for wishlists someone chose to share.
//
// One conditional write does the work: only a row that still has no token is
// updated, so concurrent requests cannot replace each other's token and a token
// already handed out is never changed. Row-level security limits the write to the
// owner. If nothing was written, the wishlist either already has a token (return
// it) or the caller may not change it.
func (s *Postgrest) EnsureShareToken(ctx context.Context, c Caller, id, token string) (json.RawMessage, error) {
	db := s.as(c)
	row, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[wishlistRow]("wishlists").Select("*").Eq("id", id).IsNull("share_token").
			Update(map[string]any{"share_token": token}).Returning(withItems))
	if err != nil {
		return nil, mapErr(err)
	}
	if found {
		row.tidy()
		return marshal(row)
	}

	current, _, err := postgrest.CollectSingle(ctx, db,
		postgrest.From[wishlistRow]("wishlists").Select(withItems).Eq("id", id))
	if err != nil {
		return nil, mapErr(err) // not visible to the caller: it does not exist for them
	}
	if current.UserID != c.ID || current.ShareToken == nil {
		return nil, apierr.ErrForbidden
	}
	current.tidy()
	return marshal(current)
}

func (s *Postgrest) DeleteWishlist(ctx context.Context, c Caller, id string) error {
	db := s.as(c)
	_, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[idRow]("wishlists").Select("id").Eq("id", id).Delete().Returning("id"))
	if err != nil {
		return mapErr(err)
	}
	if !found {
		return denyOrMissing(ctx, db, "wishlists", "id", id)
	}
	return nil
}

// ---- items ---------------------------------------------------------------------------

func (s *Postgrest) AddItem(ctx context.Context, c Caller, wishlistID string, in NewItem) (json.RawMessage, error) {
	db := s.as(c)
	if ok, err := rowExists(ctx, db, "wishlists", "id", wishlistID); err != nil {
		return nil, err
	} else if !ok {
		return nil, apierr.ErrNotFound
	}
	payload, err := marshal(map[string]any{
		"wishlist_id": wishlistID, "title": in.Title, "description": in.Description,
		"url": in.URL, "image_url": in.ImageURL, "image_urls": in.ImageURLs,
	})
	if err != nil {
		return nil, err
	}
	raw, _, err := postgrest.CollectSingle(ctx, db, postgrest.From[json.RawMessage]("items").Insert(payload))
	if err != nil {
		return nil, mapErr(err)
	}
	return normalizeItem(raw)
}

func (s *Postgrest) UpdateItem(ctx context.Context, c Caller, wishlistID, itemID string, p Patch) (json.RawMessage, error) {
	db := s.as(c)
	row, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[itemRow]("items").Select("*").Eq("id", itemID).Eq("wishlist_id", wishlistID).Update(map[string]any(p)))
	if err != nil {
		return nil, mapErr(err)
	}
	if !found {
		return nil, denyOrMissingItem(ctx, db, wishlistID, itemID)
	}
	return marshal(row)
}

func (s *Postgrest) DeleteItem(ctx context.Context, c Caller, wishlistID, itemID string) error {
	db := s.as(c)
	_, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[idRow]("items").Select("id").Eq("id", itemID).Eq("wishlist_id", wishlistID).Delete().Returning("id"))
	if err != nil {
		return mapErr(err)
	}
	if !found {
		return denyOrMissingItem(ctx, db, wishlistID, itemID)
	}
	return nil
}

// SetClaimed runs as an anonymous visitor. The claim_item database function
// (see supabase/migrations) is what lets a visitor flip `claimed` on an item of
// a shared wishlist, and nothing else, without opening general item updates. It
// matches the item to its wishlist itself, so a mismatched pair finds nothing.
func (s *Postgrest) SetClaimed(ctx context.Context, wishlistID, itemID string, claimed bool) (json.RawMessage, error) {
	rows, _, err := postgrest.Collect(ctx, s.db, postgrest.RPC[itemRow]("claim_item").Arguments(map[string]any{
		"p_wishlist_id": wishlistID, "p_item_id": itemID, "p_claimed": claimed,
	}).Rows())
	if err != nil {
		return nil, mapErr(err)
	}
	if len(rows) == 0 {
		return nil, apierr.ErrNotFound
	}
	return marshal(rows[0])
}

// ItemImage reads the image state of one item. Only the owner may read it.
func (s *Postgrest) ItemImage(ctx context.Context, c Caller, wishlistID, itemID string) (ItemImage, error) {
	db := s.as(c)
	if err := requireOwner(ctx, db, c.ID, wishlistID); err != nil {
		return ItemImage{}, err
	}
	row, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[itemImageRow]("items").Select("image_path,image_url,claimed").Eq("id", itemID).Eq("wishlist_id", wishlistID))
	if err != nil {
		return ItemImage{}, mapErr(err)
	}
	if !found {
		return ItemImage{}, apierr.ErrNotFound
	}
	return ItemImage{Path: row.ImagePath, URL: row.ImageURL, Claimed: row.Claimed}, nil
}

// SetItemImage writes image_path. The database rejects a path together with an
// external image_url, and a path that belongs to another item.
func (s *Postgrest) SetItemImage(ctx context.Context, c Caller, wishlistID, itemID string, path *string) (json.RawMessage, error) {
	db := s.as(c)
	var value any
	if path != nil {
		value = *path
	}
	row, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[itemRow]("items").Select("*").Eq("id", itemID).Eq("wishlist_id", wishlistID).Update(map[string]any{"image_path": value}))
	if err != nil {
		return nil, mapErr(err)
	}
	if !found {
		return nil, denyOrMissingItem(ctx, db, wishlistID, itemID)
	}
	return marshal(row)
}

// WishlistImagePaths lists the stored images of claimed items in a wishlist.
// Unclaimed items are left for the sweeper, so they are not listed.
func (s *Postgrest) WishlistImagePaths(ctx context.Context, c Caller, wishlistID string) ([]string, error) {
	db := s.as(c)
	if err := requireOwner(ctx, db, c.ID, wishlistID); err != nil {
		return nil, err
	}
	rows, _, err := postgrest.Collect(ctx, db,
		postgrest.From[imagePathRow]("items").Select("image_path").Eq("wishlist_id", wishlistID).Eq("claimed", "true"))
	if err != nil {
		return nil, mapErr(err)
	}
	var paths []string
	for _, r := range rows {
		if r.ImagePath != nil {
			paths = append(paths, *r.ImagePath)
		}
	}
	return paths, nil
}

// ---- follows ------------------------------------------------------------------------------

func (s *Postgrest) Follow(ctx context.Context, c Caller, wishlistID string) error {
	db := s.as(c)
	if ok, err := rowExists(ctx, db, "wishlists", "id", wishlistID); err != nil {
		return err
	} else if !ok {
		return apierr.ErrNotFound
	}
	payload, err := marshal(map[string]any{"wishlist_id": wishlistID, "user_id": c.ID})
	if err != nil {
		return err
	}
	// Following twice is a no-op, not an error.
	_, err = postgrest.Execute(ctx, db,
		postgrest.From[json.RawMessage]("wishlist_followers").Upsert(payload).OnConflict("wishlist_id", "user_id").IgnoreDuplicates())
	return mapErr(err)
}

func (s *Postgrest) Unfollow(ctx context.Context, c Caller, wishlistID string) error {
	db := s.as(c)
	if ok, err := rowExists(ctx, db, "wishlists", "id", wishlistID); err != nil {
		return err
	} else if !ok {
		return apierr.ErrNotFound
	}
	_, err := postgrest.Execute(ctx, db,
		postgrest.From[json.RawMessage]("wishlist_followers").Select("*").Eq("wishlist_id", wishlistID).Eq("user_id", c.ID).Delete())
	return mapErr(err)
}

func (s *Postgrest) IsFollowing(ctx context.Context, c Caller, wishlistID string) (bool, error) {
	db := s.as(c)
	if ok, err := rowExists(ctx, db, "wishlists", "id", wishlistID); err != nil {
		return false, err
	} else if !ok {
		return false, apierr.ErrNotFound
	}
	_, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[idRow]("wishlist_followers").Select("id").Eq("wishlist_id", wishlistID).Eq("user_id", c.ID))
	return found, mapErr(err)
}

// ---- helpers ------------------------------------------------------------------------------------

// rowExists reports whether the caller can see a row with table.column = value.
func rowExists(ctx context.Context, db *postgrest.Client, table, column, value string) (bool, error) {
	_, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[idRow](table).Select("id").Eq(column, value))
	return found, mapErr(err)
}

// requireOwner passes only when the caller owns the wishlist. Otherwise it
// reports 403 if the caller can see the wishlist, and 404 if not.
func requireOwner(ctx context.Context, db *postgrest.Client, userID, wishlistID string) error {
	_, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[idRow]("wishlists").Select("id").Eq("id", wishlistID).Eq("user_id", userID))
	if err != nil {
		return mapErr(err)
	}
	if found {
		return nil
	}
	return denyOrMissing(ctx, db, "wishlists", "id", wishlistID)
}

// denyOrMissing explains a write that matched no row: the caller can see the
// row, so row-level security refused the change (403); or they cannot, so for
// them it does not exist (404).
func denyOrMissing(ctx context.Context, db *postgrest.Client, table, column, value string) error {
	ok, err := rowExists(ctx, db, table, column, value)
	if err != nil {
		return err
	}
	if ok {
		return apierr.ErrForbidden
	}
	return apierr.ErrNotFound
}

func denyOrMissingItem(ctx context.Context, db *postgrest.Client, wishlistID, itemID string) error {
	_, found, _, err := postgrest.CollectSingleMaybe(ctx, db,
		postgrest.From[idRow]("items").Select("id").Eq("id", itemID).Eq("wishlist_id", wishlistID))
	if err != nil {
		return mapErr(err)
	}
	if found {
		return apierr.ErrForbidden
	}
	return apierr.ErrNotFound
}

// normalizeItem re-encodes a raw item row in the API's shape.
func normalizeItem(raw json.RawMessage) (json.RawMessage, error) {
	var row itemRow
	if err := json.Unmarshal(raw, &row); err != nil {
		return nil, err
	}
	return marshal(row)
}
