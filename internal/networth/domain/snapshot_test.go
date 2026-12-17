package domain_test

import (
	"testing"

	"kept/internal/networth/domain"
)

func identity(a float64, _, _ string) float64 { return a }

func TestBuildSeparatesCashAndInvestments(t *testing.T) {
	accs := []domain.Account{
		{ID: "bca", Type: "bank", Currency: "IDR", Opening: 1000},
		{ID: "rdn", Type: "investment", Currency: "IDR", Opening: 500},
	}
	bal := map[string]float64{"bca": 200, "rdn": -100}
	book := map[string]float64{"rdn": 300}
	market := map[string]float64{"rdn": 450}
	s := domain.Build("2026-01", accs, bal, book, market, 50, identity, "IDR")
	if s.Cash != 1200 || s.Invest != 700 || s.Book != 1950 || s.Actual != 2100 || s.Recv != 50 {
		t.Fatalf("snapshot = %+v", s)
	}
}

func TestBuildConvertsToBaseCurrency(t *testing.T) {
	double := func(a float64, from, to string) float64 {
		if from == to {
			return a
		}
		return a * 2
	}
	accs := []domain.Account{{ID: "w", Type: "bank", Currency: "USD", Opening: 10}}
	if s := domain.Build("m", accs, nil, nil, nil, 0, double, "IDR"); s.Cash != 20 {
		t.Fatalf("cash = %v", s.Cash)
	}
}

func TestMovementEffects(t *testing.T) {
	bal := domain.Balances([]domain.Movement{
		{Type: "income", Acc: "a", Amount: 100},
		{Type: "expense", Acc: "a", Amount: 30},
		{Type: "transfer", Acc: "a", To: "b", Amount: 50, Received: 3},
	})
	if bal["a"] != 20 || bal["b"] != 3 {
		t.Fatalf("balances = %v", bal)
	}
}

func TestBackfill(t *testing.T) {
	moves := []domain.Movement{
		{Date: "2026-01-15", Type: "income", Acc: "a", Amount: 100},
		{Date: "2026-03-02", Type: "expense", Acc: "a", Amount: 40},
	}
	var months []string
	var seen []float64
	snaps := domain.Backfill(moves, "2026-04", func(month, end string, bal map[string]float64) domain.Snapshot {
		months = append(months, month)
		seen = append(seen, bal["a"])
		return domain.Snapshot{Month: month}
	})
	if len(snaps) != 3 || months[0] != "2026-01" || months[2] != "2026-03" {
		t.Fatalf("months = %v", months)
	}
	if seen[0] != 100 || seen[1] != 100 || seen[2] != 60 {
		t.Fatalf("balances per month = %v", seen)
	}
	if domain.Backfill(nil, "2026-04", nil) != nil || domain.Backfill(moves, "2026-01", nil) != nil {
		t.Fatal("nothing to backfill")
	}
}

func TestBackfillKeepsOnlyRecentMonths(t *testing.T) {
	moves := []domain.Movement{{Date: "2020-01-01", Type: "income", Acc: "a", Amount: 1}}
	snaps := domain.Backfill(moves, "2026-06", func(m, _ string, _ map[string]float64) domain.Snapshot { return domain.Snapshot{Month: m} })
	if len(snaps) != domain.MaxBackfillMonths || snaps[0].Month != "2023-06" {
		t.Fatalf("got %d, first %s", len(snaps), snaps[0].Month)
	}
}
