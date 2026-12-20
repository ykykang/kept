package app

import (
	"context"
	"net/http"

	currencydomain "kept/internal/currency/domain"
	investingapp "kept/internal/investing/app"
	networthapp "kept/internal/networth/app"
	networthdomain "kept/internal/networth/domain"
	"kept/internal/platform/httpx"
	"kept/internal/platform/kernel"
)

// loadNetworthInputs gathers what a snapshot sync needs from the other contexts. Call it inside a
// read snapshot. Balances are rebuilt from one row per month, type and account pair rather than from
// every transaction, so the cost does not grow with the length of the ledger.
func (s *server) loadNetworthInputs(ctx context.Context, uid string) (networthapp.Inputs, error) {
	accs, err := s.ledger.Accounts(ctx, uid)
	if err != nil {
		return networthapp.Inputs{}, err
	}
	accounts := make([]networthdomain.Account, len(accs))
	for i, a := range accs {
		accounts[i] = networthdomain.Account{ID: a.ID, Type: a.Type, Currency: a.Currency, Opening: a.Opening}
	}
	flows, err := s.ledger.MonthlyFlows(ctx, uid)
	if err != nil {
		return networthapp.Inputs{}, err
	}
	moves := make([]networthdomain.Movement, len(flows))
	for i, f := range flows {
		// a month is one movement dated on its first day: balances are only read at month ends
		moves[i] = networthdomain.Movement{Date: f.Month + "-01", Type: f.Type, Acc: f.Acc, To: f.To, Amount: f.Amount, Received: f.Received}
	}
	events, err := s.investing.Events(ctx, uid)
	if err != nil {
		return networthapp.Inputs{}, err
	}
	priceList, err := s.investing.Prices(ctx, uid)
	if err != nil {
		return networthapp.Inputs{}, err
	}
	loans, err := s.lending.List(ctx, uid)
	if err != nil {
		return networthapp.Inputs{}, err
	}
	fx, err := s.currency.Rates(ctx, uid)
	if err != nil {
		return networthapp.Inputs{}, err
	}
	prices := priceMap(priceList)
	rates := currencydomain.Rates{Rates: fx.Rates}
	return networthapp.Inputs{
		Today:     kernel.Today(),
		Base:      s.currency.Base(ctx, uid),
		Convert:   rates.Convert,
		Accounts:  accounts,
		Movements: moves,
		Holdings: func(end string, market bool) map[string]float64 {
			if market {
				return investingapp.HoldingValue(events, prices, end, true)
			}
			return investingapp.HoldingValue(events, nil, end, false)
		},
		Receivable: func(end string) float64 { return receivable(loans, end) },
	}, nil
}

// refreshSnapshots brings the stored net-worth snapshots up to date and returns them. The inputs are
// read in a snapshot; the sync itself reads first and writes only when something changed.
func (s *server) refreshSnapshots(ctx context.Context, uid string) ([]networthapp.SnapshotView, error) {
	var in networthapp.Inputs
	err := s.uow.View(ctx, func(ctx context.Context) error {
		var err error
		in, err = s.loadNetworthInputs(ctx, uid)
		return err
	})
	if err != nil {
		return nil, err
	}
	return s.networth.Sync(ctx, uid, in)
}

// Networth is the user's wealth right now, in the base currency, plus the monthly history.
// Stocks are valued at their last price (at cost when no price was entered); loans count
// as what is still owed to the user minus what the user still owes.
type Networth struct {
	Cash      float64                    `json:"cash"`
	Invest    float64                    `json:"invest"`
	Recv      float64                    `json:"recv"`
	Total     float64                    `json:"total"`
	Snapshots []networthapp.SnapshotView `json:"snapshots"`
}

func (s *server) loadNetworth(ctx context.Context, uid string) (*Networth, error) {
	accounts, err := s.ledger.AccountsWithBalance(ctx, uid)
	if err != nil {
		return nil, err
	}
	pf, err := s.investing.Portfolio(ctx, uid, kernel.Today()[:4])
	if err != nil {
		return nil, err
	}
	loans, err := s.lending.List(ctx, uid)
	if err != nil {
		return nil, err
	}
	base := s.currency.Base(ctx, uid)
	n := &Networth{}
	for _, a := range accounts {
		v, err := s.currency.Convert(ctx, uid, a.Balance+pf.ByAcc[a.ID].Value, a.Currency, base)
		if err != nil {
			return nil, err
		}
		if a.Type == "investment" {
			n.Invest += v
		} else {
			n.Cash += v
		}
	}
	for _, l := range loans {
		out := max(l.Amount-l.Paid, 0)
		if l.Dir == "lent" {
			n.Recv += out
		} else {
			n.Recv -= out
		}
	}
	n.Total = n.Cash + n.Invest + n.Recv
	if n.Snapshots, err = s.networth.List(ctx, uid); err != nil {
		return nil, err
	}
	if n.Snapshots == nil {
		n.Snapshots = []networthapp.SnapshotView{}
	}
	return n, nil
}

// GET /api/v1/networth. The snapshots are brought up to date before the read snapshot opens (see serveSnapshot).
func (s *server) getNetworth(w http.ResponseWriter, r *http.Request) {
	n, err := s.loadNetworth(r.Context(), uid(r))
	if err != nil {
		httpx.WriteErr(w, err)
		return
	}
	httpx.WriteJSON(w, 200, n)
}
