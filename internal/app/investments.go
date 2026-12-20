package app

import (
	"context"
	"net/http"
	"slices"
	"strings"

	investingapp "kept/internal/investing/app"
	ledgerapp "kept/internal/ledger/app"
	ledgerdomain "kept/internal/ledger/domain"
	"kept/internal/platform/httpx"
	"kept/internal/platform/kernel"
)

// legacyIncomeTypes are the income types people used to record investment returns by hand,
// before dividends and trades went through the portfolio.
var legacyIncomeTypes = []string{"dividen", "capital gain", "trading"}

// Investments is everything the investments screen needs: the positions worked out from the
// events, the events (newest first) and prices behind them, and this year's returns that were
// recorded by hand as plain income instead of through the portfolio.
type Investments struct {
	investingapp.PortfolioView
	Events       []investingapp.EventView `json:"events"`
	Prices       []investingapp.PriceView `json:"prices"`
	LegacyIncome float64                  `json:"legacyIncome"`
}

func (s *server) loadInvestments(ctx context.Context, uid string) (*Investments, error) {
	year := kernel.Today()[:4]
	pf, err := s.investing.Portfolio(ctx, uid, year)
	if err != nil {
		return nil, err
	}
	events, err := s.investing.Events(ctx, uid)
	if err != nil {
		return nil, err
	}
	prices, err := s.investing.Prices(ctx, uid)
	if err != nil {
		return nil, err
	}
	out := &Investments{PortfolioView: pf, Events: events, Prices: prices}
	slices.Reverse(out.Events) // newest first
	if out.Events == nil {
		out.Events = []investingapp.EventView{}
	}
	if out.Prices == nil {
		out.Prices = []investingapp.PriceView{}
	}
	if out.LegacyIncome, err = s.legacyIncome(ctx, uid, year, events); err != nil {
		return nil, err
	}
	return out, nil
}

// legacyIncome adds up this year's hand-recorded investment returns in the securities accounts:
// income of a legacy type that no portfolio event is linked to.
func (s *server) legacyIncome(ctx context.Context, uid, year string, events []investingapp.EventView) (float64, error) {
	accounts, err := s.ledger.Accounts(ctx, uid)
	if err != nil {
		return 0, err
	}
	linked := make(map[string]bool, len(events))
	for _, e := range events {
		linked[e.TxID] = true
	}
	total := 0.0
	for _, a := range accounts {
		if a.Type != "investment" {
			continue
		}
		f := ledgerapp.TxFilter{From: year + "-01-01", To: year + "-12-31", Account: a.ID, Type: "income", Limit: ledgerapp.MaxTxPage}
		for {
			page, err := s.ledger.TransactionPage(ctx, uid, f)
			if err != nil {
				return 0, err
			}
			for _, t := range page.Items {
				if t.Acc != a.ID || linked[t.ID] || isAdjustment(t.Itype) {
					continue
				}
				if slices.Contains(legacyIncomeTypes, strings.ToLower(strings.TrimSpace(t.Itype))) {
					total += t.Amount
				}
			}
			if page.NextCursor == "" {
				break
			}
			f.Cursor = page.NextCursor
		}
	}
	return total, nil
}

// isAdjustment: balance corrections, loan movements and stock trades are not income.
func isAdjustment(itype string) bool {
	switch itype {
	case ledgerdomain.ItypeAdjustment, ledgerdomain.ItypeLoan, ledgerdomain.ItypeBuy, ledgerdomain.ItypeSell:
		return true
	}
	return false
}

// GET /api/v1/investments
func (s *server) getInvestments(w http.ResponseWriter, r *http.Request) {
	v, err := s.loadInvestments(r.Context(), uid(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, v)
}
