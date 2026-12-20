// Package httpx holds domain-neutral HTTP helpers: JSON responses,
// error-to-status-code mapping, and the user identity on a request.
package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strconv"
	"strings"

	"kept/internal/platform/kernel"
)

// APIError is an error that already carries an HTTP status (used by legacy code).
type APIError struct {
	Status int
	Msg    string
}

func (e *APIError) Error() string { return e.Msg }

func Bad(f string, a ...any) error { return &APIError{400, fmt.Sprintf(f, a...)} }

func WriteJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

// errBody is the JSON shape of every error response. error is the human-readable
// message (kept for older clients); code and params are the stable machine contract.
type errBody struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params,omitempty"`
}

func writeErrBody(w http.ResponseWriter, status int, code, msg string, params map[string]any) {
	WriteJSON(w, status, errBody{Error: msg, Code: code, Params: params})
}

// WriteCode answers with an error of the standard shape for failures that do not come
// from a use case (routing, CSRF, authentication).
func WriteCode(w http.ResponseWriter, status int, code, msg string) {
	writeErrBody(w, status, code, msg, nil)
}

// WriteErr maps an error to a response. kernel.Error (from the domain) is mapped
// by its Kind; the domain does not need to know status codes.
func WriteErr(w http.ResponseWriter, err error) {
	var ae *APIError
	if errors.As(err, &ae) {
		code := "bad_request"
		if ae.Status == 413 {
			code = "payload_too_large"
		}
		writeErrBody(w, ae.Status, code, ae.Msg, nil)
		return
	}
	var ke *kernel.Error
	if errors.As(err, &ke) {
		status := 400
		switch ke.Kind {
		case kernel.KindNotFound:
			status = 404
		case kernel.KindConflict:
			status = 409
		case kernel.KindUnavailable:
			status = 502
		case kernel.KindUnauthorized:
			status = 401
		case kernel.KindForbidden:
			status = 403
		case kernel.KindRateLimited:
			status = 429
			w.Header().Set("Retry-After", strconv.Itoa(ke.RetryAfter))
		}
		code := ke.Code
		if code == "" {
			code = ke.Kind.DefaultCode()
		}
		writeErrBody(w, status, code, ke.Msg, ke.Params)
		return
	}
	msg := err.Error()
	if strings.Contains(msg, "constraint") {
		writeErrBody(w, 400, "constraint_violation", "data violates a constraint: "+msg, nil)
		return
	}
	log.Printf("internal error: %v", err)
	writeErrBody(w, 500, "internal", "internal error", nil)
}

// Decode reads a JSON body; returns false (after writing the error) on failure.
func Decode(w http.ResponseWriter, r *http.Request, v any) bool {
	if err := json.NewDecoder(r.Body).Decode(v); err != nil {
		var mbe *http.MaxBytesError
		if errors.As(err, &mbe) {
			WriteErr(w, &APIError{413, "request body too large"})
			return false
		}
		WriteErr(w, Bad("invalid JSON: %v", err))
		return false
	}
	return true
}

type uidKey struct{}

// WithUID marks the request with the authenticated user's id.
func WithUID(ctx context.Context, id string) context.Context {
	return context.WithValue(ctx, uidKey{}, id)
}

// UID returns the user id from the request (empty when not logged in).
func UID(r *http.Request) string {
	id, _ := r.Context().Value(uidKey{}).(string)
	return id
}

// Collection registers the usual POST/PUT/DELETE trio for one resource under
// /api/<path>. create answers 201 with the stored value, update answers 200,
// remove answers 204. The functions are the context's use cases.
func Collection[T any](mux *http.ServeMux, path string,
	create func(ctx context.Context, owner string, in T) (T, error),
	update func(ctx context.Context, owner, id string, in T) (T, error),
	remove func(ctx context.Context, owner, id string) error) {
	mux.HandleFunc("POST /api/"+path, func(w http.ResponseWriter, r *http.Request) {
		var in T
		if !Decode(w, r, &in) {
			return
		}
		out, err := create(r.Context(), UID(r), in)
		if err != nil {
			WriteErr(w, err)
			return
		}
		WriteJSON(w, 201, out)
	})
	mux.HandleFunc("PUT /api/"+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		var in T
		if !Decode(w, r, &in) {
			return
		}
		out, err := update(r.Context(), UID(r), r.PathValue("id"), in)
		if err != nil {
			WriteErr(w, err)
			return
		}
		WriteJSON(w, 200, out)
	})
	mux.HandleFunc("DELETE /api/"+path+"/{id}", func(w http.ResponseWriter, r *http.Request) {
		if err := remove(r.Context(), UID(r), r.PathValue("id")); err != nil {
			WriteErr(w, err)
			return
		}
		w.WriteHeader(204)
	})
}
