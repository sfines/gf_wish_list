package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/sfines/gf_wish_list/api/internal/apierr"
	"github.com/sfines/gf_wish_list/api/internal/images"
	"github.com/sfines/gf_wish_list/api/internal/store"
)

func pngBytes(t *testing.T, w, h int) string {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	img.Set(0, 0, color.RGBA{R: 200, A: 255})
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.String()
}

func imageHarness(t *testing.T) (*harness, *images.Memory) {
	t.Helper()
	h := newHarness(fakeSigner{})
	mem := images.NewMemory()
	h.srv.Images = mem
	h.srv.Signed = images.NewCache(mem, 15*time.Minute, nil)
	return h, mem
}

const imagePath = "/wishlists/" + wid + "/items/" + iid + "/image"

func TestUploadStoresAndReturnsSignedURL(t *testing.T) {
	h, mem := imageHarness(t)
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 4, 4))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if mem.Len() != 1 {
		t.Fatalf("stored %d objects, want 1", mem.Len())
	}
	if h.st.setPath == nil || !strings.HasPrefix(*h.st.setPath, "items/"+iid+"/") || !strings.HasSuffix(*h.st.setPath, ".png") {
		t.Fatalf("path = %v", h.st.setPath)
	}
	var item map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &item); err != nil {
		t.Fatal(err)
	}
	if item["image_uploaded"] != true || item["image_url"] != "memory://"+*h.st.setPath {
		t.Fatalf("item = %v", item)
	}
	if _, leaked := item["image_path"]; leaked {
		t.Fatal("image_path reached the client")
	}
}

func TestUploadRejections(t *testing.T) {
	tall := pngBytes(t, 1, 8193)
	cases := []struct {
		name        string
		contentType string
		body        string
		want        int
	}{
		{"svg declared", "image/svg+xml", "<svg/>", http.StatusUnsupportedMediaType},
		{"text declared as png", "image/png", "not an image", http.StatusUnsupportedMediaType},
		{"png bytes declared as jpeg", "image/jpeg", pngBytes(t, 2, 2), http.StatusUnprocessableEntity},
		{"too tall", "image/png", tall, http.StatusUnprocessableEntity},
		{"over 5 MiB", "image/png", pngBytes(t, 2, 2) + strings.Repeat("0", 5<<20), http.StatusRequestEntityTooLarge},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			h, mem := imageHarness(t)
			rec := h.do("PUT", imagePath, "user", tc.contentType, tc.body)
			if rec.Code != tc.want {
				t.Fatalf("status %d, want %d: %s", rec.Code, tc.want, rec.Body)
			}
			if mem.Len() != 0 || h.st.setPath != nil {
				t.Fatal("a rejected upload reached storage or the database")
			}
		})
	}
}

func TestUploadNotConfigured(t *testing.T) {
	h := newHarness(fakeSigner{})
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("status %d, want 503", rec.Code)
	}
}

func TestUploadRefusedWhileExternalImageSet(t *testing.T) {
	h, mem := imageHarness(t)
	link := "https://example.com/a.jpg"
	h.st.image = store.ItemImage{URL: &link}
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusConflict || mem.Len() != 0 {
		t.Fatalf("status %d, stored %d; want 409 and nothing stored", rec.Code, mem.Len())
	}
}

func TestUploadRefusedForNonOwnerBeforeReadingBody(t *testing.T) {
	h, mem := imageHarness(t)
	h.st.err = apierr.ErrForbidden
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusForbidden || mem.Len() != 0 {
		t.Fatalf("status %d, stored %d; want 403 and nothing stored", rec.Code, mem.Len())
	}
}

func TestUploadRequiresSignIn(t *testing.T) {
	h, mem := imageHarness(t)
	rec := h.do("PUT", imagePath, "", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusUnauthorized || mem.Len() != 0 {
		t.Fatalf("status %d, stored %d; want 401 and nothing stored", rec.Code, mem.Len())
	}
}

func TestReplaceOnClaimedItemDeletesOldObject(t *testing.T) {
	h, mem := imageHarness(t)
	old := "items/" + iid + "/old.png"
	if err := mem.Put(nil, old, "image/png", []byte("x")); err != nil {
		t.Fatal(err)
	}
	h.st.image = store.ItemImage{Path: &old, Claimed: true}
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if mem.Has(old) {
		t.Fatal("old object of a claimed item was kept")
	}
}

func TestReplaceOnUnclaimedItemLeavesOldObjectForSweeper(t *testing.T) {
	h, mem := imageHarness(t)
	old := "items/" + iid + "/old.png"
	if err := mem.Put(nil, old, "image/png", []byte("x")); err != nil {
		t.Fatal(err)
	}
	h.st.image = store.ItemImage{Path: &old, Claimed: false}
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if !mem.Has(old) {
		t.Fatal("old object of an unclaimed item was deleted at request time")
	}
}

func TestDeleteImage(t *testing.T) {
	h, mem := imageHarness(t)
	obj := "items/" + iid + "/x.png"
	_ = mem.Put(nil, obj, "image/png", []byte("x"))
	h.st.image = store.ItemImage{Path: &obj, Claimed: true}
	rec := h.do("DELETE", imagePath, "user", "", "")
	if rec.Code != http.StatusNoContent || mem.Has(obj) || h.st.setPath != nil {
		t.Fatalf("status %d, object kept %v, path %v", rec.Code, mem.Has(obj), h.st.setPath)
	}

	h.st.image = store.ItemImage{}
	rec = h.do("DELETE", imagePath, "user", "", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("delete with no image: status %d, want 404", rec.Code)
	}
}

func TestEditCannotLinkExternalImageOverUpload(t *testing.T) {
	h, _ := imageHarness(t)
	path := "/wishlists/" + wid + "/items/" + iid
	obj := "items/" + iid + "/x.png"
	h.st.image = store.ItemImage{Path: &obj}
	rec := h.do("PATCH", path, "user", "application/json", `{"image_url":"https://example.com/a.jpg"}`)
	if rec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("status %d, want 422: %s", rec.Code, rec.Body)
	}
}

func TestReadsShowSignedURLAndNeverPath(t *testing.T) {
	h, _ := imageHarness(t)
	obj := "items/" + iid + "/x.png"
	body := h.st.itemJSON(&obj)
	out := h.srv.present(httptest.NewRequest(http.MethodGet, "/", nil), body)
	var item map[string]any
	if err := json.Unmarshal(out, &item); err != nil {
		t.Fatal(err)
	}
	if item["image_url"] != "memory://"+obj || item["image_uploaded"] != true {
		t.Fatalf("item = %v", item)
	}
	if strings.Contains(string(out), "image_path") {
		t.Fatal("image_path present in output")
	}
}

// brokenDelete fails every object delete; storage outages must not fail requests.
type brokenDelete struct{ images.Store }

func (brokenDelete) Delete(context.Context, string) error { return errors.New("bucket unreachable") }

// brokenSign cannot sign; the item must still be returned, without its image.
type brokenSign struct{ images.Store }

func (brokenSign) SignedURL(context.Context, string) (string, error) {
	return "", errors.New("iam signBlob denied")
}

func TestRemoveFromUnclaimedItemKeepsObjectForSweeper(t *testing.T) {
	h, mem := imageHarness(t)
	obj := "items/" + iid + "/x.png"
	_ = mem.Put(context.Background(), obj, "image/png", []byte("x"))
	h.st.image = store.ItemImage{Path: &obj, Claimed: false}
	rec := h.do("DELETE", imagePath, "user", "", "")
	if rec.Code != http.StatusNoContent || !mem.Has(obj) {
		t.Fatalf("status %d, object present %v; want 204 and object kept", rec.Code, mem.Has(obj))
	}
}

func TestRemovedUploadShowsExternalLinkAgain(t *testing.T) {
	h, _ := imageHarness(t)
	link := "https://example.com/a.jpg"
	body := []byte(`{"id":"` + iid + `","wishlist_id":"` + wid + `","title":"t","image_url":"` + link + `","image_path":null,"claimed":false,"created_at":"2026"}`)
	var item map[string]any
	if err := json.Unmarshal(h.srv.present(httptest.NewRequest(http.MethodGet, "/", nil), body), &item); err != nil {
		t.Fatal(err)
	}
	if item["image_url"] != link || item["image_uploaded"] != false {
		t.Fatalf("item = %v", item)
	}
}

func TestFailedUploadKeepsOldImage(t *testing.T) {
	h, mem := imageHarness(t)
	old := "items/" + iid + "/old.png"
	_ = mem.Put(context.Background(), old, "image/png", []byte("old"))
	h.st.image = store.ItemImage{Path: &old, Claimed: true}
	h.st.setErr = errors.New("database write failed")
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code < 500 {
		t.Fatalf("status %d, want a server error", rec.Code)
	}
	if !mem.Has(old) {
		t.Fatal("old image deleted although the replacement failed")
	}
	if mem.Len() != 1 {
		t.Fatalf("%d objects stored, want only the old one: the new upload was not cleaned up", mem.Len())
	}
}

func TestUnsignableImageReturnsItemWithoutURL(t *testing.T) {
	h, mem := imageHarness(t)
	h.srv.Signed = images.NewCache(brokenSign{mem}, 15*time.Minute, nil)
	obj := "items/" + iid + "/x.png"
	out := h.srv.present(httptest.NewRequest(http.MethodGet, "/", nil), h.st.itemJSON(&obj))
	var item map[string]any
	if err := json.Unmarshal(out, &item); err != nil {
		t.Fatal(err)
	}
	if item["image_url"] != nil || item["image_uploaded"] != true {
		t.Fatalf("item = %v; want image_url null and image_uploaded true", item)
	}
	if !strings.Contains(h.log.String(), "sign image") {
		t.Fatal("signing failure was not logged")
	}
}

func TestStorageCleanupFailureDoesNotFailRequest(t *testing.T) {
	h, mem := imageHarness(t)
	h.srv.Images = brokenDelete{mem}
	obj := "items/" + iid + "/x.png"
	_ = mem.Put(context.Background(), obj, "image/png", []byte("x"))
	h.st.image = store.ItemImage{Path: &obj, Claimed: true}
	rec := h.do("DELETE", imagePath, "user", "", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("status %d, want 204", rec.Code)
	}
	if !strings.Contains(h.log.String(), "image cleanup failed") {
		t.Fatal("cleanup failure was not logged")
	}
}

func TestDeleteItemCleansClaimedObjectOnly(t *testing.T) {
	h, mem := imageHarness(t)
	claimedObj := "items/" + iid + "/claimed.png"
	_ = mem.Put(context.Background(), claimedObj, "image/png", []byte("x"))
	h.st.image = store.ItemImage{Path: &claimedObj, Claimed: true}
	rec := h.do("DELETE", "/wishlists/"+wid+"/items/"+iid, "user", "", "")
	if rec.Code != http.StatusNoContent || mem.Has(claimedObj) {
		t.Fatalf("claimed item: status %d, object kept %v", rec.Code, mem.Has(claimedObj))
	}

	unclaimedObj := "items/" + iid + "/unclaimed.png"
	_ = mem.Put(context.Background(), unclaimedObj, "image/png", []byte("x"))
	h.st.image = store.ItemImage{Path: &unclaimedObj, Claimed: false}
	rec = h.do("DELETE", "/wishlists/"+wid+"/items/"+iid, "user", "", "")
	if rec.Code != http.StatusNoContent || !mem.Has(unclaimedObj) {
		t.Fatalf("unclaimed item: status %d, object present %v; want kept", rec.Code, mem.Has(unclaimedObj))
	}
}

func TestDeleteWishlistCleansClaimedObjects(t *testing.T) {
	h, mem := imageHarness(t)
	a := "items/" + iid + "/a.png"
	b := "items/" + iid + "/b.png"
	_ = mem.Put(context.Background(), a, "image/png", []byte("x"))
	_ = mem.Put(context.Background(), b, "image/png", []byte("x"))
	h.st.claimedPaths = []string{a}
	rec := h.do("DELETE", "/wishlists/"+wid, "user", "", "")
	if rec.Code != http.StatusNoContent || mem.Has(a) || !mem.Has(b) {
		t.Fatalf("status %d; claimed kept=%v, unclaimed kept=%v", rec.Code, mem.Has(a), mem.Has(b))
	}

	h.st.deleteErr = errors.New("row delete failed")
	_ = mem.Put(context.Background(), a, "image/png", []byte("x"))
	h.st.claimedPaths = []string{a}
	rec = h.do("DELETE", "/wishlists/"+wid, "user", "", "")
	if rec.Code == http.StatusNoContent || !mem.Has(a) {
		t.Fatalf("failed row delete: status %d, object removed=%v; want error and object kept", rec.Code, !mem.Has(a))
	}
}

func TestUploadRefusedWhenConcurrencyLimitReached(t *testing.T) {
	h, mem := imageHarness(t)
	var releases []func()
	for i := 0; i < maxConcurrentUploads; i++ {
		release, ok := h.srv.uploads.acquire()
		if !ok {
			t.Fatalf("slot %d unavailable", i)
		}
		releases = append(releases, release)
	}
	rec := h.do("PUT", imagePath, "user", "image/png", pngBytes(t, 2, 2))
	if rec.Code != http.StatusServiceUnavailable || rec.Header().Get("Retry-After") == "" || mem.Len() != 0 {
		t.Fatalf("status %d, Retry-After %q, stored %d; want 503 with Retry-After", rec.Code, rec.Header().Get("Retry-After"), mem.Len())
	}
	for _, r := range releases {
		r()
	}
}

func TestEditTitleDoesNotWriteSignedURLBack(t *testing.T) {
	h, mem := imageHarness(t)
	obj := "items/" + iid + "/x.png"
	_ = mem.Put(context.Background(), obj, "image/png", []byte("x"))
	h.st.image = store.ItemImage{Path: &obj, Claimed: false}
	rec := h.do("PATCH", "/wishlists/"+wid+"/items/"+iid, "user", "application/json", `{"title":"Renamed"}`)
	if rec.Code != http.StatusOK {
		t.Fatalf("status %d: %s", rec.Code, rec.Body)
	}
	if _, has := h.st.patch["image_url"]; has {
		t.Fatalf("title edit sent image_url: %v", h.st.patch)
	}
}
