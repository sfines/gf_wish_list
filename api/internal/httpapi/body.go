package httpapi

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"sort"
	"strings"
)

const maxBody = 1 << 20 // 1 MiB

// bodyError is a rejected request body, carrying the status to answer with.
type bodyError struct {
	status int
	detail string
}

func invalid(format string, a ...any) *bodyError {
	return &bodyError{http.StatusUnprocessableEntity, fmt.Sprintf(format, a...)}
}

// readObject parses the request body as a JSON object. 415 for a body that is
// not application/json, 400 for malformed JSON or a non-object.
func readObject(w http.ResponseWriter, r *http.Request) (map[string]json.RawMessage, *bodyError) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, &bodyError{http.StatusBadRequest, "A JSON request body is required."}
	}
	if mt, _, err := mime.ParseMediaType(r.Header.Get("Content-Type")); err != nil || mt != "application/json" {
		return nil, &bodyError{http.StatusUnsupportedMediaType, "The request Content-Type must be application/json."}
	}
	raw, err := io.ReadAll(http.MaxBytesReader(w, r.Body, maxBody))
	if err != nil {
		var tooBig *http.MaxBytesError
		if errors.As(err, &tooBig) {
			return nil, &bodyError{http.StatusRequestEntityTooLarge, "The request body is too large."}
		}
		return nil, &bodyError{http.StatusBadRequest, "The request body could not be read."}
	}
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil, &bodyError{http.StatusBadRequest, "A JSON request body is required."}
	}
	var obj map[string]json.RawMessage
	if err := json.Unmarshal(raw, &obj); err != nil || obj == nil {
		return nil, &bodyError{http.StatusBadRequest, "The request body is not a valid JSON object."}
	}
	return obj, nil
}

// onlyFields rejects any member outside allowed with a 422 naming it.
func onlyFields(obj map[string]json.RawMessage, allowed ...string) *bodyError {
	ok := map[string]bool{}
	for _, a := range allowed {
		ok[a] = true
	}
	var unknown []string
	for k := range obj {
		if !ok[k] {
			unknown = append(unknown, k)
		}
	}
	if len(unknown) == 0 {
		return nil
	}
	sort.Strings(unknown)
	return invalid("%s cannot be set; the accepted fields are %s.", strings.Join(quote(unknown), ", "), strings.Join(quote(allowed), ", "))
}

func quote(ss []string) []string {
	out := make([]string, len(ss))
	for i, s := range ss {
		out[i] = `"` + s + `"`
	}
	return out
}

func isNull(raw json.RawMessage) bool { return string(bytes.TrimSpace(raw)) == "null" }

// stringField reads a JSON string member of at most max characters. If the
// member is absent present is false. nullable allows an explicit null.
func stringField(obj map[string]json.RawMessage, name string, max int, nullable bool) (val *string, present bool, err *bodyError) {
	raw, ok := obj[name]
	if !ok {
		return nil, false, nil
	}
	if isNull(raw) {
		if !nullable {
			return nil, true, invalid("%q must not be null.", name)
		}
		return nil, true, nil
	}
	var s string
	if e := json.Unmarshal(raw, &s); e != nil {
		return nil, true, invalid("%q must be a string.", name)
	}
	if len([]rune(s)) > max {
		return nil, true, invalid("%q must be at most %d characters.", name, max)
	}
	return &s, true, nil
}

// requiredName reads a mandatory, non-blank string member.
func requiredName(obj map[string]json.RawMessage, name string, max int) (string, *bodyError) {
	v, present, err := stringField(obj, name, max, false)
	if err != nil {
		return "", err
	}
	if !present || v == nil || strings.TrimSpace(*v) == "" {
		return "", invalid("%q is required.", name)
	}
	return *v, nil
}

func stringList(obj map[string]json.RawMessage, name string, maxItems, maxLen int) (vals []string, present bool, err *bodyError) {
	raw, ok := obj[name]
	if !ok {
		return nil, false, nil
	}
	if isNull(raw) {
		return nil, true, nil
	}
	var list []string
	if e := json.Unmarshal(raw, &list); e != nil {
		return nil, true, invalid("%q must be an array of strings.", name)
	}
	if len(list) > maxItems {
		return nil, true, invalid("%q must have at most %d entries.", name, maxItems)
	}
	for _, s := range list {
		if len([]rune(s)) > maxLen {
			return nil, true, invalid("%q entries must be at most %d characters.", name, maxLen)
		}
	}
	if list == nil {
		list = []string{}
	}
	return list, true, nil
}

// checkWebURL accepts only absolute http(s) URLs with a host. Item URLs become
// links and images shown to every visitor of a shared wishlist, so schemes
// such as javascript:, data: or vbscript: must never be stored. The empty
// string is allowed and means "no URL". Surrounding whitespace is rejected
// rather than trimmed, because browsers ignore leading control characters
// when reading a scheme.
func checkWebURL(name, s string) *bodyError {
	if s == "" {
		return nil
	}
	u, err := url.Parse(s)
	if err != nil || s != strings.TrimSpace(s) || u.Hostname() == "" ||
		(!strings.EqualFold(u.Scheme, "http") && !strings.EqualFold(u.Scheme, "https")) {
		return invalid("%q must be an absolute http or https URL.", name)
	}
	return nil
}

// urlField is stringField for a member that must be a web URL.
func urlField(obj map[string]json.RawMessage, name string, max int, nullable bool) (val *string, present bool, err *bodyError) {
	val, present, err = stringField(obj, name, max, nullable)
	if err == nil && val != nil {
		err = checkWebURL(name, *val)
	}
	return val, present, err
}

// urlList is stringList for a member whose entries must all be web URLs.
func urlList(obj map[string]json.RawMessage, name string, maxItems, maxLen int) (vals []string, present bool, err *bodyError) {
	vals, present, err = stringList(obj, name, maxItems, maxLen)
	for _, v := range vals {
		if err == nil {
			err = checkWebURL(name, v)
		}
	}
	return vals, present, err
}

// isUUID reports whether s is a canonical UUID. Anything else cannot name a
// resource, so path ids that fail this are answered 404.
func isUUID(s string) bool {
	if len(s) != 36 {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case i == 8 || i == 13 || i == 18 || i == 23:
			if c != '-' {
				return false
			}
		case c >= '0' && c <= '9', c >= 'a' && c <= 'f', c >= 'A' && c <= 'F':
		default:
			return false
		}
	}
	return true
}
