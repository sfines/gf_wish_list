package httpapi

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	_ "image/gif"  // registers the GIF decoder
	_ "image/jpeg" // registers the JPEG decoder
	_ "image/png"  // registers the PNG decoder
	"io"
	"mime"
	"net/http"
	"sync"
	"time"

	_ "golang.org/x/image/webp" // registers the WebP decoder

	"github.com/sfines/gf_wish_list/api/internal/store"
)

const (
	maxImageBytes        = 5 << 20 // 5 MiB
	maxImageSide         = 8192    // pixels, per side
	maxConcurrentUploads = 8
	uploadReadTimeout    = 60 * time.Second
)

// imageExtensions maps each accepted type to its file extension. SVG is absent
// on purpose: it can carry script, so it is never stored.
var imageExtensions = map[string]string{
	"image/jpeg": "jpg",
	"image/png":  "png",
	"image/webp": "webp",
	"image/gif":  "gif",
}

// uploadSlots bounds concurrent uploads so buffered bodies fit in memory.
type uploadSlots struct {
	once sync.Once
	ch   chan struct{}
}

func (u *uploadSlots) acquire() (release func(), ok bool) {
	u.once.Do(func() { u.ch = make(chan struct{}, maxConcurrentUploads) })
	select {
	case u.ch <- struct{}{}:
		return func() { <-u.ch }, true
	default:
		return nil, false
	}
}

// ---- image handlers ------------------------------------------------------------

// putItemImage stores one uploaded photo for an item that has no external image.
// The owner is checked before the body is read, so a refused caller never
// reaches storage.
func (s *Server) putItemImage(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id", "itemId")
	if !ok {
		return
	}
	if s.Images == nil {
		w.Header().Set("Retry-After", "60")
		s.problem(w, r, http.StatusServiceUnavailable, "Image uploads are not configured on this server.")
		return
	}
	ctx := r.Context()
	st, err := s.Store.ItemImage(ctx, *c, ids[0], ids[1])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if st.URL != nil {
		s.problem(w, r, http.StatusConflict, "This item already has an image link. Remove the link before uploading a photo.")
		return
	}
	release, ok := s.uploads.acquire()
	if !ok {
		w.Header().Set("Retry-After", "5")
		s.problem(w, r, http.StatusServiceUnavailable, "Too many uploads are in progress. Try again shortly.")
		return
	}
	defer release()
	_ = http.NewResponseController(w).SetReadDeadline(time.Now().Add(uploadReadTimeout))

	data, mimeType, e := readImage(w, r)
	if e != nil {
		s.reject(w, r, e)
		return
	}
	path := fmt.Sprintf("items/%s/%s.%s", ids[1], newUUID(), imageExtensions[mimeType])
	if err := s.Images.Put(ctx, path, mimeType, data); err != nil {
		s.Log.Error("image store failed", "request_id", requestID(ctx), "error", err)
		w.Header().Set("Retry-After", "5")
		s.problem(w, r, http.StatusServiceUnavailable, "The image could not be stored. Try again.")
		return
	}
	item, err := s.Store.SetItemImage(ctx, *c, ids[0], ids[1], &path)
	if err != nil {
		s.dropObject(ctx, path) // the row did not point at it, so it is an orphan
		s.fail(w, r, err)
		return
	}
	if st.Path != nil {
		s.retirePrevious(ctx, *st.Path, st.Claimed)
	}
	writeJSON(w, http.StatusOK, s.present(r, item))
}

// deleteItemImage removes the uploaded photo, leaving the item imageless.
func (s *Server) deleteItemImage(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id", "itemId")
	if !ok {
		return
	}
	st, err := s.Store.ItemImage(r.Context(), *c, ids[0], ids[1])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if st.Path == nil {
		s.problem(w, r, http.StatusNotFound, "This item has no uploaded image.")
		return
	}
	if _, err := s.Store.SetItemImage(r.Context(), *c, ids[0], ids[1], nil); err != nil {
		s.fail(w, r, err)
		return
	}
	s.retirePrevious(r.Context(), *st.Path, st.Claimed)
	noContent(w)
}

// readImage reads the upload and checks it. The declared type must be an accepted
// image type, the bytes must sniff as that same type, and the header must decode
// with both sides within the limit. The bytes are stored exactly as received.
func readImage(w http.ResponseWriter, r *http.Request) ([]byte, string, *bodyError) {
	declared, _, err := mime.ParseMediaType(r.Header.Get("Content-Type"))
	if err != nil || imageExtensions[declared] == "" {
		return nil, "", &bodyError{http.StatusUnsupportedMediaType, "Upload a JPEG, PNG, WebP or GIF image."}
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxImageBytes)
	data, err := io.ReadAll(r.Body)
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, "", &bodyError{http.StatusRequestEntityTooLarge, "The image is larger than 5 MiB."}
		}
		return nil, "", &bodyError{http.StatusBadRequest, "The upload could not be read."}
	}
	sniffed := http.DetectContentType(data)
	if imageExtensions[sniffed] == "" {
		return nil, "", &bodyError{http.StatusUnsupportedMediaType, "The file is not a JPEG, PNG, WebP or GIF image."}
	}
	if sniffed != declared {
		return nil, "", invalid("The file content does not match its declared type %s.", declared)
	}
	cfg, format, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || format == "" {
		return nil, "", invalid("The file could not be decoded as an image.")
	}
	if cfg.Width > maxImageSide || cfg.Height > maxImageSide {
		return nil, "", invalid("The image is larger than %d pixels on a side.", maxImageSide)
	}
	return data, declared, nil
}

// retirePrevious handles an image object that is no longer referenced. A claimed
// item's object is deleted now. For an unclaimed item it is left for the sweeper.
func (s *Server) retirePrevious(ctx context.Context, path string, claimed bool) {
	if claimed {
		s.dropObject(ctx, path)
		return
	}
	s.forget(path)
}

// dropObject deletes a stored object and its cached URL. A failure is logged and
// does not fail the request that caused it.
func (s *Server) dropObject(ctx context.Context, path string) {
	s.forget(path)
	if s.Images == nil {
		return
	}
	if err := s.Images.Delete(ctx, path); err != nil {
		s.Log.Warn("image cleanup failed", "request_id", requestID(ctx), "path", path, "error", err)
	}
}

func (s *Server) forget(path string) {
	if s.Signed != nil {
		s.Signed.Forget(path)
	}
}

// ---- response presentation ---------------------------------------------------------

// present rewrites every item in a response: image_path becomes a signed
// image_url (or null when signing fails), image_uploaded says whether the item
// has an upload, and image_path is removed. Nothing else changes.
func (s *Server) present(r *http.Request, raw json.RawMessage) json.RawMessage {
	var v any
	if err := json.Unmarshal(raw, &v); err != nil {
		s.Log.Error("present response", "request_id", requestID(r.Context()), "error", err)
		return raw
	}
	s.presentValue(r.Context(), v)
	out, err := json.Marshal(v)
	if err != nil {
		s.Log.Error("present response", "request_id", requestID(r.Context()), "error", err)
		return raw
	}
	return out
}

func (s *Server) presentValue(ctx context.Context, v any) {
	switch x := v.(type) {
	case []any:
		for _, e := range x {
			s.presentValue(ctx, e)
		}
	case map[string]any:
		if _, isItem := x["wishlist_id"]; isItem {
			s.presentItem(ctx, x)
			return
		}
		for _, e := range x {
			s.presentValue(ctx, e)
		}
	}
}

func (s *Server) presentItem(ctx context.Context, item map[string]any) {
	path, _ := item["image_path"].(string)
	delete(item, "image_path")
	item["image_uploaded"] = path != ""
	if path == "" {
		return
	}
	item["image_url"] = nil
	if u := s.signedURL(ctx, path); u != "" {
		item["image_url"] = u
	}
}

// signedURL returns a short-lived URL for an uploaded image, or "" if signing
// fails. The item is still returned without its image in that case.
func (s *Server) signedURL(ctx context.Context, path string) string {
	if s.Signed == nil {
		s.Log.Error("image not signed: storage not configured", "request_id", requestID(ctx))
		return ""
	}
	u, err := s.Signed.URL(ctx, path)
	if err != nil {
		s.Log.Error("sign image", "request_id", requestID(ctx), "error", err)
		return ""
	}
	return u
}
