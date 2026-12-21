package contract

import (
	"bytes"
	"image"
	"image/color"
	"image/png"
	"net/http"
	"net/url"
	"os"
	"strings"
	"testing"
)

// The image tests need the API to run with GCS_BUCKET set to a real bucket, and
// the runtime identity to be able to read and sign there. They are opt-in: set
// CONTRACT_IMAGES=1 for a server configured that way. Other runs skip them.
func requireImages(t *testing.T) {
	t.Helper()
	if os.Getenv("CONTRACT_IMAGES") == "" {
		t.Skip("set CONTRACT_IMAGES=1 when the API runs with GCS_BUCKET and a bucket it can read and sign for")
	}
}

func pngFixture(t *testing.T, w, h int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, w, h))
	for x := 0; x < w; x++ {
		img.Set(x, 0, color.RGBA{R: 255, A: 255})
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func uploadImage(t *testing.T, token, wid, iid, contentType string, body []byte) resp {
	t.Helper()
	return rawCall(t, http.MethodPut, baseURL+"/wishlists/"+wid+"/items/"+iid+"/image",
		map[string]string{"Authorization": "Bearer " + token, "Content-Type": contentType}, body)
}

// fetch GETs a URL with no credentials and returns the status and body.
func fetch(t *testing.T, u string) resp {
	t.Helper()
	return rawCall(t, http.MethodGet, u, nil, nil)
}

// plainURL is the object URL without its signature: it names the bucket object
// but grants nothing.
func plainURL(signed string) string {
	u, err := url.Parse(signed)
	if err != nil {
		return ""
	}
	u.RawQuery = ""
	return u.String()
}

// newImageItem creates a wishlist with one item that has no image.
func newImageItem(t *testing.T, token string) (wid, iid string) {
	t.Helper()
	wid = str(createWishlist(t, token, "Images"), "id")
	iid = str(addItem(t, token, wid, map[string]any{"title": "Photo me"}), "id")
	return wid, iid
}

func TestImage_UploadShowsSignedURLAndHidesPath(t *testing.T) {
	requireImages(t)
	token, _ := newUser(t)
	wid, iid := newImageItem(t, token)
	png := pngFixture(t, 16, 16)

	r := uploadImage(t, token, wid, iid, "image/png", png)
	wantStatus(t, r, http.StatusOK)
	item := r.obj(t)
	signed := str(item, "image_url")
	if item["image_uploaded"] != true || !strings.Contains(signed, "X-Goog-Signature=") {
		t.Fatalf("upload response = %v", item)
	}
	if strings.Contains(string(r.raw), "image_path") {
		t.Fatal("image_path reached the client")
	}

	got := fetch(t, signed)
	if got.status != http.StatusOK || !bytes.Equal(got.raw, png) {
		t.Fatalf("signed URL returned %d and %d bytes, want 200 and the uploaded bytes", got.status, len(got.raw))
	}
	if denied := fetch(t, plainURL(signed)); denied.status == http.StatusOK {
		t.Fatal("the bucket object is readable without a signature")
	}
}

func TestImage_VisitorThroughShareLinkSeesImage(t *testing.T) {
	requireImages(t)
	token, _ := newUser(t)
	wid, iid := newImageItem(t, token)
	wantStatus(t, uploadImage(t, token, wid, iid, "image/png", pngFixture(t, 8, 8)), http.StatusOK)
	share := mustOK(t, call(t, http.MethodPut, "/wishlists/"+wid+"/share", token, nil))

	shared := mustOK(t, call(t, http.MethodGet, "/wishlists/shared/"+str(share, "share_token"), "", nil))
	var found map[string]any
	for _, it := range itemsOf(shared) {
		if m, ok := it.(map[string]any); ok && str(m, "id") == iid {
			found = m
		}
	}
	if found == nil || found["image_uploaded"] != true || !strings.Contains(str(found, "image_url"), "X-Goog-Signature=") {
		t.Fatalf("visitor view of the item = %v", found)
	}
	if _, leaked := found["image_path"]; leaked {
		t.Fatal("image_path reached a visitor")
	}
}

func TestImage_RejectionsStoreNothing(t *testing.T) {
	requireImages(t)
	token, _ := newUser(t)
	wid, iid := newImageItem(t, token)

	wantStatus(t, uploadImage(t, token, wid, iid, "image/svg+xml", []byte("<svg/>")), http.StatusUnsupportedMediaType)
	wantStatus(t, uploadImage(t, token, wid, iid, "image/jpeg", pngFixture(t, 4, 4)), http.StatusUnprocessableEntity)
	wantStatus(t, uploadImage(t, token, wid, iid, "image/png", pngFixture(t, 1, 8193)), http.StatusUnprocessableEntity)

	item := mustOK(t, call(t, http.MethodGet, "/wishlists/"+wid, token, nil))
	for _, it := range itemsOf(item) {
		if m := it.(map[string]any); str(m, "id") == iid && m["image_uploaded"] != false {
			t.Fatalf("a rejected upload changed the item: %v", m)
		}
	}
}

func TestImage_OnlyOwnerMayUpload(t *testing.T) {
	requireImages(t)
	owner, _ := newUser(t)
	other, _ := newUser(t)
	wid, iid := newImageItem(t, owner)

	wantStatus(t, uploadImage(t, "", wid, iid, "image/png", pngFixture(t, 2, 2)), http.StatusUnauthorized)
	assertError(t, uploadImage(t, other, wid, iid, "image/png", pngFixture(t, 2, 2)), http.StatusForbidden, http.StatusNotFound)
}

func TestImage_ExternalLinkBlocksUploadAndUploadBlocksLink(t *testing.T) {
	requireImages(t)
	token, _ := newUser(t)
	wid := str(createWishlist(t, token, "Links"), "id")
	iid := str(addItem(t, token, wid, map[string]any{"title": "Linked", "image_url": "https://example.com/a.jpg"}), "id")

	wantStatus(t, uploadImage(t, token, wid, iid, "image/png", pngFixture(t, 2, 2)), http.StatusConflict)

	wid2, iid2 := newImageItem(t, token)
	wantStatus(t, uploadImage(t, token, wid2, iid2, "image/png", pngFixture(t, 2, 2)), http.StatusOK)
	r := call(t, http.MethodPatch, "/wishlists/"+wid2+"/items/"+iid2, token, map[string]any{"image_url": "https://example.com/b.jpg"})
	wantStatus(t, r, http.StatusUnprocessableEntity)
}

func TestImage_ReplaceAndRemove(t *testing.T) {
	requireImages(t)
	token, _ := newUser(t)
	wid, iid := newImageItem(t, token)
	wantStatus(t, uploadImage(t, token, wid, iid, "image/png", pngFixture(t, 4, 4)), http.StatusOK)

	second := pngFixture(t, 6, 6)
	r := uploadImage(t, token, wid, iid, "image/png", second)
	wantStatus(t, r, http.StatusOK)
	if got := fetch(t, str(r.obj(t), "image_url")); !bytes.Equal(got.raw, second) {
		t.Fatal("replacement image not served")
	}

	mustNoContent(t, call(t, http.MethodDelete, "/wishlists/"+wid+"/items/"+iid+"/image", token, nil))
	after := call(t, http.MethodGet, "/wishlists/"+wid, token, nil)
	for _, it := range itemsOf(mustOK(t, after)) {
		m := it.(map[string]any)
		if str(m, "id") == iid && (m["image_uploaded"] != false || m["image_url"] != nil) {
			t.Fatalf("removed image still shown: %v", m)
		}
	}
	wantStatus(t, call(t, http.MethodDelete, "/wishlists/"+wid+"/items/"+iid+"/image", token, nil), http.StatusNotFound)
}
