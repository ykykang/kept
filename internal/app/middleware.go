package app

import (
	"context"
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
				httpx.WriteCode(w, 403, "csrf_header_required", "X-Requested-With header is required")
				return
			}
			limit := int64(64 << 10)
			if r.URL.Path == "/api/v1/imports" || r.URL.Path == "/api/transactions/bulk" { // a whole backup, or a CSV import
				limit = 5 << 20
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		if !identityrest.PublicPaths[r.URL.Path] && !webhook {
			authed, ok := s.identityHTTP.Authenticate(r)
			if !ok {
				httpx.WriteCode(w, 401, "unauthorized", "unauthorized")
				return
			}
			r = authed
		}
		if r.Method == http.MethodGet && strings.HasPrefix(r.URL.Path, "/api/v1/") {
			s.serveSnapshot(w, r, next)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// dueSensitive lists the v1 resources whose content depends on recurring transactions
// that have come due.
var dueSensitive = []string{"/api/v1/accounts", "/api/v1/transactions", "/api/v1/recurring-rules", "/api/v1/bootstrap", "/api/v1/networth", "/api/v1/export"}

// serveSnapshot runs a v1 read in one read-only snapshot on the reader pool, so a
// handler that issues several queries sees consistent data and never holds the writer.
// Due recurring transactions are materialised first, in a short write of their own.
func (s *server) serveSnapshot(w http.ResponseWriter, r *http.Request, next http.Handler) {
	if id := uid(r); id != "" {
		for _, p := range dueSensitive {
			if strings.HasPrefix(r.URL.Path, p) {
				if err := s.ledger.ProcessDue(r.Context(), id); err != nil {
					httpx.WriteErr(w, err)
					return
				}
				// the net-worth history is a stored read model: refresh it in its own short write first
				if p == "/api/v1/networth" || p == "/api/v1/export" {
					if _, err := s.refreshSnapshots(r.Context(), id); err != nil {
						httpx.WriteErr(w, err)
						return
					}
				}
				break
			}
		}
	}
	err := s.uow.View(r.Context(), func(ctx context.Context) error {
		next.ServeHTTP(w, r.WithContext(ctx))
		return nil
	})
	if err != nil { // the snapshot could not even start
		httpx.WriteErr(w, err)
	}
}
