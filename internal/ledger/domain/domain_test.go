package domain_test

import (
	"errors"
	"testing"

	"kept/internal/ledger/domain"
	"kept/internal/platform/kernel"
)

// fakeRefs answers the domain's questions without a database: proof that the
// transaction rules can be tested in isolation.
type fakeRefs struct {
	accounts map[string]string // id -> currency
	cats     map[string]bool
	managed  map[string]bool
}

func (f fakeRefs) AccountExists(id string) bool  { _, ok := f.accounts[id]; return ok }
func (f fakeRefs) CategoryExists(id string) bool { return f.cats[id] }
func (f fakeRefs) AccountCurrency(id string) string {
	if c, ok := f.accounts[id]; ok {
		return c
	}
	return "IDR"
}
func (f fakeRefs) ValidCurrency(c string) bool { return c == "IDR" || c == "USD" }
func (f fakeRefs) Convert(a float64, from, to string) (float64, error) {
	if from == "IDR" && to == "USD" {
		return a / 16000, nil
	}
	return a, nil
}
func (f fakeRefs) ManagedByInvestments(id string) bool { return f.managed[id] }
func (f fakeRefs) GoalExists(id string) bool           { return id == "g1" }

func refs() fakeRefs {
	return fakeRefs{
		accounts: map[string]string{"bca": "IDR", "wise": "USD", "cash": "IDR"},
		cats:     map[string]bool{"food": true},
		managed:  map[string]bool{"t-stock": true},
	}
}

func invalid(t *testing.T, err error) {
	t.Helper()
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Kind != kernel.KindInvalid {
		t.Fatalf("want invalid error, got %v", err)
	}
}

func TestTransactionRules(t *testing.T) {
	ok := domain.Transaction{ID: "1", Type: "expense", Date: "2026-01-01", Amount: 10, Acc: "bca", Cat: "food"}
	cases := map[string]func(*domain.Transaction){
		"wrong type":                   func(x *domain.Transaction) { x.Type = "gift" },
		"zero amount":                  func(x *domain.Transaction) { x.Amount = 0 },
		"wrong date":                   func(x *domain.Transaction) { x.Date = "kemarin" },
		"missing account":              func(x *domain.Transaction) { x.Acc = "nope" },
		"missing category":             func(x *domain.Transaction) { x.Cat = "nope" },
		"transfer without destination": func(x *domain.Transaction) { x.Type = "transfer" },
		"transfer ke diri":             func(x *domain.Transaction) { x.Type, x.To = "transfer", "bca" },
	}
	for name, mutate := range cases {
		x := ok
		mutate(&x)
		invalid(t, x.Validate(refs()))
		_ = name
	}
	x := ok
	if err := x.Validate(refs()); err != nil {
		t.Fatal(err)
	}
}

func TestIncomeAndExpenseIgnoreDestination(t *testing.T) {
	x := domain.Transaction{ID: "1", Type: "income", Date: "2026-01-01", Amount: 5, Acc: "bca", To: "cash"}
	if err := x.Validate(refs()); err != nil || x.To != "" {
		t.Fatalf("destination should be cleared for income: %v to=%q", err, x.To)
	}
}

func TestReservedItypesRejectedForManualInput(t *testing.T) {
	for _, it := range []string{domain.ItypeLoan, domain.ItypeBuy, domain.ItypeSell} {
		x := domain.Transaction{ID: "1", Type: "expense", Date: "2026-01-01", Amount: 1, Acc: "bca", Itype: it}
		invalid(t, x.ValidateManual(refs()))
		x2 := x
		if err := x2.Validate(refs()); err != nil { // system path: allowed
			t.Fatalf("%s should be accepted on the system path: %v", it, err)
		}
	}
	managed := domain.Transaction{ID: "t-stock", Type: "expense", Date: "2026-01-01", Amount: 1, Acc: "bca"}
	invalid(t, managed.ValidateManual(refs()))
}

func TestCrossCurrencyTransferGetsReceivedAmount(t *testing.T) {
	x := domain.Transaction{ID: "1", Type: "transfer", Date: "2026-01-01", Amount: 160000, Acc: "bca", To: "wise"}
	if err := x.Validate(refs()); err != nil {
		t.Fatal(err)
	}
	if x.ToAmount != 10 || x.ReceivedAmount() != 10 {
		t.Fatalf("received amount = %v, want 10", x.ToAmount)
	}
	same := domain.Transaction{ID: "2", Type: "transfer", Date: "2026-01-01", Amount: 50, Acc: "bca", To: "cash", ToAmount: 99}
	if err := same.Validate(refs()); err != nil || same.ToAmount != 0 || same.ReceivedAmount() != 50 {
		t.Fatalf("same currency: ToAmount must be 0: %v %v", err, same.ToAmount)
	}
}

func TestApplyToBalances(t *testing.T) {
	bal := map[string]float64{}
	for _, x := range []domain.Transaction{
		{Type: "income", Acc: "bca", Amount: 100},
		{Type: "expense", Acc: "bca", Amount: 30},
		{Type: "transfer", Acc: "bca", To: "wise", Amount: 50, ToAmount: 3},
	} {
		x.ApplyTo(bal)
	}
	if bal["bca"] != 20 || bal["wise"] != 3 {
		t.Fatalf("wrong balance: %v", bal)
	}
}

func TestAdjustment(t *testing.T) {
	if _, ok := domain.NewAdjustment("a", "bca", "2026-01-01", "", 100, 100.001); ok {
		t.Fatal("a difference below tolerance needs no correction")
	}
	up, ok := domain.NewAdjustment("a", "bca", "2026-01-01", "", 100, 150)
	if !ok || up.Type != "income" || up.Amount != 50 || up.Itype != domain.ItypeAdjustment {
		t.Fatalf("wrong upward correction: %+v", up)
	}
	down, _ := domain.NewAdjustment("b", "bca", "2026-01-01", "catatan", 100, 40)
	if down.Type != "expense" || down.Amount != 60 || down.Note != "catatan" {
		t.Fatalf("wrong downward correction: %+v", down)
	}
}

func TestAccountRules(t *testing.T) {
	valid := func(c string) bool { return c == "IDR" }
	a := domain.Account{ID: "x", Name: "BCA", Type: "bank"}
	if err := a.Validate(valid, false); err != nil || a.Currency != "IDR" {
		t.Fatalf("valid account rejected or currency not defaulted: %v %q", err, a.Currency)
	}
	recv := domain.Account{ID: "r", Name: "Piutang", Type: "receivable"}
	invalid(t, recv.Validate(valid, false))
	if err := recv.Validate(valid, true); err != nil {
		t.Fatalf("receivable should be accepted on import: %v", err)
	}
	bad := domain.Account{ID: "x", Name: "", Type: "bank"}
	invalid(t, bad.Validate(valid, false))
	usd := domain.Account{ID: "x", Name: "X", Type: "bank", Currency: "USD"}
	invalid(t, usd.Validate(valid, false))
	invalid(t, domain.Account{Currency: "IDR"}.CanChangeCurrencyTo("USD", true))
	if err := (domain.Account{Currency: "IDR"}).CanChangeCurrencyTo("USD", false); err != nil {
		t.Fatal(err)
	}
}

func TestRecurringMaterialize(t *testing.T) {
	n := 0
	id := func() string { n++; return string(rune('a' + n)) }
	r := domain.Recurring{ID: "r1", Type: "expense", Amount: 10, Acc: "bca", Freq: "monthly",
		Next: "2026-01-31", Day: 31, Active: true}
	txs, err := r.Materialize("2026-03-31", id)
	if err != nil || len(txs) != 3 {
		t.Fatalf("want 3 transactions, got %d err=%v", len(txs), err)
	}
	if txs[1].Date != "2026-02-28" || txs[2].Date != "2026-03-31" {
		t.Fatalf("wrong end-of-month date: %v %v", txs[1].Date, txs[2].Date)
	}
	if r.Next != "2026-04-30" {
		t.Fatalf("next = %s, want 2026-04-30", r.Next)
	}
	if txs[0].Rid != "r1" {
		t.Fatal("transaction must point at its source schedule")
	}
	off := domain.Recurring{ID: "r2", Freq: "daily", Next: "2020-01-01", Active: false}
	if txs, _ := off.Materialize("2026-01-01", id); len(txs) != 0 || off.Next != "2020-01-01" {
		t.Fatal("an inactive schedule must not produce transactions")
	}
}

func TestRecurringValidation(t *testing.T) {
	r := domain.Recurring{ID: "r", Type: "expense", Amount: 1, Acc: "bca", Freq: "monthly", Next: "2026-01-01"}
	if err := r.Validate(refs()); err != nil {
		t.Fatal(err)
	}
	bad := r
	bad.Freq = "hourly"
	invalid(t, bad.Validate(refs()))
	bad = r
	bad.Itype = domain.ItypeLoan
	invalid(t, bad.Validate(refs()))
	bad = r
	bad.Type, bad.To = "transfer", "wise"
	invalid(t, bad.Validate(refs())) // recurring cross-currency transfers are not supported yet
}

func TestBudgetRules(t *testing.T) {
	invalid(t, (&domain.Bucket{Name: ""}).Validate())
	invalid(t, (&domain.Bucket{Name: "x", Pct: -1}).Validate())
	c := domain.Category{Name: "Makan", Bucket: "need"}
	invalid(t, c.Validate(func(string) bool { return false }))
	if err := c.Validate(func(string) bool { return true }); err != nil {
		t.Fatal(err)
	}
	got, err := domain.NormalizeIncomeTypes([]string{"Gaji", "Bonus", "Gaji"})
	if err != nil || len(got) != 2 {
		t.Fatalf("duplicates must be dropped: %v %v", got, err)
	}
	if _, err := domain.NormalizeIncomeTypes([]string{"pinjaman"}); err == nil {
		t.Fatal("reserved name must be rejected (case-insensitive)")
	}
	if !domain.ValidMonth("2026-12") || domain.ValidMonth("2026-13") {
		t.Fatal("wrong month validation")
	}
}
