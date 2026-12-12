package store

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"sync"
	"testing"

	supabase "github.com/supabase/supabase-go"
	"github.com/supabase/supabase-go/core/configuration"

	"github.com/sfines/gf_wish_list/api/internal/apierr"
)

const (
	anonKey = "anon-key"
	userID  = "11111111-1111-4111-8111-111111111111"
	userTok = "user-access-token"
	wid     = "aaaaaaaa-aaaa-4aaa-8aaa-aaaaaaaaaaaa"
	iid     = "bbbbbbbb-bbbb-4bbb-8bbb-bbbbbbbbbbbb"
)

var caller = Caller{ID: userID, Token: userTok}

// call is one request the store sent to the fake PostgREST.
type call struct {
	Method string
	Path   string
	Query  url.Values
	Header http.Header
	Body   string
}

// json decodes the request body as one row. The SDK sends inserted rows as an
// array, so a one-element array counts as that row.
func (c call) json(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal([]byte(c.Body), &m); err == nil {
		return m
	}
	var rows []map[string]any
	if err := json.Unmarshal([]byte(c.Body), &rows); err != nil || len(rows) != 1 {
		t.Fatalf("request body is not one JSON row: %q", c.Body)
	}
	return rows[0]
}

type reply struct {
	status int
	body   string
}

func ok(body string) reply { return reply{200, body} }

// pgError builds a PostgREST error response.
func pgError(status int, code, message string) reply {
	return pgErrorDetails(status, code, message, "")
}

func pgErrorDetails(status int, code, message, details string) reply {
	var d any
	if details != "" {
		d = details
	}
	b, _ := json.Marshal(map[string]any{"code": code, "message": message, "details": d, "hint": nil})
	return reply{status, string(b)}
}

// noRowsForSingular is exactly what PostgREST answers a singular-object
// request that matched nothing. The SDK tells "no row" from "many rows" by the
// details text, so it must read like the real thing.
var noRowsForSingular = pgErrorDetails(406, "PGRST116", "JSON object requested, multiple (or no) rows returned", "The result contains 0 rows")

type fakeDB struct {
	t       *testing.T
	mu      sync.Mutex
	calls   []call
	handler func(c call) reply
}

func (f *fakeDB) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	body, _ := io.ReadAll(r.Body)
	c := call{Method: r.Method, Path: r.URL.Path, Query: r.URL.Query(), Header: r.Header.Clone(), Body: string(body)}
	f.mu.Lock()
	f.calls = append(f.calls, c)
	f.mu.Unlock()
	rep := ok(`[]`)
	if f.handler != nil {
		rep = f.handler(c)
	}
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(rep.status)
	_, _ = w.Write([]byte(rep.body))
}

func (f *fakeDB) only(t *testing.T) call {
	t.Helper()
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) != 1 {
		t.Fatalf("want exactly 1 request, got %d: %+v", len(f.calls), f.calls)
	}
	return f.calls[0]
}

func (f *fakeDB) count() int { f.mu.Lock(); defer f.mu.Unlock(); return len(f.calls) }

func newStore(t *testing.T, handler func(call) reply) (*fakeDB, *Postgrest) {
	t.Helper()
	f := &fakeDB{t: t, handler: handler}
	srv := httptest.NewServer(f)
	t.Cleanup(srv.Close)
	// No automatic retries: tests assert on exactly the requests the store sends.
	client, err := supabase.New(srv.URL, anonKey, configuration.WithRetry(false))
	if err != nil {
		t.Fatal(err)
	}
	return f, NewPostgrest(client.Database())
}

func wantBearer(t *testing.T, c call, token string) {
	t.Helper()
	if got := c.Header.Get("Authorization"); got != "Bearer "+token {
		t.Fatalf("Authorization = %q, want the caller's token", got)
	}
	if got := c.Header.Get("Apikey"); got != anonKey {
		t.Fatalf("apikey = %q, want the project key", got)
	}
}

func decode(t *testing.T, raw json.RawMessage) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("not a JSON object: %s", raw)
	}
	return m
}

const wishlistJSON = `{"id":"` + wid + `","user_id":"` + userID + `","name":"W","description":null,"share_token":"tok","created_at":"2026-01-02T00:00:00+00:00","items":[]}`

// ---- reads ------------------------------------------------------------------------------

func TestListWishlists(t *testing.T) {
	f, s := newStore(t, func(c call) reply {
		if strings.HasSuffix(c.Path, "/wishlist_followers") {
			return ok(`[
			  {"created_at":"2026-01-03","wishlists":{"id":"f1","user_id":"someone","name":"Followed","description":"d","share_token":"t","created_at":"2026-01-01T00:00:00+00:00",
			     "items":[{"id":"i2","wishlist_id":"f1","title":"B","created_at":"2026-01-02T00:00:00+00:00","claimed":true,"image_urls":["u"]},
			              {"id":"i1","wishlist_id":"f1","title":"A","created_at":"2026-01-01T00:00:00+00:00","claimed":null}]}},
			  {"created_at":"2026-01-02","wishlists":null}]`)
		}
		return ok(`[` + wishlistJSON + `]`)
	})
	out, err := s.ListWishlists(context.Background(), caller)
	if err != nil {
		t.Fatal(err)
	}

	owned, follows := f.calls[0], f.calls[1]
	for _, c := range []call{owned, follows} {
		if c.Method != "GET" {
			t.Fatalf("%s %s: want GET", c.Method, c.Path)
		}
		wantBearer(t, c, userTok)
		if got := c.Query.Get("user_id"); got != "eq."+userID {
			t.Fatalf("user_id filter = %q", got)
		}
		if got := c.Query.Get("order"); !strings.HasPrefix(got, "created_at.desc") {
			t.Fatalf("newest first expected, order = %q", got)
		}
		if !strings.Contains(c.Query.Get("select"), "items(*)") {
			t.Fatalf("select must embed items: %q", c.Query.Get("select"))
		}
	}
	if !strings.HasSuffix(owned.Path, "/rest/v1/wishlists") || !strings.HasSuffix(follows.Path, "/rest/v1/wishlist_followers") {
		t.Fatalf("paths: %s, %s", owned.Path, follows.Path)
	}

	var got struct {
		Wishlists []map[string]any `json:"wishlists"`
		Following []map[string]any `json:"following"`
	}
	if err := json.Unmarshal(out, &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Wishlists) != 1 || len(got.Following) != 1 {
		t.Fatalf("a followed wishlist the user can no longer see must be skipped: %s", out)
	}
	items, _ := got.Following[0]["items"].([]any)
	if len(items) != 2 || items[0].(map[string]any)["id"] != "i1" || items[1].(map[string]any)["id"] != "i2" {
		t.Fatalf("items must come oldest first: %s", out)
	}
	if first := items[0].(map[string]any); first["claimed"] != false {
		t.Fatalf("a null claimed column must read as false: %v", first)
	}
	if owned := got.Wishlists[0]["items"]; owned == nil {
		t.Fatalf("items must be [] not null: %s", out)
	}
}

func TestListWishlists_EmptyAreArraysNotNull(t *testing.T) {
	_, s := newStore(t, nil)
	out, err := s.ListWishlists(context.Background(), caller)
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != `{"wishlists":[],"following":[]}` {
		t.Fatalf("got %s", out)
	}
}

func TestGetWishlist(t *testing.T) {
	f, s := newStore(t, func(call) reply { return ok(wishlistJSON) })
	out, err := s.GetWishlist(context.Background(), caller, wid)
	if err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	wantBearer(t, c, userTok)
	if c.Query.Get("id") != "eq."+wid || !strings.Contains(c.Header.Get("Accept"), "vnd.pgrst.object") {
		t.Fatalf("query %v, Accept %q", c.Query, c.Header.Get("Accept"))
	}
	if m := decode(t, out); m["id"] != wid || m["description"] != nil {
		t.Fatalf("got %s", out)
	}
	if !strings.Contains(string(out), `"items":[]`) {
		t.Fatalf("items must be present: %s", out)
	}
}

func TestGetSharedWishlist_ActsAsAnAnonymousVisitor(t *testing.T) {
	f, s := newStore(t, func(call) reply { return ok(wishlistJSON) })
	if _, err := s.GetSharedWishlist(context.Background(), "tok"); err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	if c.Query.Get("share_token") != "eq.tok" {
		t.Fatalf("query %v", c.Query)
	}
	if strings.Contains(c.Header.Get("Authorization"), userTok) {
		t.Fatalf("a share-link read must not carry any user's token: %q", c.Header.Get("Authorization"))
	}
	if c.Header.Get("Apikey") != anonKey {
		t.Fatalf("apikey = %q", c.Header.Get("Apikey"))
	}
}

func TestGetWishlist_NoRowIsNotFound(t *testing.T) {
	_, s := newStore(t, func(call) reply { return noRowsForSingular })
	if _, err := s.GetWishlist(context.Background(), caller, wid); !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

// ---- wishlist writes ---------------------------------------------------------------------------

func TestCreateWishlist(t *testing.T) {
	desc := "d"
	f, s := newStore(t, func(call) reply { return reply{201, wishlistJSON} })
	out, err := s.CreateWishlist(context.Background(), caller, NewWishlist{Name: "W", Description: &desc, ShareToken: "tok"})
	if err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	wantBearer(t, c, userTok)
	if c.Method != "POST" || !strings.HasSuffix(c.Path, "/rest/v1/wishlists") {
		t.Fatalf("%s %s", c.Method, c.Path)
	}
	if !strings.Contains(c.Header.Get("Prefer"), "return=representation") {
		t.Fatalf("Prefer = %q", c.Header.Get("Prefer"))
	}
	body := c.json(t)
	if body["user_id"] != userID || body["name"] != "W" || body["description"] != "d" || body["share_token"] != "tok" {
		t.Fatalf("body = %v", body)
	}
	if len(body) != 4 {
		t.Fatalf("only the four insertable columns may be sent: %v", body)
	}
	if !strings.Contains(string(out), `"items":[]`) {
		t.Fatalf("a new wishlist has no items: %s", out)
	}
}

func TestUpdateWishlist(t *testing.T) {
	f, s := newStore(t, func(call) reply { return ok(wishlistJSON) })
	if _, err := s.UpdateWishlist(context.Background(), caller, wid, Patch{"name": "New", "description": nil}); err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	wantBearer(t, c, userTok)
	if c.Method != "PATCH" || c.Query.Get("id") != "eq."+wid {
		t.Fatalf("%s %v", c.Method, c.Query)
	}
	body := c.json(t)
	if body["name"] != "New" || len(body) != 2 {
		t.Fatalf("body = %v", body)
	}
	if v, present := body["description"]; !present || v != nil {
		t.Fatalf("an explicit null must clear the column: %v", body)
	}
}

// A write that matched no row is explained: if the caller can see the row,
// row-level security refused (403); if not, it does not exist for them (404).
func TestWriteThatMatchesNothing_Is403OrNotFound(t *testing.T) {
	writes := map[string]func(*Postgrest) error{
		"update wishlist": func(s *Postgrest) error {
			_, err := s.UpdateWishlist(context.Background(), caller, wid, Patch{"name": "x"})
			return err
		},
		"delete wishlist": func(s *Postgrest) error { return s.DeleteWishlist(context.Background(), caller, wid) },
		"update item": func(s *Postgrest) error {
			_, err := s.UpdateItem(context.Background(), caller, wid, iid, Patch{"title": "x"})
			return err
		},
		"delete item": func(s *Postgrest) error { return s.DeleteItem(context.Background(), caller, wid, iid) },
	}
	for name, write := range writes {
		for _, visible := range []bool{true, false} {
			t.Run(name, func(t *testing.T) {
				f, s := newStore(t, func(c call) reply {
					if c.Method == "GET" {
						if visible {
							return ok(`[{"id":"` + wid + `"}]`) // reads come back as arrays
						}
						return ok(`[]`)
					}
					return noRowsForSingular
				})
				err := write(s)
				want := apierr.ErrNotFound
				if visible {
					want = apierr.ErrForbidden
				}
				if !errors.Is(err, want) {
					t.Fatalf("visible=%v: got %v, want %v", visible, err, want)
				}
				if f.count() != 2 {
					t.Fatalf("want the write plus one existence check, got %d requests", f.count())
				}
			})
		}
	}
}

// ---- sharing -----------------------------------------------------------------------------------

const otherUserID = "22222222-2222-4222-8222-222222222222"

func wishlistOf(owner, token string) string {
	tok := "null"
	if token != "" {
		tok = `"` + token + `"`
	}
	return `{"id":"` + wid + `","user_id":"` + owner + `","name":"W","description":null,"share_token":` + tok + `,"created_at":"2026-01-02T00:00:00+00:00","items":[]}`
}

// A wishlist without a token gets one, in a single conditional write: only a row
// that still has no token is touched, so two requests at once cannot overwrite
// each other's token, and a token already handed out is never replaced.
func TestEnsureShareToken_GivesAWishlistWithoutOneANewToken(t *testing.T) {
	f, s := newStore(t, func(call) reply { return ok(wishlistOf(userID, "new-token")) })
	out, err := s.EnsureShareToken(context.Background(), caller, wid, "new-token")
	if err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	wantBearer(t, c, userTok)
	if c.Method != "PATCH" || c.Query.Get("id") != "eq."+wid || c.Query.Get("share_token") != "is.null" {
		t.Fatalf("%s %v: the write must only touch this wishlist while it has no token", c.Method, c.Query)
	}
	if body := c.json(t); body["share_token"] != "new-token" || len(body) != 1 {
		t.Fatalf("body = %v, want only the token", body)
	}
	if m := decode(t, out); m["share_token"] != "new-token" || m["id"] != wid {
		t.Fatalf("got %s", out)
	}
}

func TestEnsureShareToken_ReturnsTheExistingTokenOfTheOwner(t *testing.T) {
	f, s := newStore(t, func(c call) reply {
		if c.Method == "PATCH" {
			return noRowsForSingular // it already has a token, so nothing matched
		}
		return ok(wishlistOf(userID, "old-token"))
	})
	out, err := s.EnsureShareToken(context.Background(), caller, wid, "ignored-token")
	if err != nil {
		t.Fatal(err)
	}
	if m := decode(t, out); m["share_token"] != "old-token" {
		t.Fatalf("a token already handed out must be kept: %s", out)
	}
	if f.count() != 2 {
		t.Fatalf("want the conditional write plus one read, got %d requests", f.count())
	}
}

func TestEnsureShareToken_NotForSomeoneElsesWishlist(t *testing.T) {
	_, s := newStore(t, func(c call) reply {
		if c.Method == "PATCH" {
			return noRowsForSingular
		}
		return ok(wishlistOf(otherUserID, "their-token")) // visible because it is shared
	})
	out, err := s.EnsureShareToken(context.Background(), caller, wid, "x")
	if !errors.Is(err, apierr.ErrForbidden) {
		t.Fatalf("got %v, want forbidden", err)
	}
	if out != nil {
		t.Fatalf("must not return the wishlist to someone who does not own it: %s", out)
	}
}

func TestEnsureShareToken_AWishlistTheCallerCannotSeeDoesNotExistForThem(t *testing.T) {
	_, s := newStore(t, func(call) reply { return noRowsForSingular })
	if _, err := s.EnsureShareToken(context.Background(), caller, wid, "x"); !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("got %v, want not found", err)
	}
}

// The owner has a wishlist without a token, yet the write matched nothing: the
// database refused it. That is a refusal, not "already shared".
func TestEnsureShareToken_ARefusedWriteIsNotMistakenForAnExistingToken(t *testing.T) {
	_, s := newStore(t, func(c call) reply {
		if c.Method == "PATCH" {
			return noRowsForSingular
		}
		return ok(wishlistOf(userID, ""))
	})
	if _, err := s.EnsureShareToken(context.Background(), caller, wid, "x"); !errors.Is(err, apierr.ErrForbidden) {
		t.Fatalf("got %v, want forbidden", err)
	}
}

func TestDeleteWishlist(t *testing.T) {
	f, s := newStore(t, func(call) reply { return ok(`{"id":"` + wid + `"}`) })
	if err := s.DeleteWishlist(context.Background(), caller, wid); err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	if c.Method != "DELETE" || c.Query.Get("id") != "eq."+wid {
		t.Fatalf("%s %v", c.Method, c.Query)
	}
	wantBearer(t, c, userTok)
}

// ---- items ----------------------------------------------------------------------------------------

const itemJSON = `{"id":"` + iid + `","wishlist_id":"` + wid + `","title":"T","description":null,"url":null,"image_url":null,"image_urls":null,"claimed":false,"created_at":"2026-01-01T00:00:00+00:00"}`

func TestAddItem(t *testing.T) {
	u := "https://example.com/p"
	f, s := newStore(t, func(c call) reply {
		if c.Method == "GET" {
			return ok(`[{"id":"` + wid + `"}]`)
		}
		return reply{201, itemJSON}
	})
	out, err := s.AddItem(context.Background(), caller, wid, NewItem{Title: "T", URL: &u, ImageURLs: []string{"a", "b"}})
	if err != nil {
		t.Fatal(err)
	}
	if f.count() != 2 {
		t.Fatalf("want an existence check then the insert, got %d", f.count())
	}
	post := f.calls[1]
	if post.Method != "POST" || !strings.HasSuffix(post.Path, "/rest/v1/items") {
		t.Fatalf("%s %s", post.Method, post.Path)
	}
	wantBearer(t, post, userTok)
	body := post.json(t)
	if body["wishlist_id"] != wid || body["title"] != "T" || body["url"] != u {
		t.Fatalf("body = %v", body)
	}
	if urls, _ := body["image_urls"].([]any); len(urls) != 2 {
		t.Fatalf("image_urls = %v", body["image_urls"])
	}
	if m := decode(t, out); m["id"] != iid || m["claimed"] != false {
		t.Fatalf("got %s", out)
	}
}

func TestAddItem_UnknownWishlistInsertsNothing(t *testing.T) {
	f, s := newStore(t, nil) // every query returns no rows
	_, err := s.AddItem(context.Background(), caller, wid, NewItem{Title: "T"})
	if !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
	for _, c := range f.calls {
		if c.Method != "GET" {
			t.Fatalf("a %s was sent for a wishlist that does not exist", c.Method)
		}
	}
}

func TestAddItem_RowLevelSecurityRefusalIs403(t *testing.T) {
	_, s := newStore(t, func(c call) reply {
		if c.Method == "GET" {
			return ok(`[{"id":"` + wid + `"}]`)
		}
		return pgError(403, "42501", `new row violates row-level security policy for table "items"`)
	})
	_, err := s.AddItem(context.Background(), caller, wid, NewItem{Title: "T"})
	if !errors.Is(err, apierr.ErrForbidden) {
		t.Fatalf("got %v", err)
	}
	if strings.Contains(apierr.DetailOf(err), "policy") {
		t.Fatalf("database text leaked into the client detail: %q", apierr.DetailOf(err))
	}
}

func TestItemWritesAreScopedToTheWishlistInThePath(t *testing.T) {
	f, s := newStore(t, func(call) reply { return ok(itemJSON) })
	if _, err := s.UpdateItem(context.Background(), caller, wid, iid, Patch{"title": "x"}); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteItem(context.Background(), caller, wid, iid); err != nil {
		t.Fatal(err)
	}
	for _, c := range f.calls {
		if c.Query.Get("id") != "eq."+iid || c.Query.Get("wishlist_id") != "eq."+wid {
			t.Fatalf("%s must filter on the item and its wishlist, query = %v", c.Method, c.Query)
		}
	}
}

func TestSetClaimed_IsAnAnonymousRPC(t *testing.T) {
	f, s := newStore(t, func(call) reply {
		return ok(`[` + strings.Replace(itemJSON, `"claimed":false`, `"claimed":true`, 1) + `]`)
	})
	out, err := s.SetClaimed(context.Background(), wid, iid, true)
	if err != nil {
		t.Fatal(err)
	}
	c := f.only(t)
	if c.Method != "POST" || !strings.HasSuffix(c.Path, "/rest/v1/rpc/claim_item") {
		t.Fatalf("%s %s", c.Method, c.Path)
	}
	if strings.Contains(c.Header.Get("Authorization"), userTok) {
		t.Fatal("claiming must not depend on a user")
	}
	args := c.json(t)
	if args["p_wishlist_id"] != wid || args["p_item_id"] != iid || args["p_claimed"] != true || len(args) != 3 {
		t.Fatalf("args = %v", args)
	}
	if m := decode(t, out); m["claimed"] != true {
		t.Fatalf("got %s", out)
	}
}

func TestSetClaimed_NoRowIsNotFound(t *testing.T) {
	_, s := newStore(t, func(call) reply { return ok(`[]`) })
	if _, err := s.SetClaimed(context.Background(), wid, iid, true); !errors.Is(err, apierr.ErrNotFound) {
		t.Fatalf("got %v", err)
	}
}

// ---- follows ------------------------------------------------------------------------------------------

func TestFollow(t *testing.T) {
	f, s := newStore(t, func(c call) reply {
		if c.Method == "GET" {
			return ok(`[{"id":"` + wid + `"}]`)
		}
		return reply{201, ``}
	})
	if err := s.Follow(context.Background(), caller, wid); err != nil {
		t.Fatal(err)
	}
	post := f.calls[len(f.calls)-1]
	wantBearer(t, post, userTok)
	if post.Method != "POST" || !strings.HasSuffix(post.Path, "/rest/v1/wishlist_followers") {
		t.Fatalf("%s %s", post.Method, post.Path)
	}
	if !strings.Contains(post.Header.Get("Prefer"), "resolution=ignore-duplicates") || post.Query.Get("on_conflict") != "wishlist_id,user_id" {
		t.Fatalf("following twice must be a no-op: Prefer %q, query %v", post.Header.Get("Prefer"), post.Query)
	}
	body := post.json(t)
	if body["wishlist_id"] != wid || body["user_id"] != userID {
		t.Fatalf("body = %v", body)
	}
}

func TestFollowUnfollowStatus_UnknownWishlistIsNotFound(t *testing.T) {
	f, s := newStore(t, nil)
	ctx := context.Background()
	if err := s.Follow(ctx, caller, wid); !errors.Is(err, apierr.ErrNotFound) {
		t.Errorf("follow: %v", err)
	}
	if err := s.Unfollow(ctx, caller, wid); !errors.Is(err, apierr.ErrNotFound) {
		t.Errorf("unfollow: %v", err)
	}
	if _, err := s.IsFollowing(ctx, caller, wid); !errors.Is(err, apierr.ErrNotFound) {
		t.Errorf("status: %v", err)
	}
	for _, c := range f.calls {
		if c.Method != "GET" {
			t.Fatalf("a %s was sent for a wishlist that does not exist", c.Method)
		}
	}
}

func TestUnfollow(t *testing.T) {
	f, s := newStore(t, func(c call) reply {
		if c.Method == "GET" {
			return ok(`[{"id":"` + wid + `"}]`)
		}
		return reply{204, ``}
	})
	if err := s.Unfollow(context.Background(), caller, wid); err != nil {
		t.Fatal(err)
	}
	del := f.calls[len(f.calls)-1]
	if del.Method != "DELETE" || del.Query.Get("wishlist_id") != "eq."+wid || del.Query.Get("user_id") != "eq."+userID {
		t.Fatalf("%s %v", del.Method, del.Query)
	}
}

func TestIsFollowing(t *testing.T) {
	for _, follows := range []bool{true, false} {
		_, s := newStore(t, func(c call) reply {
			if strings.HasSuffix(c.Path, "/wishlist_followers") && !follows {
				return ok(`[]`)
			}
			return ok(`[{"id":"x"}]`)
		})
		got, err := s.IsFollowing(context.Background(), caller, wid)
		if err != nil || got != follows {
			t.Fatalf("follows=%v: got %v, %v", follows, got, err)
		}
	}
}

// ---- failure mapping ------------------------------------------------------------------------------------------

func TestMapErr(t *testing.T) {
	tests := []struct {
		name  string
		reply reply
		check func(error) bool
	}{
		{"token refused", pgError(401, "PGRST303", "JWT expired"), func(e error) bool { return errors.Is(e, apierr.ErrUnauthorized) }},
		{"rls refusal", pgError(403, "42501", "new row violates row-level security policy"), func(e error) bool { return errors.Is(e, apierr.ErrForbidden) }},
		{"unique violation", pgError(409, "23505", "duplicate key value violates unique constraint"), func(e error) bool { return errors.Is(e, apierr.ErrConflict) }},
		{"foreign key", pgError(409, "23503", "violates foreign key constraint"), func(e error) bool { return errors.Is(e, apierr.ErrNotFound) }},
		{"bad uuid", pgError(400, "22P02", `invalid input syntax for type uuid: "x"`), func(e error) bool { return errors.Is(e, apierr.ErrNotFound) }},
		{"not null", pgError(400, "23502", "null value in column"), func(e error) bool { return errors.Is(e, apierr.ErrInvalid) }},
		{"check", pgError(400, "23514", "violates check constraint"), func(e error) bool { return errors.Is(e, apierr.ErrInvalid) }},
		{"too long", pgError(400, "22001", "value too long"), func(e error) bool { return errors.Is(e, apierr.ErrInvalid) }},
		{"database down", pgError(503, "PGRST000", "Database client error"), func(e error) bool {
			var u *apierr.UnavailableError
			return errors.As(e, &u) && u.RetryAfter == apierr.UnavailableRetrySeconds
		}},
		{"schema cache loading", pgError(503, "PGRST002", "Could not query the database for the schema cache"), func(e error) bool {
			var u *apierr.UnavailableError
			return errors.As(e, &u)
		}},
		{"bad gateway", reply{502, `<html>Bad gateway</html>`}, func(e error) bool {
			var u *apierr.UnavailableError
			return errors.As(e, &u)
		}},
		{"rate limited", reply{429, `{"message":"slow down"}`}, func(e error) bool {
			var r *apierr.RateLimitedError
			return errors.As(e, &r) && r.RetryAfter == apierr.RateLimitedRetrySeconds
		}},
		{"more than one row is our bug, not a 404", pgErrorDetails(406, "PGRST116", "JSON object requested, multiple (or no) rows returned", "The result contains 2 rows"), func(e error) bool {
			return e != nil && !errors.Is(e, apierr.ErrNotFound)
		}},
		{"our own bug is not disguised", pgError(400, "PGRST100", "failed to parse filter"), func(e error) bool {
			return e != nil && !errors.Is(e, apierr.ErrInvalid) && !errors.Is(e, apierr.ErrNotFound) && !errors.Is(e, apierr.ErrForbidden)
		}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, s := newStore(t, func(call) reply { return tt.reply })
			_, err := s.GetWishlist(context.Background(), caller, wid)
			if !tt.check(err) {
				t.Fatalf("got %#v", err)
			}
		})
	}
}

func TestUnreachableDatabaseIsUnavailable(t *testing.T) {
	f := &fakeDB{t: t}
	srv := httptest.NewServer(f)
	client, err := supabase.New(srv.URL, anonKey, configuration.WithRetry(false))
	if err != nil {
		t.Fatal(err)
	}
	srv.Close() // nothing is listening any more

	_, err = NewPostgrest(client.Database()).GetWishlist(context.Background(), caller, wid)
	var u *apierr.UnavailableError
	if !errors.As(err, &u) || u.RetryAfter != apierr.UnavailableRetrySeconds {
		t.Fatalf("got %#v", err)
	}
}

func TestCancelledRequestIsNotAnOutage(t *testing.T) {
	_, s := newStore(t, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := s.GetWishlist(ctx, caller, wid)
	var u *apierr.UnavailableError
	if err == nil || errors.As(err, &u) {
		t.Fatalf("got %#v", err)
	}
}
