package app

import (
	"database/sql"
	"strconv"
	"strings"

	identityapp "kept/internal/identity/app"
	identityargon2 "kept/internal/identity/argon2"
	identitydomain "kept/internal/identity/domain"
	identitymail "kept/internal/identity/mail"
	identityrest "kept/internal/identity/rest"
	identitysqlite "kept/internal/identity/sqlite"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/ratelimit"
)

func envInt(k string) int {
	n, err := strconv.Atoi(strings.TrimSpace(env(k, "")))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

// newIdentityService assembles the Identity context with its concrete adapters.
func newIdentityService(db *sql.DB, auth *ratelimit.Limiter) *identityapp.Service {
	return identityapp.NewService(dbtx.UnitOfWork{DB: db}, identitysqlite.NewRepository(db), identityargon2.Hasher{},
		identitymail.FromEnv(env), auth, identityapp.Config{
			BaseURL: func() string { return env("APP_BASE_URL", "http://localhost:8080") },
			FreeLimits: func() identitydomain.Limits {
				return identitydomain.Limits{Accounts: envInt("PLAN_FREE_MAX_ACCOUNTS"), TransactionsPerMonth: envInt("PLAN_FREE_MAX_TX_PER_MONTH")}
			},
		})
}

func newIdentityHandler(svc *identityapp.Service) *identityrest.Handler {
	return identityrest.NewHandler(svc, identityrest.Config{
		CookieSecure: func() bool { return env("COOKIE_SECURE", "") == "1" },
		TrustProxy:   func() bool { return env("TRUST_PROXY", "") == "1" },
	})
}
