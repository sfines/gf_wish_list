// Package problem writes RFC 9457 problem details (application/problem+json).
package problem

import (
	"encoding/json"
	"net/http"
	"strconv"
)

// Problem type URIs. Everything else uses about:blank, whose title is the
// HTTP status phrase (RFC 9457 section 4.2.1).
const (
	TypeBlank       = "about:blank"
	TypeUnavailable = "https://wishlist.goodandfine.com/problems/unavailable"
	TypeRateLimited = "https://wishlist.goodandfine.com/problems/rate-limited"
)

// Problem is an RFC 9457 problem details object. RetryAfter is an extension
// member mirroring the Retry-After header, so a browser client does not depend
// on CORS exposing that header.
type Problem struct {
	Type       string `json:"type"`
	Title      string `json:"title"`
	Status     int    `json:"status"`
	Detail     string `json:"detail"`
	Instance   string `json:"instance"`
	RetryAfter int    `json:"retry_after,omitempty"`
}

// Write sends p. Type defaults to about:blank and Title to the status phrase.
// A positive RetryAfter also sets the Retry-After header.
func Write(w http.ResponseWriter, p Problem) {
	if p.Type == "" {
		p.Type = TypeBlank
	}
	if p.Title == "" {
		p.Title = http.StatusText(p.Status)
	}
	if p.RetryAfter > 0 {
		w.Header().Set("Retry-After", strconv.Itoa(p.RetryAfter))
	}
	w.Header().Set("Content-Type", "application/problem+json")
	w.WriteHeader(p.Status)
	_ = json.NewEncoder(w).Encode(p)
}
