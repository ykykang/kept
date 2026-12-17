package app

import (
	identityrest "kept/internal/identity/rest"
	telegramrest "kept/internal/telegram/rest"
	"net/http"
	"strings"

	"kept/internal/platform/httpx"
)

const (
	csrfHeader = "X-Requested-With"
	csrfValue  = "keuangan"
)

// uid is the owner (tenant) id of the authenticated request.
func uid(r *http.Request) string { return httpx.UID(r) }

// apiGuard: CSRF header, body limit, and required session for /api/*.
func (s *server) apiGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		webhook := strings.HasPrefix(r.URL.Path, telegramrest.WebhookPrefix) // called by Telegram: no CSRF header or session
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !webhook && r.Header.Get(csrfHeader) != csrfValue {
				httpx.WriteJSON(w, 403, map[string]string{"error": "X-Requested-With header is required"})
				return
			}
			limit := int64(64 << 10)
			if r.URL.Path == "/api/state" || r.URL.Path == "/api/transactions/bulk" {
				limit = 5 << 20
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		if !identityrest.PublicPaths[r.URL.Path] && !webhook {
			authed, ok := s.identityHTTP.Authenticate(r)
			if !ok {
				httpx.WriteJSON(w, 401, map[string]string{"error": "unauthorized"})
				return
			}
			r = authed
		}
		next.ServeHTTP(w, r)
	})
}
