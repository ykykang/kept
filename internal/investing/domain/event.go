// Package domain is the core of the Investing context: stock trades and
// dividends on a broker (RDN) account, and the positions they produce.
//
// It does not import database/sql, net/http, or other contexts.
package domain

import (
	"fmt"
	"math"
	"regexp"
	"strings"
	"time"

	"kept/internal/platform/kernel"
)

// Kind is what happened in an Event.
type Kind string

const (
	Buy      Kind = "buy"
	Sell     Kind = "sell"
	Dividend Kind = "dividend"
)

var tickerRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9.\-]{0,11}$`)

// ValidTicker reports whether s (already upper-case) looks like an IDX ticker.
func ValidTicker(s string) bool { return tickerRe.MatchString(s) }

// Epsilon is the tolerance when comparing share quantities.
const Epsilon = 1e-9

// Event is an entity: one buy, sell, or dividend. TxID links the ledger
// transaction created along with it.
type Event struct {
	ID     string
	Kind   Kind
	Acc    string
	Ticker string
	Date   string
	Qty    float64 // shares
	Price  float64 // per share
	Fee    float64 // commission + tax
	Amount float64 // total money moved (computed for trades; input for dividends)
	Note   string
	TxID   string
}

// AccountInfo is what Investing needs to know about an account.
type AccountInfo struct{ Type, Currency string }

// Accounts is a specification: the questions the outside world must answer so
// an event can be validated. The application layer supplies the answers.
type Accounts interface {
	Account(id string) (AccountInfo, bool)
}

// Position answers how many shares are held in one account+ticker.
type Position interface {
	// Held is buys minus sells, optionally excluding one event.
	Held(acc, ticker, skipID string) float64
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

// validDate checks YYYY-MM-DD.
func validDate(s string) bool { _, err := time.Parse("2006-01-02", s); return err == nil }

// Validate normalizes the event and checks every rule; for trades it also
// computes Amount (gross ± fee).
func (e *Event) Validate(accounts Accounts, pos Position) error {
	e.Ticker = strings.ToUpper(strings.TrimSpace(e.Ticker))
	e.Note = strings.TrimSpace(e.Note)
	if len(e.Note) > 200 {
		return kernel.Invalid("note too long")
	}
	if e.Kind != Buy && e.Kind != Sell && e.Kind != Dividend {
		return kernel.Invalid("kind must be buy, sell, or dividend")
	}
	if !ValidTicker(e.Ticker) {
		return kernel.Invalid("invalid ticker")
	}
	if !validDate(e.Date) {
		return kernel.WithCode(kernel.Invalid("date must be in YYYY-MM-DD format"), "invalid_date")
	}
	acc, ok := accounts.Account(e.Acc)
	if !ok {
		return kernel.WithCode(kernel.Invalid("account not found"), "account_not_found")
	}
	if acc.Type != "investment" {
		return kernel.Invalid("account must be an investment (RDN) account")
	}
	if acc.Currency != "IDR" {
		return kernel.Invalid("IDX stocks can only be recorded in an IDR RDN account")
	}
	if e.Fee < 0 || e.Fee > 1e12 {
		return kernel.Invalid("invalid fee")
	}
	if e.Kind == Dividend {
		if !(e.Amount > 0) || e.Amount > 1e13 {
			return kernel.Invalid("dividend amount must be greater than 0")
		}
		e.Qty, e.Price, e.Fee = 0, 0, 0
		return nil
	}
	if !(e.Qty > 0) || e.Qty > 1e12 || !(e.Price > 0) || e.Price > 1e10 {
		return kernel.Invalid("quantity and price must be greater than 0")
	}
	gross := e.Qty * e.Price
	if e.Kind == Buy {
		e.Amount = round2(gross + e.Fee)
		return nil
	}
	e.Amount = round2(gross - e.Fee)
	if e.Amount <= 0 {
		return kernel.Invalid("fee exceeds sale proceeds")
	}
	if pos.Held(e.Acc, e.Ticker, e.ID) < e.Qty-Epsilon {
		return kernel.Invalid("sell quantity exceeds shares held")
	}
	return nil
}

// EnsureRemovable checks that deleting this event keeps the position
// non-negative. heldWithout is the held quantity excluding this event.
func (e Event) EnsureRemovable(heldWithout float64) error {
	if e.Kind == Buy && heldWithout < 0 {
		return kernel.Conflict("this purchase is already used by a sale; delete the sale first")
	}
	return nil
}

// Flow is the direction of money relative to the RDN account.
type Flow string

const (
	Inflow  Flow = "income"
	Outflow Flow = "expense"
)

// Flow: buying moves money out of the RDN account; selling and dividends move it in.
func (e Event) Flow() Flow {
	if e.Kind == Buy {
		return Outflow
	}
	return Inflow
}

// LedgerNote is the human-readable note of the matching ledger entry.
func (e Event) LedgerNote() string {
	var n string
	switch e.Kind {
	case Buy:
		n = fmt.Sprintf("Beli %s %s @ %s", trimNum(e.Qty), e.Ticker, trimNum(e.Price))
	case Sell:
		n = fmt.Sprintf("Jual %s %s @ %s", trimNum(e.Qty), e.Ticker, trimNum(e.Price))
	default:
		n = "Dividen " + e.Ticker
	}
	if e.Note != "" {
		n += " · " + e.Note
	}
	return n
}

func trimNum(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// Price is the last known market price of a ticker.
type Price struct {
	Ticker string
	Price  float64
	Date   string
}

// Normalize upper-cases the ticker, defaults the date to today, and validates.
// A price of 0 is valid and means "remove this price".
func (p *Price) Normalize(today string) error {
	p.Ticker = strings.ToUpper(strings.TrimSpace(p.Ticker))
	if !ValidTicker(p.Ticker) {
		return kernel.Invalid("invalid ticker")
	}
	if p.Price < 0 || p.Price > 1e10 {
		return kernel.Invalid("invalid price")
	}
	if p.Date == "" {
		p.Date = today
	}
	if !validDate(p.Date) {
		return kernel.WithCode(kernel.Invalid("date must be in YYYY-MM-DD format"), "invalid_date")
	}
	return nil
}

// HoldingValue is the value of positions per account as of date end
// (inclusive): cost basis (moving average) or, with market=true, last price ×
// shares (falling back to cost).
func HoldingValue(events []Event, prices map[string]float64, end string, market bool) map[string]float64 {
	type pos struct{ qty, cost float64 }
	ps := map[string]*pos{}
	for _, e := range events {
		if e.Date > end || e.Kind == Dividend {
			continue
		}
		k := e.Acc + "\x00" + e.Ticker
		p := ps[k]
		if p == nil {
			p = &pos{}
			ps[k] = p
		}
		if e.Kind == Buy {
			p.qty += e.Qty
			p.cost += e.Amount
		} else if p.qty > 0 {
			avg := p.cost / p.qty
			p.qty -= e.Qty
			p.cost -= avg * e.Qty
			if p.qty < Epsilon {
				p.qty, p.cost = 0, 0
			}
		}
	}
	out := map[string]float64{}
	for k, p := range ps {
		if p.qty <= 0 {
			continue
		}
		acc, ticker, _ := strings.Cut(k, "\x00")
		v := p.cost
		if pr, ok := prices[ticker]; market && ok {
			v = pr * p.qty
		}
		out[acc] += v
	}
	return out
}
