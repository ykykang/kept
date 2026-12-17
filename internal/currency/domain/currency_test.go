package domain_test

import (
	"testing"

	"kept/internal/currency/domain"
)

func TestCatalog(t *testing.T) {
	if !domain.Valid("IDR") || domain.Valid("XXX") {
		t.Fatal("wrong validity")
	}
	if domain.Round(1234.567, "IDR") != 1235 || domain.Round(1.005, "USD") != 1 && domain.Round(1.005, "USD") != 1.01 {
		t.Fatal("wrong rounding")
	}
	if len(domain.Codes()) != 20 {
		t.Fatalf("codes = %d", len(domain.Codes()))
	}
}

func TestRatesAutomaticAndManual(t *testing.T) {
	r := domain.BuildRates([]domain.Stored{
		{Cur: "IDR", PerUSD: 16000, Updated: "2026-01-02"},
		{Cur: "USD", PerUSD: 15000, Manual: true}, // 1 USD = 15,000 IDR
		{Cur: "XXX", PerUSD: 5},                   // unsupported: ignored
		{Cur: "EUR", PerUSD: -1},                  // invalid: ignored
	}, "IDR")
	if r.Updated != "2026-01-02" {
		t.Fatalf("updated = %q", r.Updated)
	}
	if got := r.Rates["IDR"] / r.Rates["USD"]; got < 14999 || got > 15001 {
		t.Fatalf("manual rate not applied: %v", got)
	}
	if len(r.Manual) != 1 || r.Manual[0] != "USD" {
		t.Fatalf("manual = %v", r.Manual)
	}
	if r.Convert(30000, "IDR", "USD") != 2 {
		t.Fatalf("convert = %v", r.Convert(30000, "IDR", "USD"))
	}
	if r.Convert(5, "IDR", "IDR") != 5 || r.Convert(0, "IDR", "USD") != 0 {
		t.Fatal("identity conversions must be exact")
	}
}

func TestManualRateRules(t *testing.T) {
	if domain.ValidateManualRate("IDR", "USD", 15000) != nil || domain.ValidateManualRate("IDR", "USD", 0) != nil {
		t.Fatal("valid rates rejected")
	}
	for _, c := range []struct {
		cur  string
		rate float64
	}{{"XXX", 1}, {"USD", -1}, {"USD", 1e13}, {"IDR", 1}} {
		if domain.ValidateManualRate("IDR", c.cur, c.rate) == nil {
			t.Fatalf("%v should be rejected", c)
		}
	}
}

func TestBaseChange(t *testing.T) {
	r := domain.BuildRates(nil, "IDR")
	ev, err := domain.NewBaseChange("u", "IDR", "USD", r)
	if err != nil {
		t.Fatal(err)
	}
	if ev.Decimals != 2 || ev.Factor <= 0 || ev.Factor > 0.001 {
		t.Fatalf("event = %+v", ev)
	}
	if got := ev.Scale(1630000); got < 99 || got > 101 {
		t.Fatalf("scaled = %v", got)
	}
	if _, err := domain.NewBaseChange("u", "IDR", "XXX", r); err == nil {
		t.Fatal("unsupported currency must be rejected")
	}
}
