package main

import (
	"context"
	"database/sql"
	"embed"
	"io/fs"
	"log"
	"net/http"
	"os"
	"time"
)

//go:embed web
var webFS embed.FS

type server struct {
	db      *sql.DB
	limiter *limiter
}

func (s *server) getState(w http.ResponseWriter, r *http.Request) {
	var st *State
	err := s.inTx(func(tx *sql.Tx) error {
		if err := processRecurring(tx, uid(r)); err != nil {
			return err
		}
		var err error
		st, err = loadState(tx, uid(r))
		if err != nil {
			return err
		}
		return syncSnapshots(tx, uid(r), st)
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, st)
}

func (s *server) putState(w http.ResponseWriter, r *http.Request) {
	var st State
	if !decode(w, r, &st) {
		return
	}
	var out *State
	err := s.inTx(func(tx *sql.Tx) error {
		if err := replaceState(tx, uid(r), &st); err != nil {
			return err
		}
		var err error
		out, err = loadState(tx, uid(r))
		if err != nil {
			return err
		}
		return syncSnapshots(tx, uid(r), out)
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

// routes menyusun seluruh API per area; urutan middleware ada di bawah.
func (s *server) routes() http.Handler {
	mux := http.NewServeMux()
	s.registerAuth(mux)
	s.registerState(mux)
	s.registerCollections(mux)
	s.registerExtra(mux)
	s.registerLoans(mux)
	s.registerInvest(mux)
	s.registerQuotes(mux)
	s.registerCurrency(mux)
	s.registerPrefs(mux)
	mux.HandleFunc("/api/", func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, 404, map[string]string{"error": "endpoint not found"})
	})

	sub, err := fs.Sub(webFS, "web")
	if err != nil {
		log.Fatal(err)
	}
	mux.Handle("/", http.FileServer(http.FS(sub)))
	// dari luar ke dalam: log -> header keamanan -> ETag/gzip -> auth/CSRF -> handler
	return logging(securityHeaders(conditionalGET(s.apiGuard(mux))))
}

func (s *server) registerAuth(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/auth/register", s.register)
	mux.HandleFunc("POST /api/auth/login", s.login)
	mux.HandleFunc("POST /api/auth/logout", s.logout)
	mux.HandleFunc("GET /api/auth/me", s.me)
	mux.HandleFunc("POST /api/auth/password", s.changePassword)
	mux.HandleFunc("PUT /api/auth/profile", s.updateProfile)
	mux.HandleFunc("DELETE /api/auth/account", s.deleteAccountHandler)
}

// registerState: snapshot seluruh data (GET) dan impor/ganti seluruhnya (PUT).
func (s *server) registerState(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/state", s.getState)
	mux.HandleFunc("PUT /api/state", s.putState)

}

// registerCollections: CRUD akun, transaksi, berulang, bucket, kategori, tujuan,
// ditambah jenis pemasukan dan dasar budget per bulan.
func (s *server) registerCollections(mux *http.ServeMux) {
	crud(s, mux, "accounts", func(a *Account) *string { return &a.ID },
		func(q execer, _ string, a *Account) error { return validateAccount(a) },
		insertAccount, updateAccount, deleteAccount)
	crud(s, mux, "transactions", func(t *Tx) *string { return &t.ID }, validateTxManual,
		insertTx, updateTx, deleteManualTx)
	crud(s, mux, "recurring", func(t *Recurring) *string { return &t.ID }, validateRecurring,
		insertRecurring, updateRecurring, simpleDelete("recurring"))
	crud(s, mux, "buckets", func(b *Bucket) *string { return &b.ID },
		func(q execer, _ string, b *Bucket) error { return validateBucket(b) },
		insertBucket, updateBucket, deleteBucket)
	crud(s, mux, "categories", func(c *Category) *string { return &c.ID }, validateCategory,
		insertCategory, updateCategory, deleteCategory)

	crud(s, mux, "goals", func(g *Goal) *string { return &g.ID }, validateGoal,
		insertGoal, updateGoal, simpleDelete("goals"))
	mux.HandleFunc("POST /api/accounts/{id}/adjust", s.adjustAccount)
	mux.HandleFunc("POST /api/transactions/bulk", s.bulkTx)

	mux.HandleFunc("PUT /api/income-types", func(w http.ResponseWriter, r *http.Request) {
		var names []string
		if !decode(w, r, &names) {
			return
		}
		if names == nil {
			names = []string{}
		}
		if err := s.inTx(func(tx *sql.Tx) error { return setIncomeTypes(tx, uid(r), names) }); err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, names)
	})
	mux.HandleFunc("PUT /api/budget-base/{month}", func(w http.ResponseWriter, r *http.Request) {
		m := r.PathValue("month")
		if !monthRe.MatchString(m) {
			writeErr(w, bad("month must be in YYYY-MM format"))
			return
		}
		var body struct {
			Amount float64 `json:"amount"`
		}
		if !decode(w, r, &body) {
			return
		}
		var err error
		if body.Amount <= 0 {
			_, err = s.db.Exec(`DELETE FROM budget_base WHERE user_id=? AND month=?`, uid(r), m)
		} else {
			_, err = s.db.Exec(`INSERT INTO budget_base(user_id,month,amount) VALUES(?,?,?) ON CONFLICT(user_id,month) DO UPDATE SET amount=excluded.amount`, uid(r), m, body.Amount)
		}
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"month": m, "amount": body.Amount})
	})
	mux.HandleFunc("DELETE /api/budget-base/{month}", func(w http.ResponseWriter, r *http.Request) {
		m := r.PathValue("month")
		if !monthRe.MatchString(m) {
			writeErr(w, bad("month must be in YYYY-MM format"))
			return
		}
		if _, err := s.db.Exec(`DELETE FROM budget_base WHERE user_id=? AND month=?`, uid(r), m); err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(204)
	})
}

type statusRec struct {
	http.ResponseWriter
	code int
}

func (s *statusRec) WriteHeader(c int) { s.code = c; s.ResponseWriter.WriteHeader(c) }

func logging(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		start := time.Now()
		rec := &statusRec{ResponseWriter: w, code: 200}
		defer func() {
			if p := recover(); p != nil {
				log.Printf("panic: %v", p)
				if rec.code == 200 {
					writeJSON(rec, 500, map[string]string{"error": "internal error"})
				}
			}
			log.Printf("%s %s %d %s", r.Method, r.URL.Path, rec.code, time.Since(start).Round(time.Microsecond))
		}()
		next.ServeHTTP(rec, r)
	})
}

func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}

func main() {
	db, err := openDB(env("DB_PATH", "keuangan.db"))
	if err != nil {
		log.Fatalf("db: %v", err)
	}
	defer db.Close()
	s := &server{db: db, limiter: newLimiter(10, 15*time.Minute)}
	go s.cleanupLoop(10*time.Minute, make(chan struct{}))
	if os.Getenv("TELEGRAM_BOT_TOKEN") != "" {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		go runReminders(ctx, s)
	}
	addr := ":" + env("PORT", "8080")
	log.Printf("listening on %s", addr)
	srv := &http.Server{Addr: addr, Handler: s.routes(), ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout: 30 * time.Second, WriteTimeout: 60 * time.Second, IdleTimeout: 120 * time.Second, MaxHeaderBytes: 16 << 10}
	log.Fatal(srv.ListenAndServe())
}
