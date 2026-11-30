package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// PgStore implements Store on Postgres.
type PgStore struct{ pool *pgxpool.Pool }

// NewPgStore connects lazily: the service starts even if the database is down,
// and requests then fail with a retryable 503.
func NewPgStore(ctx context.Context, databaseURL string) (*PgStore, error) {
	cfg, err := pgxpool.ParseConfig(databaseURL)
	if err != nil {
		return nil, fmt.Errorf("parsing DATABASE_URL: %w", err)
	}
	// Unnamed statements only: safe behind Supabase's transaction pooler,
	// which cannot keep prepared statements across transactions.
	cfg.ConnConfig.DefaultQueryExecMode = pgx.QueryExecModeExec
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		return nil, err
	}
	return &PgStore{pool: pool}, nil
}

// NewPgStoreFromPool wraps an existing pool (used by tests).
func NewPgStoreFromPool(pool *pgxpool.Pool) *PgStore { return &PgStore{pool: pool} }

// Close releases the connection pool.
func (s *PgStore) Close() { s.pool.Close() }

// Ping checks database connectivity.
func (s *PgStore) Ping(ctx context.Context) error { return mapErr(s.pool.Ping(ctx)) }

// withTx runs fn in a transaction as the caller's database role. Setting the
// role and request.jwt.claims with is_local=true scopes both to this
// transaction, so a pooled connection never leaks one caller's identity into
// the next request, and auth.uid() in the RLS policies returns the caller.
func (s *PgStore) withTx(ctx context.Context, c *Caller, fn func(pgx.Tx) error) error {
	role, claims := "anon", []byte(`{"role":"anon"}`)
	if c != nil {
		role, claims = "authenticated", c.Claims
	}
	tx, err := s.pool.BeginTx(ctx, pgx.TxOptions{})
	if err != nil {
		return mapErr(err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT set_config('role', $1, true), set_config('request.jwt.claims', $2, true)`, role, string(claims)); err != nil {
		return mapErr(err)
	}
	if err := fn(tx); err != nil {
		return mapErr(err)
	}
	return mapErr(tx.Commit(ctx))
}

// wlJSON renders a wishlists row aliased w, with its items, in the API shape.
const wlJSON = `to_jsonb(w) || jsonb_build_object('items', COALESCE(
  (SELECT jsonb_agg(to_jsonb(i) ORDER BY i.created_at, i.id) FROM public.items i WHERE i.wishlist_id = w.id), '[]'::jsonb))`

func queryJSON(ctx context.Context, tx pgx.Tx, sql string, args ...any) (json.RawMessage, error) {
	var out []byte
	if err := tx.QueryRow(ctx, sql, args...).Scan(&out); err != nil {
		return nil, err
	}
	return out, nil
}

func exists(ctx context.Context, tx pgx.Tx, sql string, args ...any) (bool, error) {
	var ok bool
	err := tx.QueryRow(ctx, "SELECT EXISTS ("+sql+")", args...).Scan(&ok)
	return ok, err
}

// denyOrMissing explains a zero-row mutation: the row is visible but RLS
// stopped the change (403), or it does not exist for this caller (404).
func denyOrMissing(ctx context.Context, tx pgx.Tx, sql string, args ...any) error {
	ok, err := exists(ctx, tx, sql, args...)
	if err != nil {
		return err
	}
	if ok {
		return ErrForbidden
	}
	return ErrNotFound
}

const (
	wishlistByID = `SELECT 1 FROM public.wishlists WHERE id = $1::uuid`
	itemInList   = `SELECT 1 FROM public.items WHERE id = $1::uuid AND wishlist_id = $2::uuid`
)

func (s *PgStore) ListWishlists(ctx context.Context, c Caller) (out json.RawMessage, err error) {
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		out, err = queryJSON(ctx, tx, `SELECT jsonb_build_object(
  'wishlists', COALESCE((SELECT jsonb_agg(`+wlJSON+` ORDER BY w.created_at DESC, w.id)
      FROM public.wishlists w WHERE w.user_id = $1::uuid), '[]'::jsonb),
  'following', COALESCE((SELECT jsonb_agg(`+wlJSON+` ORDER BY wf.created_at DESC, wf.id)
      FROM public.wishlist_followers wf JOIN public.wishlists w ON w.id = wf.wishlist_id
      WHERE wf.user_id = $1::uuid), '[]'::jsonb))`, c.ID)
		return err
	})
	return out, err
}

func (s *PgStore) CreateWishlist(ctx context.Context, c Caller, in NewWishlist) (out json.RawMessage, err error) {
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		out, err = queryJSON(ctx, tx, `WITH w AS (
  INSERT INTO public.wishlists (user_id, name, description, share_token)
  VALUES ($1::uuid, $2, $3, $4) RETURNING *) SELECT `+wlJSON+` FROM w`,
			c.ID, in.Name, in.Description, in.ShareToken)
		return err
	})
	return out, err
}

func (s *PgStore) GetWishlist(ctx context.Context, c Caller, id string) (out json.RawMessage, err error) {
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		out, err = queryJSON(ctx, tx, `SELECT `+wlJSON+` FROM public.wishlists w WHERE w.id = $1::uuid`, id)
		return err
	})
	return out, err
}

func (s *PgStore) GetSharedWishlist(ctx context.Context, token string) (out json.RawMessage, err error) {
	err = s.withTx(ctx, nil, func(tx pgx.Tx) error {
		out, err = queryJSON(ctx, tx, `SELECT `+wlJSON+` FROM public.wishlists w WHERE w.share_token = $1`, token)
		return err
	})
	return out, err
}

// setClause builds "col = $n, ..." for the whitelisted keys of p. Column names
// come only from the whitelist, never from user input.
func setClause(p Patch, allowed map[string]bool, firstParam int) (string, []any, error) {
	keys := make([]string, 0, len(p))
	for k := range p {
		if !allowed[k] {
			return "", nil, &InvalidError{Msg: k}
		}
		keys = append(keys, k)
	}
	if len(keys) == 0 {
		return "", nil, &InvalidError{Msg: "no fields"}
	}
	sort.Strings(keys)
	parts := make([]string, len(keys))
	args := make([]any, len(keys))
	for i, k := range keys {
		parts[i] = fmt.Sprintf("%s = $%d", k, firstParam+i)
		args[i] = p[k]
	}
	return strings.Join(parts, ", "), args, nil
}

var (
	wishlistFields = map[string]bool{"name": true, "description": true}
	itemFields     = map[string]bool{"title": true, "url": true, "description": true, "image_url": true, "image_urls": true}
)

func (s *PgStore) UpdateWishlist(ctx context.Context, c Caller, id string, p Patch) (out json.RawMessage, err error) {
	set, args, err := setClause(p, wishlistFields, 2)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		out, err = queryJSON(ctx, tx, `WITH w AS (UPDATE public.wishlists SET `+set+` WHERE id = $1::uuid RETURNING *)
SELECT `+wlJSON+` FROM w`, append([]any{id}, args...)...)
		if err == pgx.ErrNoRows {
			return denyOrMissing(ctx, tx, wishlistByID, id)
		}
		return err
	})
	return out, err
}

func (s *PgStore) DeleteWishlist(ctx context.Context, c Caller, id string) error {
	return s.withTx(ctx, &c, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM public.wishlists WHERE id = $1::uuid`, id)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return denyOrMissing(ctx, tx, wishlistByID, id)
		}
		return nil
	})
}

func (s *PgStore) AddItem(ctx context.Context, c Caller, wishlistID string, in NewItem) (out json.RawMessage, err error) {
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		ok, err := exists(ctx, tx, wishlistByID, wishlistID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		out, err = queryJSON(ctx, tx, `INSERT INTO public.items (wishlist_id, title, description, url, image_url, image_urls)
VALUES ($1::uuid, $2, $3, $4, $5, $6) RETURNING to_jsonb(items)`,
			wishlistID, in.Title, in.Description, in.URL, in.ImageURL, in.ImageURLs)
		return err
	})
	return out, err
}

func (s *PgStore) UpdateItem(ctx context.Context, c Caller, wishlistID, itemID string, p Patch) (out json.RawMessage, err error) {
	set, args, err := setClause(p, itemFields, 3)
	if err != nil {
		return nil, err
	}
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		out, err = queryJSON(ctx, tx, `UPDATE public.items SET `+set+`
WHERE id = $1::uuid AND wishlist_id = $2::uuid RETURNING to_jsonb(items)`, append([]any{itemID, wishlistID}, args...)...)
		if err == pgx.ErrNoRows {
			return denyOrMissing(ctx, tx, itemInList, itemID, wishlistID)
		}
		return err
	})
	return out, err
}

func (s *PgStore) DeleteItem(ctx context.Context, c Caller, wishlistID, itemID string) error {
	return s.withTx(ctx, &c, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM public.items WHERE id = $1::uuid AND wishlist_id = $2::uuid`, itemID, wishlistID)
		if err != nil {
			return err
		}
		if tag.RowsAffected() == 0 {
			return denyOrMissing(ctx, tx, itemInList, itemID, wishlistID)
		}
		return nil
	})
}

// SetClaimed runs as anon: visitors claim without an account. The
// claim_item function (see migrations) is what allows this without opening
// general item updates.
func (s *PgStore) SetClaimed(ctx context.Context, wishlistID, itemID string, claimed bool) (out json.RawMessage, err error) {
	err = s.withTx(ctx, nil, func(tx pgx.Tx) error {
		ok, err := exists(ctx, tx, itemInList, itemID, wishlistID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		out, err = queryJSON(ctx, tx, `SELECT to_jsonb(c) FROM public.claim_item($1::uuid, $2) c`, itemID, claimed)
		return err
	})
	return out, err
}

func (s *PgStore) Follow(ctx context.Context, c Caller, wishlistID string) error {
	return s.withTx(ctx, &c, func(tx pgx.Tx) error {
		ok, err := exists(ctx, tx, wishlistByID, wishlistID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `INSERT INTO public.wishlist_followers (wishlist_id, user_id) VALUES ($1::uuid, $2::uuid)
ON CONFLICT (wishlist_id, user_id) DO NOTHING`, wishlistID, c.ID)
		return err
	})
}

func (s *PgStore) Unfollow(ctx context.Context, c Caller, wishlistID string) error {
	return s.withTx(ctx, &c, func(tx pgx.Tx) error {
		ok, err := exists(ctx, tx, wishlistByID, wishlistID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		_, err = tx.Exec(ctx, `DELETE FROM public.wishlist_followers WHERE wishlist_id = $1::uuid AND user_id = $2::uuid`, wishlistID, c.ID)
		return err
	})
}

func (s *PgStore) IsFollowing(ctx context.Context, c Caller, wishlistID string) (following bool, err error) {
	err = s.withTx(ctx, &c, func(tx pgx.Tx) error {
		ok, err := exists(ctx, tx, wishlistByID, wishlistID)
		if err != nil {
			return err
		}
		if !ok {
			return ErrNotFound
		}
		following, err = exists(ctx, tx, `SELECT 1 FROM public.wishlist_followers WHERE wishlist_id = $1::uuid AND user_id = $2::uuid`, wishlistID, c.ID)
		return err
	})
	return following, err
}

var _ Store = (*PgStore)(nil)
