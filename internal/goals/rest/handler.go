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
