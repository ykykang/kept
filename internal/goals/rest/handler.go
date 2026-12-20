// Package rest is the HTTP adapter of the Goals context.
package rest

import (
	"net/http"

	"kept/internal/goals/app"
	"kept/internal/platform/httpx"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	httpx.Collection(mux, "goals", h.svc.Create, h.svc.Update, h.svc.Delete)
}

// RegisterV1 mounts the versioned API.
func (h *Handler) RegisterV1(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/goals", func(w http.ResponseWriter, r *http.Request) {
		out, err := h.svc.List(r.Context(), httpx.UID(r))
		if err != nil {
			httpx.WriteErr(w, err)
			return
		}
		httpx.WriteJSON(w, 200, out)
	})
	httpx.Collection(mux, "v1/goals", h.svc.Create, h.svc.Update, h.svc.Delete)
}
