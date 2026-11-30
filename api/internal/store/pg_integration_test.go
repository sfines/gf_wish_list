package store

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

// These tests need a database with supabase/migrations applied. Set
// DATABASE_URL (for example the local `supabase start` database). Without it
// they are skipped.
func testStore(t *testing.T) (*PgStore, *pgxpool.Pool) {
	t.Helper()
	url := os.Getenv("DATABASE_URL")
	if url == "" {
		t.Skip("DATABASE_URL not set")
	}
	ctx := context.Background()
	s, err := NewPgStore(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.Close)
	admin, err := pgxpool.New(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(admin.Close)
	return s, admin
}

func uuid4() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}

// newCaller seeds an auth user and removes it (cascading to its data) afterwards.
func newCaller(t *testing.T, admin *pgxpool.Pool) Caller {
	t.Helper()
	id := uuid4()
	if _, err := admin.Exec(context.Background(), `INSERT INTO auth.users (id) VALUES ($1::uuid)`, id); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _, _ = admin.Exec(context.Background(), `DELETE FROM auth.users WHERE id = $1::uuid`, id) })
	return Caller{ID: id, Claims: []byte(fmt.Sprintf(`{"sub":%q,"role":"authenticated"}`, id))}
}

func field(t *testing.T, raw json.RawMessage, key string) string {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not JSON: %s", raw)
	}
	s, _ := m[key].(string)
	return s
}

func TestPg_AuthUIDIsTheCaller(t *testing.T) {
	s, admin := testStore(t)
	a := newCaller(t, admin)
	var got string
	err := s.withTx(context.Background(), &a, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT auth.uid()::text`).Scan(&got)
	})
	if err != nil || got != a.ID {
		t.Fatalf("auth.uid() = %q (err %v), want %q", got, err, a.ID)
	}

	var anon *string
	err = s.withTx(context.Background(), nil, func(tx pgx.Tx) error {
		return tx.QueryRow(context.Background(), `SELECT auth.uid()::text`).Scan(&anon)
	})
	if err != nil || anon != nil {
		t.Fatalf("anonymous auth.uid() = %v (err %v), want NULL", anon, err)
	}
}

func TestPg_IdentityDoesNotLeakAcrossPooledConnections(t *testing.T) {
	s, admin := testStore(t)
	a := newCaller(t, admin)
	ctx := context.Background()
	if err := s.withTx(ctx, &a, func(pgx.Tx) error { return nil }); err != nil {
		t.Fatal(err)
	}
	// Any connection used afterwards must be back to its default role.
	var role string
	if err := s.pool.QueryRow(ctx, `SELECT current_user`).Scan(&role); err != nil {
		t.Fatal(err)
	}
	if role == "authenticated" || role == "anon" {
		t.Fatalf("connection kept role %q after the transaction ended", role)
	}
}

func TestPg_NonOwnerCannotChangeAWishlist(t *testing.T) {
	s, admin := testStore(t)
	ctx := context.Background()
	owner, other := newCaller(t, admin), newCaller(t, admin)

	w, err := s.CreateWishlist(ctx, owner, NewWishlist{Name: "Mine", ShareToken: uuid4()})
	if err != nil {
		t.Fatal(err)
	}
	id := field(t, w, "id")

	if _, err := s.UpdateWishlist(ctx, other, id, Patch{"name": "Hacked"}); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-owner update: err = %v, want ErrForbidden", err)
	}
	if err := s.DeleteWishlist(ctx, other, id); !errors.Is(err, ErrForbidden) {
		t.Fatalf("non-owner delete: err = %v, want ErrForbidden", err)
	}
	got, err := s.GetWishlist(ctx, owner, id)
	if err != nil || field(t, got, "name") != "Mine" {
		t.Fatalf("wishlist changed or vanished: %s (%v)", got, err)
	}
	if _, err := s.UpdateWishlist(ctx, owner, uuid4(), Patch{"name": "x"}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("unknown wishlist: err = %v, want ErrNotFound", err)
	}
}

func TestPg_ItemsAreScopedToTheirWishlist(t *testing.T) {
	s, admin := testStore(t)
	ctx := context.Background()
	u := newCaller(t, admin)
	a, _ := s.CreateWishlist(ctx, u, NewWishlist{Name: "A", ShareToken: uuid4()})
	b, _ := s.CreateWishlist(ctx, u, NewWishlist{Name: "B", ShareToken: uuid4()})
	it, err := s.AddItem(ctx, u, field(t, b, "id"), NewItem{Title: "OfB"})
	if err != nil {
		t.Fatal(err)
	}
	itemID := field(t, it, "id")

	if err := s.DeleteItem(ctx, u, field(t, a, "id"), itemID); !errors.Is(err, ErrNotFound) {
		t.Fatalf("delete via wrong wishlist: err = %v, want ErrNotFound", err)
	}
	if _, err := s.SetClaimed(ctx, field(t, a, "id"), itemID, true); !errors.Is(err, ErrNotFound) {
		t.Fatalf("claim via wrong wishlist: err = %v, want ErrNotFound", err)
	}
	if err := s.DeleteItem(ctx, u, field(t, b, "id"), itemID); err != nil {
		t.Fatalf("delete via right wishlist: %v", err)
	}
}

func TestPg_ClaimAsAnonymousChangesOnlyClaimed(t *testing.T) {
	s, admin := testStore(t)
	ctx := context.Background()
	u := newCaller(t, admin)
	w, _ := s.CreateWishlist(ctx, u, NewWishlist{Name: "W", ShareToken: uuid4()})
	it, _ := s.AddItem(ctx, u, field(t, w, "id"), NewItem{Title: "Orig"})

	claimed, err := s.SetClaimed(ctx, field(t, w, "id"), field(t, it, "id"), true)
	if err != nil {
		t.Fatal(err)
	}
	var m map[string]any
	_ = json.Unmarshal(claimed, &m)
	if m["claimed"] != true || m["title"] != "Orig" {
		t.Fatalf("claim result: %s", claimed)
	}
}

func TestPg_FollowIsIdempotent(t *testing.T) {
	s, admin := testStore(t)
	ctx := context.Background()
	owner, fan := newCaller(t, admin), newCaller(t, admin)
	w, _ := s.CreateWishlist(ctx, owner, NewWishlist{Name: "W", ShareToken: uuid4()})
	id := field(t, w, "id")

	for i := 0; i < 2; i++ {
		if err := s.Follow(ctx, fan, id); err != nil {
			t.Fatalf("follow #%d: %v", i, err)
		}
	}
	if ok, err := s.IsFollowing(ctx, fan, id); err != nil || !ok {
		t.Fatalf("IsFollowing = %v, %v", ok, err)
	}
	var n int
	_ = admin.QueryRow(ctx, `SELECT count(*) FROM public.wishlist_followers WHERE wishlist_id = $1::uuid`, id).Scan(&n)
	if n != 1 {
		t.Fatalf("%d follow rows, want 1", n)
	}
	for i := 0; i < 2; i++ {
		if err := s.Unfollow(ctx, fan, id); err != nil {
			t.Fatalf("unfollow #%d: %v", i, err)
		}
	}
	if err := s.Follow(ctx, fan, uuid4()); !errors.Is(err, ErrNotFound) {
		t.Fatalf("follow unknown wishlist: %v, want ErrNotFound", err)
	}
}
