package app

import "kept/internal/ledger/domain"

// DTOs are the data shapes going in and out of this context. JSON tags preserve
// the frontend API contract. Conversion to/from the domain lives in this file only.

type AccountDTO struct {
	ID         string   `json:"id"`
	Name       string   `json:"name"`
	Type       string   `json:"type"`
	Opening    float64  `json:"opening"`
	Market     *float64 `json:"market"`
	MarketBase *float64 `json:"marketBase"`
	MarketDate *string  `json:"marketDate"`
	Due        string   `json:"due"`
	Note       string   `json:"note"`
	Currency   string   `json:"currency"`
}

type TxDTO struct {
	ID         string  `json:"id"`
	Type       string  `json:"type"`
	Date       string  `json:"date"`
	Amount     float64 `json:"amount"`
	Acc        string  `json:"acc"`
	To         string  `json:"to"`
	Cat        string  `json:"cat"`
	Itype      string  `json:"itype"`
	Note       string  `json:"note"`
	Rid        string  `json:"rid"`
	Goal       string  `json:"goal"`
	ToAmount   float64 `json:"toAmount"`
	OrigAmount float64 `json:"origAmount"`
	OrigCur    string  `json:"origCur"`
}

type RecurringDTO struct {
	ID     string  `json:"id"`
	Type   string  `json:"type"`
	Amount float64 `json:"amount"`
	Acc    string  `json:"acc"`
	To     string  `json:"to"`
	Cat    string  `json:"cat"`
	Itype  string  `json:"itype"`
	Note   string  `json:"note"`
	Goal   string  `json:"goal"`
	Freq   string  `json:"freq"`
	Next   string  `json:"next"`
	Day    int     `json:"day"`
	Active bool    `json:"active"`
}

type BucketDTO struct {
	ID   string  `json:"id"`
	Name string  `json:"name"`
	Pct  float64 `json:"pct"`
}

type CategoryDTO struct {
	ID     string  `json:"id"`
	Name   string  `json:"name"`
	Bucket string  `json:"bucket"`
	Limit  float64 `json:"limit"`
}

func (d AccountDTO) domain() domain.Account {
	return domain.Account{ID: d.ID, Name: d.Name, Type: d.Type, Opening: d.Opening, Market: d.Market,
		MarketBase: d.MarketBase, MarketDate: d.MarketDate, Due: d.Due, Note: d.Note, Currency: d.Currency}
}

func accountDTO(a domain.Account) AccountDTO {
	return AccountDTO{ID: a.ID, Name: a.Name, Type: a.Type, Opening: a.Opening, Market: a.Market,
		MarketBase: a.MarketBase, MarketDate: a.MarketDate, Due: a.Due, Note: a.Note, Currency: a.Currency}
}

func (d TxDTO) domain() domain.Transaction {
	return domain.Transaction{ID: d.ID, Type: d.Type, Date: d.Date, Amount: d.Amount, Acc: d.Acc, To: d.To,
		Cat: d.Cat, Itype: d.Itype, Note: d.Note, Rid: d.Rid, Goal: d.Goal, ToAmount: d.ToAmount,
		OrigAmount: d.OrigAmount, OrigCur: d.OrigCur}
}

func txDTO(t domain.Transaction) TxDTO {
	return TxDTO{ID: t.ID, Type: t.Type, Date: t.Date, Amount: t.Amount, Acc: t.Acc, To: t.To, Cat: t.Cat,
		Itype: t.Itype, Note: t.Note, Rid: t.Rid, Goal: t.Goal, ToAmount: t.ToAmount, OrigAmount: t.OrigAmount, OrigCur: t.OrigCur}
}

func (d RecurringDTO) domain() domain.Recurring {
	return domain.Recurring{ID: d.ID, Type: d.Type, Amount: d.Amount, Acc: d.Acc, To: d.To, Cat: d.Cat,
		Itype: d.Itype, Note: d.Note, Goal: d.Goal, Freq: d.Freq, Next: d.Next, Day: d.Day, Active: d.Active}
}

func recurringDTO(r domain.Recurring) RecurringDTO {
	return RecurringDTO{ID: r.ID, Type: r.Type, Amount: r.Amount, Acc: r.Acc, To: r.To, Cat: r.Cat,
		Itype: r.Itype, Note: r.Note, Goal: r.Goal, Freq: r.Freq, Next: r.Next, Day: r.Day, Active: r.Active}
}

func (d BucketDTO) domain() domain.Bucket { return domain.Bucket{ID: d.ID, Name: d.Name, Pct: d.Pct} }
func bucketDTO(b domain.Bucket) BucketDTO { return BucketDTO{ID: b.ID, Name: b.Name, Pct: b.Pct} }

func (d CategoryDTO) domain() domain.Category {
	return domain.Category{ID: d.ID, Name: d.Name, Bucket: d.Bucket, Limit: d.Limit}
}

func categoryDTO(c domain.Category) CategoryDTO {
	return CategoryDTO{ID: c.ID, Name: c.Name, Bucket: c.Bucket, Limit: c.Limit}
}

func mapSlice[A, B any](in []A, f func(A) B) []B {
	out := make([]B, 0, len(in))
	for _, v := range in {
		out = append(out, f(v))
	}
	return out
}

// ReceivedAmount is the amount credited to a transfer's destination account.
func (d TxDTO) ReceivedAmount() float64 {
	if d.ToAmount > 0 {
		return d.ToAmount
	}
	return d.Amount
}

// AccountView is an account together with what the server derives about it: the current
// balance (opening balance plus the effect of all transactions) and whether anything
// still references it (such an account cannot be deleted and keeps its currency).
type AccountView struct {
	AccountDTO
	Balance float64 `json:"balance"`
	InUse   bool    `json:"inUse"`
}

// TxFilter is the query of a transaction listing. Empty fields match everything.
type TxFilter struct {
	From, To string
	Account  string
	Category string
	Type     string
	Text     string
	Cursor   string // opaque value from a previous page's NextCursor
	Limit    int    // 0 = default; capped at MaxTxPage
}

// TxPage is one page of transactions, newest first.
type TxPage struct {
	Items      []TxDTO `json:"items"`
	NextCursor string  `json:"nextCursor,omitempty"` // empty on the last page
}

// TxSummary totals a transaction filter; amounts are in the owner's base currency.
type TxSummary struct {
	Income  float64 `json:"income"`
	Expense float64 `json:"expense"`
	Count   int     `json:"count"` // transactions matching the filter
	Total   int     `json:"total"` // all of the owner's transactions, ignoring the filter
}

// PeriodSummary is everything a month-style screen needs to know about a period, computed by
// the server so a client never has to hold the whole ledger. Amounts are in the owner's base currency.
type PeriodSummary struct {
	Income float64 `json:"income"`
	// BudgetIncome is income without dividends (investment returns are not the salary a budget is based on).
	BudgetIncome float64 `json:"budgetIncome"`
	Expense      float64 `json:"expense"`
	// IncomeByType maps an income type to what it brought in; income without a type is under "".
	IncomeByType map[string]float64 `json:"incomeByType"`
	// SpentByCategory counts expenses and categorised transfers (e.g. paying into a goal); "" is not used.
	SpentByCategory map[string]float64 `json:"spentByCategory"`
	// ExpenseByCategory counts expenses only; "" collects the uncategorised ones.
	ExpenseByCategory map[string]float64 `json:"expenseByCategory"`
	// ExpenseByDay maps YYYY-MM-DD to the day's expenses.
	ExpenseByDay map[string]float64 `json:"expenseByDay"`
	// Largest holds the biggest expenses (three unless asked for more), biggest first.
	Largest []TxDTO `json:"largest"`
	// ActiveDays lists, oldest first, the days of the period with at least one income, expense or transfer
	// (system-made adjustments do not count). It is what a "days in a row" streak is counted from.
	ActiveDays []string `json:"activeDays"`
	Count      int      `json:"count"` // transactions in the period
}
