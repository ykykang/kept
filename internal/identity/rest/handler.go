// Package rest is the HTTP adapter of the Identity context: auth endpoints,
// the session cookie, and request authentication for the other contexts.
package rest

import (
	"context"
	"net"
	"net/http"
	"strings"
	"time"

	"kept/internal/identity/app"
	"kept/internal/platform/httpx"
)

const cookieName = "session"

// Config holds deployment settings read from the environment by the
// composition root. Functions are used so they can follow environment changes.
type Config struct {
	CookieSecure func() bool // always mark the cookie Secure
	TrustProxy   func() bool // trust X-Forwarded-For / X-Forwarded-Proto
}

type Handler struct {
	svc *app.Service
	cfg Config
}

func NewHandler(svc *app.Service, cfg Config) *Handler { return &Handler{svc, cfg} }

func (h *Handler) Register(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", h.register)
	mux.HandleFunc("POST /api/auth/login", h.login)
	mux.HandleFunc("POST /api/auth/logout", h.logout)
	mux.HandleFunc("GET /api/auth/me", h.me)
	mux.HandleFunc("POST /api/auth/password", h.changePassword)
	mux.HandleFunc("PUT /api/auth/profile", h.updateProfile)
	mux.HandleFunc("DELETE /api/auth/account", h.deleteAccount)
	mux.HandleFunc("POST /api/auth/forgot", h.forgot)
	mux.HandleFunc("POST /api/auth/reset", h.reset)
	mux.HandleFunc("POST /api/auth/verify", h.verify)
	mux.HandleFunc("POST /api/auth/resend-verification", h.resend)
	mux.HandleFunc("GET /api/plan", h.plan)
}

// PublicPaths can be called without a session.
var PublicPaths = map[string]bool{"/api/auth/register": true, "/api/auth/login": true, "/api/auth/logout": true,
	"/api/auth/forgot": true, "/api/auth/reset": true, "/api/auth/verify": true}

// ---- request authentication ----

type ctxKey int

const (
	userKey ctxKey = iota
	tokenKey
)

// Authenticate checks the session cookie. On success it returns the request
// carrying the user (and the owner id for other contexts) in its context.
func (h *Handler) Authenticate(r *http.Request) (*http.Request, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil {
		return r, false
	}
	u, th, ok := h.svc.Authenticate(r.Context(), c.Value)
	if !ok {
		return r, false
	}
	ctx := context.WithValue(context.WithValue(httpx.WithUID(r.Context(), u.ID), userKey, u), tokenKey, th)
	return r.WithContext(ctx), true
}

func userFrom(r *http.Request) app.UserView {
	u, _ := r.Context().Value(userKey).(app.UserView)
	return u
}

// ---- cookie and client address ----

func (h *Handler) secure(r *http.Request) bool {
	return r.TLS != nil || h.cfg.CookieSecure() ||
		(h.cfg.TrustProxy() && r.Header.Get("X-Forwarded-Proto") == "https")
}

func (h *Handler) setCookie(w http.ResponseWriter, r *http.Request, s app.Session) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: s.Token, Path: "/", Expires: s.Expires,
		MaxAge: int(time.Until(s.Expires).Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.secure(r)})
}

func (h *Handler) clearCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		Expires: time.Unix(0, 0), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: h.secure(r)})
}

func (h *Handler) clientIP(r *http.Request) string {
	if h.cfg.TrustProxy() {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			parts := strings.Split(xf, ",")
			return strings.TrimSpace(parts[len(parts)-1]) // entry appended by the trusted proxy
		}
	}
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// ---- handlers ----

func (h *Handler) register(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password, Name string }
	if !httpx.Decode(w, r, &in) {
		return
	}
	u, s, err := h.svc.Register(r.Context(), app.RegisterInput{Email: in.Email, Password: in.Password, Name: in.Name, IP: h.clientIP(r)})
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	h.setCookie(w, r, s)
	httpx.WriteJSON(w, 201, map[string]app.UserView{"user": u})
}

func (h *Handler) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !httpx.Decode(w, r, &in) {
		return
	}
	u, s, err := h.svc.Login(r.Context(), in.Email, in.Password, h.clientIP(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	h.setCookie(w, r, s)
	httpx.WriteJSON(w, 200, map[string]app.UserView{"user": u})
}

func (h *Handler) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		h.svc.Logout(r.Context(), c.Value)
	}
	h.clearCookie(w, r)
	w.WriteHeader(204)
}

func (h *Handler) me(w http.ResponseWriter, r *http.Request) {
	httpx.WriteJSON(w, 200, map[string]app.UserView{"user": userFrom(r)})
}

func (h *Handler) updateProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	h.done(w, h.svc.UpdateProfile(r.Context(), httpx.UID(r), in.Name))
}

func (h *Handler) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	keep, _ := r.Context().Value(tokenKey).(string)
	h.done(w, h.svc.ChangePassword(r.Context(), httpx.UID(r), in.Current, in.New, keep))
}

func (h *Handler) deleteAccount(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !httpx.Decode(w, r, &in) {
		return
	}
	if err := h.svc.DeleteAccount(r.Context(), httpx.UID(r), in.Password); err != nil {
		httpx.WriteErr(w, err)
		return
	}
	h.clearCookie(w, r)
	w.WriteHeader(204)
}

func (h *Handler) forgot(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !httpx.Decode(w, r, &in) {
		return
	}
	h.done(w, h.svc.ForgotPassword(r.Context(), in.Email, h.clientIP(r)))
}

func (h *Handler) reset(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if !httpx.Decode(w, r, &in) {
		return
	}
	h.done(w, h.svc.ResetPassword(r.Context(), in.Token, in.Password))
}

func (h *Handler) verify(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !httpx.Decode(w, r, &in) {
		return
	}
	h.done(w, h.svc.VerifyEmail(r.Context(), in.Token))
}

func (h *Handler) resend(w http.ResponseWriter, r *http.Request) {
	h.done(w, h.svc.ResendVerification(r.Context(), userFrom(r)))
}

func (h *Handler) plan(w http.ResponseWriter, r *http.Request) {
	p, err := h.svc.Plan(r.Context(), userFrom(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, p)
}

// done answers 204 on success.
func (h *Handler) done(w http.ResponseWriter, err error) {
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	w.WriteHeader(204)
}
