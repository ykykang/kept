package app

import (
	"context"
	"database/sql"
	"fmt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"os"
	"os/signal"
	"syscall"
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

// newServer wires the app. read is the reader pool (nil = reads share the writer connection).
func newServer(db, read *sql.DB, lim *ratelimit.Limiter) *server {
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
	led.UseGoals(goals)
	goals.OnGoalRemoved(led)
	if err := goals.AdoptBalances(context.Background()); err != nil {
		log.Printf("goals: adopting balances failed: %v", err)
	}
	nw := newNetworthService(db)
	cur.OnBaseChanged(func(ctx context.Context, ev currencydomain.BaseChange) error {
		if err := goals.RescaleAmounts(ctx, ev.Owner, ev.Factor, ev.Decimals); err != nil {
			return err
		}
		return nw.Reset(ctx, ev.Owner)
	})
	tg := newTelegramService(db, led, lend, cur)
	ident := newIdentityService(dbtx.UnitOfWork{DB: db, Read: read}, lim)
	ident.OnRegistered(led.SeedDefaults)
	return &server{db: db, uow: dbtx.UnitOfWork{DB: db, Read: read}, identity: ident, telegram: tg, prefs: prefsapp.NewService(dbtx.UnitOfWork{DB: db}, prefssqlite.NewRepository(db)), identityHTTP: newIdentityHandler(ident), lending: lend, ledger: led, currency: cur, investing: inv, goals: goals, networth: nw}
}

// routes assembles the whole API by area; middleware order is below.
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	s.identityHTTP.Register(mux)
	s.registerCollections(mux)
	s.registerV1(mux)
	newTelegramHandler(s.telegram).Register(mux)
	lendingrest.NewHandler(s.lending).Register(mux)
	investingrest.NewHandler(s.investing).Register(mux)
	currencyrest.NewHandler(s.currency).Register(mux)
	prefsrest.NewHandler(s.prefs).Register(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		httpx.WriteCode(w, 404, "endpoint_not_found", "endpoint not found")
	})

	sub, err := fs.Sub(kept.Web, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// from outside in: log -> security headers -> ETag/gzip -> auth/CSRF -> handler
	return httpx.Logging(httpx.SecurityHeaders(httpx.ConditionalGET(s.apiGuard(mux))))
}

// registerCollections: CRUD for accounts, transactions, recurring, buckets, categories, goals,
// plus income types and the per-month budget base.
func (s *server) registerCollections(mux *http.ServeMux) {
	ledgerrest.NewHandler(s.ledger).Register(mux)

	goalsrest.NewHandler(s.goals).Register(mux)
}

// registerV1 mounts the versioned, resource-oriented API next to the legacy one.
// Reads under /api/v1 run in a read-only snapshot (see apiGuard).
func (s *server) registerV1(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/v1/bootstrap", s.getBootstrap)
	mux.HandleFunc("GET /api/v1/networth", s.getNetworth)
	mux.HandleFunc("GET /api/v1/export", s.getExport)
	mux.HandleFunc("POST /api/v1/imports", s.postImport)
	mux.HandleFunc("DELETE /api/v1/data", s.deleteData)
	mux.HandleFunc("GET /api/v1/investments", s.getInvestments)
	ledgerrest.NewHandler(s.ledger).RegisterV1(mux)
	goalsrest.NewHandler(s.goals).RegisterV1(mux)
	lendingrest.NewHandler(s.lending).RegisterV1(mux)
	currencyrest.NewHandler(s.currency).RegisterV1(mux)
	prefsrest.NewHandler(s.prefs).RegisterV1(mux)
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

// Run wires the application together and serves HTTP until it fails or the process
// is asked to stop (SIGINT/SIGTERM). On a stop it finishes in-flight requests, then
// closes the databases so SQLite checkpoints its WAL and leaves a single clean file.
func Run() error {
	path := env("DB_PATH", "data/kept.db")
	db, err := database.Open(path)
	if err != nil {
		return fmt.Errorf("db: %w", err)
	}
	defer db.Close()
	read, err := database.OpenReader(path)
	if err != nil {
		return fmt.Errorf("db reader: %w", err)
	}
	if read != nil {
		defer read.Close()
	}
	s := newServer(db, read, ratelimit.New(10, 15*time.Minute))
	stop := make(chan struct{})
	defer close(stop)
	go s.cleanupLoop(10*time.Minute, stop)

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	if os.Getenv("TELEGRAM_BOT_TOKEN") != "" {
		go s.telegram.RunReminders(ctx, reminderLoc())
	}
	addr := ":" + env("PORT", "8080")
	srv := &http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 16 << 10,
		BaseContext: func(net.Listener) context.Context { return ctx }}
	errc := make(chan error, 1)
	go func() { log.Printf("listening on %s", addr); errc <- srv.ListenAndServe() }()
	select {
	case err := <-errc:
		return err
	case <-ctx.Done():
	}
	log.Print("shutting down")
	shutdown, done := context.WithTimeout(context.Background(), 15*time.Second)
	defer done()
	return srv.Shutdown(shutdown)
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
