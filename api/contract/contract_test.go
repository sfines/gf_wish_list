// Package contract holds black-box HTTP tests for the wishlist API.
//
// It tests the corrected contract in
// openspec/changes/refactor-api-to-go/specs/wishlist-api/spec.md, one test (or a few)
// per scenario. It does NOT target the legacy Deno function, which deliberately
// behaves differently (see "Corrections to the Deno behavior" in that change's
// proposal.md).
//
// Configuration (environment):
//
//	BASE_URL            API root, e.g. http://127.0.0.1:8080
//	SUPABASE_URL        Supabase API root, used only to create test users
//	SUPABASE_ANON_KEY   public anon key for that Supabase project
//
// When these are not set the suite does nothing, so `go test ./...` stays green.
// Email confirmation must be disabled on the Supabase project so test users can
// sign in immediately (it is by default for `supabase start`).
package contract

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"
)

var (
	baseURL     string
	supabaseURL string
	anonKey     string
	httpClient  = &http.Client{
		Timeout: 30 * time.Second,
		// Never follow redirects: a redirect is a contract violation worth seeing.
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse },
	}
)

const missingID = "00000000-0000-4000-8000-000000000000"

func TestMain(m *testing.M) {
	baseURL = strings.TrimRight(os.Getenv("BASE_URL"), "/")
	supabaseURL = strings.TrimRight(os.Getenv("SUPABASE_URL"), "/")
	anonKey = os.Getenv("SUPABASE_ANON_KEY")
	if baseURL == "" || supabaseURL == "" || anonKey == "" {
		fmt.Fprintln(os.Stderr, "contract: skipped (set BASE_URL, SUPABASE_URL and SUPABASE_ANON_KEY to run)")
		os.Exit(0)
	}
	os.Exit(m.Run())
}

// ---- helpers ---------------------------------------------------------------

type resp struct {
	status int
	header http.Header
	raw    []byte
}

func (r resp) obj(t *testing.T) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(r.raw, &m); err != nil {
		t.Fatalf("response is not a JSON object (status %d): %v\n%s", r.status, err, r.raw)
	}
	return m
}

func rawCall(t *testing.T, method, url string, headers map[string]string, body []byte) resp {
	t.Helper()
	var rdr io.Reader
	if body != nil {
		rdr = bytes.NewReader(body)
	}
	req, err := http.NewRequest(method, url, rdr)
	if err != nil {
		t.Fatal(err)
	}
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	res, err := httpClient.Do(req)
	if err != nil {
		t.Fatalf("%s %s: %v", method, url, err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return resp{status: res.StatusCode, header: res.Header, raw: b}
}

// call sends JSON to the API. token "" sends no Authorization header.
func call(t *testing.T, method, path, token string, body any) resp {
	t.Helper()
	h := map[string]string{}
	var b []byte
	if body != nil {
		var err error
		if b, err = json.Marshal(body); err != nil {
			t.Fatal(err)
		}
		h["Content-Type"] = "application/json"
	}
	if token != "" {
		h["Authorization"] = "Bearer " + token
	}
	return rawCall(t, method, baseURL+path, h, b)
}

var userSeq int

// newUser creates a confirmed user in Supabase Auth and returns its access token and id.
func newUser(t *testing.T) (token, id string) {
	t.Helper()
	userSeq++
	email := fmt.Sprintf("contract-%d-%d@example.test", time.Now().UnixNano(), userSeq)
	b, _ := json.Marshal(map[string]any{"email": email, "password": "Passw0rd!contract"})
	r := rawCall(t, "POST", supabaseURL+"/auth/v1/signup",
		map[string]string{"apikey": anonKey, "Authorization": "Bearer " + anonKey, "Content-Type": "application/json"}, b)
	if r.status != 200 {
		t.Fatalf("creating test user failed (status %d): %s\n(is email confirmation disabled on the test Supabase?)", r.status, r.raw)
	}
	m := r.obj(t)
	tok, _ := m["access_token"].(string)
	user, _ := m["user"].(map[string]any)
	uid, _ := user["id"].(string)
	if tok == "" || uid == "" {
		t.Fatalf("signup did not return a session: %s", r.raw)
	}
	return tok, uid
}

func wantStatus(t *testing.T, r resp, want int) {
	t.Helper()
	if r.status != want {
		t.Fatalf("want status %d, got %d: %s", want, r.status, r.raw)
	}
}

func mustOK(t *testing.T, r resp) map[string]any {
	t.Helper()
	wantStatus(t, r, 200)
	return r.obj(t)
}

func mustCreated(t *testing.T, r resp, locationPrefix string) map[string]any {
	t.Helper()
	wantStatus(t, r, 201)
	m := r.obj(t)
	want := locationPrefix + "/" + str(m, "id")
	if loc := r.header.Get("Location"); loc != want {
		t.Fatalf("Location = %q, want %q", loc, want)
	}
	return m
}

func mustNoContent(t *testing.T, r resp) {
	t.Helper()
	wantStatus(t, r, 204)
	if len(r.raw) != 0 {
		t.Fatalf("204 response has a body: %q", r.raw)
	}
}

func createWishlist(t *testing.T, token, name string) map[string]any {
	t.Helper()
	return mustCreated(t, call(t, "POST", "/wishlists", token, map[string]any{"name": name, "description": "d"}), "/wishlists")
}

func addItem(t *testing.T, token, wid string, body map[string]any) map[string]any {
	t.Helper()
	return mustCreated(t, call(t, "POST", "/wishlists/"+wid+"/items", token, body), "/wishlists/"+wid+"/items")
}

func str(m map[string]any, k string) string { s, _ := m[k].(string); return s }
func itemsOf(m map[string]any) []any        { a, _ := m["items"].([]any); return a }
func jsonOf(v any) string                   { b, _ := json.Marshal(v); return string(b) }

// assertError checks the status is one of statuses and the body is RFC 9457
// problem details that leak no internals.
func assertError(t *testing.T, r resp, statuses ...int) {
	t.Helper()
	ok := false
	for _, s := range statuses {
		if r.status == s {
			ok = true
		}
	}
	if !ok {
		t.Fatalf("want status in %v, got %d: %s", statuses, r.status, r.raw)
	}
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/problem+json") {
		t.Fatalf("Content-Type = %q, want application/problem+json", ct)
	}
	m := r.obj(t)
	if got, _ := m["status"].(float64); int(got) != r.status {
		t.Fatalf("body status %v != HTTP status %d: %s", m["status"], r.status, r.raw)
	}
	for _, k := range []string{"type", "title", "detail", "instance"} {
		if s, _ := m[k].(string); s == "" {
			t.Fatalf("problem member %q missing or empty: %s", k, r.raw)
		}
	}
	for _, leak := range []string{"SQLSTATE", "violates", "duplicate key", "PGRST", "pgx", "relation \"", "JSON object requested"} {
		if strings.Contains(string(r.raw), leak) {
			t.Fatalf("problem details leak internal text %q: %s", leak, r.raw)
		}
	}
}

// ---- Request authentication ---------------------------------------------------

func TestAuth_MissingToken(t *testing.T) {
	assertError(t, call(t, "GET", "/wishlists", "", nil), 401)
}

func TestAuth_InvalidToken(t *testing.T) {
	assertError(t, call(t, "GET", "/wishlists", "not-a-jwt", nil), 401)
}

func TestAuth_PublicRoutesNeedNoToken(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "Public")
	mustOK(t, call(t, "GET", "/wishlists/shared/"+str(w, "share_token"), "", nil))
}

// ---- Ownership is enforced by the data layer -------------------------------------

func TestOwnership_NonOwnerCannotUpdate(t *testing.T) {
	owner, _ := newUser(t)
	other, _ := newUser(t)
	w := createWishlist(t, owner, "Mine")
	assertError(t, call(t, "PATCH", "/wishlists/"+str(w, "id"), other, map[string]any{"name": "Hacked"}), 403, 404)
	got := mustOK(t, call(t, "GET", "/wishlists/"+str(w, "id"), owner, nil))
	if str(got, "name") != "Mine" {
		t.Fatalf("name changed to %q", str(got, "name"))
	}
}

// ---- Sign up ------------------------------------------------------------------------

func TestSignup(t *testing.T) {
	email := fmt.Sprintf("signup-%d@example.test", time.Now().UnixNano())
	body := map[string]any{"email": email, "password": "Passw0rd!contract", "name": "Ada"}

	r := call(t, "POST", "/signup", "", body)
	wantStatus(t, r, 201)
	b, _ := json.Marshal(map[string]any{"email": email, "password": "Passw0rd!contract"})
	login := rawCall(t, "POST", supabaseURL+"/auth/v1/token?grant_type=password",
		map[string]string{"apikey": anonKey, "Content-Type": "application/json"}, b)
	if login.status != 200 {
		t.Fatalf("created user cannot sign in: %d %s", login.status, login.raw)
	}

	t.Run("already registered", func(t *testing.T) {
		assertError(t, call(t, "POST", "/signup", "", body), 409)
	})
	t.Run("weak password", func(t *testing.T) {
		weak := map[string]any{"email": "weak-" + email, "password": "x", "name": "Ada"}
		assertError(t, call(t, "POST", "/signup", "", weak), 422)
	})
}

// ---- List the caller's wishlists ------------------------------------------------------

func TestList_OwnedAndFollowed(t *testing.T) {
	a, _ := newUser(t)
	c, _ := newUser(t)
	x := createWishlist(t, c, "Followed")
	addItem(t, c, str(x, "id"), map[string]any{"title": "Thing"})
	w1 := createWishlist(t, a, "First")
	time.Sleep(20 * time.Millisecond)
	w2 := createWishlist(t, a, "Second")
	mustNoContent(t, call(t, "PUT", "/wishlists/"+str(x, "id")+"/follow", a, nil))

	m := mustOK(t, call(t, "GET", "/wishlists", a, nil))
	owned, _ := m["wishlists"].([]any)
	following, _ := m["following"].([]any)
	if len(owned) != 2 || len(following) != 1 {
		t.Fatalf("owned=%d following=%d, want 2 and 1: %s", len(owned), len(following), jsonOf(m))
	}
	if str(owned[0].(map[string]any), "id") != str(w2, "id") || str(owned[1].(map[string]any), "id") != str(w1, "id") {
		t.Fatalf("owned wishlists not newest first: %s", jsonOf(m))
	}
	f := following[0].(map[string]any)
	if str(f, "id") != str(x, "id") || len(itemsOf(f)) != 1 {
		t.Fatalf("followed wishlist wrong or missing items: %s", jsonOf(f))
	}
}

func TestList_NewUser(t *testing.T) {
	u, _ := newUser(t)
	m := mustOK(t, call(t, "GET", "/wishlists", u, nil))
	owned, ok1 := m["wishlists"].([]any)
	following, ok2 := m["following"].([]any)
	if !ok1 || !ok2 || len(owned) != 0 || len(following) != 0 {
		t.Fatalf("want empty arrays, got %s", jsonOf(m))
	}
}

// ---- Create / read / update / delete a wishlist ---------------------------------------------

func TestWishlist_Create(t *testing.T) {
	u, uid := newUser(t)
	w := mustCreated(t, call(t, "POST", "/wishlists", u, map[string]any{"name": "Birthday"}), "/wishlists")
	if str(w, "share_token") == "" || str(w, "user_id") != uid || str(w, "name") != "Birthday" {
		t.Fatalf("unexpected wishlist: %s", jsonOf(w))
	}
	if items, ok := w["items"].([]any); !ok || len(items) != 0 {
		t.Fatalf("items must be an empty array: %s", jsonOf(w))
	}
}

func TestWishlist_ReadByIDAndToken(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "Readable")
	addItem(t, u, str(w, "id"), map[string]any{"title": "A"})

	byID := mustOK(t, call(t, "GET", "/wishlists/"+str(w, "id"), u, nil))
	if len(itemsOf(byID)) != 1 {
		t.Fatalf("by id: want 1 item: %s", jsonOf(byID))
	}
	byTok := mustOK(t, call(t, "GET", "/wishlists/shared/"+str(w, "share_token"), "", nil))
	if str(byTok, "id") != str(w, "id") || len(itemsOf(byTok)) != 1 {
		t.Fatalf("by token: %s", jsonOf(byTok))
	}
}

func TestWishlist_UnknownOrMalformedIDIs404(t *testing.T) {
	u, _ := newUser(t)
	assertError(t, call(t, "GET", "/wishlists/"+missingID, u, nil), 404)
	assertError(t, call(t, "GET", "/wishlists/not-a-uuid", u, nil), 404)
	assertError(t, call(t, "GET", "/wishlists/shared/no-such-token", "", nil), 404)
}

func TestWishlist_Update(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "Old")
	path := "/wishlists/" + str(w, "id")

	up := mustOK(t, call(t, "PATCH", path, u, map[string]any{"name": "New"}))
	if str(up, "name") != "New" {
		t.Fatalf("name not updated: %s", jsonOf(up))
	}
	t.Run("read-only field rejected", func(t *testing.T) {
		assertError(t, call(t, "PATCH", path, u, map[string]any{"share_token": "x"}), 422)
		if got := mustOK(t, call(t, "GET", path, u, nil)); str(got, "share_token") != str(w, "share_token") {
			t.Fatalf("share_token changed: %s", jsonOf(got))
		}
	})
	t.Run("empty body rejected", func(t *testing.T) {
		assertError(t, call(t, "PATCH", path, u, map[string]any{}), 422)
	})
}

func TestWishlist_Delete(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "Doomed")
	path := "/wishlists/" + str(w, "id")
	mustNoContent(t, call(t, "DELETE", path, u, nil))
	assertError(t, call(t, "GET", path, u, nil), 404)
}

// ---- Sharing -----------------------------------------------------------------------------------

// legacyWishlist inserts a wishlist the way old data exists in production: owned
// by the user, with NO share token. It writes through Supabase's REST API as the
// owner, so row-level security applies exactly as it would for the owner.
func legacyWishlist(t *testing.T, token, userID, name string) string {
	t.Helper()
	b, _ := json.Marshal(map[string]any{"user_id": userID, "name": name, "share_token": nil})
	r := rawCall(t, "POST", supabaseURL+"/rest/v1/wishlists", map[string]string{
		"apikey": anonKey, "Authorization": "Bearer " + token,
		"Content-Type": "application/json", "Prefer": "return=representation",
	}, b)
	if r.status != 201 {
		t.Fatalf("inserting a legacy wishlist failed (status %d): %s", r.status, r.raw)
	}
	var rows []map[string]any
	if err := json.Unmarshal(r.raw, &rows); err != nil || len(rows) != 1 || str(rows[0], "id") == "" {
		t.Fatalf("unexpected insert response: %s", r.raw)
	}
	if rows[0]["share_token"] != nil {
		t.Fatalf("the legacy row has a share token: %s", r.raw)
	}
	return str(rows[0], "id")
}

// A wishlist created before share tokens existed has none, so the owner could
// never share it: the link was built from the missing token (".../?share=null").
func TestShare_GivesALegacyWishlistATokenThatWorks(t *testing.T) {
	owner, ownerID := newUser(t)
	id := legacyWishlist(t, owner, ownerID, "Legacy")

	// Before sharing: private. Nobody can open it, not even by guessing "null".
	if got := call(t, "GET", "/wishlists/"+id, owner, nil).obj(t); got["share_token"] != nil {
		t.Fatalf("precondition: expected no token, got %v", got["share_token"])
	}
	assertError(t, call(t, "GET", "/wishlists/shared/null", "", nil), 404)

	r := call(t, "PUT", "/wishlists/"+id+"/share", owner, nil)
	wantStatus(t, r, 200)
	w := r.obj(t)
	token := str(w, "share_token")
	if token == "" || str(w, "id") != id {
		t.Fatalf("PUT /share must return the wishlist with a token: %s", r.raw)
	}
	if _, ok := w["items"].([]any); !ok {
		t.Fatalf("the wishlist should include its items: %s", r.raw)
	}

	// The token works for someone with no account.
	shared := call(t, "GET", "/wishlists/shared/"+token, "", nil)
	wantStatus(t, shared, 200)
	if str(shared.obj(t), "id") != id {
		t.Fatalf("the share link opens a different wishlist: %s", shared.raw)
	}

	// Asking again returns the same token: a link already handed out keeps working.
	again := call(t, "PUT", "/wishlists/"+id+"/share", owner, nil)
	wantStatus(t, again, 200)
	if got := str(again.obj(t), "share_token"); got != token {
		t.Fatalf("a second PUT changed the token: %q then %q", token, got)
	}
}

func TestShare_KeepsTheTokenOfAWishlistThatAlreadyHasOne(t *testing.T) {
	owner, _ := newUser(t)
	w := createWishlist(t, owner, "Has a token")
	want := str(w, "share_token")
	if want == "" {
		t.Fatal("a new wishlist should have a token")
	}
	r := call(t, "PUT", "/wishlists/"+str(w, "id")+"/share", owner, nil)
	wantStatus(t, r, 200)
	if got := str(r.obj(t), "share_token"); got != want {
		t.Fatalf("token changed from %q to %q", want, got)
	}
}

func TestShare_OnlyTheOwnerCanShare(t *testing.T) {
	owner, ownerID := newUser(t)
	other, _ := newUser(t)
	legacy := legacyWishlist(t, owner, ownerID, "Private legacy")
	tokened := createWishlist(t, owner, "Has a token")

	// Someone else cannot even see a private wishlist, so it does not exist for them.
	assertError(t, call(t, "PUT", "/wishlists/"+legacy+"/share", other, nil), 404)
	// A wishlist they can read (it is shared) is still not theirs to manage.
	assertError(t, call(t, "PUT", "/wishlists/"+str(tokened, "id")+"/share", other, nil), 403)

	// And the refused attempt did not hand the private wishlist a token.
	if got := call(t, "GET", "/wishlists/"+legacy, owner, nil).obj(t); got["share_token"] != nil {
		t.Fatalf("a refused request created a token: %v", got["share_token"])
	}
}

func TestShare_RequiresAUserAndAKnownWishlist(t *testing.T) {
	owner, _ := newUser(t)
	assertError(t, call(t, "PUT", "/wishlists/00000000-0000-0000-0000-000000000000/share", "", nil), 401)
	assertError(t, call(t, "PUT", "/wishlists/00000000-0000-0000-0000-000000000000/share", owner, nil), 404)
	assertError(t, call(t, "PUT", "/wishlists/not-a-uuid/share", owner, nil), 404)

	r := call(t, "POST", "/wishlists/00000000-0000-0000-0000-000000000000/share", owner, nil)
	assertError(t, r, 405)
	if allow := strings.ToUpper(r.header.Get("Allow")); !strings.Contains(allow, "PUT") {
		t.Fatalf("Allow = %q, want PUT", allow)
	}
}

// ---- Items ----------------------------------------------------------------------------------

func TestItem_AddDefaultsTitle(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	it := addItem(t, u, str(w, "id"), map[string]any{"url": "https://example.com/p"})
	if str(it, "title") != "New Item" {
		t.Fatalf("title = %q, want New Item", str(it, "title"))
	}
}

func TestItem_ImageFieldsPersisted(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	it := addItem(t, u, str(w, "id"), map[string]any{
		"title": "T", "image_url": "https://img/1.jpg", "image_urls": []string{"https://img/1.jpg", "https://img/2.jpg"},
	})
	urls, _ := it["image_urls"].([]any)
	if str(it, "image_url") != "https://img/1.jpg" || len(urls) != 2 {
		t.Fatalf("image fields not persisted: %s", jsonOf(it))
	}
}

func TestItem_UpdateAndSelectImage(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	wid := str(w, "id")
	it := addItem(t, u, wid, map[string]any{"title": "Shoes", "description": "blue", "url": "https://example.com/s"})
	path := "/wishlists/" + wid + "/items/" + str(it, "id")

	up := mustOK(t, call(t, "PATCH", path, u, map[string]any{"title": "Socks"}))
	if str(up, "title") != "Socks" || str(up, "description") != "blue" || str(up, "url") != "https://example.com/s" {
		t.Fatalf("partial update changed other fields: %s", jsonOf(up))
	}
	img := mustOK(t, call(t, "PATCH", path, u, map[string]any{"image_url": "https://example.com/a.jpg"}))
	if str(img, "image_url") != "https://example.com/a.jpg" || str(img, "title") != "Socks" {
		t.Fatalf("image not selected: %s", jsonOf(img))
	}
	t.Run("unknown field rejected", func(t *testing.T) {
		assertError(t, call(t, "PATCH", path, u, map[string]any{"wishlist_id": missingID}), 422)
	})
}

func TestItem_Delete(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	wid := str(w, "id")
	it := addItem(t, u, wid, map[string]any{"title": "X"})
	mustNoContent(t, call(t, "DELETE", "/wishlists/"+wid+"/items/"+str(it, "id"), u, nil))
	if got := mustOK(t, call(t, "GET", "/wishlists/"+wid, u, nil)); len(itemsOf(got)) != 0 {
		t.Fatalf("item still present: %s", jsonOf(got))
	}
}

func TestItem_MustBelongToWishlistInPath(t *testing.T) {
	u, _ := newUser(t)
	a := createWishlist(t, u, "A")
	b := createWishlist(t, u, "B")
	it := addItem(t, u, str(b, "id"), map[string]any{"title": "OfB"})
	wrong := "/wishlists/" + str(a, "id") + "/items/" + str(it, "id")

	assertError(t, call(t, "DELETE", wrong, u, nil), 404)
	assertError(t, call(t, "PATCH", wrong, u, map[string]any{"title": "x"}), 404)
	assertError(t, call(t, "PUT", wrong+"/claim", "", nil), 404)
	if got := mustOK(t, call(t, "GET", "/wishlists/"+str(b, "id"), u, nil)); len(itemsOf(got)) != 1 {
		t.Fatalf("item of B was affected: %s", jsonOf(got))
	}
}

func TestItem_AddToMissingWishlistLeaksNothing(t *testing.T) {
	u, _ := newUser(t)
	assertError(t, call(t, "POST", "/wishlists/"+missingID+"/items", u, map[string]any{"title": "x"}), 403, 404)
}

// ---- Claim an item ----------------------------------------------------------------------------

func TestClaim(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	it := addItem(t, u, str(w, "id"), map[string]any{"title": "Orig", "description": "keep"})
	path := "/wishlists/" + str(w, "id") + "/items/" + str(it, "id") + "/claim"

	// No user token: visitors claim with no credentials.
	if got := mustOK(t, call(t, "PUT", path, "", nil)); got["claimed"] != true {
		t.Fatalf("claim: %s", jsonOf(got))
	}
	t.Run("repeat is idempotent", func(t *testing.T) {
		if got := mustOK(t, call(t, "PUT", path, "", nil)); got["claimed"] != true {
			t.Fatalf("second claim: %s", jsonOf(got))
		}
	})
	t.Run("body cannot change other fields", func(t *testing.T) {
		got := mustOK(t, call(t, "PUT", path, "", map[string]any{"title": "Hijack"}))
		if str(got, "title") != "Orig" || str(got, "description") != "keep" {
			t.Fatalf("claim changed other fields: %s", jsonOf(got))
		}
	})
	t.Run("release", func(t *testing.T) {
		if got := mustOK(t, call(t, "DELETE", path, "", nil)); got["claimed"] != false {
			t.Fatalf("release: %s", jsonOf(got))
		}
	})
}

// ---- Follow and unfollow --------------------------------------------------------------------------

func TestFollow_Lifecycle(t *testing.T) {
	owner, _ := newUser(t)
	fan, _ := newUser(t)
	w := createWishlist(t, owner, "W")
	path := "/wishlists/" + str(w, "id") + "/follow"

	mustNoContent(t, call(t, "PUT", path, fan, nil))
	if m := mustOK(t, call(t, "GET", path, fan, nil)); m["is_following"] != true {
		t.Fatalf("want is_following true: %s", jsonOf(m))
	}
	mustNoContent(t, call(t, "PUT", path, fan, nil)) // following twice is a no-op
	list := mustOK(t, call(t, "GET", "/wishlists", fan, nil))
	if f, _ := list["following"].([]any); len(f) != 1 {
		t.Fatalf("followed twice but listed %d times: %s", len(f), jsonOf(list))
	}
	mustNoContent(t, call(t, "DELETE", path, fan, nil))
	mustNoContent(t, call(t, "DELETE", path, fan, nil)) // unfollowing when not following is fine
	if m := mustOK(t, call(t, "GET", path, fan, nil)); m["is_following"] != false {
		t.Fatalf("want is_following false: %s", jsonOf(m))
	}
}

// ---- Methods, routes and validation ------------------------------------------------------------------

func TestMethods_UnsupportedVerbIs405WithAllow(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	r := call(t, "POST", "/wishlists/"+str(w, "id")+"/follow", u, nil)
	assertError(t, r, 405)
	allow := strings.ToUpper(r.header.Get("Allow"))
	for _, m := range []string{"GET", "PUT", "DELETE"} {
		if !strings.Contains(allow, m) {
			t.Fatalf("Allow = %q, want it to include %s", allow, m)
		}
	}
}

// Anyone can ask which release the API is running; it needs no account.
func TestVersion_IsPublicAndNamesTheBuild(t *testing.T) {
	r := call(t, "GET", "/version", "", nil)
	wantStatus(t, r, 200)
	m := r.obj(t)
	if len(m) != 2 || str(m, "version") == "" || str(m, "commit") == "" {
		t.Fatalf("want exactly a non-empty version and commit, got %s", r.raw)
	}
}

// The health probe is public and answers on /health. The retired /healthz path
// is not served; on Cloud Run its 404 comes from Google's front end, not the API.
func TestHealth_IsPublicOnHealthPath(t *testing.T) {
	wantStatus(t, call(t, "GET", "/health", "", nil), 200)
	wantStatus(t, call(t, "GET", "/healthz", "", nil), 404)
}

func TestMethods_UnknownRouteIs404(t *testing.T) {
	assertError(t, call(t, "GET", "/does-not-exist", "", nil), 404)
}

func TestValidation(t *testing.T) {
	u, _ := newUser(t)
	h := map[string]string{"Authorization": "Bearer " + u}

	t.Run("malformed JSON", func(t *testing.T) {
		hh := map[string]string{"Authorization": h["Authorization"], "Content-Type": "application/json"}
		assertError(t, rawCall(t, "POST", baseURL+"/wishlists", hh, []byte("{")), 400)
	})
	t.Run("wrong media type", func(t *testing.T) {
		hh := map[string]string{"Authorization": h["Authorization"], "Content-Type": "text/plain"}
		assertError(t, rawCall(t, "POST", baseURL+"/wishlists", hh, []byte(`{"name":"x"}`)), 415)
	})
	t.Run("missing required field", func(t *testing.T) {
		r := call(t, "POST", "/wishlists", u, map[string]any{})
		assertError(t, r, 422)
		if d, _ := r.obj(t)["detail"].(string); !strings.Contains(strings.ToLower(d), "name") {
			t.Fatalf("detail should name the field: %s", r.raw)
		}
	})
}

// Item URLs are shown to every visitor of a shared wishlist as links and images,
// so a stored javascript: or data: URL would run in a visitor's session.
func TestItem_RejectsNonWebURLs(t *testing.T) {
	u, _ := newUser(t)
	w := createWishlist(t, u, "W")
	id := str(w, "id")
	for _, field := range []string{"url", "image_url"} {
		for _, bad := range []string{"javascript:alert(document.cookie)", "data:text/html,x", "//evil.example/x", "https://"} {
			assertError(t, call(t, "POST", "/wishlists/"+id+"/items", u, map[string]any{field: bad}), 422)
		}
	}
	assertError(t, call(t, "POST", "/wishlists/"+id+"/items", u,
		map[string]any{"image_urls": []string{"https://ok.example/a.png", "javascript:x"}}), 422)

	// Nothing was stored, and a later PATCH cannot introduce one either.
	it := addItem(t, u, id, map[string]any{"title": "T", "url": "https://example.com/p"})
	assertError(t, call(t, "PATCH", "/wishlists/"+id+"/items/"+str(it, "id"), u, map[string]any{"url": "javascript:x"}), 422)

	got := call(t, "GET", "/wishlists/"+id, u, nil)
	wantStatus(t, got, 200)
	items, _ := got.obj(t)["items"].([]any)
	if len(items) != 1 || str(items[0].(map[string]any), "url") != "https://example.com/p" {
		t.Fatalf("a rejected request changed the wishlist: %s", got.raw)
	}
}

// ---- Response conventions and CORS ----------------------------------------------------------------------

func TestResponses_Headers(t *testing.T) {
	u, _ := newUser(t)
	r := call(t, "GET", "/wishlists", u, nil)
	wantStatus(t, r, 200)
	if ct := r.header.Get("Content-Type"); !strings.HasPrefix(ct, "application/json") {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := r.header.Get("Cache-Control"); !strings.Contains(cc, "no-store") {
		t.Fatalf("Cache-Control = %q, want no-store", cc)
	}
}

func TestCORS_PreflightForMutatingMethod(t *testing.T) {
	r := rawCall(t, "OPTIONS", baseURL+"/wishlists/"+missingID, map[string]string{
		"Origin":                         "http://localhost:5173",
		"Access-Control-Request-Method":  "PATCH",
		"Access-Control-Request-Headers": "authorization,content-type",
	}, nil)
	if r.status < 200 || r.status > 299 {
		t.Fatalf("preflight status %d: %s", r.status, r.raw)
	}
	if r.header.Get("Access-Control-Allow-Origin") == "" {
		t.Fatal("missing Access-Control-Allow-Origin")
	}
	if !strings.Contains(strings.ToUpper(r.header.Get("Access-Control-Allow-Methods")), "PATCH") {
		t.Fatalf("Allow-Methods = %q, want PATCH", r.header.Get("Access-Control-Allow-Methods"))
	}
	if !strings.Contains(strings.ToLower(r.header.Get("Access-Control-Allow-Headers")), "authorization") {
		t.Fatalf("Allow-Headers = %q", r.header.Get("Access-Control-Allow-Headers"))
	}
}

func TestCORS_ExposesRetryAfter(t *testing.T) {
	r := call(t, "GET", "/does-not-exist", "", nil)
	if !strings.Contains(strings.ToLower(r.header.Get("Access-Control-Expose-Headers")), "retry-after") {
		t.Fatalf("Access-Control-Expose-Headers = %q, want Retry-After", r.header.Get("Access-Control-Expose-Headers"))
	}
}
