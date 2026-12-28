package order

import (
	"net/http"
	"strings"

	"stallmart/internal/httpx"
)

// Handler returns the order service's HTTP routes: /healthz, the deprecated
// API v1 and API v2.
func Handler(s *Service) http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, http.StatusOK, map[string]string{"status": "ok", "service": "order"})
	})
	registerV1(mux, s)
	registerV2(mux, s)
	return deprecateV1(mux)
}

// successorPath maps a v1 path to the v2 path of the same resource.
func successorPath(v1 string) string {
	p := "/api/v2/" + strings.TrimPrefix(v1, "/api/v1/")
	if strings.HasSuffix(p, "/history") {
		p = strings.TrimSuffix(p, "/history") + "/events"
	}
	return p
}

// deprecateV1 marks every /api/v1/ response as deprecated (RFC 9745 style
// Deprecation header plus a successor-version link).
func deprecateV1(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasPrefix(r.URL.Path, "/api/v1/") {
			w.Header().Set("Deprecation", "true")
			w.Header().Set("Link", "<"+successorPath(r.URL.Path)+`>; rel="successor-version"`)
		}
		next.ServeHTTP(w, r)
	})
}
