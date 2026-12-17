// Package rest is the HTTP adapter of the Ledger context. No business rules here.
package rest

import (
	"net/http"

	"kept/internal/ledger/app"
	"kept/internal/platform/httpx"
)

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc: svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	httpx.Collection(mux, "accounts", h.svc.CreateAccount, h.svc.UpdateAccount, h.svc.DeleteAccount)
	httpx.Collection(mux, "transactions", h.svc.CreateManual, h.svc.UpdateManual, h.svc.DeleteManual)
	httpx.Collection(mux, "recurring", h.svc.CreateRecurring, h.svc.UpdateRecurring, h.svc.DeleteRecurring)
	httpx.Collection(mux, "buckets", h.svc.CreateBucket, h.svc.UpdateBucket, h.svc.DeleteBucket)
	httpx.Collection(mux, "categories", h.svc.CreateCategory, h.svc.UpdateCategory, h.svc.DeleteCategory)

	mux.HandleFunc("POST /api/accounts/{id}/adjust", h.adjust)
	mux.HandleFunc("POST /api/transactions/bulk", h.bulk)
	mux.HandleFunc("PUT /api/income-types", h.incomeTypes)
	mux.HandleFunc("PUT /api/budget-base/{month}", h.setBudgetBase)
	mux.HandleFunc("DELETE /api/budget-base/{month}", h.deleteBudgetBase)
}

func (h *Handler) adjust(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Balance *float64 `json:"balance"`
		Date    string   `json:"date"`
		Note    string   `json:"note"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if body.Balance == nil {
		httpx.WriteErr(w, httpx.Bad("balance is required"))
		return
	}
	res, err := h.svc.AdjustBalance(r.Context(), httpx.UID(r), r.PathValue("id"), *body.Balance, body.Date, body.Note)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	if !res.Adjusted {
		httpx.WriteJSON(w, 200, map[string]any{"adjusted": false})
		return
	}
	httpx.WriteJSON(w, 201, map[string]any{"adjusted": true, "tx": res.Tx})
}

func (h *Handler) bulk(w http.ResponseWriter, r *http.Request) {
	var items []app.TxDTO
	if !httpx.Decode(w, r, &items) {
		return
	}
	n, err := h.svc.BulkCreate(r.Context(), httpx.UID(r), items)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 201, map[string]int{"created": n})
}

func (h *Handler) incomeTypes(w http.ResponseWriter, r *http.Request) {
	var names []string
	if !httpx.Decode(w, r, &names) {
		return
	}
	if names == nil {
		names = []string{}
	}
	if err := h.svc.SetIncomeTypes(r.Context(), httpx.UID(r), names); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, names)
}

func (h *Handler) setBudgetBase(w http.ResponseWriter, r *http.Request) {
	month := r.PathValue("month")
	var body struct {
		Amount float64 `json:"amount"`
	}
	if !httpx.Decode(w, r, &body) {
		return
	}
	if err := h.svc.SetBudgetBase(r.Context(), httpx.UID(r), month, body.Amount); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, map[string]any{"month": month, "amount": body.Amount})
}

func (h *Handler) deleteBudgetBase(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.DeleteBudgetBase(r.Context(), httpx.UID(r), r.PathValue("month")); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}
