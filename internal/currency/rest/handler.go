// Package rest is the HTTP adapter of the Currency context.
package rest

import (
	"net/http"

	"kept/internal/currency/app"
	"kept/internal/platform/httpx"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("PUT /api/currency", h.setBase)
	mux.HandleFunc("PUT /api/fx/{cur}", h.setManual)
	mux.HandleFunc("POST /api/fx/refresh", h.refresh)
}

func (h *Handler) setBase(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Currency string `json:"currency"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if err := h.svc.SetBase(r.Context(), httpx.UID(r), in.Currency); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) setManual(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Rate float64 `json:"rate"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if err := h.svc.SetManualRate(r.Context(), httpx.UID(r), r.PathValue("cur"), in.Rate); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	n, err := h.svc.Refresh(r.Context(), httpx.UID(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]int{"updated": n})
}
