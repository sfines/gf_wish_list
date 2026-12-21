package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/sfines/gf_wish_list/api/internal/store"
)

const (
	maxName        = 200
	maxDescription = 2000
	maxTitle       = 500
	maxURL         = 2048
	maxImageURLs   = 50
)

func writeJSON(w http.ResponseWriter, status int, body json.RawMessage) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	// #nosec G705 -- body is JSON served as application/json, and every response
	// carries X-Content-Type-Options: nosniff (see withRequest), so it cannot be
	// interpreted as HTML.
	_, _ = w.Write(append(body, '\n'))
}

func noContent(w http.ResponseWriter) { w.WriteHeader(http.StatusNoContent) }

func created(w http.ResponseWriter, location string, body json.RawMessage) {
	w.Header().Set("Location", location)
	writeJSON(w, http.StatusCreated, body)
}

func idOf(body json.RawMessage) string {
	var m struct {
		ID string `json:"id"`
	}
	_ = json.Unmarshal(body, &m)
	return m.ID
}

// pathID returns the named path parameter, or answers 404 if it is not a UUID.
func (s *Server) pathID(w http.ResponseWriter, r *http.Request, p params, names ...string) ([]string, bool) {
	out := make([]string, len(names))
	for i, n := range names {
		if !isUUID(p[n]) {
			s.problem(w, r, http.StatusNotFound, "The requested resource was not found.")
			return nil, false
		}
		out[i] = p[n]
	}
	return out, true
}

func (s *Server) reject(w http.ResponseWriter, r *http.Request, e *bodyError) {
	s.problem(w, r, e.status, e.detail)
}

func (s *Server) health(w http.ResponseWriter, _ *http.Request, _ params, _ *store.Caller) {
	writeJSON(w, http.StatusOK, json.RawMessage(`{"status":"ok"}`))
}

// version tells anyone which release is running. A binary that was not stamped
// at build time says so, rather than answering with empty strings.
func (s *Server) version(w http.ResponseWriter, _ *http.Request, _ params, _ *store.Caller) {
	b := s.Build
	if b.Version == "" {
		b.Version = "dev"
	}
	if b.Commit == "" {
		b.Commit = "unknown"
	}
	body, _ := json.Marshal(b) // two strings always encode
	writeJSON(w, http.StatusOK, body)
}

// ---- wishlists ------------------------------------------------------------------

func (s *Server) listWishlists(w http.ResponseWriter, r *http.Request, _ params, c *store.Caller) {
	out, err := s.Store.ListWishlists(r.Context(), *c)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.present(r, out))
}

func (s *Server) createWishlist(w http.ResponseWriter, r *http.Request, _ params, c *store.Caller) {
	obj, e := readObject(w, r)
	if e == nil {
		e = onlyFields(obj, "name", "description")
	}
	var in store.NewWishlist
	if e == nil {
		in.Name, e = requiredName(obj, "name", maxName)
	}
	if e == nil {
		in.Description, _, e = stringField(obj, "description", maxDescription, true)
	}
	if e != nil {
		s.reject(w, r, e)
		return
	}
	in.ShareToken = newUUID()
	out, err := s.Store.CreateWishlist(r.Context(), *c, in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	created(w, "/wishlists/"+idOf(out), s.present(r, out))
}

func (s *Server) getWishlist(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	out, err := s.Store.GetWishlist(r.Context(), *c, ids[0])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.present(r, out))
}

func (s *Server) getShared(w http.ResponseWriter, r *http.Request, p params, _ *store.Caller) {
	out, err := s.Store.GetSharedWishlist(r.Context(), p["token"])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.present(r, out))
}

func (s *Server) updateWishlist(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	obj, e := readObject(w, r)
	if e == nil {
		e = onlyFields(obj, "name", "description")
	}
	patch := store.Patch{}
	if e == nil {
		if _, present := obj["name"]; present {
			var name string
			name, e = requiredName(obj, "name", maxName)
			patch["name"] = name
		}
	}
	if e == nil {
		if v, present, err := stringField(obj, "description", maxDescription, true); err != nil {
			e = err
		} else if present {
			patch["description"] = deref(v)
		}
	}
	if e == nil && len(patch) == 0 {
		e = invalid(`At least one of "name" or "description" is required.`)
	}
	if e != nil {
		s.reject(w, r, e)
		return
	}
	out, err := s.Store.UpdateWishlist(r.Context(), *c, ids[0], patch)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.present(r, out))
}

// shareWishlist makes sure the wishlist has a share token and returns it with its
// items. It is idempotent: a wishlist that already has a token keeps it, so a
// link that was handed out earlier keeps working. Wishlists created before share
// tokens existed have none until their owner asks to share them.
func (s *Server) shareWishlist(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	out, err := s.Store.EnsureShareToken(r.Context(), *c, ids[0], newUUID())
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.present(r, out))
}

func (s *Server) deleteWishlist(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	paths, err := s.Store.WishlistImagePaths(r.Context(), *c, ids[0])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Store.DeleteWishlist(r.Context(), *c, ids[0]); err != nil {
		s.fail(w, r, err)
		return
	}
	for _, path := range paths {
		s.dropObject(r.Context(), path)
	}
	noContent(w)
}

// deref turns an optional string into a value for a Patch: nil stores NULL.
func deref(s *string) any {
	if s == nil {
		return nil
	}
	return *s
}

// ---- items ----------------------------------------------------------------------

var itemFields = []string{"title", "url", "description", "image_url", "image_urls"}

func (s *Server) addItem(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	obj, e := readObject(w, r)
	if e == nil {
		e = onlyFields(obj, itemFields...)
	}
	in := store.NewItem{Title: "New Item"}
	if e == nil {
		var title *string
		title, _, e = stringField(obj, "title", maxTitle, true)
		if e == nil && title != nil && *title != "" {
			in.Title = *title
		}
	}
	if e == nil {
		in.URL, _, e = urlField(obj, "url", maxURL, true)
	}
	if e == nil {
		in.Description, _, e = stringField(obj, "description", maxDescription, true)
	}
	if e == nil {
		in.ImageURL, _, e = urlField(obj, "image_url", maxURL, true)
	}
	if e == nil {
		in.ImageURLs, _, e = urlList(obj, "image_urls", maxImageURLs, maxURL)
	}
	if e != nil {
		s.reject(w, r, e)
		return
	}
	out, err := s.Store.AddItem(r.Context(), *c, ids[0], in)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	created(w, "/wishlists/"+ids[0]+"/items/"+idOf(out), s.present(r, out))
}

func (s *Server) updateItem(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id", "itemId")
	if !ok {
		return
	}
	obj, e := readObject(w, r)
	if e == nil {
		e = onlyFields(obj, itemFields...)
	}
	patch := store.Patch{}
	if e == nil {
		if _, present := obj["title"]; present {
			var title string
			title, e = requiredName(obj, "title", maxTitle)
			patch["title"] = title
		}
	}
	for _, f := range []struct {
		name string
		max  int
		read func(map[string]json.RawMessage, string, int, bool) (*string, bool, *bodyError)
	}{{"url", maxURL, urlField}, {"description", maxDescription, stringField}, {"image_url", maxURL, urlField}} {
		if e != nil {
			break
		}
		var v *string
		var present bool
		if v, present, e = f.read(obj, f.name, f.max, true); present && e == nil {
			patch[f.name] = deref(v)
		}
	}
	if e == nil {
		var list []string
		var present bool
		if list, present, e = urlList(obj, "image_urls", maxImageURLs, maxURL); present && e == nil {
			patch["image_urls"] = list // nil stores NULL
		}
	}
	if e == nil && len(patch) == 0 {
		e = invalid("At least one item field is required.")
	}
	if e != nil {
		s.reject(w, r, e)
		return
	}
	if _, linking := patch["image_url"].(string); linking {
		st, err := s.Store.ItemImage(r.Context(), *c, ids[0], ids[1])
		if err != nil {
			s.fail(w, r, err)
			return
		}
		if st.Path != nil {
			s.problem(w, r, http.StatusUnprocessableEntity, "This item has an uploaded photo. Remove the photo before setting an image link.")
			return
		}
	}
	out, err := s.Store.UpdateItem(r.Context(), *c, ids[0], ids[1], patch)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	writeJSON(w, http.StatusOK, s.present(r, out))
}

func (s *Server) deleteItem(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id", "itemId")
	if !ok {
		return
	}
	st, err := s.Store.ItemImage(r.Context(), *c, ids[0], ids[1])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	if err := s.Store.DeleteItem(r.Context(), *c, ids[0], ids[1]); err != nil {
		s.fail(w, r, err)
		return
	}
	if st.Path != nil {
		s.retirePrevious(r.Context(), *st.Path, st.Claimed)
	}
	noContent(w)
}

// claim returns the PUT (claim) or DELETE (release) handler. Both are public
// and idempotent, and ignore any request body.
func (s *Server) claim(claimed bool) handler {
	return func(w http.ResponseWriter, r *http.Request, p params, _ *store.Caller) {
		ids, ok := s.pathID(w, r, p, "id", "itemId")
		if !ok {
			return
		}
		out, err := s.Store.SetClaimed(r.Context(), ids[0], ids[1], claimed)
		if err != nil {
			s.fail(w, r, err)
			return
		}
		writeJSON(w, http.StatusOK, s.present(r, out))
	}
}

// ---- follows --------------------------------------------------------------------

func (s *Server) follow(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	if err := s.Store.Follow(r.Context(), *c, ids[0]); err != nil {
		s.fail(w, r, err)
		return
	}
	noContent(w)
}

func (s *Server) unfollow(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	if err := s.Store.Unfollow(r.Context(), *c, ids[0]); err != nil {
		s.fail(w, r, err)
		return
	}
	noContent(w)
}

func (s *Server) followStatus(w http.ResponseWriter, r *http.Request, p params, c *store.Caller) {
	ids, ok := s.pathID(w, r, p, "id")
	if !ok {
		return
	}
	following, err := s.Store.IsFollowing(r.Context(), *c, ids[0])
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body, _ := json.Marshal(map[string]bool{"is_following": following})
	writeJSON(w, http.StatusOK, body)
}
