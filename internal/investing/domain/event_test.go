package domain_test

import (
	"testing"

	"kept/internal/investing/domain"
)

type accounts map[string]domain.AccountInfo

func (a accounts) Account(id string) (domain.AccountInfo, bool) { i, ok := a[id]; return i, ok }

type held float64

func (h held) Held(string, string, string) float64 { return float64(h) }

var rdn = accounts{
	"rdn":  {Type: "investment", Currency: "IDR"},
	"bank": {Type: "bank", Currency: "IDR"},
	"usd":  {Type: "investment", Currency: "USD"},
}

func ev(k domain.Kind) domain.Event {
	return domain.Event{ID: "e", Kind: k, Acc: "rdn", Ticker: " bbri ", Date: "2026-01-02", Qty: 100, Price: 5000, Fee: 1000}
}

func TestBuyComputesAmountAndNormalizes(t *testing.T) {
	e := ev(domain.Buy)
	if err := e.Validate(rdn, held(0)); err != nil {
		t.Fatal(err)
	}
	if e.Ticker != "BBRI" || e.Amount != 501000 || e.Flow() != domain.Outflow {
		t.Fatalf("event = %+v", e)
	}
}

func TestSellRules(t *testing.T) {
	e := ev(domain.Sell)
	if err := e.Validate(rdn, held(100)); err != nil || e.Amount != 499000 || e.Flow() != domain.Inflow {
		t.Fatalf("valid sale: %v %+v", err, e)
	}
	over := ev(domain.Sell)
	if over.Validate(rdn, held(50)) == nil {
		t.Fatal("selling more than held must be rejected")
	}
	fee := ev(domain.Sell)
	fee.Fee = 600000
	if fee.Validate(rdn, held(100)) == nil {
		t.Fatal("fee above proceeds must be rejected")
	}
}

func TestDividend(t *testing.T) {
	e := domain.Event{ID: "d", Kind: domain.Dividend, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-02", Amount: 250000, Qty: 5, Price: 5, Fee: 5}
	if err := e.Validate(rdn, held(0)); err != nil || e.Qty != 0 || e.Price != 0 || e.Fee != 0 {
		t.Fatalf("dividend: %v %+v", err, e)
	}
	zero := domain.Event{Kind: domain.Dividend, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-02"}
	if zero.Validate(rdn, held(0)) == nil {
		t.Fatal("dividend needs an amount")
	}
}

func TestAccountAndFieldRules(t *testing.T) {
	cases := map[string]func(*domain.Event){
		"bad kind":     func(e *domain.Event) { e.Kind = "gift" },
		"bad ticker":   func(e *domain.Event) { e.Ticker = "bb ri" },
		"bad date":     func(e *domain.Event) { e.Date = "2026/01/02" },
		"no account":   func(e *domain.Event) { e.Acc = "x" },
		"not an RDN":   func(e *domain.Event) { e.Acc = "bank" },
		"foreign RDN":  func(e *domain.Event) { e.Acc = "usd" },
		"negative fee": func(e *domain.Event) { e.Fee = -1 },
		"zero qty":     func(e *domain.Event) { e.Qty = 0 },
	}
	for name, mutate := range cases {
		e := ev(domain.Buy)
		mutate(&e)
		if e.Validate(rdn, held(0)) == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
}

func TestEnsureRemovable(t *testing.T) {
	b := ev(domain.Buy)
	if b.EnsureRemovable(-1) == nil || b.EnsureRemovable(0) != nil {
		t.Fatal("a buy that later sales depend on must not be removable")
	}
	s := ev(domain.Sell)
	if s.EnsureRemovable(-100) != nil {
		t.Fatal("sales are always removable")
	}
}

func TestPriceNormalize(t *testing.T) {
	p := domain.Price{Ticker: " bbri", Price: 9000}
	if err := p.Normalize("2026-02-01"); err != nil || p.Ticker != "BBRI" || p.Date != "2026-02-01" {
		t.Fatalf("%v %+v", err, p)
	}
	for _, bad := range []domain.Price{{Ticker: "b b"}, {Ticker: "X", Price: -1}, {Ticker: "X", Date: "nope"}} {
		if bad.Normalize("2026-02-01") == nil {
			t.Fatalf("%+v should be rejected", bad)
		}
	}
}

func TestHoldingValueMovingAverage(t *testing.T) {
	events := []domain.Event{
		{Kind: domain.Buy, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-01", Qty: 100, Amount: 1000},
		{Kind: domain.Buy, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-02", Qty: 100, Amount: 1200},
		{Kind: domain.Sell, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-03", Qty: 100, Amount: 1500},
		{Kind: domain.Dividend, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-04", Amount: 50},
	}
	if got := domain.HoldingValue(events, nil, "9999-12-31", false)["rdn"]; got != 1100 {
		t.Fatalf("cost basis = %v, want 1100", got)
	}
	if got := domain.HoldingValue(events, map[string]float64{"BBRI": 20}, "9999-12-31", true)["rdn"]; got != 2000 {
		t.Fatalf("market value = %v, want 2000", got)
	}
	if got := domain.HoldingValue(events, nil, "2026-01-01", false)["rdn"]; got != 1000 {
		t.Fatalf("as of first day = %v, want 1000", got)
	}
}
