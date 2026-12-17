package app

import "kept/internal/investing/domain"

// EventView is the shape of an event going in and out of this context. JSON
// tags preserve the API contract used by the frontend.
type EventView struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"` // buy | sell | dividend
	Acc    string  `json:"acc"`
	Ticker string  `json:"ticker"`
	Date   string  `json:"date"`
	Qty    float64 `json:"qty"`    // shares
	Price  float64 `json:"price"`  // per share
	Fee    float64 `json:"fee"`    // commission + tax
	Amount float64 `json:"amount"` // total money moved (filled by the server; dividend: input)
	Note   string  `json:"note"`
	TxID   string  `json:"txId"`
}

// PriceView is the last known market price of a ticker.
type PriceView struct {
	Ticker string  `json:"ticker"`
	Price  float64 `json:"price"`
	Date   string  `json:"date"`
}

func (v EventView) domain() domain.Event {
	return domain.Event{ID: v.ID, Kind: domain.Kind(v.Kind), Acc: v.Acc, Ticker: v.Ticker, Date: v.Date,
		Qty: v.Qty, Price: v.Price, Fee: v.Fee, Amount: v.Amount, Note: v.Note, TxID: v.TxID}
}

func eventView(e domain.Event) EventView {
	return EventView{ID: e.ID, Kind: string(e.Kind), Acc: e.Acc, Ticker: e.Ticker, Date: e.Date,
		Qty: e.Qty, Price: e.Price, Fee: e.Fee, Amount: e.Amount, Note: e.Note, TxID: e.TxID}
}

func (v PriceView) domain() domain.Price {
	return domain.Price{Ticker: v.Ticker, Price: v.Price, Date: v.Date}
}
func priceView(p domain.Price) PriceView {
	return PriceView{Ticker: p.Ticker, Price: p.Price, Date: p.Date}
}

// HoldingValue is the value of positions per account as of date end, for
// read models such as net-worth snapshots.
func HoldingValue(events []EventView, prices map[string]float64, end string, market bool) map[string]float64 {
	ds := make([]domain.Event, len(events))
	for i, e := range events {
		ds[i] = e.domain()
	}
	return domain.HoldingValue(ds, prices, end, market)
}
