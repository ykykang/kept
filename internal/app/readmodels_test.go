package app

import (
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"kept/internal/platform/kernel"
)

func TestV1Networth(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("nw@example.com", "A")
	today := kernel.Today()
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "rdn", "name": "RDN", "type": "investment", "opening": 10000000})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "usd", "name": "USD", "type": "bank", "currency": "USD", "opening": 10})
	a.expect(204, A, "PUT", "/api/v1/fx-rates/USD", map[string]any{"rate": 16000})
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l1", "person": "Budi", "dir": "lent", "amount": 300, "date": today, "acc": "bca"})     // bca -300
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l2", "person": "Siti", "dir": "borrowed", "amount": 200, "date": today, "acc": "bca"}) // bca +200
	a.expect(201, A, "POST", "/api/invest/events", map[string]any{"kind": "buy", "acc": "rdn", "ticker": "BBCA", "date": today, "qty": 1000, "price": 9000, "fee": 10000})
	a.expect(200, A, "PUT", "/api/invest/prices/BBCA", map[string]any{"price": 9800})

	type nw struct {
		Cash      float64 `json:"cash"`
		Invest    float64 `json:"invest"`
		Recv      float64 `json:"recv"`
		Total     float64 `json:"total"`
		Snapshots []struct {
			Month  string  `json:"month"`
			Actual float64 `json:"actual"`
		} `json:"snapshots"`
	}
	got := decodeInto[nw](t, a.expect(200, A, "GET", "/api/v1/networth", nil))

	// the numbers the client's totals() used to compute: bca 900, usd 10*16000, rdn cash + stocks at the last price, loans net
	rdnCash := 10000000.0 - 1000*9000 - 10000
	if want := 900.0 + 160000; got.Cash != want {
		t.Errorf("cash = %v, want %v", got.Cash, want)
	}
	if want := rdnCash + 1000*9800; got.Invest != want {
		t.Errorf("invest = %v, want %v (RDN cash plus 1000 shares at 9800)", got.Invest, want)
	}
	if got.Recv != 100 {
		t.Errorf("recv = %v, want 100 (lent 300 minus borrowed 200)", got.Recv)
	}
	if got.Total != got.Cash+got.Invest+got.Recv {
		t.Errorf("total = %v, want the sum of its parts", got.Total)
	}
	// the history is refreshed by this read: the current month exists and agrees with the live total
	if n := len(got.Snapshots); n == 0 || got.Snapshots[n-1].Month != today[:7] || got.Snapshots[n-1].Actual != got.Total {
		t.Errorf("snapshots = %+v, want the current month with actual = %v", got.Snapshots, got.Total)
	}
	// and it matches what the legacy state reports
	if st := a.state(A); len(st.Snapshots) != len(got.Snapshots) || st.Snapshots[len(st.Snapshots)-1].Actual != got.Total {
		t.Errorf("legacy snapshots differ: %+v", st.Snapshots)
	}

	// another user starts at zero
	B := a.register("nw2@example.com", "B")
	if z := decodeInto[nw](t, a.expect(200, B, "GET", "/api/v1/networth", nil)); z.Total != 0 || z.Cash != 0 || z.Invest != 0 {
		t.Errorf("tenant leak: %+v", z)
	}
}

func TestV1Investments(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("inv2@example.com", "A")
	today := kernel.Today()
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "rdn", "name": "RDN", "type": "investment", "opening": 10000000})
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bank", "name": "Bank", "type": "bank"})
	ev := func(m map[string]any) { a.expect(201, A, "POST", "/api/invest/events", m) }
	ev(map[string]any{"kind": "buy", "acc": "rdn", "ticker": "BBCA", "date": today, "qty": 1000, "price": 9000})
	ev(map[string]any{"kind": "sell", "acc": "rdn", "ticker": "BBCA", "date": today, "qty": 400, "price": 9500})
	ev(map[string]any{"kind": "dividend", "acc": "rdn", "ticker": "BBCA", "date": today, "amount": 250000})
	a.expect(200, A, "PUT", "/api/invest/prices/BBCA", map[string]any{"price": 9800})
	// returns recorded by hand as plain income in the securities account count too; other income and other accounts do not
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "old", "type": "income", "date": today, "amount": 300, "acc": "rdn", "itype": "Dividen"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "salary", "type": "income", "date": today, "amount": 999, "acc": "rdn", "itype": "Gaji"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "bankdiv", "type": "income", "date": today, "amount": 777, "acc": "bank", "itype": "Dividen"})

	type pos struct {
		Ticker   string   `json:"ticker"`
		Qty      float64  `json:"qty"`
		Price    *float64 `json:"price"`
		Value    float64  `json:"value"`
		Div      float64  `json:"div"`
		DivYear  float64  `json:"divYear"`
		Realized float64  `json:"realized"`
	}
	var got struct {
		Positions []pos                     `json:"positions"`
		Open      []pos                     `json:"open"`
		ByAcc     map[string]map[string]any `json:"byAcc"`
		Events    []struct {
			Kind string `json:"kind"`
		} `json:"events"`
		Prices []struct {
			Ticker string `json:"ticker"`
		} `json:"prices"`
		LegacyIncome float64 `json:"legacyIncome"`
	}
	if err := json.Unmarshal([]byte(a.expect(200, A, "GET", "/api/v1/investments", nil)), &got); err != nil {
		t.Fatal(err)
	}
	if len(got.Positions) != 1 || len(got.Open) != 1 {
		t.Fatalf("positions = %+v", got.Positions)
	}
	p := got.Open[0]
	if p.Ticker != "BBCA" || p.Qty != 600 || p.Price == nil || *p.Price != 9800 || p.Value != 600*9800 {
		t.Errorf("open position = %+v", p)
	}
	if p.Div != 250000 || p.DivYear != 250000 || p.Realized != 400*(9500-9000) {
		t.Errorf("div/divYear/realized = %v/%v/%v", p.Div, p.DivYear, p.Realized)
	}
	if v, _ := got.ByAcc["rdn"]["value"].(float64); v != 600*9800 {
		t.Errorf("byAcc = %+v", got.ByAcc)
	}
	// newest first: the dividend was recorded last
	if len(got.Events) != 3 || got.Events[0].Kind != "dividend" || got.Events[2].Kind != "buy" {
		t.Errorf("events = %+v, want newest first", got.Events)
	}
	if len(got.Prices) != 1 || got.Prices[0].Ticker != "BBCA" {
		t.Errorf("prices = %+v", got.Prices)
	}
	// 300 recorded by hand; the dividend event's own ledger entry is linked, so it is not counted twice
	if got.LegacyIncome != 300 {
		t.Errorf("legacyIncome = %v, want 300", got.LegacyIncome)
	}

	// a new user: empty collections, never null
	B := a.register("inv3@example.com", "B")
	empty := a.expect(200, B, "GET", "/api/v1/investments", nil)
	for _, frag := range []string{`"positions":[]`, `"open":[]`, `"byAcc":{}`, `"events":[]`, `"prices":[]`, `"legacyIncome":0`} {
		if !strings.Contains(empty, frag) {
			t.Errorf("empty investments = %s, want %s", empty, frag)
		}
	}
}

func TestV1GetTransactionAndCount(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("one@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "expense", "date": "2026-01-02", "amount": 25, "acc": "bca", "note": "lunch"})

	got := decodeInto[Tx](t, a.expect(200, A, "GET", "/api/v1/transactions/t1", nil))
	if got.ID != "t1" || got.Amount != 25 || got.Note != "lunch" {
		t.Errorf("transaction = %+v", got)
	}
	if e := decodeInto[apiErr](t, a.expect(404, A, "GET", "/api/v1/transactions/nope", nil)); e.Code != "not_found" {
		t.Errorf("unknown id: %+v", e)
	}
	// "summary" is a route of its own, not an id
	a.expect(200, A, "GET", "/api/v1/transactions/summary", nil)

	// someone else's transaction is a plain 404
	B := a.register("two@example.com", "B")
	a.expect(404, B, "GET", "/api/v1/transactions/t1", nil)

	boot := func(c any) int {
		return decodeInto[struct {
			N int `json:"transactionCount"`
		}](t, a.expect(200, c.(*http.Client), "GET", "/api/v1/bootstrap", nil)).N
	}
	if boot(A) != 1 || boot(B) != 0 {
		t.Errorf("transactionCount A/B = %d/%d, want 1/0", boot(A), boot(B))
	}
}
