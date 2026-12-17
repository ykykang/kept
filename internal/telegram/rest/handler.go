// Package rest is the HTTP adapter of the Telegram context.
package rest

import (
	"encoding/json"
	"net/http"
	"strconv"

	"kept/internal/platform/httpx"
	"kept/internal/telegram/app"
)

// WebhookPrefix is the path prefix Telegram calls; it needs no session or CSRF header.
const WebhookPrefix = "/api/telegram/webhook/"

type Handler struct{ svc *app.Service }

func NewHandler(svc *app.Service) *Handler { return &Handler{svc} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/telegram/link", h.link)
	mux.HandleFunc("GET /api/telegram/status", h.status)
	mux.HandleFunc("DELETE /api/telegram/link", h.unlink)
	mux.HandleFunc("POST "+WebhookPrefix+"{secret}", h.webhook)
}

func (h *Handler) link(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.LinkCode(r.Context(), httpx.UID(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, v)
}

func (h *Handler) status(w http.ResponseWriter, r *http.Request) {
	v, err := h.svc.Status(r.Context(), httpx.UID(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, v)
}

func (h *Handler) unlink(w http.ResponseWriter, r *http.Request) {
	if err := h.svc.Unlink(r.Context(), httpx.UID(r)); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}

type update struct {
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"message"`
}

func (h *Handler) webhook(w http.ResponseWriter, r *http.Request) {
	if !h.svc.SecretOK(r.PathValue("secret")) {
		httpx.WriteJSON(w, 404, map[string]string{"error": "endpoint not found"})
		return
	}
	var up update
	if err := json.NewDecoder(r.Body).Decode(&up); err == nil && up.Message != nil && up.Message.Text != "" {
		h.svc.HandleMessage(r.Context(), strconv.FormatInt(up.Message.Chat.ID, 10), up.Message.Text)
	}
	w.WriteHeader(200) // always 2xx so Telegram does not retry
}
