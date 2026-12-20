// Package rest is the HTTP adapter of the Preferences context.
package rest

import (
	"net/http"

	"kept/internal/platform/httpx"
	"kept/internal/preferences/app"
	"kept/internal/preferences/domain"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/prefs/{scope}", h.get)
	mux.HandleFunc("PUT /api/prefs/{scope}", h.update)
}

func (h *Handler) get(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Get(r.Context(), httpx.UID(r), r.PathValue("scope"))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, v)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Data domain.Settings `json:"data"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	v, err := h.svc.Update(r.Context(), httpx.UID(r), r.PathValue("scope"), in.Data)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, v)
}

// RegisterV1 mounts the versioned API.
func (h *Handler) RegisterV1(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/preferences/{scope}", h.get)
	mux.HandleFunc("PUT /api/v1/preferences/{scope}", h.update)
}
