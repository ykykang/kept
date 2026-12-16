package main

import (
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
)

// ---- Error dan respons JSON ----

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, err error) {
	var ae *apiErr
	if errors.As(err, &ae) {
		writeJSON(w, ae.Status, map[string]string{"error": ae.Msg})
		return
	}
	msg := err.Error()
	if strings.Contains(msg, "constraint") {
		writeJSON(w, 400, map[string]string{"error": "data violates a constraint: " + msg})
		return
	}
	log.Printf("internal error: %v", err)
	writeJSON(w, 500, map[string]string{"error": "internal error"})
}

func decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			writeErr(w, &apiErr{413, "request body too large"})
			return false
		}
		writeErr(w, bad("invalid JSON: %v", err))
		return false
	}
	return true
}

// inTx runs fn in a transaction; commits on nil error.
func (s *server) inTx(fn func(tx *sql.Tx) error) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(tx); err != nil {
		return err
	}
	return tx.Commit()
}

// crud registers POST/PUT/DELETE for a collection. T is decoded from the body;
// prep validates (and may fix up) it, set returns pointer to ID field.
func crud[T any](s *server, mux *http.ServeMux, path string,
	id func(*T) *string,
	validate func(q execer, uid string, v *T) error,
	insert func(q execer, uid string, v T) error,
	update func(q execer, uid string, v T) (bool, error),
	del func(q execer, uid, id string) error,
) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		var v T
		if !decode(w, r, &v) {
			return
		}
		if *id(&v) == "" {
			*id(&v) = newID()
		}
		err := s.inTx(func(tx *sql.Tx) error {
			if err := validate(tx, uid(r), &v); err != nil {
				return err
			}
			if err := insert(tx, uid(r), v); err != nil {
				if strings.Contains(err.Error(), "UNIQUE") {
					return &apiErr{409, "id already exists"}
				}
				return err
			}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 201, v)
	})
	mux.HandleFunc("PUT /api/"+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var v T
		if !decode(w, r, &v) {
			return
		}
		*id(&v) = r.PathValue("id")
		err := s.inTx(func(tx *sql.Tx) error {
			if err := validate(tx, uid(r), &v); err != nil {
				return err
			}
			ok, err := update(tx, uid(r), v)
			if err != nil {
				return err
			}
			if !ok {
				return &apiErr{404, "not found"}
			}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, v)
	})
	mux.HandleFunc("DELETE /api/"+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		err := s.inTx(func(tx *sql.Tx) error { return del(tx, uid(r), r.PathValue("id")) })
		if err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(204)
	})
}

type apiErr struct {
	Status int
	Msg    string
}

func (e *apiErr) Error() string { return e.Msg }
func bad(f string, a ...any) error {
	return &apiErr{400, fmt.Sprintf(f, a...)}
}

// ---- Middleware baca: ETag + gzip ----

// minGzip: respons di bawah ukuran ini tidak layak dikompres.
const minGzip = 1024

// bufWriter menampung respons agar ETag bisa dihitung dari isinya.
type bufWriter struct {
	http.ResponseWriter
	code int
	buf  bytes.Buffer
}

func (b *bufWriter) WriteHeader(c int)           { b.code = c }
func (b *bufWriter) Write(p []byte) (int, error) { return b.buf.Write(p) }

// conditionalGET menambahkan ETag pada setiap GET /api/* yang sukses dan
// menjawab 304 bila klien sudah memegang versi yang sama (If-None-Match).
// Isi dikompres gzip bila klien mendukung. Browser mengirim If-None-Match
// sendiri, jadi frontend tidak perlu diubah.
func conditionalGET(next http.Handler) http.Handler {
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
		h.Set("Cache-Control", "private, no-cache") // boleh disimpan, wajib divalidasi
		if match(r.Header.Get("If-None-Match"), etag) {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		if bw.buf.Len() >= minGzip && strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			h.Set("Content-Encoding", "gzip")
			h.Del("Content-Length")
			w.WriteHeader(200)
			gz := gzip.NewWriter(w)
			gz.Write(bw.buf.Bytes())
			gz.Close()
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
