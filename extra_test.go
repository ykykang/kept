package main

import (
	"encoding/json"
	"regexp"
	"strings"
	"sync"
	"testing"
	"time"
)

type capMail struct {
	mu   sync.Mutex
	msgs []struct{ to, subject, body string }
}

func (c *capMail) Send(to, subject, body string) error {
	c.mu.Lock()
	c.msgs = append(c.msgs, struct{ to, subject, body string }{to, subject, body})
	c.mu.Unlock()
	return nil
}

// waitToken menunggu email ke-n (1-based) dan mengambil token dari tautan ?key=<token>.
func (c *capMail) waitToken(t *testing.T, n int, key string) string {
	t.Helper()
	re := regexp.MustCompile(`\?` + key + `=([A-Za-z0-9_-]+)`)
	for i := 0; i < 200; i++ {
		c.mu.Lock()
		if len(c.msgs) >= n {
			m := re.FindStringSubmatch(c.msgs[n-1].body)
			c.mu.Unlock()
			if m == nil {
				t.Fatalf("tautan %s tidak ada di email: %v", key, c.msgs[n-1].body)
			}
			return m[1]
		}
		c.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("email ke-%d tidak terkirim", n)
	return ""
}

func (c *capMail) count() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.msgs) }

func useMail(t *testing.T) *capMail {
	m := &capMail{}
	setMailer(m)
	t.Cleanup(func() { setMailer(nil) })
	t.Setenv("APP_BASE_URL", "http://app.test")
	return m
}

func TestForgotResetFlow(t *testing.T) {
	m := useMail(t)
	a := newApp(t, 1000)
	cl := a.register("ani@example.com", "Ani") // email #1 = verifikasi
	m.waitToken(t, 1, "verify")

	// email tak dikenal tetap 204 dan tidak mengirim email
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "nobody@example.com"})
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "ani@example.com"})
	tok := m.waitToken(t, 2, "reset")
	if m.count() != 2 || !strings.Contains(m.msgs[1].body, "http://app.test/?reset="+tok) {
		t.Fatalf("email reset salah: %+v", m.msgs)
	}
	var n int
	a.s.db.QueryRow(`SELECT COUNT(*) FROM password_resets WHERE token_hash=?`, tok).Scan(&n)
	if n != 0 {
		t.Fatal("token mentah tersimpan")
	}
	// password pendek ditolak, token tetap valid
	a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok, "password": "pendek"})
	a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": "salah", "password": "passwordbaru1"})
	a.expect(204, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok, "password": "passwordbaru1"})
	// sesi lama mati
	a.expect(401, cl, "GET", "/api/auth/me", nil)
	// login password baru ok, lama gagal
	a.expect(401, newClient(), "POST", "/api/auth/login", map[string]string{"email": "ani@example.com", "password": "password123"})
	a.expect(200, newClient(), "POST", "/api/auth/login", map[string]string{"email": "ani@example.com", "password": "passwordbaru1"})
	// token dipakai ulang
	body := a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok, "password": "passwordlagi1"})
	if !strings.Contains(body, "invalid or expired link") {
		t.Fatal(body)
	}
	// kedaluwarsa
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "ani@example.com"})
	tok2 := m.waitToken(t, 3, "reset")
	a.s.db.Exec(`UPDATE password_resets SET expires_at=? WHERE token_hash=?`, time.Now().Add(-time.Minute).Unix(), hashToken(tok2))
	a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok2, "password": "passwordlagi1"})
	// CSRF header wajib
	if st, _, _ := a.do(newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "x@y.zz"}, false); st != 403 {
		t.Fatalf("forgot tanpa CSRF: %d", st)
	}
}

func TestForgotRateLimit(t *testing.T) {
	useMail(t)
	a := newApp(t, 1000)
	for i := 0; i < 5; i++ {
		a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "x@example.com"})
	}
	a.expect(429, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "x@example.com"})
	// email lain (kunci lain) masih boleh
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "y@example.com"})
}

func TestVerifyFlow(t *testing.T) {
	m := useMail(t)
	a := newApp(t, 1000)
	cl := a.register("v@example.com", "Vi")
	if !strings.Contains(a.expect(200, cl, "GET", "/api/auth/me", nil), `"verified":false`) {
		t.Fatal("harus belum terverifikasi")
	}
	tok := m.waitToken(t, 1, "verify")
	a.expect(400, newClient(), "POST", "/api/auth/verify", map[string]string{"token": "salah"})
	a.expect(204, newClient(), "POST", "/api/auth/verify", map[string]string{"token": tok}) // publik
	body := a.expect(200, cl, "GET", "/api/auth/me", nil)
	if !strings.Contains(body, `"verified":true`) || !strings.Contains(body, `"plan":"free"`) {
		t.Fatal(body)
	}
	a.expect(400, newClient(), "POST", "/api/auth/verify", map[string]string{"token": tok}) // sudah dipakai
	a.expect(409, cl, "POST", "/api/auth/resend-verification", nil)
	a.expect(401, newClient(), "POST", "/api/auth/resend-verification", nil)

	// resend untuk user belum terverifikasi + limit 3/jam
	c2 := a.register("w@example.com", "Wi") // email #2
	for i := 0; i < 3; i++ {
		a.expect(204, c2, "POST", "/api/auth/resend-verification", nil)
	}
	a.expect(429, c2, "POST", "/api/auth/resend-verification", nil)
	tok2 := m.waitToken(t, 3, "verify")
	a.expect(204, newClient(), "POST", "/api/auth/verify", map[string]string{"token": tok2})
}

func TestPlan(t *testing.T) {
	useMail(t)
	t.Setenv("PLAN_FREE_MAX_ACCOUNTS", "3")
	a := newApp(t, 1000)
	cl := a.register("p@example.com", "Pi")
	a.expect(201, cl, "POST", "/api/accounts", map[string]any{"id": "a1", "name": "BCA", "type": "bank", "opening": 0})
	a.expect(201, cl, "POST", "/api/transactions", map[string]any{"type": "expense", "date": today(), "amount": 5000, "acc": "a1"})
	var p struct {
		Plan   string
		Limits map[string]int
		Usage  map[string]int
	}
	if err := json.Unmarshal([]byte(a.expect(200, cl, "GET", "/api/plan", nil)), &p); err != nil {
		t.Fatal(err)
	}
	if p.Plan != "free" || p.Limits["accounts"] != 3 || p.Limits["transactionsPerMonth"] != 0 ||
		p.Usage["accounts"] != 1 || p.Usage["transactionsThisMonth"] != 1 {
		t.Fatalf("%+v", p)
	}
	a.expect(401, newClient(), "GET", "/api/plan", nil)
}

// ---- parser ----

func TestParseQuickText(t *testing.T) {
	accs := []Account{{ID: "a1", Name: "BCA"}, {ID: "a2", Name: "Cash"}, {ID: "a3", Name: "Stockbit"}}
	cats := []Category{{ID: "cat_makan", Name: "Makan"}, {ID: "cat_transport", Name: "Transport"}}
	its := []string{"Gaji", "Dividen", "Lainnya"}
	cases := []struct {
		in           string
		typ          string
		amount       float64
		acc, to, cat string
		itype        string
		wantErr      bool
	}{
		{"makan 25rb bca", "expense", 25000, "a1", "", "cat_makan", "", false},
		{"Makan siang 1,5jt BCA", "expense", 1500000, "a1", "", "cat_makan", "", false},
		{"bensin 25.000 cash", "expense", 25000, "a2", "", "", "", false},
		{"bensin 50k", "expense", 50000, "", "", "", "", false},
		{"kopi 2500000", "expense", 2500000, "", "", "", "", false},
		{"makan 2 porsi 40 rb", "expense", 40000, "", "", "cat_makan", "", false},
		{"transfer 1jt bca ke stockbit", "transfer", 1000000, "a1", "a3", "", "", false},
		{"transfer 1jt bca", "transfer", 1000000, "a1", "", "", "", true},
		{"gaji 12jt", "income", 12000000, "", "", "", "Gaji", false},
		{"dividen BBCA 300rb bca", "income", 300000, "a1", "", "", "Dividen", false},
		{"terima hadiah 100rb", "income", 100000, "", "", "", "Lainnya", false},
		{"halo", "", 0, "", "", "", "", true},
	}
	for _, c := range cases {
		r := parseQuickText(c.in, accs, cats, its)
		if (r.Err != "") != c.wantErr {
			t.Errorf("%q: err=%q", c.in, r.Err)
			continue
		}
		if c.wantErr {
			continue
		}
		if r.Type != c.typ || r.Amount != c.amount || r.Acc != c.acc || r.To != c.to || r.Cat != c.cat || r.Itype != c.itype || r.Note != c.in {
			t.Errorf("%q: %+v", c.in, r)
		}
	}
}

// ---- telegram ----

type tgSent struct{ chat, text string }

func mockTelegram(t *testing.T) (*[]tgSent, *sync.Mutex) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "tok")
	t.Setenv("TELEGRAM_WEBHOOK_SECRET", "s3cret")
	t.Setenv("TELEGRAM_BOT_USERNAME", "KeuanganBot")
	var mu sync.Mutex
	var sent []tgSent
	old := telegramSend
	telegramSend = func(token, chat, text string) error {
		mu.Lock()
		sent = append(sent, tgSent{chat, text})
		mu.Unlock()
		return nil
	}
	t.Cleanup(func() { telegramSend = old })
	return &sent, &mu
}

func (a *tc) tgMsg(secret string, chat int64, text string) int {
	a.t.Helper()
	// tanpa header CSRF dan tanpa sesi
	st, _, _ := a.do(newClient(), "POST", "/api/telegram/webhook/"+secret,
		map[string]any{"update_id": 1, "message": map[string]any{"text": text, "chat": map[string]any{"id": chat}}}, false)
	return st
}

func TestTelegramFlow(t *testing.T) {
	useMail(t)
	sent, mu := mockTelegram(t)
	last := func() string { mu.Lock(); defer mu.Unlock(); return (*sent)[len(*sent)-1].text }
	a := newApp(t, 1000)

	u1 := a.register("u1@example.com", "U1")
	u2 := a.register("u2@example.com", "U2")
	a.expect(201, u1, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 100000})
	a.expect(201, u2, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 0})

	// secret salah / kosong -> 404
	if st := a.tgMsg("salah", 1, "halo"); st != 404 {
		t.Fatalf("secret salah: %d", st)
	}
	var stt struct {
		Configured, Linked bool
		BotUsername        string
	}
	json.Unmarshal([]byte(a.expect(200, u1, "GET", "/api/telegram/status", nil)), &stt)
	if !stt.Configured || stt.Linked || stt.BotUsername != "KeuanganBot" {
		t.Fatalf("%+v", stt)
	}

	// chat belum tertaut -> petunjuk, tidak ada transaksi
	if a.tgMsg("s3cret", 111, "makan 25rb bca") != 200 || !strings.Contains(last(), "belum tertaut") {
		t.Fatalf("balasan: %q", last())
	}
	var link struct {
		Code       string
		Configured bool
	}
	json.Unmarshal([]byte(a.expect(200, u1, "POST", "/api/telegram/link", nil)), &link)
	if len(link.Code) < 6 || len(link.Code) > 8 || !link.Configured {
		t.Fatalf("%+v", link)
	}
	a.tgMsg("s3cret", 111, "/start SALAH123")
	if !strings.Contains(last(), "tidak valid") {
		t.Fatal(last())
	}
	a.tgMsg("s3cret", 111, "/start "+link.Code)
	if !strings.Contains(last(), "Berhasil") {
		t.Fatal(last())
	}
	json.Unmarshal([]byte(a.expect(200, u1, "GET", "/api/telegram/status", nil)), &stt)
	if !stt.Linked {
		t.Fatal("harus tertaut")
	}
	// kode sekali pakai
	a.tgMsg("s3cret", 222, "/start "+link.Code)
	if !strings.Contains(last(), "tidak valid") {
		t.Fatal(last())
	}

	// transaksi masuk ke user 1 saja
	a.tgMsg("s3cret", 111, "makan 25rb bca")
	if last() != "Tercatat: Pengeluaran Rp25.000 · Makan · BCA" {
		t.Fatalf("balasan: %q", last())
	}
	a.tgMsg("s3cret", 111, "gaji 1jt")
	if !strings.Contains(last(), "Pemasukan Rp1.000.000 · Gaji · BCA") {
		t.Fatalf("balasan: %q", last())
	}
	s1, s2 := a.state(u1), a.state(u2)
	if len(s1.Tx) != 2 || len(s2.Tx) != 0 {
		t.Fatalf("tx u1=%d u2=%d", len(s1.Tx), len(s2.Tx))
	}
	if s1.Tx[0].Cat != "cat_makan" || s1.Tx[0].Note != "makan 25rb bca" || s1.Tx[0].Amount != 25000 {
		t.Fatalf("%+v", s1.Tx[0])
	}
	a.tgMsg("s3cret", 111, "/saldo")
	if !strings.Contains(last(), "BCA: Rp1.075.000") {
		t.Fatalf("saldo: %q", last())
	}
	// /undo menghapus yang terakhir saja
	a.tgMsg("s3cret", 111, "/undo")
	if len(a.state(u1).Tx) != 1 {
		t.Fatal("undo gagal")
	}
	a.tgMsg("s3cret", 111, "/undo")
	a.tgMsg("s3cret", 111, "/undo")
	if !strings.Contains(last(), "Tidak ada") || len(a.state(u1).Tx) != 0 {
		t.Fatalf("%q", last())
	}

	// putuskan
	a.expect(204, u1, "DELETE", "/api/telegram/link", nil)
	a.tgMsg("s3cret", 111, "makan 25rb")
	if !strings.Contains(last(), "belum tertaut") || len(a.state(u1).Tx) != 0 {
		t.Fatal(last())
	}
	a.expect(401, newClient(), "GET", "/api/telegram/status", nil)
}

func TestTelegramNotConfigured(t *testing.T) {
	useMail(t)
	t.Setenv("TELEGRAM_WEBHOOK_SECRET", "")
	a := newApp(t, 1000)
	if st := a.tgMsg("", 1, "x"); st != 404 && st != 405 {
		t.Fatalf("status %d", st)
	}
	if st := a.tgMsg("apapun", 1, "x"); st != 404 {
		t.Fatalf("status %d", st)
	}
}
