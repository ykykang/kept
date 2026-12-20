package domain

import (
	"time"

	"kept/internal/platform/kernel"
)

// Recurring is a recurring transaction schedule (salary, subscription, installment).
type Recurring struct {
	ID     string
	Type   string
	Amount float64
	Acc    string
	To     string
	Cat    string
	Itype  string
	Note   string
	Goal   string // savings goal every generated transaction counts toward ("" = none)
	Freq   string // daily | weekly | monthly | yearly
	Next   string // next due date
	Day    int    // date anchor for monthly/yearly (0 = follow Next)
	Active bool
}

// Validate checks the schedule and its money movement.
func (r *Recurring) Validate(ref References) error {
	if r.Itype == ItypeLoan {
		return kernel.Invalid("type 'Pinjaman' is reserved for the Loans feature")
	}
	switch r.Freq {
	case "daily", "weekly", "monthly", "yearly":
	default:
		return kernel.Invalid("invalid freq")
	}
	if !ValidDate(r.Next) {
		return kernel.Invalid("next must be in YYYY-MM-DD format")
	}
	if r.Day < 0 || r.Day > 31 {
		return kernel.Invalid("day must be 0..31")
	}
	if err := validateMovement(ref, r.Type, r.Amount, &r.Acc, &r.To, &r.Cat); err != nil {
		return err
	}
	if r.Goal != "" && !ref.GoalExists(r.Goal) {
		return kernel.WithCode(kernel.Invalid("goal not found"), "goal_not_found")
	}
	if r.Type == "transfer" && ref.AccountCurrency(r.Acc) != ref.AccountCurrency(r.To) {
		return kernel.Invalid("recurring transfers between different currencies are not supported yet")
	}
	return nil
}

// maxCatchUp caps how many occurrences are created at once, as a safeguard
// when Next is far in the past.
const maxCatchUp = 1000

// Materialize creates a transaction for every due date up to today and
// advances Next. When nothing is due (or it is inactive), the result is
// empty and the schedule is unchanged.
func (r *Recurring) Materialize(today string, newID func() string) ([]Transaction, error) {
	if !r.Active {
		return nil, nil
	}
	var out []Transaction
	for i := 0; i < maxCatchUp && r.Next <= today; i++ {
		out = append(out, Transaction{ID: newID(), Type: r.Type, Date: r.Next, Amount: r.Amount,
			Acc: r.Acc, To: r.To, Cat: r.Cat, Itype: r.Itype, Note: r.Note, Goal: r.Goal, Rid: r.ID})
		n, err := Advance(r.Freq, r.Next, r.Day)
		if err != nil {
			return nil, err
		}
		r.Next = n
	}
	return out, nil
}

// Advance computes the next due date.
func Advance(freq, next string, day int) (string, error) {
	d, err := time.Parse(dateFmt, next)
	if err != nil {
		return "", err
	}
	switch freq {
	case "daily":
		d = d.AddDate(0, 0, 1)
	case "weekly":
		d = d.AddDate(0, 0, 7)
	case "monthly":
		d = AddMonths(d, 1, day)
	case "yearly":
		d = AddMonths(d, 12, day)
	default:
		return "", kernel.Invalid("invalid freq")
	}
	return d.Format(dateFmt), nil
}

func daysIn(y int, m time.Month) int {
	return time.Date(y, m+1, 0, 0, 0, 0, 0, time.UTC).Day()
}

// AddMonths adds n months, with the day anchored to anchor and clamped
// to the end of the month (31 Jan + 1 month = 28/29 Feb).
func AddMonths(d time.Time, n, anchor int) time.Time {
	if anchor < 1 || anchor > 31 {
		anchor = d.Day()
	}
	first := time.Date(d.Year(), d.Month()+time.Month(n), 1, 0, 0, 0, 0, time.UTC)
	day := anchor
	if dm := daysIn(first.Year(), first.Month()); day > dm {
		day = dm
	}
	return time.Date(first.Year(), first.Month(), day, 0, 0, 0, 0, time.UTC)
}
