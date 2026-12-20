// Package rest is the HTTP adapter of the Ledger context. No business rules here.
package rest

import (
	"context"
	"net/http"
	"strconv"

	"kept/internal/ledger/app"
	"kept/internal/platform/httpx"
	"kept/internal/platform/kernel"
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

// RegisterV1 mounts the versioned API: every collection can be listed, lists that can
// grow are paged, and derived data (balances) is computed by the server.
func (h *Handler) RegisterV1(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/accounts", h.listAccounts)
	httpx.Collection(mux, "v1/accounts", h.svc.CreateAccount, h.svc.UpdateAccount, h.svc.DeleteAccount)
	mux.HandleFunc("POST /api/v1/accounts/{id}/adjustments", h.adjust)

	mux.HandleFunc("GET /api/v1/transactions", h.listTransactions)
	httpx.Collection(mux, "v1/transactions", h.svc.CreateManual, h.svc.UpdateManual, h.svc.DeleteManual)
	mux.HandleFunc("GET /api/v1/transactions/summary", h.summarizeTransactions)
	mux.HandleFunc("GET /api/v1/summary", h.summarizePeriod)
	mux.HandleFunc("GET /api/v1/transactions/{id}", h.getTransaction)
	mux.HandleFunc("POST /api/v1/transactions/batch", h.bulk)

	mux.HandleFunc("GET /api/v1/recurring-rules", list(h.svc.Recurrings))
	httpx.Collection(mux, "v1/recurring-rules", h.svc.CreateRecurring, h.svc.UpdateRecurring, h.svc.DeleteRecurring)
	mux.HandleFunc("GET /api/v1/buckets", list(h.svc.Buckets))
	httpx.Collection(mux, "v1/buckets", h.svc.CreateBucket, h.svc.UpdateBucket, h.svc.DeleteBucket)
	mux.HandleFunc("GET /api/v1/categories", list(h.svc.Categories))
	httpx.Collection(mux, "v1/categories", h.svc.CreateCategory, h.svc.UpdateCategory, h.svc.DeleteCategory)

	mux.HandleFunc("GET /api/v1/income-types", list(h.svc.IncomeTypes))
	mux.HandleFunc("PUT /api/v1/income-types", h.incomeTypes)
	mux.HandleFunc("GET /api/v1/budgets", list(h.svc.BudgetBase))
	mux.HandleFunc("PUT /api/v1/budgets/{month}", h.setBudgetBase)
	mux.HandleFunc("DELETE /api/v1/budgets/{month}", h.deleteBudgetBase)
}

// list adapts a "list everything of an owner" use case into a GET handler.
func list[T any](fn func(ctx context.Context, owner string) (T, error)) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		out, err := fn(r.Context(), httpx.UID(r))
		if err != nil {
			httpx.WriteErr(w, err)
			return
		}
		httpx.WriteJSON(w, 200, out)
	}
}

func (h *Handler) listAccounts(w http.ResponseWriter, r *http.Request) {
	list(h.svc.AccountsWithBalance)(w, r)
}

// txFilter reads the filter shared by the listing and the summary from the query string.
func txFilter(r *http.Request) (app.TxFilter, error) {
	q := r.URL.Query()
	f := app.TxFilter{From: q.Get("from"), To: q.Get("to"), Account: q.Get("account"), Category: q.Get("category"),
		Type: q.Get("type"), Text: q.Get("q"), Cursor: q.Get("cursor")}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 {
			return f, kernel.WithCode(kernel.Invalid("limit must be a positive number"), "invalid_limit")
		}
		f.Limit = n
	}
	return f, nil
}

// listTransactions: GET /api/v1/transactions?from=&to=&account=&category=&type=&q=&limit=&cursor=
func (h *Handler) listTransactions(w http.ResponseWriter, r *http.Request) {
	f, err := txFilter(r)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	page, err := h.svc.TransactionPage(r.Context(), httpx.UID(r), f)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, page)
}

// summarizeTransactions: GET /api/v1/transactions/summary?<same filters>
func (h *Handler) summarizeTransactions(w http.ResponseWriter, r *http.Request) {
	f, err := txFilter(r)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	sum, err := h.svc.TransactionSummary(r.Context(), httpx.UID(r), f)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, sum)
}

// summarizePeriod: GET /api/v1/summary?from=&to=[&account=][&top=N]
func (h *Handler) summarizePeriod(w http.ResponseWriter, r *http.Request) {
	f, err := txFilter(r)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	top := 0
	if v := r.URL.Query().Get("top"); v != "" {
		n, convErr := strconv.Atoi(v)
		if convErr != nil || n < 1 {
			httpx.WriteErr(w, kernel.WithCode(kernel.Invalid("top must be a positive number"), "invalid_limit"))
			return
		}
		top = n
	}
	sum, err := h.svc.PeriodSummary(r.Context(), httpx.UID(r), f, top)
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, sum)
}

// getTransaction: GET /api/v1/transactions/{id}
func (h *Handler) getTransaction(w http.ResponseWriter, r *http.Request) {
	t, err := h.svc.Transaction(r.Context(), httpx.UID(r), r.PathValue("id"))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, t)
}
