// Package rest is the HTTP adapter of the Lending context: it translates requests into
// use cases and results into JSON. No business rules here.
package rest

import (
	"net/http"

	"kept/internal/lending/app"
	"kept/internal/platform/httpx"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/loans", h.create)
	mux.HandleFunc("PUT /api/loans/{id}", h.update)
	mux.HandleFunc("DELETE /api/loans/{id}", h.delete)
	mux.HandleFunc("POST /api/loans/{id}/payments", h.addPayment)
	mux.HandleFunc("DELETE /api/loans/{id}/payments/{pid}", h.deletePayment)
}

func (h *Handler) create(w http.ResponseWriter, r *http.Request) {
	var in app.LoanInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	out, err := h.svc.Create(r.Context(), httpx.UID(r), in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 201, out)
}

func (h *Handler) update(w http.ResponseWriter, r *http.Request) {
	var in app.LoanInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	out, err := h.svc.Update(r.Context(), httpx.UID(r), r.PathValue("id"), in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, out)
}

func (h *Handler) delete(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Delete(r.Context(), httpx.UID(r), r.PathValue("id")); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (h *Handler) addPayment(w http.ResponseWriter, r *http.Request) {
	var in app.PaymentInput
	if !httpx.Decode(w, r, &in) {
		return
	}
	out, err := h.svc.AddPayment(r.Context(), httpx.UID(r), r.PathValue("id"), in)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 201, out)
}

func (h *Handler) deletePayment(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeletePayment(r.Context(), httpx.UID(r), r.PathValue("id"), r.PathValue("pid")); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}

// RegisterV1 mounts the versioned API.
func (h *Handler) RegisterV1(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/loans", func(w http.ResponseWriter, r *http.Request) {
		out, err := h.svc.List(r.Context(), httpx.UID(r))
		if err != nil {
			httpx.WriteErr(w, err)
			return
		}
		httpx.WriteJSON(w, 200, out)
	})
	mux.HandleFunc("POST /api/v1/loans", h.create)
	mux.HandleFunc("PUT /api/v1/loans/{id}", h.update)
	mux.HandleFunc("DELETE /api/v1/loans/{id}", h.delete)
	mux.HandleFunc("POST /api/v1/loans/{id}/payments", h.addPayment)
	mux.HandleFunc("DELETE /api/v1/loans/{id}/payments/{pid}", h.deletePayment)
}
