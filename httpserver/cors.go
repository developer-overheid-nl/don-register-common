package httpserver

import (
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"
)

// corsConfig staat alle origins toe, zoals de vroegere gin-router
// (gin-contrib/cors met AllowAllOrigins). De headerlijsten zijn al
// gecanonicaliseerd en met komma's samengevoegd.
type corsConfig struct {
	allowHeaders  string
	exposeHeaders string
}

var corsAllowMethods = strings.Join([]string{"GET", "POST", "PUT", "PATCH", "DELETE", "HEAD", "OPTIONS"}, ",")

const corsMaxAge = 12 * time.Hour

// apply zet de CORS-headers. Requests zonder Origin of van hetzelfde domein
// krijgen niets. Bij een preflight (OPTIONS van een ander domein) is het
// antwoord 204 en geeft apply true terug.
func (c corsConfig) apply(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" || origin == "http://"+r.Host || origin == "https://"+r.Host {
		return false
	}
	h := w.Header()
	if r.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", corsAllowMethods)
		h.Set("Access-Control-Allow-Headers", c.allowHeaders)
		h.Set("Access-Control-Max-Age", strconv.FormatInt(int64(corsMaxAge/time.Second), 10))
		h.Set("Access-Control-Allow-Origin", "*")
		w.WriteHeader(http.StatusNoContent)
		return true
	}
	h.Set("Access-Control-Expose-Headers", c.exposeHeaders)
	h.Set("Access-Control-Allow-Origin", "*")
	return false
}

func canonicalList(headers []string) string {
	out := make([]string, 0, len(headers))
	for _, v := range headers {
		v = http.CanonicalHeaderKey(strings.ToLower(strings.TrimSpace(v)))
		if !slices.Contains(out, v) {
			out = append(out, v)
		}
	}
	return strings.Join(out, ",")
}
