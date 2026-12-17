// Package rest is the HTTP adapter of the Investing context.
package rest

import (
	"net/http"

	"kept/internal/investing/app"
	"kept/internal/platform/httpx"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/invest/events", h.record)
	mux.HandleFunc("DELETE /api/invest/events/{id}", h.remove)
	mux.HandleFunc("PUT /api/invest/prices/{ticker}", h.setPrice)
	mux.HandleFunc("GET /api/invest/quote/{ticker}", h.quote)
	mux.HandleFunc("POST /api/invest/prices/refresh", h.refresh)
}

func (h *Handler) record(w http.ResponseWriter, r *http.Request) {
	var in app.EventView
	if !httpx.Decode(w, r, &in) {
		return
	}
	out, err := h.svc.Record(r.Context(), httpx.UID(r), in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 201, out)
}

func (h *Handler) remove(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Remove(r.Context(), httpx.UID(r), r.PathValue("id")); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) setPrice(w http.ResponseWriter, r *http.Request) {
	var in app.PriceView
	if !httpx.Decode(w, r, &in) {
		return
	}
	in.Ticker = r.PathValue("ticker")
	out, err := h.svc.SetPrice(r.Context(), httpx.UID(r), in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func (h *Handler) quote(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.Quote(r.Context(), r.PathValue("ticker"))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func (h *Handler) refresh(w http.ResponseWriter, r *http.Request) {
	out, err := h.svc.RefreshPrices(r.Context(), httpx.UID(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, out)
}
