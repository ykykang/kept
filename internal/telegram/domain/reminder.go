package domain

import (
	"fmt"
	"strings"
	"time"
)

// ReminderHour is the local hour from which the daily reminder may be sent.
const ReminderHour = 8

// DateFmt is the layout of dates in this context (YYYY-MM-DD).
const DateFmt = "2006-01-02"

// Due is an unpaid loan with a due date. Dir is "lent" or "borrowed";
// Remaining is in Currency.
type Due struct {
	Dir       string
	Person    string
	Remaining float64
	Currency  string
	Date      string
}

// Scheduled is an active recurring transaction.
type Scheduled struct {
	Type     string // income | expense | transfer
	Note     string
	Amount   float64
	Currency string
	Next     string
}

// MoneyFn formats an amount in a currency.
type MoneyFn func(amount float64, currency string) string

// BuildReminder builds the digest for day (YYYY-MM-DD): loans overdue, due
// today or tomorrow, and recurring transactions happening today or tomorrow.
// An empty string means there is nothing to say.
func BuildReminder(day string, dues []Due, scheduled []Scheduled, money MoneyFn) (string, error) {
	td, err := time.Parse(DateFmt, day)
	if err != nil {
		return "", err
	}
	tomorrow := td.AddDate(0, 0, 1).Format(DateFmt)
	var late, now, next []string
	for _, d := range dues {
		if d.Date == "" || d.Date > tomorrow {
			continue
		}
		var line string
		if d.Dir == "lent" {
			line = fmt.Sprintf("• Tagih %s %s (jatuh tempo %s)", d.Person, money(d.Remaining, d.Currency), d.Date)
		} else {
			line = fmt.Sprintf("• Bayar hutang ke %s %s (jatuh tempo %s)", d.Person, money(d.Remaining, d.Currency), d.Date)
		}
		switch {
		case d.Date < day:
			late = append(late, line)
		case d.Date == day:
			now = append(now, line)
		default:
			next = append(next, line)
		}
	}
	var rec []string
	for _, r := range scheduled {
		if r.Next != day && r.Next != tomorrow {
			continue
		}
		when := "hari ini"
		if r.Next == tomorrow {
			when = "besok"
		}
		label := map[string]string{"income": "Pemasukan", "expense": "Pengeluaran", "transfer": "Transfer"}[r.Type]
		name := strings.TrimSpace(r.Note)
		if name != "" {
			name = " " + name
		}
		rec = append(rec, fmt.Sprintf("• %s%s %s (%s)", label, name, money(r.Amount, r.Currency), when))
	}
	if len(late)+len(now)+len(next)+len(rec) == 0 {
		return "", nil
	}
	var sb strings.Builder
	sb.WriteString("Pengingat keuangan " + day)
	for _, g := range []struct {
		title string
		lines []string
	}{{"Terlewat jatuh tempo:", late}, {"Jatuh tempo hari ini:", now}, {"Jatuh tempo besok:", next}, {"Transaksi berulang:", rec}} {
		if len(g.lines) == 0 {
			continue
		}
		sb.WriteString("\n\n" + g.title + "\n" + strings.Join(g.lines, "\n"))
	}
	return sb.String(), nil
}
