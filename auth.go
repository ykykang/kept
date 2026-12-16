package main

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"database/sql"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/argon2"
)

const (
	sessionTTL    = 30 * 24 * time.Hour
	cookieName    = "session"
	csrfHeader    = "X-Requested-With"
	csrfValue     = "keuangan"
	argonTime     = 2
	argonMemory   = 64 * 1024 // KiB
	argonThreads  = 2
	argonKeyLen   = 32
	argonSaltLen  = 16
	maxPassword   = 128
	minPassword   = 8
	maxNameLen    = 100
	maxEmailLen   = 254
	genericLogin  = "wrong email or password"
	sessionPrefix = "s:"
)

// ---- password hashing (argon2id, PHC string) ----

// hashSem membatasi jumlah hashing argon2 paralel (tiap hash memakai 64 MiB).
var hashSem = make(chan struct{}, 4)

func hashPassword(pw string) (string, error) {
	salt := make([]byte, argonSaltLen)
	if _, err := rand.Read(salt); err != nil {
		return "", err
	}
	hashSem <- struct{}{}
	key := argon2.IDKey([]byte(pw), salt, argonTime, argonMemory, argonThreads, argonKeyLen)
	<-hashSem
	return fmt.Sprintf("$argon2id$v=%d$m=%d,t=%d,p=%d$%s$%s", argon2.Version, argonMemory, argonTime, argonThreads,
		base64.RawStdEncoding.EncodeToString(salt), base64.RawStdEncoding.EncodeToString(key)), nil
}

func verifyPassword(pw, encoded string) bool {
	parts := strings.Split(encoded, "$")
	if len(parts) != 6 || parts[1] != "argon2id" {
		return false
	}
	var ver int
	if _, err := fmt.Sscanf(parts[2], "v=%d", &ver); err != nil || ver != argon2.Version {
		return false
	}
	var m, t uint32
	var p uint8
	if _, err := fmt.Sscanf(parts[3], "m=%d,t=%d,p=%d", &m, &t, &p); err != nil {
		return false
	}
	if m > 256*1024 || t > 10 || p == 0 || p > 16 { // cegah DoS dari hash korup
		return false
	}
	salt, err := base64.RawStdEncoding.DecodeString(parts[4])
	if err != nil {
		return false
	}
	want, err := base64.RawStdEncoding.DecodeString(parts[5])
	if err != nil || len(want) == 0 {
		return false
	}
	hashSem <- struct{}{}
	got := argon2.IDKey([]byte(pw), salt, t, m, p, uint32(len(want)))
	<-hashSem
	return subtle.ConstantTimeCompare(got, want) == 1
}

var dummyHash = func() string { h, _ := hashPassword("dummy-password-for-timing"); return h }()

// ---- sessions ----

func hashToken(tok string) string {
	h := sha256.Sum256([]byte(tok))
	return hex.EncodeToString(h[:])
}

func newToken() (string, error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func (s *server) createSession(q execer, uid string) (string, time.Time, error) {
	tok, err := newToken()
	if err != nil {
		return "", time.Time{}, err
	}
	now := time.Now()
	exp := now.Add(sessionTTL)
	_, err = q.Exec(`INSERT INTO sessions(token_hash,user_id,expires_at,created_at) VALUES(?,?,?,?)`,
		hashToken(tok), uid, exp.Unix(), now.Unix())
	return tok, exp, err
}

func secureReq(r *http.Request) bool {
	return r.TLS != nil || env("COOKIE_SECURE", "") == "1" ||
		(env("TRUST_PROXY", "") == "1" && r.Header.Get("X-Forwarded-Proto") == "https")
}

func setSessionCookie(w http.ResponseWriter, r *http.Request, tok string, exp time.Time) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: tok, Path: "/", Expires: exp,
		MaxAge: int(time.Until(exp).Seconds()), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secureReq(r)})
}

func clearSessionCookie(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{Name: cookieName, Value: "", Path: "/", MaxAge: -1,
		Expires: time.Unix(0, 0), HttpOnly: true, SameSite: http.SameSiteLaxMode, Secure: secureReq(r)})
}

type User struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Verified bool   `json:"verified"`
	Plan     string `json:"plan"`
}

type ctxKey int

const (
	userKey ctxKey = iota
	tokenKey
)

func userFrom(r *http.Request) User { u, _ := r.Context().Value(userKey).(User); return u }
func uid(r *http.Request) string    { return userFrom(r).ID }

// sessionUser memvalidasi cookie; mengembalikan user dan token_hash sesi.
func (s *server) sessionUser(r *http.Request) (User, string, bool) {
	c, err := r.Cookie(cookieName)
	if err != nil || c.Value == "" || len(c.Value) > 128 {
		return User{}, "", false
	}
	th := hashToken(c.Value)
	var u User
	var exp int64
	var ver sql.NullString
	err = s.db.QueryRow(`SELECT u.id,u.email,u.name,u.verified_at,u.plan,s.expires_at FROM sessions s JOIN users u ON u.id=s.user_id WHERE s.token_hash=?`, th).
		Scan(&u.ID, &u.Email, &u.Name, &ver, &u.Plan, &exp)
	u.Verified = ver.Valid
	if err != nil || exp <= time.Now().Unix() {
		return User{}, "", false
	}
	return u, th, true
}

func (s *server) cleanupLoop(every time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			if _, err := s.db.Exec(`DELETE FROM sessions WHERE expires_at<=?`, time.Now().Unix()); err != nil {
				log.Printf("cleanup sessions: %v", err)
			}
			s.limiter.prune()
		}
	}
}

// ---- rate limiter ----

type limiter struct {
	mu     sync.Mutex
	max    int
	window time.Duration
	hits   map[string][]time.Time
}

func newLimiter(max int, window time.Duration) *limiter {
	return &limiter{max: max, window: window, hits: map[string][]time.Time{}}
}

// allow mencatat satu percobaan; false jika sudah melewati batas.
func (l *limiter) allow(key string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	h := l.hits[key]
	i := 0
	for i < len(h) && now.Sub(h[i]) > l.window {
		i++
	}
	h = h[i:]
	if len(h) >= l.max {
		l.hits[key] = h
		return false
	}
	l.hits[key] = append(h, now)
	return true
}

func (l *limiter) prune() {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := time.Now()
	for k, h := range l.hits {
		if len(h) == 0 || now.Sub(h[len(h)-1]) > l.window {
			delete(l.hits, k)
		}
	}
}

func clientIP(r *http.Request) string {
	if env("TRUST_PROXY", "") == "1" {
		if xf := r.Header.Get("X-Forwarded-For"); xf != "" {
			parts := strings.Split(xf, ",")
			return strings.TrimSpace(parts[len(parts)-1]) // entri yang ditambahkan proxy tepercaya
		}
	}
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func (s *server) rateOK(w http.ResponseWriter, keys ...string) bool {
	ok := true
	for _, k := range keys { // catat semua kunci
		if !s.limiter.allow(k) {
			ok = false
		}
	}
	if !ok {
		w.Header().Set("Retry-After", "900")
		writeJSON(w, 429, map[string]string{"error": "too many attempts, try again later"})
	}
	return ok
}

// ---- validation ----

var emailRe = regexp.MustCompile(`^[^@\s]+@[^@\s]+\.[^@\s]+$`)

func validPassword(pw string) error {
	if len(pw) < minPassword {
		return bad("password must be at least 8 characters")
	}
	if len(pw) > maxPassword {
		return bad("password must be at most 128 characters")
	}
	return nil
}

// ---- handlers ----

func (s *server) register(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password, Name string }
	if !decode(w, r, &in) {
		return
	}
	email := strings.TrimSpace(in.Email)
	name := strings.TrimSpace(in.Name)
	if !s.rateOK(w, "reg:ip:"+clientIP(r), "reg:em:"+strings.ToLower(email)) {
		return
	}
	switch {
	case len(email) > maxEmailLen || !emailRe.MatchString(email):
		writeErr(w, bad("invalid email format"))
		return
	case name == "" || len(name) > maxNameLen:
		writeErr(w, bad("name is required (max 100 characters)"))
		return
	}
	if err := validPassword(in.Password); err != nil {
		writeErr(w, err)
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	u := User{ID: newUserID(), Email: email, Name: name, Plan: "free"}
	var tok, verTok string
	var exp time.Time
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`INSERT INTO users(id,email,name,password_hash,created_at) VALUES(?,?,?,?,?)`,
			u.ID, u.Email, u.Name, hash, time.Now().UTC().Format(time.RFC3339)); err != nil {
			if strings.Contains(err.Error(), "UNIQUE") {
				return &apiErr{409, "email already registered"}
			}
			return err
		}
		if err := seedUser(tx, u.ID); err != nil {
			return err
		}
		var err error
		if verTok, err = createVerification(tx, u.ID); err != nil {
			return err
		}
		tok, exp, err = s.createSession(tx, u.ID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	sendVerificationMail(u.Email, u.Name, verTok)
	setSessionCookie(w, r, tok, exp)
	writeJSON(w, 201, map[string]User{"user": u})
}

func newUserID() string {
	b := make([]byte, 16)
	rand.Read(b)
	return hex.EncodeToString(b)
}

func (s *server) login(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email, Password string }
	if !decode(w, r, &in) {
		return
	}
	email := strings.TrimSpace(in.Email)
	if !s.rateOK(w, "login:ip:"+clientIP(r), "login:em:"+strings.ToLower(email)) {
		return
	}
	var u User
	var hash string
	var ver sql.NullString
	err := s.db.QueryRow(`SELECT id,email,name,password_hash,verified_at,plan FROM users WHERE email=?`, email).Scan(&u.ID, &u.Email, &u.Name, &hash, &ver, &u.Plan)
	u.Verified = ver.Valid
	found := err == nil
	if err != nil && err != sql.ErrNoRows {
		writeErr(w, err)
		return
	}
	if !found {
		hash = dummyHash
	}
	okPw := verifyPassword(in.Password, hash)
	if !found || !okPw {
		writeJSON(w, 401, map[string]string{"error": genericLogin})
		return
	}
	tok, exp, err := s.createSession(s.db, u.ID)
	if err != nil {
		writeErr(w, err)
		return
	}
	setSessionCookie(w, r, tok, exp)
	writeJSON(w, 200, map[string]User{"user": u})
}

func (s *server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(cookieName); err == nil {
		s.db.Exec(`DELETE FROM sessions WHERE token_hash=?`, hashToken(c.Value))
	}
	clearSessionCookie(w, r)
	w.WriteHeader(204)
}

func (s *server) me(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, 200, map[string]User{"user": userFrom(r)})
}

// updateProfile mengubah nama tampilan user.
func (s *server) updateProfile(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Name string `json:"name"`
	}
	if !decode(w, r, &in) {
		return
	}
	name := strings.TrimSpace(in.Name)
	if name == "" || len(name) > maxNameLen {
		writeErr(w, bad("name is required (max 100 characters)"))
		return
	}
	if _, err := s.db.Exec(`UPDATE users SET name=? WHERE id=?`, name, uid(r)); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

// checkPassword memverifikasi password user saat ini (dengan rate limit).
func (s *server) checkPassword(w http.ResponseWriter, r *http.Request, pw string) bool {
	if !s.rateOK(w, "pw:"+uid(r)) {
		return false
	}
	var hash string
	if err := s.db.QueryRow(`SELECT password_hash FROM users WHERE id=?`, uid(r)).Scan(&hash); err != nil {
		writeErr(w, err)
		return false
	}
	if !verifyPassword(pw, hash) {
		writeJSON(w, 403, map[string]string{"error": "wrong password"})
		return false
	}
	return true
}

func (s *server) changePassword(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if !decode(w, r, &in) {
		return
	}
	if err := validPassword(in.New); err != nil {
		writeErr(w, err)
		return
	}
	if !s.checkPassword(w, r, in.Current) {
		return
	}
	hash, err := hashPassword(in.New)
	if err != nil {
		writeErr(w, err)
		return
	}
	cur, _ := r.Context().Value(tokenKey).(string)
	err = s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hash, uid(r)); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM sessions WHERE user_id=? AND token_hash<>?`, uid(r), cur)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *server) deleteAccountHandler(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Password string `json:"password"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !s.checkPassword(w, r, in.Password) {
		return
	}
	err := s.inTx(func(tx *sql.Tx) error {
		for _, t := range []string{"transactions", "recurring", "categories", "buckets", "accounts", "income_types", "budget_base", "user_prefs", "sessions"} {
			if _, err := tx.Exec(`DELETE FROM `+t+` WHERE user_id=?`, uid(r)); err != nil {
				return err
			}
		}
		_, err := tx.Exec(`DELETE FROM users WHERE id=?`, uid(r))
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	clearSessionCookie(w, r)
	w.WriteHeader(204)
}

// ---- middleware ----

var publicAPI = map[string]bool{"/api/auth/register": true, "/api/auth/login": true, "/api/auth/logout": true,
	"/api/auth/forgot": true, "/api/auth/reset": true, "/api/auth/verify": true}

const telegramWebhookPrefix = "/api/telegram/webhook/"

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "same-origin")
		h.Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; "+
			"style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'")
		if strings.HasPrefix(r.URL.Path, "/api/") {
			h.Set("Cache-Control", "no-store")
		}
		next.ServeHTTP(w, r)
	})
}

// apiGuard: CSRF header, batas body, dan wajib sesi untuk /api/*.
func (s *server) apiGuard(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !strings.HasPrefix(r.URL.Path, "/api/") {
			next.ServeHTTP(w, r)
			return
		}
		webhook := strings.HasPrefix(r.URL.Path, telegramWebhookPrefix) // dipanggil Telegram: tanpa CSRF header & sesi
		if r.Method != http.MethodGet && r.Method != http.MethodHead {
			if !webhook && r.Header.Get(csrfHeader) != csrfValue {
				writeJSON(w, 403, map[string]string{"error": "X-Requested-With header is required"})
				return
			}
			limit := int64(64 << 10)
			if r.URL.Path == "/api/state" || r.URL.Path == "/api/transactions/bulk" {
				limit = 5 << 20
			}
			r.Body = http.MaxBytesReader(w, r.Body, limit)
		}
		if !publicAPI[r.URL.Path] && !webhook {
			u, th, ok := s.sessionUser(r)
			if !ok {
				writeJSON(w, 401, map[string]string{"error": "unauthorized"})
				return
			}
			ctx := context.WithValue(context.WithValue(r.Context(), userKey, u), tokenKey, th)
			r = r.WithContext(ctx)
		}
		next.ServeHTTP(w, r)
	})
}
