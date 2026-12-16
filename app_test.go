package main

import (
	"bytes"
	"compress/gzip"
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

type tc struct {
	t   *testing.T
	srv *httptest.Server
	cl  *http.Client
	s   *server
}

func newApp(t *testing.T, limit int) *tc {
	t.Helper()
	db, err := openDB(filepath.Join(t.TempDir(), "t.db"))
	if err != nil {
		t.Fatal(err)
	}
	s := &server{db: db, limiter: newLimiter(limit, time.Minute)}
	ts := httptest.NewServer(s.routes())
	t.Cleanup(func() { ts.Close(); db.Close() })
	return &tc{t: t, srv: ts, s: s, cl: newClient()}
}

func newClient() *http.Client {
	jar, _ := cookiejar.New(nil)
	return &http.Client{Jar: jar, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
}

// do mengirim request dengan header CSRF; hasil: status dan body.
func (a *tc) do(cl *http.Client, method, path string, body any, csrf bool) (int, string, *http.Response) {
	a.t.Helper()
	var rd *bytes.Reader
	if body != nil {
		b, _ := json.Marshal(body)
		rd = bytes.NewReader(b)
	} else {
		rd = bytes.NewReader(nil)
	}
	req, _ := http.NewRequest(method, a.srv.URL+path, rd)
	if csrf {
		req.Header.Set("X-Requested-With", "keuangan")
	}
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	res, err := cl.Do(req)
	if err != nil {
		a.t.Fatal(err)
	}
	defer res.Body.Close()
	var buf bytes.Buffer
	buf.ReadFrom(res.Body)
	return res.StatusCode, buf.String(), res
}

func (a *tc) req(cl *http.Client, method, path string, body any) (int, string) {
	st, b, _ := a.do(cl, method, path, body, true)
	return st, b
}

func (a *tc) expect(want int, cl *http.Client, method, path string, body any) string {
	a.t.Helper()
	st, b := a.req(cl, method, path, body)
	if st != want {
		a.t.Fatalf("%s %s: status %d, want %d: %s", method, path, st, want, b)
	}
	return b
}

func (a *tc) register(email, name string) *http.Client {
	a.t.Helper()
	cl := newClient()
	a.expect(201, cl, "POST", "/api/auth/register", map[string]string{"email": email, "password": "password123", "name": name})
	return cl
}

func (a *tc) state(cl *http.Client) State {
	a.t.Helper()
	var st State
	if err := json.Unmarshal([]byte(a.expect(200, cl, "GET", "/api/state", nil)), &st); err != nil {
		a.t.Fatal(err)
	}
	return st
}

func TestAuthFlow(t *testing.T) {
	a := newApp(t, 1000)
	cl := newClient()
	st, body, res := a.do(cl, "POST", "/api/auth/register", map[string]string{"email": "A@Example.com", "password": "password123", "name": "Ani"}, true)
	if st != 201 || !strings.Contains(body, `"email":"A@Example.com"`) {
		t.Fatalf("register: %d %s", st, body)
	}
	var ck *http.Cookie
	for _, c := range res.Cookies() {
		if c.Name == "session" {
			ck = c
		}
	}
	if ck == nil || !ck.HttpOnly || ck.SameSite != http.SameSiteLaxMode || ck.Path != "/" || ck.MaxAge < 29*86400 {
		t.Fatalf("cookie salah: %+v", ck)
	}
	// hanya hash token yang disimpan
	var n int
	a.s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token_hash=?`, ck.Value).Scan(&n)
	if n != 0 {
		t.Fatal("token mentah tersimpan di DB")
	}
	a.s.db.QueryRow(`SELECT COUNT(*) FROM sessions WHERE token_hash=?`, hashToken(ck.Value)).Scan(&n)
	if n != 1 {
		t.Fatal("hash token tidak ada")
	}
	var ph string
	a.s.db.QueryRow(`SELECT password_hash FROM users`).Scan(&ph)
	if !strings.HasPrefix(ph, "$argon2id$v=19$m=") {
		t.Fatalf("hash bukan PHC argon2id: %s", ph)
	}
	if !strings.Contains(a.expect(200, cl, "GET", "/api/auth/me", nil), `"name":"Ani"`) {
		t.Fatal("me")
	}
	s0 := a.state(cl)
	if len(s0.Buckets) != 4 || len(s0.Categories) != 10 || len(s0.IncomeTypes) != 5 {
		t.Fatalf("seed salah: %+v", s0)
	}
	// duplikat email (case-insensitive)
	a.expect(409, newClient(), "POST", "/api/auth/register", map[string]string{"email": "a@example.com", "password": "password123", "name": "X"})
	// validasi
	for _, in := range []map[string]string{
		{"email": "bukan-email", "password": "password123", "name": "X"},
		{"email": "x@y.id", "password": "short", "name": "X"},
		{"email": "x@y.id", "password": strings.Repeat("a", 129), "name": "X"},
		{"email": "x@y.id", "password": "password123", "name": " "},
	} {
		a.expect(400, newClient(), "POST", "/api/auth/register", in)
	}
	// logout
	a.expect(204, cl, "POST", "/api/auth/logout", nil)
	a.expect(401, cl, "GET", "/api/auth/me", nil)
	// login
	b := newClient()
	a.expect(401, b, "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "salah-salah"})
	a.expect(401, b, "POST", "/api/auth/login", map[string]string{"email": "tidakada@example.com", "password": "password123"})
	st1, b1 := a.req(b, "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "salah-salah"})
	_, b2 := a.req(b, "POST", "/api/auth/login", map[string]string{"email": "tidakada@example.com", "password": "x"})
	if st1 != 401 || b1 != b2 || !strings.Contains(b1, "wrong email or password") {
		t.Fatalf("pesan login tidak generik: %q vs %q", b1, b2)
	}
	a.expect(200, b, "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "password123"})
	a.expect(200, b, "GET", "/api/auth/me", nil)
}

func TestSessionExpiry(t *testing.T) {
	a := newApp(t, 1000)
	cl := a.register("a@example.com", "A")
	a.expect(200, cl, "GET", "/api/auth/me", nil)
	a.s.db.Exec(`UPDATE sessions SET expires_at=?`, time.Now().Add(-time.Hour).Unix())
	a.expect(401, cl, "GET", "/api/auth/me", nil)
}

func TestUnauthorizedAndCSRF(t *testing.T) {
	a := newApp(t, 1000)
	cl := newClient()
	for _, p := range [][2]string{{"GET", "/api/state"}, {"PUT", "/api/state"}, {"POST", "/api/accounts"}, {"DELETE", "/api/accounts/x"},
		{"PUT", "/api/income-types"}, {"GET", "/api/nonexistent"}, {"GET", "/api/auth/me"}, {"POST", "/api/auth/password"}, {"DELETE", "/api/auth/account"}} {
		st, body := a.req(cl, p[0], p[1], map[string]any{})
		if st != 401 || !strings.Contains(body, `"error":"unauthorized"`) {
			t.Errorf("%v: %d %s", p, st, body)
		}
	}
	u := a.register("a@example.com", "A")
	for _, p := range [][2]string{{"POST", "/api/accounts"}, {"PUT", "/api/state"}, {"POST", "/api/auth/logout"}, {"POST", "/api/auth/login"}, {"DELETE", "/api/auth/account"}} {
		st, _, _ := a.do(u, p[0], p[1], map[string]any{}, false)
		if st != 403 {
			t.Errorf("tanpa CSRF %v: %d", p, st)
		}
	}
	// GET tanpa header tetap boleh
	if st, _, res := a.do(u, "GET", "/api/state", nil, false); st != 200 || res.Header.Get("X-Content-Type-Options") != "nosniff" ||
		res.Header.Get("X-Frame-Options") != "DENY" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "script-src 'self';") {
		t.Errorf("GET state %d / headers", st)
	}
}

func TestBodyLimit(t *testing.T) {
	a := newApp(t, 1000)
	u := a.register("a@example.com", "A")
	big := map[string]string{"name": strings.Repeat("x", 70<<10), "type": "bank"}
	a.expect(413, u, "POST", "/api/accounts", big)
}

func TestIsolation(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	B := a.register("b@example.com", "B")

	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "acc1", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "acc2", "name": "Cash", "type": "cash"})
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"id": "t1", "type": "expense", "date": "2025-01-02", "amount": 10, "acc": "acc1", "cat": "cat_makan"})
	a.expect(201, A, "POST", "/api/recurring", map[string]any{"id": "r1", "type": "expense", "amount": 5, "acc": "acc1", "freq": "monthly", "next": "2999-01-01", "active": true})
	a.expect(201, A, "POST", "/api/buckets", map[string]any{"id": "bk1", "name": "Extra", "pct": 5})
	a.expect(201, A, "POST", "/api/categories", map[string]any{"id": "ct1", "name": "Kat", "bucket": "bk1"})
	a.expect(200, A, "PUT", "/api/budget-base/2025-01", map[string]any{"amount": 99})

	// B tidak melihat data A
	sb := a.state(B)
	if len(sb.Accounts) != 0 || len(sb.Tx) != 0 || len(sb.Recurring) != 0 || len(sb.Buckets) != 4 || len(sb.BudgetBase) != 0 {
		t.Fatalf("B melihat data A: %+v", sb)
	}
	// B tidak bisa ubah/hapus milik A
	a.expect(404, B, "PUT", "/api/accounts/acc1", map[string]any{"name": "hack", "type": "bank"})
	a.expect(404, B, "DELETE", "/api/accounts/acc1", nil)
	a.expect(404, B, "DELETE", "/api/transactions/t1", nil)
	a.expect(404, B, "DELETE", "/api/recurring/r1", nil)
	a.expect(404, B, "DELETE", "/api/buckets/bk1", nil)
	a.expect(404, B, "DELETE", "/api/categories/ct1", nil)
	a.expect(404, B, "PUT", "/api/buckets/bk1", map[string]any{"name": "x", "pct": 1})
	// B tidak bisa merujuk akun/kategori/bucket A
	a.expect(400, B, "POST", "/api/transactions", map[string]any{"type": "expense", "date": "2025-01-02", "amount": 1, "acc": "acc1"})
	a.expect(201, B, "POST", "/api/accounts", map[string]any{"id": "bacc", "name": "B", "type": "bank"})
	a.expect(404, B, "PUT", "/api/transactions/t1", map[string]any{"type": "expense", "date": "2025-01-02", "amount": 1, "acc": "bacc"})
	a.expect(400, B, "POST", "/api/transactions", map[string]any{"type": "transfer", "date": "2025-01-02", "amount": 1, "acc": "bacc", "to": "acc2"})
	a.expect(400, B, "POST", "/api/transactions", map[string]any{"type": "expense", "date": "2025-01-02", "amount": 1, "acc": "bacc", "cat": "ct1"})
	a.expect(400, B, "POST", "/api/recurring", map[string]any{"type": "expense", "amount": 1, "acc": "acc1", "freq": "daily", "next": "2999-01-01"})
	a.expect(400, B, "POST", "/api/categories", map[string]any{"name": "x", "bucket": "bk1"})
	// PUT /api/state B (dengan referensi ke akun A) ditolak & tidak menyentuh data A
	a.expect(400, B, "PUT", "/api/state", State{Accounts: []Account{{ID: "z", Name: "z", Type: "bank"}},
		Tx: []Tx{{ID: "q", Type: "expense", Date: "2025-01-01", Amount: 1, Acc: "acc1"}}})
	a.expect(200, B, "PUT", "/api/state", State{Accounts: []Account{{ID: "acc1", Name: "milik B", Type: "bank"}}}) // id sama boleh, per user
	sa := a.state(A)
	if len(sa.Accounts) != 2 || sa.Accounts[0].Name != "BCA" || len(sa.Tx) != 1 || len(sa.Recurring) != 1 || sa.BudgetBase["2025-01"] != 99 {
		t.Fatalf("data A berubah: %+v", sa)
	}
	if sb := a.state(B); len(sb.Accounts) != 1 || sb.Accounts[0].Name != "milik B" {
		t.Fatalf("state B: %+v", sb)
	}
	// hapus kategori: tx.cat jadi kosong, tidak error
	a.expect(204, A, "DELETE", "/api/categories/cat_makan", nil)
	if sa := a.state(A); sa.Tx[0].Cat != "" {
		t.Fatalf("cat tx tidak dikosongkan: %+v", sa.Tx[0])
	}
	// FK DB menolak lintas-user walau handler lolos
	if _, err := a.s.db.Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc) SELECT id,'x','expense','2025-01-01',1,'acc2' FROM users WHERE email='b@example.com'`); err == nil {
		t.Fatal("FK komposit tidak menolak referensi lintas user")
	}
}

func TestRecurringPerUser(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	B := a.register("b@example.com", "B")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	a.expect(201, A, "POST", "/api/recurring", map[string]any{"id": "r", "type": "expense", "amount": 5, "acc": "x", "freq": "daily", "next": time.Now().AddDate(0, 0, -2).Format(dateFmt), "active": true})
	if sa := a.state(A); len(sa.Tx) != 3 {
		t.Fatalf("recurring A: %d tx", len(sa.Tx))
	}
	if sb := a.state(B); len(sb.Tx) != 0 {
		t.Fatal("recurring bocor ke B")
	}
}

func TestRateLimit(t *testing.T) {
	a := newApp(t, 3)
	cl := newClient()
	for i := 0; i < 3; i++ {
		a.expect(401, cl, "POST", "/api/auth/login", map[string]string{"email": "x@example.com", "password": "password123"})
	}
	a.expect(429, cl, "POST", "/api/auth/login", map[string]string{"email": "x@example.com", "password": "password123"})
	// limit per IP juga berlaku untuk register (email berbeda-beda)
	for i, em := range []string{"n1@example.com", "n2@example.com", "n3@example.com", "n4@example.com"} {
		want := 201
		if i == 3 {
			want = 429
		}
		a.expect(want, newClient(), "POST", "/api/auth/register", map[string]string{"email": em, "password": "password123", "name": "N"})
	}
}

func TestChangePassword(t *testing.T) {
	a := newApp(t, 1000)
	c1 := a.register("a@example.com", "A")
	c2 := newClient()
	a.expect(200, c2, "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "password123"})
	a.expect(403, c1, "POST", "/api/auth/password", map[string]string{"current": "salahsalah", "new": "passwordbaru1"})
	a.expect(400, c1, "POST", "/api/auth/password", map[string]string{"current": "password123", "new": "pendek"})
	a.expect(204, c1, "POST", "/api/auth/password", map[string]string{"current": "password123", "new": "passwordbaru1"})
	a.expect(200, c1, "GET", "/api/auth/me", nil) // sesi sekarang tetap
	a.expect(401, c2, "GET", "/api/auth/me", nil) // sesi lain dicabut
	a.expect(401, newClient(), "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "password123"})
	a.expect(200, newClient(), "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "passwordbaru1"})
}

func TestDeleteAccount(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	B := a.register("b@example.com", "B")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"type": "income", "date": "2025-01-02", "amount": 10, "acc": "x"})
	a.expect(403, A, "DELETE", "/api/auth/account", map[string]string{"password": "salahsalah"})
	a.expect(204, A, "DELETE", "/api/auth/account", map[string]string{"password": "password123"})
	a.expect(401, A, "GET", "/api/auth/me", nil)
	a.expect(401, newClient(), "POST", "/api/auth/login", map[string]string{"email": "a@example.com", "password": "password123"})
	for _, tb := range []string{"users", "sessions", "accounts", "transactions", "recurring", "buckets", "categories", "income_types", "budget_base"} {
		var n int
		a.s.db.QueryRow(`SELECT COUNT(*) FROM ` + tb + ` WHERE user_id=(SELECT 'none')`).Scan(&n)
	}
	var n int
	a.s.db.QueryRow(`SELECT (SELECT COUNT(*) FROM accounts WHERE id='x')+(SELECT COUNT(*) FROM transactions)+(SELECT COUNT(*) FROM users WHERE email='a@example.com')`).Scan(&n)
	if n != 0 {
		t.Fatalf("sisa data user terhapus: %d", n)
	}
	if len(a.state(B).Buckets) != 4 {
		t.Fatal("data B ikut terhapus")
	}
}

func TestLegacyDBMoved(t *testing.T) {
	p := filepath.Join(t.TempDir(), "old.db")
	db, err := openDBRaw(p, `CREATE TABLE accounts (id TEXT PRIMARY KEY, name TEXT)`)
	if err != nil {
		t.Fatal(err)
	}
	db.Close()
	nd, err := openDB(p)
	if err != nil {
		t.Fatal(err)
	}
	nd.Close()
	if _, err := os.Stat(p + ".bak"); err != nil {
		t.Fatal("backup tidak dibuat")
	}
	if legacyDB(p) {
		t.Fatal("DB baru masih legacy")
	}
}

func TestPasswordHashing(t *testing.T) {
	h1, _ := hashPassword("rahasia123")
	h2, _ := hashPassword("rahasia123")
	if h1 == h2 || !verifyPassword("rahasia123", h1) || verifyPassword("rahasia124", h1) || verifyPassword("x", "garbage") {
		t.Fatal("hashing salah")
	}
	_ = url.URL{}
}

// openDBRaw dipakai tes untuk membuat DB dengan schema sembarang.
func openDBRaw(path, ddl string) (*sql.DB, error) {
	db, err := sql.Open("sqlite", dsn(path))
	if err != nil {
		return nil, err
	}
	_, err = db.Exec(ddl)
	return db, err
}

func TestGoalsCRUDAndIsolation(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("ga@example.com", "A")
	B := a.register("gb@example.com", "B")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "ga1", "name": "Tab", "type": "bank", "due": "2030-01-05", "note": "n"})
	a.expect(400, A, "POST", "/api/accounts", map[string]any{"name": "x", "type": "bank", "due": "bukan"})
	a.expect(201, A, "POST", "/api/goals", map[string]any{"id": "g1", "name": "Rumah", "target": 1000, "acc": "ga1", "deadline": "2030-01-01"})
	a.expect(400, A, "POST", "/api/goals", map[string]any{"name": "", "target": 1})
	a.expect(400, A, "POST", "/api/goals", map[string]any{"name": "x", "target": 0})
	a.expect(400, A, "POST", "/api/goals", map[string]any{"name": "x", "target": 1, "saved": -1})
	a.expect(400, A, "POST", "/api/goals", map[string]any{"name": "x", "target": 1, "deadline": "zzz"})
	a.expect(400, B, "POST", "/api/goals", map[string]any{"name": "x", "target": 1, "acc": "ga1"}) // akun milik A
	a.expect(200, A, "PUT", "/api/goals/g1", map[string]any{"name": "Rumah2", "target": 2000, "saved": 5, "acc": "ga1"})
	if sb := a.state(B); len(sb.Goals) != 0 {
		t.Fatalf("B melihat goal A: %+v", sb.Goals)
	}
	a.expect(404, B, "PUT", "/api/goals/g1", map[string]any{"name": "h", "target": 1})
	a.expect(404, B, "DELETE", "/api/goals/g1", nil)
	sa := a.state(A)
	if len(sa.Goals) != 1 || sa.Goals[0].Name != "Rumah2" || sa.Goals[0].Saved != 5 || sa.Accounts[0].Due != "2030-01-05" || sa.Accounts[0].Note != "n" {
		t.Fatalf("state A: %+v", sa)
	}
	// hapus akun mengosongkan goal.acc
	a.expect(204, A, "DELETE", "/api/accounts/ga1", nil)
	if sa := a.state(A); sa.Goals[0].Acc != "" {
		t.Fatalf("acc goal tidak dikosongkan: %+v", sa.Goals)
	}
	a.expect(204, A, "DELETE", "/api/goals/g1", nil)
}

func TestAdjust(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("adj@example.com", "A")
	B := a.register("adj2@example.com", "B")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank", "opening": 100})
	a.expect(404, B, "POST", "/api/accounts/x/adjust", map[string]any{"balance": 5})
	a.expect(404, A, "POST", "/api/accounts/nope/adjust", map[string]any{"balance": 5})
	if b := a.expect(200, A, "POST", "/api/accounts/x/adjust", map[string]any{"balance": 100}); !strings.Contains(b, `"adjusted":false`) {
		t.Fatal(b)
	}
	var out struct {
		Adjusted bool
		Tx       Tx
	}
	json.Unmarshal([]byte(a.expect(201, A, "POST", "/api/accounts/x/adjust", map[string]any{"balance": 150, "date": "2025-03-01"})), &out)
	if !out.Adjusted || out.Tx.Type != "income" || out.Tx.Amount != 50 || out.Tx.Itype != "Penyesuaian" || out.Tx.Date != "2025-03-01" {
		t.Fatalf("naik: %+v", out)
	}
	json.Unmarshal([]byte(a.expect(201, A, "POST", "/api/accounts/x/adjust", map[string]any{"balance": 120})), &out)
	if out.Tx.Type != "expense" || out.Tx.Amount != 30 || out.Tx.Itype != "Penyesuaian" || out.Tx.Note != "Penyesuaian saldo" || out.Tx.Date != today() {
		t.Fatalf("turun: %+v", out)
	}
	a.expect(400, A, "POST", "/api/accounts/x/adjust", map[string]any{"balance": 1, "date": "bad"})
	a.expect(400, A, "POST", "/api/accounts/x/adjust", map[string]any{})
}

func TestBulk(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("bulk@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	ok := []map[string]any{
		{"type": "income", "date": "2025-01-01", "amount": 10, "acc": "x", "itype": "Gaji"},
		{"type": "expense", "date": "2025-01-02", "amount": 3, "acc": "x", "cat": "cat_makan"},
	}
	if b := a.expect(201, A, "POST", "/api/transactions/bulk", ok); !strings.Contains(b, `"created":2`) {
		t.Fatal(b)
	}
	if len(a.state(A).Tx) != 2 {
		t.Fatal("tx tidak tersimpan")
	}
	badSet := append(append([]map[string]any{}, ok...), map[string]any{"type": "expense", "date": "2025-01-02", "amount": 0, "acc": "x"})
	b := a.expect(400, A, "POST", "/api/transactions/bulk", badSet)
	if !strings.Contains(b, "row 3") {
		t.Fatalf("pesan tanpa nomor baris: %s", b)
	}
	if len(a.state(A).Tx) != 2 {
		t.Fatal("rollback gagal")
	}
}

func TestSnapshotsAndGzip(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("snap@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank", "opening": 100})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "inv", "name": "I", "type": "investment", "opening": 50})
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"type": "income", "date": "2020-01-15", "amount": 10, "acc": "x"})
	st := a.state(A)
	cur := today()[:7]
	if len(st.Snapshots) != 37 || st.Snapshots[0].Month >= st.Snapshots[1].Month || st.Snapshots[len(st.Snapshots)-1].Month != cur {
		t.Fatalf("snapshots: %+v", st.Snapshots)
	}
	// maks 36 bulan lampau + bulan berjalan
	if len(st.Snapshots) > 37 {
		t.Fatalf("terlalu banyak snapshot: %d", len(st.Snapshots))
	}
	last := st.Snapshots[len(st.Snapshots)-1]
	if last.Book != 160 || last.Actual != 160 || last.Cash != 110 || last.Invest != 50 {
		t.Fatalf("bulan berjalan: %+v", last)
	}
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"type": "expense", "date": today(), "amount": 40, "acc": "x"})
	st = a.state(A)
	if l := st.Snapshots[len(st.Snapshots)-1]; l.Book != 120 || l.Cash != 70 {
		t.Fatalf("snapshot tidak berubah: %+v", l)
	}
	// isolasi
	B := a.register("snap2@example.com", "B")
	if sb := a.state(B); len(sb.Snapshots) != 1 || sb.Snapshots[0].Book != 0 {
		t.Fatalf("snapshot B: %+v", sb.Snapshots)
	}

	// gzip
	req, _ := http.NewRequest("GET", a.srv.URL+"/api/state", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	tr := &http.Transport{DisableCompression: true}
	cl := &http.Client{Jar: A.Jar, Transport: tr}
	res, err := cl.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if res.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("tidak di-gzip: %v", res.Header)
	}
	zr, err := gzip.NewReader(res.Body)
	if err != nil {
		t.Fatal(err)
	}
	var st2 State
	if err := json.NewDecoder(zr).Decode(&st2); err != nil || len(st2.Accounts) != 2 {
		t.Fatalf("decode gzip: %v %+v", err, st2)
	}
}

func TestStateRoundtripNewFields(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("rt@example.com", "A")
	in := State{
		Accounts: []Account{{ID: "a1", Name: "A", Type: "bank", Due: "2031-02-03", Note: "catatan"}},
		Goals:    []Goal{{ID: "g1", Name: "G", Target: 10, Acc: "a1", Saved: 2, Deadline: "2030-01-01", Note: "q"}},
	}
	a.expect(200, A, "PUT", "/api/state", in)
	st := a.state(A)
	if len(st.Goals) != 1 || st.Goals[0] != in.Goals[0] || st.Accounts[0].Due != "2031-02-03" || st.Accounts[0].Note != "catatan" {
		t.Fatalf("roundtrip: %+v", st)
	}
	bad := in
	bad.Goals = []Goal{{ID: "g1", Name: "G", Target: 10, Acc: "zzz"}}
	a.expect(400, A, "PUT", "/api/state", bad)
	if len(a.state(A).Goals) != 1 {
		t.Fatal("rollback import gagal")
	}
}

func TestInvestPortfolio(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("inv@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "rdn", "name": "RDN", "type": "investment", "opening": 10000000})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bank", "name": "Bank", "type": "bank"})
	ev := func(m map[string]any) string { return a.expect(201, A, "POST", "/api/invest/events", m) }
	ev(map[string]any{"kind": "buy", "acc": "rdn", "ticker": "bbca", "date": "2026-01-05", "qty": 1000, "price": 9000, "fee": 10000})
	ev(map[string]any{"kind": "dividend", "acc": "rdn", "ticker": "BBCA", "date": "2026-03-01", "amount": 250000})
	// bank bukan RDN, jual melebihi posisi, kode salah
	a.expect(400, A, "POST", "/api/invest/events", map[string]any{"kind": "buy", "acc": "bank", "ticker": "BBCA", "date": "2026-01-05", "qty": 1, "price": 1})
	a.expect(400, A, "POST", "/api/invest/events", map[string]any{"kind": "sell", "acc": "rdn", "ticker": "BBCA", "date": "2026-02-05", "qty": 2000, "price": 9500})
	a.expect(400, A, "POST", "/api/invest/events", map[string]any{"kind": "buy", "acc": "rdn", "ticker": "bad ticker", "date": "2026-01-05", "qty": 1, "price": 1})
	ev(map[string]any{"kind": "sell", "acc": "rdn", "ticker": "BBCA", "date": "2026-02-05", "qty": 400, "price": 9500, "fee": 5000})
	a.expect(200, A, "PUT", "/api/invest/prices/BBCA", map[string]any{"price": 9800})
	st := a.state(A)
	if len(st.InvEvents) != 3 || len(st.InvPrices) != 1 || st.InvPrices[0].Price != 9800 {
		t.Fatalf("state: %+v %+v", st.InvEvents, st.InvPrices)
	}
	// kas RDN: 10.000.000 - (9.000.000+10.000) + 250.000 + (3.800.000-5.000)
	want := 10000000.0 - 9010000 + 250000 + 3795000
	bal := map[string]float64{}
	for _, tx := range st.Tx {
		txEffect(bal, tx)
	}
	got := 10000000 + bal["rdn"]
	if got != want {
		t.Fatalf("saldo RDN %v, mau %v", got, want)
	}
	// transaksi yang dibuat modul investasi tidak boleh diubah/dihapus manual
	var linked string
	for _, tx := range st.Tx {
		if tx.Itype == "Dividen" {
			linked = tx.ID
		}
	}
	a.expect(409, A, "DELETE", "/api/transactions/"+linked, nil)
	// hapus penjualan -> posisi kembali 1000, kas balik
	var sid string
	for _, e := range st.InvEvents {
		if e.Kind == "sell" {
			sid = e.ID
		}
	}
	a.expect(204, A, "DELETE", "/api/invest/events/"+sid, nil)
	if n := len(a.state(A).Tx); n != 2 {
		t.Fatalf("tx tersisa %d", n)
	}
	// snapshot bulan berjalan: aktual memakai harga terakhir (9.800 > modal 9.010)
	snaps := a.state(A).Snapshots
	if l := snaps[len(snaps)-1]; l.Actual-l.Book != 1000*9800-9010000 {
		t.Fatalf("snapshot: %+v", l)
	}
}

func TestInvestQuotes(t *testing.T) {
	old := fetchQuote
	defer func() { fetchQuote = old }()
	fetchQuote = func(_ context.Context, tk string) (float64, string, error) {
		if tk == "BBCA" {
			return 9100, "2026-12-14", nil
		}
		return 0, "", fmt.Errorf("tidak ada")
	}
	a := newApp(t, 1000)
	A := a.register("quote@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "rdn", "name": "RDN", "type": "investment", "opening": 20000000})
	for _, tk := range []string{"BBCA", "ZZZZ"} {
		a.expect(201, A, "POST", "/api/invest/events", map[string]any{"kind": "buy", "acc": "rdn", "ticker": tk, "date": "2026-01-05", "qty": 100, "price": 1000})
	}
	a.expect(200, A, "GET", "/api/invest/quote/BBCA", nil)
	a.expect(502, A, "GET", "/api/invest/quote/QQQQ", nil)
	b := a.expect(200, A, "POST", "/api/invest/prices/refresh", nil)
	if !strings.Contains(b, `"BBCA"`) || !strings.Contains(b, `"failed":["ZZZZ"]`) {
		t.Fatal(b)
	}
	if ps := a.state(A).InvPrices; len(ps) != 1 || ps[0].Price != 9100 {
		t.Fatalf("harga: %+v", ps)
	}
}

func TestCurrency(t *testing.T) {
	old := fetchRates
	defer func() { fetchRates = old }()
	fetchRates = func(context.Context) (map[string]float64, error) {
		return map[string]float64{"IDR": 16000, "USD": 1, "EUR": 0.9}, nil
	}
	a := newApp(t, 1000)
	A := a.register("fx@example.com", "A")
	a.expect(400, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank", "currency": "ZZZ"})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000000})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "wise", "name": "Wise", "type": "bank", "opening": 100, "currency": "USD"})
	a.expect(200, A, "POST", "/api/fx/refresh", nil)
	st := a.state(A)
	if st.Currency != "IDR" || st.Fx["IDR"] != 16000 || st.FxUpdated == "" {
		t.Fatalf("state: %+v", st.Fx)
	}
	// transfer antar mata uang: jumlah terima dihitung dari kurs
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"id": "t1", "type": "transfer", "date": "2026-01-02", "amount": 1600000, "acc": "bca", "to": "wise"})
	// transaksi dalam mata uang asing di akun IDR menyimpan nominal asli
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"id": "t2", "type": "expense", "date": "2026-01-03", "amount": 80000, "acc": "bca", "origAmount": 5, "origCur": "USD"})
	for _, x := range a.state(A).Tx {
		if x.ID == "t1" && x.ToAmount != 100 {
			t.Fatalf("toAmount: %+v", x)
		}
		if x.ID == "t2" && (x.OrigAmount != 5 || x.OrigCur != "USD") {
			t.Fatalf("orig: %+v", x)
		}
	}
	// akun yang sudah punya transaksi tidak boleh ganti mata uang
	a.expect(400, A, "PUT", "/api/accounts/wise", map[string]any{"id": "wise", "name": "Wise", "type": "bank", "opening": 100, "currency": "EUR"})
	// kurs manual: 1 USD = 15.000 IDR, tidak ditimpa refresh
	a.expect(204, A, "PUT", "/api/fx/USD", map[string]any{"rate": 15000})
	a.expect(200, A, "POST", "/api/fx/refresh", nil)
	if st := a.state(A); st.Fx["IDR"]/st.Fx["USD"] < 14999 || st.Fx["IDR"]/st.Fx["USD"] > 15001 || len(st.FxManual) != 1 {
		t.Fatalf("manual: %+v %v", st.Fx, st.FxManual)
	}
	// ganti mata uang dasar mengonversi budget; snapshot dihitung ulang
	a.expect(201, A, "POST", "/api/goals", map[string]any{"id": "g", "name": "G", "target": 15000000})
	a.expect(204, A, "PUT", "/api/currency", map[string]any{"currency": "USD"})
	st = a.state(A)
	if st.Currency != "USD" || st.Goals[0].Target != 1000 {
		t.Fatalf("base: %s %+v", st.Currency, st.Goals)
	}
	a.expect(400, A, "PUT", "/api/currency", map[string]any{"currency": "ABC"})
}

func TestPrefs(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("pref@example.com", "A")
	B := a.register("pref2@example.com", "B")

	code, body := a.req(A, "GET", "/api/prefs/general", nil)
	if code != 200 || !strings.Contains(body, `"exists":false`) {
		t.Fatalf("awal: %d %s", code, body)
	}
	a.expect(404, A, "GET", "/api/prefs/nope", nil)
	a.expect(200, A, "PUT", "/api/prefs/general", map[string]any{"data": map[string]any{"lang": "en", "cycleDay": 25, "onboarded": true}})
	// gabung: kunci lain tidak hilang, null menghapus
	a.expect(200, A, "PUT", "/api/prefs/general", map[string]any{"data": map[string]any{"theme": "dark", "onboarded": nil}})
	_, body = a.req(A, "GET", "/api/prefs/general", nil)
	var got struct {
		Data   map[string]any `json:"data"`
		Exists bool           `json:"exists"`
	}
	if err := json.Unmarshal([]byte(body), &got); err != nil {
		t.Fatal(err)
	}
	if !got.Exists || got.Data["lang"] != "en" || got.Data["theme"] != "dark" || got.Data["cycleDay"] != float64(25) {
		t.Fatalf("data: %s", body)
	}
	if _, has := got.Data["onboarded"]; has {
		t.Fatalf("onboarded harus terhapus: %s", body)
	}
	// validasi: kunci asing, tipe salah, di luar rentang, terlalu besar
	a.expect(400, A, "PUT", "/api/prefs/general", map[string]any{"data": map[string]any{"hack": 1}})
	a.expect(400, A, "PUT", "/api/prefs/general", map[string]any{"data": map[string]any{"lang": "fr"}})
	a.expect(400, A, "PUT", "/api/prefs/general", map[string]any{"data": map[string]any{"cycleDay": 40}})
	a.expect(400, A, "PUT", "/api/prefs/features", map[string]any{"data": map[string]any{"budget": "ya"}})
	a.expect(400, A, "PUT", "/api/prefs/accounts", map[string]any{"data": map[string]any{"themes": "bukan-objek"}})
	a.expect(200, A, "PUT", "/api/prefs/accounts", map[string]any{"data": map[string]any{"themes": map[string]string{"bca": "sand"}}})
	// terpisah per scope dan per pengguna
	_, body = a.req(A, "GET", "/api/prefs/features", nil)
	if !strings.Contains(body, `"exists":false`) {
		t.Fatalf("scope lain harus kosong: %s", body)
	}
	_, body = a.req(B, "GET", "/api/prefs/general", nil)
	if !strings.Contains(body, `"exists":false`) {
		t.Fatalf("pengguna lain harus kosong: %s", body)
	}
}

func TestConditionalGET(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("etag@example.com", "A")
	for i := 0; i < 40; i++ { // cukup besar agar lolos ambang gzip
		a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": fmt.Sprintf("acc-with-long-id-%02d", i), "name": fmt.Sprintf("Akun nomor %02d", i), "type": "bank", "opening": 1000})
	}
	req := func(inm string) *http.Response {
		r, _ := http.NewRequest("GET", a.srv.URL+"/api/state", nil)
		r.Header.Set("Accept-Encoding", "gzip")
		if inm != "" {
			r.Header.Set("If-None-Match", inm)
		}
		res, err := A.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		return res
	}
	r1 := req("")
	etag := r1.Header.Get("ETag")
	if r1.StatusCode != 200 || etag == "" || r1.Header.Get("Cache-Control") == "" {
		t.Fatalf("pertama: %d etag=%q", r1.StatusCode, etag)
	}
	r2 := req(etag)
	if r2.StatusCode != 304 {
		t.Fatalf("harus 304, dapat %d", r2.StatusCode)
	}
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "baru", "name": "Baru", "type": "bank"})
	r3 := req(etag)
	if r3.StatusCode != 200 || r3.Header.Get("ETag") == etag {
		t.Fatalf("setelah ubah harus 200 + ETag baru, dapat %d", r3.StatusCode)
	}
}

func TestPrefsLegacyNames(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("legacy@example.com", "A")
	var id string
	a.s.db.QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&id)
	a.s.db.Exec(`INSERT INTO user_prefs(user_id,scope,data) VALUES(?,?,?)`, id, "features", `{"tujuan":true,"budget":false}`)
	a.s.db.Exec(`INSERT INTO user_prefs(user_id,scope,data) VALUES(?,?,?)`, id, "tour", `{"seen":{"akun":true},"done":true}`)
	_, body := a.req(A, "GET", "/api/prefs/features", nil)
	if !strings.Contains(body, `"goals":true`) || strings.Contains(body, "tujuan") {
		t.Fatalf("features: %s", body)
	}
	_, body = a.req(A, "GET", "/api/prefs/tour", nil)
	if !strings.Contains(body, `"accounts":true`) || strings.Contains(body, "akun") {
		t.Fatalf("tour: %s", body)
	}
}
