// Package domain is the Networth read model: monthly snapshots of the user's
// total wealth, built from data owned by other contexts (accounts and
// transactions from Ledger, positions from Investing, loans from Lending).
//
// It owns no business rules about those contexts; it only knows how to sum
// them up. It does not import database/sql, net/http, or other contexts.
package domain

// MaxBackfillMonths limits how far back missing monthly snapshots are rebuilt.
const MaxBackfillMonths = 36

// Snapshot is the user's wealth at the end of a month, in the base currency.
// Book values stocks at cost, Actual at the last market price.
type Snapshot struct {
	Month  string
	Book   float64
	Actual float64
	Cash   float64
	Invest float64
	Recv   float64
}

// Account is what a snapshot needs to know about an account.
type Account struct {
	ID       string
	Type     string
	Currency string
	Opening  float64
}

// Movement is the effect of one transaction on account balances. Received is
// the amount credited to the destination account of a transfer.
type Movement struct {
	Date     string
	Type     string
	Acc      string
	To       string
	Amount   float64
	Received float64
}

// ApplyTo adds the movement to a per-account balance map.
func (m Movement) ApplyTo(bal map[string]float64) {
	switch m.Type {
	case "income":
		bal[m.Acc] += m.Amount
	case "expense":
		bal[m.Acc] -= m.Amount
	case "transfer":
		bal[m.Acc] -= m.Amount
		bal[m.To] += m.Received
	}
}

// Convert converts an amount between currencies.
type Convert func(amount float64, from, to string) float64

// Build sums net worth in the base currency: convert turns each account's
// balance from its own currency (IDX stocks always sit in an IDR account).
// bal holds balance changes per account, book and market hold stock values per account.
func Build(month string, accounts []Account, bal, book, market map[string]float64, recv float64, convert Convert, base string) Snapshot {
	sn := Snapshot{Month: month, Recv: recv, Book: recv, Actual: recv}
	for _, a := range accounts {
		c := func(v float64) float64 { return convert(v, a.Currency, base) }
		b := c(a.Opening + bal[a.ID])
		sn.Book += b + c(book[a.ID])
		sn.Actual += b + c(market[a.ID])
		if a.Type == "investment" {
			sn.Invest += b + c(book[a.ID])
		} else {
			sn.Cash += b
		}
	}
	return sn
}

// SnapshotAt builds one snapshot given the balance state at the end of month.
type SnapshotAt func(month, end string, bal map[string]float64) Snapshot

// Backfill rebuilds the snapshot of every past month (before cur) from the
// first transaction onward, keeping only the last MaxBackfillMonths. movements
// must be sorted by date.
func Backfill(movements []Movement, cur string, at SnapshotAt) []Snapshot {
	if len(movements) == 0 {
		return nil
	}
	first := movements[0].Date[:7]
	if first >= cur {
		return nil
	}
	var out []Snapshot
	bal := map[string]float64{}
	i := 0
	y, m := splitMonth(first)
	for n := 0; n < 600; n++ {
		month := joinMonth(y, m)
		if month >= cur {
			break
		}
		end := month + "-31"
		for i < len(movements) && movements[i].Date <= end {
			movements[i].ApplyTo(bal)
			i++
		}
		if MonthsBetween(month, cur) <= MaxBackfillMonths {
			out = append(out, at(month, end, bal))
		}
		m++
		if m > 12 {
			m, y = 1, y+1
		}
	}
	return out
}

// Balances applies every movement to a fresh balance map.
func Balances(movements []Movement) map[string]float64 {
	bal := map[string]float64{}
	for _, m := range movements {
		m.ApplyTo(bal)
	}
	return bal
}

func splitMonth(s string) (int, int) {
	y, m := 0, 0
	for _, c := range s[:4] {
		y = y*10 + int(c-'0')
	}
	for _, c := range s[5:7] {
		m = m*10 + int(c-'0')
	}
	return y, m
}

func joinMonth(y, m int) string {
	d := []byte("0000-00")
	for i := 3; i >= 0; i-- {
		d[i] = byte('0' + y%10)
		y /= 10
	}
	d[5], d[6] = byte('0'+m/10), byte('0'+m%10)
	return string(d)
}

// MonthsBetween is the number of months from a to b (YYYY-MM).
func MonthsBetween(a, b string) int {
	ya, ma := splitMonth(a)
	yb, mb := splitMonth(b)
	return (yb-ya)*12 + mb - ma
}
