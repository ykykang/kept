package app

import "kept/internal/lending/domain"

// PaymentView and LoanView are the data shapes leaving this context.
// JSON tags preserve the API contract used by the frontend.
type PaymentView struct {
	ID      string  `json:"id"`
	Date    string  `json:"date"`
	Amount  float64 `json:"amount"`
	Account string  `json:"acc"`
	Note    string  `json:"note"`
}

type LoanView struct {
	ID       string        `json:"id"`
	Person   string        `json:"person"`
	Dir      string        `json:"dir"` // lent (receivable) | borrowed (debt)
	Amount   float64       `json:"amount"`
	Date     string        `json:"date"`
	Due      string        `json:"due"`
	Note     string        `json:"note"`
	Account  string        `json:"acc"`
	Paid     float64       `json:"paid"`
	Payments []PaymentView `json:"payments"`
}

// LoanInput is the data the client sends to create/update a loan.
type LoanInput struct {
	ID      string  `json:"id"`
	Person  string  `json:"person"`
	Dir     string  `json:"dir"`
	Amount  float64 `json:"amount"`
	Date    string  `json:"date"`
	Due     string  `json:"due"`
	Note    string  `json:"note"`
	Account string  `json:"acc"`
}

func (in LoanInput) draft() domain.Draft {
	return domain.Draft{ID: in.ID, Person: in.Person, Dir: in.Dir, Amount: in.Amount,
		Date: in.Date, Due: in.Due, Note: in.Note, Account: in.Account}
}

// PaymentInput is the payment data from the client.
type PaymentInput struct {
	ID      string  `json:"id"`
	Date    string  `json:"date"`
	Amount  float64 `json:"amount"`
	Account string  `json:"acc"`
	Note    string  `json:"note"`
}

func (in PaymentInput) draft() domain.PaymentDraft {
	return domain.PaymentDraft{ID: in.ID, Date: in.Date, Amount: in.Amount, Account: in.Account, Note: in.Note}
}

func viewOf(l *domain.Loan) LoanView {
	ps := l.Payments()
	v := LoanView{ID: l.ID(), Person: l.Person(), Dir: string(l.Dir()), Amount: l.Amount(), Date: l.Date(),
		Due: l.Due(), Note: l.Note(), Account: l.Account(), Paid: l.Paid(), Payments: make([]PaymentView, 0, len(ps))}
	for _, p := range ps {
		v.Payments = append(v.Payments, PaymentView{ID: p.ID, Date: p.Date, Amount: p.Amount, Account: p.Account, Note: p.Note})
	}
	return v
}
