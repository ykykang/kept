package domain

import "sort"

// Holding is what one account holds of one ticker, worked out from its events with the
// moving-average cost method.
type Holding struct {
	Acc, Ticker string
	Qty         float64 // shares held
	Cost        float64 // cost of the shares still held
	Avg         float64 // average cost per share
	// Price is the last known market price (nil = never entered; Value then falls back to Cost).
	Price     *float64
	PriceDate *string
	Value     float64
	PL        float64 // Value - Cost (unrealised)
	PLPct     float64
	Div       float64 // dividends received, ever
	DivYear   float64 // dividends received in the given year
	Realized  float64 // profit already taken by selling
}

// AccountTotal is the stock value, cost and unrealised result of one account.
type AccountTotal struct{ Value, Cost, PL float64 }

// Portfolio is every position (closed ones included, they carry dividends and realised profit),
// the open ones biggest first, and the totals per account.
type Portfolio struct {
	Positions []Holding
	Open      []Holding
	ByAcc     map[string]AccountTotal
}

// BuildPortfolio replays events (oldest first) into positions. year ("2026") picks which dividends count as this year's.
func BuildPortfolio(events []Event, prices map[string]Price, year string) Portfolio {
	var order []string
	byKey := map[string]*Holding{}
	get := func(acc, ticker string) *Holding {
		k := acc + "\x00" + ticker
		p := byKey[k]
		if p == nil {
			p = &Holding{Acc: acc, Ticker: ticker}
			byKey[k] = p
			order = append(order, k)
		}
		return p
	}
	for _, e := range events {
		p := get(e.Acc, e.Ticker)
		switch e.Kind {
		case Buy:
			p.Qty += e.Qty
			p.Cost += e.Amount
		case Sell:
			avg := 0.0
			if p.Qty > 0 {
				avg = p.Cost / p.Qty
			}
			p.Realized += e.Amount - avg*e.Qty
			p.Qty -= e.Qty
			p.Cost -= avg * e.Qty
			if p.Qty < Epsilon {
				p.Qty, p.Cost = 0, 0
			}
		default: // dividend
			p.Div += e.Amount
			if len(e.Date) >= len(year) && e.Date[:len(year)] == year {
				p.DivYear += e.Amount
			}
		}
	}
	out := Portfolio{Positions: make([]Holding, 0, len(order)), Open: []Holding{}, ByAcc: map[string]AccountTotal{}}
	for _, k := range order {
		p := byKey[k]
		if pr, ok := prices[p.Ticker]; ok {
			price, date := pr.Price, pr.Date
			p.Price, p.PriceDate = &price, &date
		}
		if p.Qty > 0 {
			p.Avg = p.Cost / p.Qty
			if p.Price != nil {
				p.Value = *p.Price * p.Qty
			} else {
				p.Value = p.Cost
			}
		}
		p.PL = p.Value - p.Cost
		if p.Cost > 0 {
			p.PLPct = p.PL / p.Cost * 100
		}
		t := out.ByAcc[p.Acc]
		t.Value += p.Value
		t.Cost += p.Cost
		t.PL += p.PL
		out.ByAcc[p.Acc] = t
		out.Positions = append(out.Positions, *p)
		if p.Qty > 0 {
			out.Open = append(out.Open, *p)
		}
	}
	sort.SliceStable(out.Open, func(i, j int) bool { return out.Open[i].Value > out.Open[j].Value })
	return out
}
