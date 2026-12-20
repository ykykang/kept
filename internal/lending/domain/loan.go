// Package domain is the core of the Lending context (debts & receivables).
//
// Business rules live here and do not depend on the database, HTTP, or other
// contexts. Loan is the aggregate root: a Payment can only be changed through Loan,
// so the invariant "total payments never exceed the loan amount" always
// holds.
package domain

import (
	"math"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"kept/internal/platform/kernel"
)

// Epsilon is the rounding tolerance when comparing amounts.
const Epsilon = 0.005

const dateFmt = "2006-01-02"

// Direction (value object): the loan's direction from the owner's point of view.
type Direction string

const (
	Lent     Direction = "lent"     // receivable: the owner lent money
	Borrowed Direction = "borrowed" // debt: the owner borrowed money
)

func (d Direction) valid() bool { return d == Lent || d == Borrowed }

// Flow is the direction of money relative to the owner's account.
type Flow string

const (
	Inflow  Flow = "income"
	Outflow Flow = "expense"
)

// AccountExists is a specification: whether this account belongs to the loan's owner.
// Supplied by the application layer, because accounts are not part of this context.
type AccountExists func(id string) bool

// Payment is an entity inside the Loan aggregate. EntryID points to the ledger
// record created along with it; empty when there is no account.
type Payment struct {
	ID      string
	Date    string
	Amount  float64
	Account string
	Note    string
	EntryID string
}

// Loan is the aggregate root.
type Loan struct {
	id       string
	person   string
	dir      Direction
	amount   float64
	date     string
	due      string
	note     string
	account  string
	entryID  string
	payments []Payment
}

// Draft is the raw input for creating or changing a loan.
type Draft struct {
	ID      string
	Person  string
	Dir     string
	Amount  float64
	Date    string
	Due     string
	Note    string
	Account string
	EntryID string
}

// PaymentDraft is the raw payment input.
type PaymentDraft struct {
	ID      string
	Date    string
	Amount  float64
	Account string
	Note    string
	EntryID string
}

// clean validates a draft. strict=false is used when importing old data: an account that
// does not exist is cleared (not an error) and the due date may precede the date.
func (d *Draft) clean(today string, strict bool, exists AccountExists) error {
	d.Person = strings.TrimSpace(d.Person)
	if d.Person == "" {
		return kernel.Invalid("person is required")
	}
	if utf8.RuneCountInString(d.Person) > 80 {
		return kernel.Invalid("person must be at most 80 characters")
	}
	if !Direction(d.Dir).valid() {
		return kernel.Invalid("dir must be lent or borrowed")
	}
	if !(d.Amount > 0) {
		return kernel.WithCode(kernel.Invalid("amount must be > 0"), "amount_not_positive")
	}
	if d.Date == "" {
		d.Date = today
	}
	if !validDate(d.Date) {
		return kernel.WithCode(kernel.Invalid("date must be in YYYY-MM-DD format"), "invalid_date")
	}
	if d.Due != "" {
		if !validDate(d.Due) {
			return kernel.Invalid("due must be empty or in YYYY-MM-DD format")
		}
		if strict && d.Due < d.Date {
			return kernel.Invalid("due cannot be before date")
		}
	}
	if utf8.RuneCountInString(d.Note) > 500 {
		return kernel.WithCode(kernel.Invalid("note must be at most 500 characters"), "note_too_long")
	}
	if d.Account != "" && !exists(d.Account) {
		if strict {
			return kernel.WithCode(kernel.Invalid("account not found"), "account_not_found")
		}
		d.Account = ""
	}
	return nil
}

// NewLoan creates a new loan with strict validation.
func NewLoan(d Draft, today string, exists AccountExists) (*Loan, error) {
	if err := d.clean(today, true, exists); err != nil {
		return nil, err
	}
	return &Loan{id: d.ID, person: d.Person, dir: Direction(d.Dir), amount: d.Amount,
		date: d.Date, due: d.Due, note: d.Note, account: d.Account, entryID: d.EntryID,
		payments: []Payment{}}, nil
}

// ImportLoan builds a loan together with its payments from imported data. Validation
// is looser than NewLoan, but the total-payments invariant is still enforced.
func ImportLoan(d Draft, pays []PaymentDraft, today string, exists AccountExists) (*Loan, error) {
	if err := d.clean(today, false, exists); err != nil {
		return nil, err
	}
	l := &Loan{id: d.ID, person: d.Person, dir: Direction(d.Dir), amount: d.Amount,
		date: d.Date, due: d.Due, note: d.Note, account: d.Account, payments: []Payment{}}
	var paid float64
	for _, p := range pays {
		paid += p.Amount
	}
	if paid > l.amount+Epsilon {
		return nil, kernel.Invalid("total payments exceed loan amount %s", l.id)
	}
	for _, p := range pays {
		if !(p.Amount > 0) {
			return nil, kernel.WithCode(kernel.Invalid("payment amount must be > 0"), "amount_not_positive")
		}
		if p.Date == "" {
			p.Date = today
		}
		if !validDate(p.Date) {
			return nil, kernel.Invalid("payment date must be in YYYY-MM-DD format")
		}
		if p.Account != "" && !exists(p.Account) {
			p.Account = ""
		}
		l.payments = append(l.payments, Payment{ID: p.ID, Date: p.Date, Amount: p.Amount,
			Account: p.Account, Note: p.Note})
	}
	return l, nil
}

// Amend changes the loan data. The direction (Dir) cannot change, and the amount
// cannot be lower than what has already been paid.
func (l *Loan) Amend(d Draft, today string, exists AccountExists) error {
	if d.Dir != "" && Direction(d.Dir) != l.dir {
		return kernel.Invalid("dir cannot be changed")
	}
	d.ID, d.Dir = l.id, string(l.dir)
	if d.Date == "" {
		d.Date = l.date
	}
	if err := d.clean(today, true, exists); err != nil {
		return err
	}
	if d.Amount < l.Paid()-Epsilon {
		return kernel.Invalid("amount cannot be less than what is already paid (%s)", rupiah(l.Paid()))
	}
	l.person, l.amount, l.date, l.due, l.note, l.account = d.Person, d.Amount, d.Date, d.Due, d.Note, d.Account
	return nil
}

// RecordPayment adds a payment. A payment may not exceed the remaining amount.
func (l *Loan) RecordPayment(d PaymentDraft, today string, exists AccountExists) (Payment, error) {
	if !(d.Amount > 0) {
		return Payment{}, kernel.WithCode(kernel.Invalid("amount must be > 0"), "amount_not_positive")
	}
	if d.Amount > l.Remaining()+Epsilon {
		return Payment{}, kernel.Invalid("payment exceeds remaining balance (%s)", rupiah(l.Remaining()))
	}
	if d.Date == "" {
		d.Date = today
	}
	if !validDate(d.Date) {
		return Payment{}, kernel.WithCode(kernel.Invalid("date must be in YYYY-MM-DD format"), "invalid_date")
	}
	if utf8.RuneCountInString(d.Note) > 500 {
		return Payment{}, kernel.WithCode(kernel.Invalid("note must be at most 500 characters"), "note_too_long")
	}
	if d.Account != "" && !exists(d.Account) {
		return Payment{}, kernel.WithCode(kernel.Invalid("account not found"), "account_not_found")
	}
	p := Payment{ID: d.ID, Date: d.Date, Amount: d.Amount, Account: d.Account, Note: d.Note, EntryID: d.EntryID}
	l.payments = append(l.payments, p)
	return p, nil
}

// RemovePayment removes a payment and returns it (so the related entry can be deleted).
func (l *Loan) RemovePayment(id string) (Payment, error) {
	for i, p := range l.payments {
		if p.ID == id {
			l.payments = append(l.payments[:i], l.payments[i+1:]...)
			return p, nil
		}
	}
	return Payment{}, kernel.NotFound("payment not found")
}

// LinkEntry links the loan to a ledger record (or detaches it with "").
func (l *Loan) LinkEntry(id string) { l.entryID = id }

// ---- query ----

func (l *Loan) ID() string          { return l.id }
func (l *Loan) Person() string      { return l.person }
func (l *Loan) Dir() Direction      { return l.dir }
func (l *Loan) Amount() float64     { return l.amount }
func (l *Loan) Date() string        { return l.date }
func (l *Loan) Due() string         { return l.due }
func (l *Loan) Note() string        { return l.note }
func (l *Loan) Account() string     { return l.account }
func (l *Loan) EntryID() string     { return l.entryID }
func (l *Loan) Payments() []Payment { return append([]Payment(nil), l.payments...) }

// Paid is the total of payments.
func (l *Loan) Paid() float64 {
	var s float64
	for _, p := range l.payments {
		s += p.Amount
	}
	return s
}

// Remaining is the amount not yet paid.
func (l *Loan) Remaining() float64 { return l.amount - l.Paid() }

// Settled: whether it is fully paid off.
func (l *Loan) Settled() bool { return l.Remaining() <= Epsilon }

// ---- ubiquitous language: effect on the ledger ----

// OpeningFlow: when money is lent it goes out; when borrowing, it comes in.
func (l *Loan) OpeningFlow() Flow {
	if l.dir == Lent {
		return Outflow
	}
	return Inflow
}

// PaymentFlow: a receivable payment means money in; a debt payment, money out.
func (l *Loan) PaymentFlow() Flow {
	if l.dir == Lent {
		return Inflow
	}
	return Outflow
}

func (l *Loan) OpeningNote() string {
	if l.dir == Lent {
		return "Pinjaman ke " + l.person
	}
	return "Pinjaman dari " + l.person
}

func (l *Loan) PaymentNote() string {
	if l.dir == Lent {
		return "Pembayaran dari " + l.person
	}
	return "Bayar hutang ke " + l.person
}

// ---- snapshot: bridge to persistence ----

// Snapshot is the plain data form of the aggregate, used by the repository.
type Snapshot struct {
	ID, Person string
	Dir        Direction
	Amount     float64
	Date, Due  string
	Note       string
	Account    string
	EntryID    string
	Payments   []Payment
}

func (l *Loan) Snapshot() Snapshot {
	return Snapshot{ID: l.id, Person: l.person, Dir: l.dir, Amount: l.amount, Date: l.date,
		Due: l.due, Note: l.note, Account: l.account, EntryID: l.entryID, Payments: l.Payments()}
}

// Restore rebuilds the aggregate from stored data (without validation).
func Restore(s Snapshot) *Loan {
	p := s.Payments
	if p == nil {
		p = []Payment{}
	}
	return &Loan{id: s.ID, person: s.Person, dir: s.Dir, amount: s.Amount, date: s.Date,
		due: s.Due, note: s.Note, account: s.Account, entryID: s.EntryID, payments: p}
}

// ---- helper ----

func validDate(s string) bool {
	_, err := time.Parse(dateFmt, s)
	return err == nil
}

func rupiah(v float64) string {
	n := int64(math.Round(math.Abs(v)))
	s := strconv.FormatInt(n, 10)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := "Rp" + strings.Join(parts, ".")
	if v < 0 {
		out = "-" + out
	}
	return out
}
