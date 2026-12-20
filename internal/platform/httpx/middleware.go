package httpx

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"io"
	"log"
	"net/http"
	"strings"
	"sync"
	"time"
)

// ---- Read middleware: ETag + gzip ----

// minGzip: responses below this size are not worth compressing.
const minGzip = 1024

var gzipPool = sync.Pool{New: func() any { return gzip.NewWriter(io.Discard) }}

// bufWriter buffers the response so the ETag can be computed from its body.
type bufWriter struct {
	http.ResponseWriter
	code int
	buf  bytes.Buffer
}

func (b *bufWriter) WriteHeader(c int)           { b.code = c }
func (b *bufWriter) Write(p []byte) (int, error) { return b.buf.Write(p) }

// ConditionalGET adds an ETag to every successful GET /api/* and
// answers 304 when the client already holds the same version (If-None-Match).
// The body is gzipped when the client supports it. Browsers send If-None-Match
// on their own, so the frontend needs no change.
// ConditionalGET is the ETag/gzip middleware described above.
func ConditionalGET(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != http.MethodGet || !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		bw := &bufWriter{ResponseWriter: w}
		next.ServeHTTP(bw, r)
		if bw.code == 0 {
			bw.code = 200
		}
		h := w.Header()
		h.Add("Vary", "Accept-Encoding")
		if bw.code != 200 {
			w.WriteHeader(bw.code)
			w.Write(bw.buf.Bytes())
			return
		}
		sum := sha256.Sum256(bw.buf.Bytes())
		etag := `"` + base64.RawURLEncoding.EncodeToString(sum[:12]) + `"`
		h.Set("ETag", etag)
		h.Set("Cache-Control", "private, no-cache") // may be stored, must be revalidated
		if match(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if bw.buf.Len() >= minGzip && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			w.WriteHeader(200)
			gz := gzipPool.Get().(*gzip.Writer) // a fresh gzip.Writer allocates ~800 KB
			gz.Reset(w)
			gz.Write(bw.buf.Bytes())
			gz.Close()
			gzipPool.Put(gz)
			return
		}
		w.WriteHeader(200)
		w.Write(bw.buf.Bytes())
	})
}

func match(header, etag string) bool {
	for _, p := range strings.Split(header, ",") {
		if p = strings.TrimSpace(p); p == etag || p == "W/"+etag || p == "*" {
			return true
		}
	}
	return false
}

// SecurityHeaders sets the browser hardening headers and disables caching of API responses.
func SecurityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; "+
			"style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

type statusRecorder struct {
	http.ResponseWriter
	code int
}

func (s *statusRecorder) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

// Logging logs every request and turns a panic into a 500 response.
func Logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRecorder{ResponseWriter: w, code: 200}
		defer func() {
			if p := recover(); p != nil {
				log.Printf("panic: %v", p)
				if rec.code == 200 {
					WriteJSON(rec, 500, map[string]string{"error": "internal error"})
				}
			}
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.code, time.Since(start).Round(time.Microsecond))
		}()
		next.ServeHTTP(rec, r)
	})
}
