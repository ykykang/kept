package domain_test

import (
	"math"
	"testing"

	"kept/internal/investing/domain"
)

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestBuildPortfolioMovingAverage(t *testing.T) {
	events := []domain.Event{
		{Kind: domain.Buy, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-02", Qty: 100, Amount: 400000},
		{Kind: domain.Buy, Acc: "rdn", Ticker: "BBRI", Date: "2026-01-10", Qty: 100, Amount: 440000}, // avg 4200
		{Kind: domain.Sell, Acc: "rdn", Ticker: "BBRI", Date: "2026-02-01", Qty: 50, Amount: 250000}, // cost basis 210000, profit 40000
		{Kind: domain.Dividend, Acc: "rdn", Ticker: "BBRI", Date: "2026-03-01", Amount: 1000},
		{Kind: domain.Dividend, Acc: "rdn", Ticker: "BBRI", Date: "2025-03-01", Amount: 700},
	}
	p := domain.BuildPortfolio(events, map[string]domain.Price{"BBRI": {Ticker: "BBRI", Price: 5000, Date: "2026-03-05"}}, "2026")
	if len(p.Positions) != 1 || len(p.Open) != 1 {
		t.Fatalf("positions = %+v", p.Positions)
	}
	x := p.Positions[0]
	if !near(x.Qty, 150) || !near(x.Cost, 630000) || !near(x.Avg, 4200) {
		t.Errorf("qty/cost/avg = %v/%v/%v, want 150/630000/4200", x.Qty, x.Cost, x.Avg)
	}
	if !near(x.Realized, 40000) || !near(x.Div, 1700) || !near(x.DivYear, 1000) {
		t.Errorf("realized/div/divYear = %v/%v/%v, want 40000/1700/1000", x.Realized, x.Div, x.DivYear)
	}
	if x.Price == nil || *x.Price != 5000 || x.PriceDate == nil || *x.PriceDate != "2026-03-05" {
		t.Errorf("price = %v date = %v", x.Price, x.PriceDate)
	}
	if !near(x.Value, 750000) || !near(x.PL, 120000) || !near(x.PLPct, 120000.0/630000*100) {
		t.Errorf("value/pl/pct = %v/%v/%v", x.Value, x.PL, x.PLPct)
	}
	if got := p.ByAcc["rdn"]; !near(got.Value, 750000) || !near(got.Cost, 630000) || !near(got.PL, 120000) {
		t.Errorf("byAcc = %+v", got)
	}
}

func TestBuildPortfolioWithoutPriceValuesAtCostAndKeepsClosedPositions(t *testing.T) {
	events := []domain.Event{
		{Kind: domain.Buy, Acc: "a", Ticker: "AAA", Date: "2026-01-01", Qty: 10, Amount: 1000},
		{Kind: domain.Buy, Acc: "a", Ticker: "BBB", Date: "2026-01-01", Qty: 1, Amount: 5000},
		{Kind: domain.Sell, Acc: "a", Ticker: "BBB", Date: "2026-01-02", Qty: 1, Amount: 6000},
	}
	p := domain.BuildPortfolio(events, nil, "2026")
	if len(p.Positions) != 2 || len(p.Open) != 1 || p.Open[0].Ticker != "AAA" {
		t.Fatalf("positions %d open %+v", len(p.Positions), p.Open)
	}
	if a := p.Open[0]; a.Price != nil || a.PriceDate != nil || !near(a.Value, 1000) || !near(a.PL, 0) {
		t.Errorf("unpriced position = %+v, want value at cost", a)
	}
	b := p.Positions[1]
	if b.Qty != 0 || b.Cost != 0 || b.Value != 0 || !near(b.Realized, 1000) {
		t.Errorf("closed position = %+v", b)
	}
}

func TestBuildPortfolioOpenIsBiggestFirstAndSplitsAccounts(t *testing.T) {
	events := []domain.Event{
		{Kind: domain.Buy, Acc: "a", Ticker: "SMALL", Date: "2026-01-01", Qty: 1, Amount: 10},
		{Kind: domain.Buy, Acc: "a", Ticker: "BIG", Date: "2026-01-01", Qty: 1, Amount: 100},
		{Kind: domain.Buy, Acc: "b", Ticker: "BIG", Date: "2026-01-01", Qty: 2, Amount: 400},
	}
	p := domain.BuildPortfolio(events, nil, "2026")
	if len(p.Positions) != 3 || p.Open[0].Value != 400 || p.Open[2].Ticker != "SMALL" {
		t.Fatalf("open = %+v", p.Open)
	}
	if p.ByAcc["a"].Value != 110 || p.ByAcc["b"].Value != 400 {
		t.Errorf("byAcc = %+v", p.ByAcc)
	}
}
