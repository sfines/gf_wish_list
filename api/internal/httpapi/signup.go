package httpapi

import (
	"encoding/json"
	"net/http"

	"github.com/sfines/gf_wish_list/api/internal/store"
)

// signUp registers an account through Supabase Auth. The answer carries only the
// new user's id and email; no session or token is ever returned from here (the
// browser signs in with Supabase directly).
func (s *Server) signUp(w http.ResponseWriter, r *http.Request, _ params, _ *store.Caller) {
	obj, e := readObject(w, r)
	if e == nil {
		e = onlyFields(obj, "email", "password", "name")
	}
	var email, password string
	var name *string
	if e == nil {
		email, e = requiredName(obj, "email", 320)
	}
	if e == nil {
		password, e = requiredName(obj, "password", 1024)
	}
	if e == nil {
		name, _, e = stringField(obj, "name", maxName, true)
	}
	if e != nil {
		s.reject(w, r, e)
		return
	}
	var fullName string
	if name != nil {
		fullName = *name
	}
	user, err := s.Signer.SignUp(r.Context(), email, password, fullName)
	if err != nil {
		s.fail(w, r, err)
		return
	}
	body, _ := json.Marshal(map[string]string{"id": user.ID, "email": user.Email})
	writeJSON(w, http.StatusCreated, body)
}
