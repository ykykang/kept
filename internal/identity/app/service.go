// Package app holds the Identity context's use cases.
package app

import (
	"context"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"kept/internal/identity/domain"
	"kept/internal/platform/kernel"
	"kept/internal/platform/ratelimit"
)

const (
	genericLogin = "wrong email or password"
	invalidLink  = "invalid or expired link"
)

// UnitOfWork wraps several steps in a single transaction. View runs read-only work
// (the per-request session lookup) off the writer connection.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
	View(ctx context.Context, fn func(ctx context.Context) error) error
}

// Mailer sends plain-text email.
type Mailer interface {
	Send(to, subject, textBody string) error
}

// Config holds deployment settings.
type Config struct {
	// BaseURL is the public address used in email links. It is a function so
	// it can follow configuration changes.
	BaseURL func() string
	// FreeLimits returns the (informational) limits of the free plan.
	FreeLimits func() domain.Limits
}

// UserView is the user as shown to clients.
type UserView struct {
	ID       string `json:"id"`
	Email    string `json:"email"`
	Name     string `json:"name"`
	Verified bool   `json:"verified"`
	Plan     string `json:"plan"`
}

func view(u domain.User) UserView {
	return UserView{ID: u.ID, Email: u.Email, Name: u.Name, Verified: u.Verified, Plan: u.Plan}
}

// Session is a freshly created login session; Token is the raw secret for the cookie.
type Session struct {
	Token   string
	Expires time.Time
}

// PlanView reports plan, limits and usage (informational only).
type PlanView struct {
	Plan   string         `json:"plan"`
	Limits map[string]int `json:"limits"`
	Usage  map[string]int `json:"usage"`
}

// RegistrationListener runs inside the registration transaction, e.g. to seed
// default data in another context.
type RegistrationListener func(ctx context.Context, userID string) error

type Service struct {
	uow    UnitOfWork
	repo   domain.Repository
	hasher domain.Hasher
	cfg    Config

	auth, forgot, resend *ratelimit.Limiter

	mu         sync.RWMutex
	mailer     Mailer
	listeners  []RegistrationListener
	dummyHash  string
	now        func() time.Time
	sessionTTL time.Duration
}

// NewService creates the service. auth limits registration, login and
// password checks; the forgot and resend limiters are internal.
func NewService(uow UnitOfWork, repo domain.Repository, hasher domain.Hasher, mailer Mailer, auth *ratelimit.Limiter, cfg Config) *Service {
	dummy, _ := hasher.Hash("dummy-password-for-timing")
	return &Service{uow: uow, repo: repo, hasher: hasher, mailer: mailer, cfg: cfg, auth: auth,
		forgot: ratelimit.New(5, time.Hour), resend: ratelimit.New(3, time.Hour),
		dummyHash: dummy, now: time.Now, sessionTTL: domain.SessionTTL}
}

// UseMailer swaps the mail sender (tests, alternative providers).
func (s *Service) UseMailer(m Mailer) { s.mu.Lock(); s.mailer = m; s.mu.Unlock() }

// OnRegistered adds a listener run when a user registers.
func (s *Service) OnRegistered(l RegistrationListener) { s.listeners = append(s.listeners, l) }

// allow records an attempt on every key (no short-circuit) and reports whether all were allowed.
func allow(l *ratelimit.Limiter, retryAfter int, keys ...string) error {
	ok := true
	for _, k := range keys {
		if !l.Allow(k) {
			ok = false
		}
	}
	if !ok {
		return kernel.RateLimited(retryAfter)
	}
	return nil
}

// ---- sessions ----

func (s *Service) newSession(ctx context.Context, userID string) (Session, error) {
	tok, err := domain.NewToken()
	if err != nil {
		return Session{}, err
	}
	now := s.now()
	exp := now.Add(s.sessionTTL)
	return Session{tok, exp}, s.repo.CreateSession(ctx, domain.HashToken(tok), userID, exp, now)
}

// Authenticate resolves a raw session token to its user and the token's hash.
func (s *Service) Authenticate(ctx context.Context, token string) (UserView, string, bool) {
	if !domain.ValidTokenShape(token) {
		return UserView{}, "", false
	}
	th := domain.HashToken(token)
	var u domain.User
	var ok bool
	err := s.uow.View(ctx, func(ctx context.Context) error {
		var err error
		u, ok, err = s.repo.SessionUser(ctx, th, s.now())
		return err
	})
	if err != nil || !ok {
		return UserView{}, "", false
	}
	return view(u), th, true
}

// Cleanup drops expired sessions and forgotten rate-limit keys.
func (s *Service) Cleanup(ctx context.Context) {
	if err := s.repo.PurgeSessions(ctx, s.now()); err != nil {
		log.Printf("cleanup sessions: %v", err)
	}
	s.auth.Prune()
	s.forgot.Prune()
	s.resend.Prune()
}

// ---- registration and login ----

type RegisterInput struct {
	Email, Password, Name string
	IP                    string // for rate limiting
}

func (s *Service) Register(ctx context.Context, in RegisterInput) (UserView, Session, error) {
	email, name := strings.TrimSpace(in.Email), strings.TrimSpace(in.Name)
	if err := allow(s.auth, 900, "reg:ip:"+in.IP, "reg:em:"+strings.ToLower(email)); err != nil {
		return UserView{}, Session{}, err
	}
	if err := domain.ValidateEmail(email); err != nil {
		return UserView{}, Session{}, err
	}
	if err := domain.ValidateName(name); err != nil {
		return UserView{}, Session{}, err
	}
	if err := domain.ValidatePassword(in.Password); err != nil {
		return UserView{}, Session{}, err
	}
	hash, err := s.hasher.Hash(in.Password)
	if err != nil {
		return UserView{}, Session{}, err
	}
	u := domain.User{ID: domain.NewUserID(), Email: email, Name: name, Plan: domain.PlanFree}
	var sess Session
	var verToken string
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.CreateUser(ctx, u, hash, s.now()); err != nil {
			return err
		}
		for _, l := range s.listeners {
			if err := l(ctx, u.ID); err != nil {
				return err
			}
		}
		var err error
		if verToken, err = s.issue(ctx, domain.EmailVerification, u.ID); err != nil {
			return err
		}
		sess, err = s.newSession(ctx, u.ID)
		return err
	})
	if err != nil {
		return UserView{}, Session{}, err
	}
	s.sendVerification(u.Email, u.Name, verToken)
	return view(u), sess, nil
}

func (s *Service) Login(ctx context.Context, email, password, ip string) (UserView, Session, error) {
	email = strings.TrimSpace(email)
	if err := allow(s.auth, 900, "login:ip:"+ip, "login:em:"+strings.ToLower(email)); err != nil {
		return UserView{}, Session{}, err
	}
	u, hash, found, err := s.repo.UserByEmail(ctx, email)
	if err != nil {
		return UserView{}, Session{}, err
	}
	if !found {
		hash = s.dummyHash // spend the same time as a real check
	}
	if !s.hasher.Verify(password, hash) || !found {
		return UserView{}, Session{}, kernel.Unauthorized(genericLogin)
	}
	sess, err := s.newSession(ctx, u.ID)
	return view(u), sess, err
}

// Logout ends a session; an unknown token is ignored.
func (s *Service) Logout(ctx context.Context, token string) {
	if token != "" {
		s.repo.DeleteSession(ctx, domain.HashToken(token))
	}
}

// ---- profile and password ----

func (s *Service) UpdateProfile(ctx context.Context, userID, name string) error {
	name = strings.TrimSpace(name)
	if err := domain.ValidateName(name); err != nil {
		return err
	}
	return s.repo.SetName(ctx, userID, name)
}

// checkPassword verifies the signed-in user's password (rate limited).
func (s *Service) checkPassword(ctx context.Context, userID, pw string) error {
	if err := allow(s.auth, 900, "pw:"+userID); err != nil {
		return err
	}
	hash, err := s.repo.PasswordHash(ctx, userID)
	if err != nil {
		return err
	}
	if !s.hasher.Verify(pw, hash) {
		return kernel.Forbidden("wrong password")
	}
	return nil
}

// ChangePassword sets a new password and signs the user out of every other session.
func (s *Service) ChangePassword(ctx context.Context, userID, current, next, keepTokenHash string) error {
	if err := domain.ValidatePassword(next); err != nil {
		return err
	}
	if err := s.checkPassword(ctx, userID, current); err != nil {
		return err
	}
	hash, err := s.hasher.Hash(next)
	if err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		if err := s.repo.SetPassword(ctx, userID, hash); err != nil {
			return err
		}
		return s.repo.DeleteOtherSessions(ctx, userID, keepTokenHash)
	})
}

// DeleteAccount erases the user and all their data after a password check.
func (s *Service) DeleteAccount(ctx context.Context, userID, password string) error {
	if err := s.checkPassword(ctx, userID, password); err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error { return s.repo.DeleteUser(ctx, userID) })
}

// ---- email tokens ----

func (s *Service) issue(ctx context.Context, p domain.Purpose, userID string) (string, error) {
	tok, err := domain.NewToken()
	if err != nil {
		return "", err
	}
	now := s.now()
	return tok, s.repo.IssueToken(ctx, p, domain.HashToken(tok), userID, now.Add(p.TTL()), now)
}

func (s *Service) send(to, subject, body string) {
	s.mu.RLock()
	m := s.mailer
	s.mu.RUnlock()
	go func() { // do not block the request on SMTP
		if err := m.Send(to, subject, body); err != nil {
			log.Printf("send email to %s failed: %v", to, err)
		}
	}()
}

func (s *Service) baseURL() string { return strings.TrimRight(s.cfg.BaseURL(), "/") }

// Email bodies are user-facing copy and intentionally stay in Indonesian.
func (s *Service) sendVerification(to, name, token string) {
	s.send(to, "Verifikasi email Kept", fmt.Sprintf(
		"Halo %s,\n\nKlik tautan berikut untuk memverifikasi email Anda (berlaku 24 jam):\n\n%s/?verify=%s\n\nAbaikan email ini jika Anda tidak mendaftar.\n",
		name, s.baseURL(), token))
}

func (s *Service) sendReset(to, token string) {
	s.send(to, "Reset password Kept", fmt.Sprintf(
		"Kami menerima permintaan reset password. Klik tautan berikut (berlaku 1 jam):\n\n%s/?reset=%s\n\nAbaikan email ini jika bukan Anda yang meminta.\n",
		s.baseURL(), token))
}

// ForgotPassword emails a reset link when the address is known. It always
// succeeds, so it cannot be used to discover registered emails.
func (s *Service) ForgotPassword(ctx context.Context, email, ip string) error {
	email = strings.TrimSpace(email)
	if err := allow(s.forgot, 3600, "forgot:"+ip+":"+strings.ToLower(email)); err != nil {
		return err
	}
	u, _, found, err := s.repo.UserByEmail(ctx, email)
	if err != nil || !found {
		return nil
	}
	if tok, err := s.issue(ctx, domain.PasswordReset, u.ID); err == nil {
		s.sendReset(email, tok)
	}
	return nil
}

// ResetPassword sets a new password from an emailed token and signs the user out everywhere.
func (s *Service) ResetPassword(ctx context.Context, token, password string) error {
	if err := domain.ValidatePassword(password); err != nil {
		return err
	}
	if !domain.ValidTokenShape(token) {
		return kernel.Invalid(invalidLink)
	}
	hash, err := s.hasher.Hash(password)
	if err != nil {
		return err
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		userID, ok, err := s.repo.RedeemToken(ctx, domain.PasswordReset, domain.HashToken(token), s.now())
		if err != nil {
			return err
		}
		if !ok {
			return kernel.Invalid(invalidLink)
		}
		if err := s.repo.SetPassword(ctx, userID, hash); err != nil {
			return err
		}
		return s.repo.DeleteSessions(ctx, userID)
	})
}

// VerifyEmail confirms an address from an emailed token.
func (s *Service) VerifyEmail(ctx context.Context, token string) error {
	if !domain.ValidTokenShape(token) {
		return kernel.Invalid(invalidLink)
	}
	return s.uow.Do(ctx, func(ctx context.Context) error {
		userID, ok, err := s.repo.RedeemToken(ctx, domain.EmailVerification, domain.HashToken(token), s.now())
		if err != nil {
			return err
		}
		if !ok {
			return kernel.Invalid(invalidLink)
		}
		return s.repo.MarkVerified(ctx, userID, s.now())
	})
}

// ResendVerification emails a fresh verification link to an unverified user.
func (s *Service) ResendVerification(ctx context.Context, u UserView) error {
	if u.Verified {
		return kernel.Conflict("email already verified")
	}
	if err := allow(s.resend, 3600, "resend:"+u.ID); err != nil {
		return err
	}
	var tok string
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		var err error
		tok, err = s.issue(ctx, domain.EmailVerification, u.ID)
		return err
	})
	if err != nil {
		return err
	}
	s.sendVerification(u.Email, u.Name, tok)
	return nil
}

// ---- plan ----

// Plan reports the user's plan, its limits and current usage (informational only).
func (s *Service) Plan(ctx context.Context, u UserView) (PlanView, error) {
	month := s.now().Format("2006-01")
	accs, txs, err := s.repo.Usage(ctx, u.ID, month+"-01", month+"-32")
	if err != nil {
		return PlanView{}, err
	}
	l := domain.PlanLimits(u.Plan, s.cfg.FreeLimits())
	return PlanView{Plan: u.Plan,
		Limits: map[string]int{"accounts": l.Accounts, "transactionsPerMonth": l.TransactionsPerMonth},
		Usage:  map[string]int{"accounts": accs, "transactionsThisMonth": txs}}, nil
}
