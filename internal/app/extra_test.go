package app

import (
	"encoding/json"
	identitydomain "kept/internal/identity/domain"
	"kept/internal/platform/kernel"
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

// waitToken waits for the n-th email (1-based) and extracts the token from the ?key=<token> link.
func (c *capMail) waitToken(t *testing.T, n int, key string) string {
	t.Helper()
	re := regexp.MustCompile(`\?` + key + `=([A-Za-z0-9_-]+)`)
	for i := 0; i < 200; i++ {
		c.mu.Lock()
		if len(c.msgs) >= n {
			m := re.FindStringSubmatch(c.msgs[n-1].body)
			c.mu.Unlock()
			if m == nil {
				t.Fatalf("link %s not found in email: %v", key, c.msgs[n-1].body)
			}
			return m[1]
		}
		c.mu.Unlock()
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("email #%d was not sent", n)
	return ""
}

func (c *capMail) count() int { c.mu.Lock(); defer c.mu.Unlock(); return len(c.msgs) }

func useMail(t *testing.T, a *tc) *capMail {
	m := &capMail{}
	a.s.identity.UseMailer(m)
	t.Setenv("APP_BASE_URL", "http://app.test")
	return m
}

func TestForgotResetFlow(t *testing.T) {
	a := newApp(t, 1000)
	m := useMail(t, a)
	cl := a.register("ani@example.com", "Ani") // email #1 = verification
	m.waitToken(t, 1, "verify")

	// unknown email still returns 204 and sends no email
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "nobody@example.com"})
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "ani@example.com"})
	tok := m.waitToken(t, 2, "reset")
	if m.count() != 2 || !strings.Contains(m.msgs[1].body, "http://app.test/?reset="+tok) {
		t.Fatalf("wrong reset email: %+v", m.msgs)
	}
	var n int
	a.s.db.QueryRow(`SELECT COUNT(*) FROM password_resets WHERE token_hash=?`, tok).Scan(&n)
	if n != 0 {
		t.Fatal("token mentah tersimpan")
	}
	// short password rejected, token stays valid
	a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok, "password": "pendek"})
	a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": "salah", "password": "passwordbaru1"})
	a.expect(204, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok, "password": "passwordbaru1"})
	// old session is dead
	a.expect(401, cl, "GET", "/api/auth/me", nil)
	// login with the new password works, the old one fails
	a.expect(401, newClient(), "POST", "/api/auth/login", map[string]string{"email": "ani@example.com", "password": "password123"})
	a.expect(200, newClient(), "POST", "/api/auth/login", map[string]string{"email": "ani@example.com", "password": "passwordbaru1"})
	// token reuse
	body := a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok, "password": "passwordlagi1"})
	if !strings.Contains(body, "invalid or expired link") {
		t.Fatal(body)
	}
	// expired
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "ani@example.com"})
	tok2 := m.waitToken(t, 3, "reset")
	a.s.db.Exec(`UPDATE password_resets SET expires_at=? WHERE token_hash=?`, time.Now().Add(-time.Minute).Unix(), identitydomain.HashToken(tok2))
	a.expect(400, newClient(), "POST", "/api/auth/reset", map[string]string{"token": tok2, "password": "passwordlagi1"})
	// CSRF header required
	if st, _, _ := a.do(newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "x@y.zz"}, false); st != 403 {
		t.Fatalf("forgot tanpa CSRF: %d", st)
	}
}

func TestForgotRateLimit(t *testing.T) {
	a := newApp(t, 1000)
	useMail(t, a)
	for i := 0; i < 5; i++ {
		a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "x@example.com"})
	}
	a.expect(429, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "x@example.com"})
	// a different email (different key) is still allowed
	a.expect(204, newClient(), "POST", "/api/auth/forgot", map[string]string{"email": "y@example.com"})
}

func TestVerifyFlow(t *testing.T) {
	a := newApp(t, 1000)
	m := useMail(t, a)
	cl := a.register("v@example.com", "Vi")
	if !strings.Contains(a.expect(200, cl, "GET", "/api/auth/me", nil), `"verified":false`) {
		t.Fatal("must not be verified yet")
	}
	tok := m.waitToken(t, 1, "verify")
	a.expect(400, newClient(), "POST", "/api/auth/verify", map[string]string{"token": "salah"})
	a.expect(204, newClient(), "POST", "/api/auth/verify", map[string]string{"token": tok}) // public
	body := a.expect(200, cl, "GET", "/api/auth/me", nil)
	if !strings.Contains(body, `"verified":true`) || !strings.Contains(body, `"plan":"free"`) {
		t.Fatal(body)
	}
	a.expect(400, newClient(), "POST", "/api/auth/verify", map[string]string{"token": tok}) // already used
	a.expect(409, cl, "POST", "/api/auth/resend-verification", nil)
	a.expect(401, newClient(), "POST", "/api/auth/resend-verification", nil)

	// resend for an unverified user + limit 3/hour
	c2 := a.register("w@example.com", "Wi") // email #2
	for i := 0; i < 3; i++ {
		a.expect(204, c2, "POST", "/api/auth/resend-verification", nil)
	}
	a.expect(429, c2, "POST", "/api/auth/resend-verification", nil)
	tok2 := m.waitToken(t, 3, "verify")
	a.expect(204, newClient(), "POST", "/api/auth/verify", map[string]string{"token": tok2})
}

func TestPlan(t *testing.T) {
	t.Setenv("PLAN_FREE_MAX_ACCOUNTS", "3")
	a := newApp(t, 1000)
	useMail(t, a)
	cl := a.register("p@example.com", "Pi")
	a.expect(201, cl, "POST", "/api/accounts", map[string]any{"id": "a1", "name": "BCA", "type": "bank", "opening": 0})
	a.expect(201, cl, "POST", "/api/transactions", map[string]any{"type": "expense", "date": kernel.Today(), "amount": 5000, "acc": "a1"})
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

// ---- telegram ----

type tgSent struct{ chat, text string }

// fakeBot records the messages the bot would send.
type fakeBot struct {
	mu   *sync.Mutex
	sent *[]tgSent
}

func (b fakeBot) Send(_, chat, text string) error {
	b.mu.Lock()
	*b.sent = append(*b.sent, tgSent{chat, text})
	b.mu.Unlock()
	return nil
}

func mockTelegram(t *testing.T, a *tc) (*[]tgSent, *sync.Mutex) {
	t.Setenv("TELEGRAM_BOT_TOKEN", "tok")
	t.Setenv("TELEGRAM_WEBHOOK_SECRET", "s3cret")
	t.Setenv("TELEGRAM_BOT_USERNAME", "KeuanganBot")
	var mu sync.Mutex
	var sent []tgSent
	a.s.telegram.UseBot(fakeBot{&mu, &sent})
	return &sent, &mu
}

func (a *tc) tgMsg(secret string, chat int64, text string) int {
	a.t.Helper()
	// without CSRF header and without session
	st, _, _ := a.do(newClient(), "POST", "/api/telegram/webhook/"+secret,
		map[string]any{"update_id": 1, "message": map[string]any{"text": text, "chat": map[string]any{"id": chat}}}, false)
	return st
}

func TestTelegramFlow(t *testing.T) {
	a := newApp(t, 1000)
	sent, mu := mockTelegram(t, a)
	last := func() string { mu.Lock(); defer mu.Unlock(); return (*sent)[len(*sent)-1].text }
	useMail(t, a)

	u1 := a.register("u1@example.com", "U1")
	u2 := a.register("u2@example.com", "U2")
	a.expect(201, u1, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 100000})
	a.expect(201, u2, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 0})

	// wrong / empty secret -> 404
	if st := a.tgMsg("salah", 1, "halo"); st != 404 {
		t.Fatalf("wrong secret: %d", st)
	}
	var stt struct {
		Configured, Linked bool
		BotUsername        string
	}
	json.Unmarshal([]byte(a.expect(200, u1, "GET", "/api/telegram/status", nil)), &stt)
	if !stt.Configured || stt.Linked || stt.BotUsername != "KeuanganBot" {
		t.Fatalf("%+v", stt)
	}

	// chat not linked yet -> hint, no transaction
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
		t.Fatal("must be linked")
	}
	// one-time code
	a.tgMsg("s3cret", 222, "/start "+link.Code)
	if !strings.Contains(last(), "tidak valid") {
		t.Fatal(last())
	}

	// transaction goes to user 1 only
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
		t.Fatalf("balance: %q", last())
	}
	// /undo deletes only the latest one
	a.tgMsg("s3cret", 111, "/undo")
	if len(a.state(u1).Tx) != 1 {
		t.Fatal("undo gagal")
	}
	a.tgMsg("s3cret", 111, "/undo")
	a.tgMsg("s3cret", 111, "/undo")
	if !strings.Contains(last(), "Tidak ada") || len(a.state(u1).Tx) != 0 {
		t.Fatalf("%q", last())
	}

	// unlink
	a.expect(204, u1, "DELETE", "/api/telegram/link", nil)
	a.tgMsg("s3cret", 111, "makan 25rb")
	if !strings.Contains(last(), "belum tertaut") || len(a.state(u1).Tx) != 0 {
		t.Fatal(last())
	}
	a.expect(401, newClient(), "GET", "/api/telegram/status", nil)
}

func TestTelegramNotConfigured(t *testing.T) {
	t.Setenv("TELEGRAM_WEBHOOK_SECRET", "")
	a := newApp(t, 1000)
	useMail(t, a)
	if st := a.tgMsg("", 1, "x"); st != 404 && st != 405 {
		t.Fatalf("status %d", st)
	}
	if st := a.tgMsg("apapun", 1, "x"); st != 404 {
		t.Fatalf("status %d", st)
	}
}
