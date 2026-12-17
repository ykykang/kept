package app

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"

	"kept"
	currencyapp "kept/internal/currency/app"
	currencydomain "kept/internal/currency/domain"
	currencyrest "kept/internal/currency/rest"
	goalsapp "kept/internal/goals/app"
	goalsrest "kept/internal/goals/rest"
	identityapp "kept/internal/identity/app"
	identityrest "kept/internal/identity/rest"
	investingapp "kept/internal/investing/app"
	investingrest "kept/internal/investing/rest"
	ledgerapp "kept/internal/ledger/app"
	ledgerrest "kept/internal/ledger/rest"
	lendingapp "kept/internal/lending/app"
	lendingrest "kept/internal/lending/rest"
	networthapp "kept/internal/networth/app"
	"kept/internal/platform/database"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/httpx"
	"kept/internal/platform/ratelimit"
	prefsapp "kept/internal/preferences/app"
	prefsrest "kept/internal/preferences/rest"
	prefssqlite "kept/internal/preferences/sqlite"
	telegramapp "kept/internal/telegram/app"
)

type server struct {
	db           *sql.DB
	uow          dbtx.UnitOfWork
	identity     *identityapp.Service
	telegram     *telegramapp.Service
	prefs        *prefsapp.Service
	identityHTTP *identityrest.Handler
	lending      *lendingapp.Service
	ledger       *ledgerapp.Service
	currency     *currencyapp.Service
	investing    *investingapp.Service
	goals        *goalsapp.Service
	networth     *networthapp.Service
}

func newServer(db *sql.DB, lim *ratelimit.Limiter) *server {
	cur := newCurrencyService(db)
	led := newLedgerService(db, cur)
	lend := newLendingService(db, led, cur)
	cur.OnBaseChanged(func(ctx context.Context, ev currencydomain.BaseChange) error {
		if err := led.RescaleAmounts(ctx, ev.Owner, ev.Factor, ev.Decimals); err != nil {
			return err
		}
		return lend.RescaleAmounts(ctx, ev.Owner, ev.Factor, ev.Decimals)
	})
	inv := newInvestingService(db, led)
	led.UseInvestments(inv)
	goals := newGoalsService(db, led)
	led.OnAccountRemoved(goals)
	nw := newNetworthService(db)
	cur.OnBaseChanged(func(ctx context.Context, ev currencydomain.BaseChange) error {
		if err := goals.RescaleAmounts(ctx, ev.Owner, ev.Factor, ev.Decimals); err != nil {
			return err
		}
		return nw.Reset(ctx, ev.Owner)
	})
	tg := newTelegramService(db, led, lend, cur)
	ident := newIdentityService(db, lim)
	ident.OnRegistered(led.SeedDefaults)
	return &server{db: db, uow: dbtx.UnitOfWork{DB: db}, identity: ident, telegram: tg, prefs: prefsapp.NewService(dbtx.UnitOfWork{DB: db}, prefssqlite.NewRepository(db)), identityHTTP: newIdentityHandler(ident), lending: lend, ledger: led, currency: cur, investing: inv, goals: goals, networth: nw}
}

func (s *server) getState(w http.ResponseWriter, r *http.Request) {
	var st *State
	err := s.uow.Do(r.Context(), func(ctx context.Context) error {
		if err := s.ledger.ProcessDue(ctx, uid(r)); err != nil {
			return err
		}
		var err error
		if st, err = s.loadState(ctx, uid(r)); err != nil {
			return err
		}
		return s.syncSnapshots(ctx, uid(r), st)
	})
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, st)
}

func (s *server) putState(w http.ResponseWriter, r *http.Request) {
	var st State
	if !httpx.Decode(w, r, &st) {
		return
	}
	var out *State
	err := s.uow.Do(r.Context(), func(ctx context.Context) error {
		if err := s.replaceState(ctx, uid(r), &st); err != nil {
			return err
		}
		var err error
		if out, err = s.loadState(ctx, uid(r)); err != nil {
			return err
		}
		return s.syncSnapshots(ctx, uid(r), out)
	})
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, out)
}

// routes assembles the whole API by area; middleware order is below.
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	s.identityHTTP.Register(mux)
	s.registerState(mux)
	s.registerCollections(mux)
	newTelegramHandler(s.telegram).Register(mux)
	lendingrest.NewHandler(s.lending).Register(mux)
	investingrest.NewHandler(s.investing).Register(mux)
	currencyrest.NewHandler(s.currency).Register(mux)
	prefsrest.NewHandler(s.prefs).Register(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteJSON(w, 404, map[string]string{"error": "endpoint not found"})
	})

	sub, err := fs.Sub(kept.Web, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// from outside in: log -> security headers -> ETag/gzip -> auth/CSRF -> handler
	return httpx.Logging(httpx.SecurityHeaders(httpx.ConditionalGET(s.apiGuard(mux))))
}

// registerState: a snapshot of all data (GET) and import/replace everything (PUT).
func (s *server) registerState(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", s.getState)
	mux.HandleFunc("PUT /api/state", s.putState)

}

// registerCollections: CRUD for accounts, transactions, recurring, buckets, categories, goals,
// plus income types and the per-month budget base.
func (s *server) registerCollections(mux *http.ServeMux) {
	ledgerrest.NewHandler(s.ledger).Register(mux)

	goalsrest.NewHandler(s.goals).Register(mux)
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// Run wires the application together and serves HTTP until it fails.
func Run() error {
	db, err := database.Open(env("DB_PATH", "data/kept.db"))
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer db.Close()
	s := newServer(db, ratelimit.New(10, 15*time.Minute))
	go s.cleanupLoop(10*time.Minute, make(chan struct{}))
	if os.Getenv("TELEGRAM_BOT_TOKEN") != "" {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go s.telegram.RunReminders(ctx, reminderLoc())
	}
	addr := ":" + env("PORT", "8080")
	log.Printf("listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 16 << 10}
	return srv.ListenAndServe()
}

// cleanupLoop periodically drops expired sessions and stale rate-limit keys.
func (s *server) cleanupLoop(every time.Duration, stop <-chan struct{}) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-stop:
			return
		case <-t.C:
			s.identity.Cleanup(context.Background())
		}
	}
}
