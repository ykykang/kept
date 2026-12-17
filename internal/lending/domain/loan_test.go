package domain_test

import (
	"errors"
	"testing"

	"kept/internal/lending/domain"
	"kept/internal/platform/kernel"
)

func anyAccount(string) bool { return true }
func noAccount(string) bool  { return false }
func draft(amount float64) domain.Draft {
	return domain.Draft{ID: "l1", Person: " Budi ", Dir: "lent", Amount: amount, Date: "2026-01-10"}
}

func wantKind(t *testing.T, err error, kind kernel.Kind) {
	t.Helper()
	var ke *kernel.Error
	if !errors.As(err, &ke) || ke.Kind != kind {
		t.Fatalf("want kernel error kind %d, got %v", kind, err)
	}
}

func TestNewLoanValidation(t *testing.T) {
	cases := map[string]func(d *domain.Draft){
		"person kosong":   func(d *domain.Draft) { d.Person = "  " },
		"wrong dir":       func(d *domain.Draft) { d.Dir = "gift" },
		"amount nol":      func(d *domain.Draft) { d.Amount = 0 },
		"wrong date":      func(d *domain.Draft) { d.Date = "10/01/2026" },
		"due before date": func(d *domain.Draft) { d.Due = "2026-01-01" },
		"missing account": func(d *domain.Draft) { d.Account = "x" },
	}
	for name, mutate := range cases {
		d := draft(100)
		mutate(&d)
		if _, err := domain.NewLoan(d, "2026-01-01", noAccount); err == nil {
			t.Errorf("%s: should be rejected", name)
		} else {
			wantKind(t, err, kernel.KindInvalid)
		}
	}
	l, err := domain.NewLoan(draft(100), "2026-01-01", anyAccount)
	if err != nil || l.Person() != "Budi" {
		t.Fatalf("valid draft rejected or person not trimmed: %v %q", err, l.Person())
	}
}

func TestPaymentCannotExceedRemaining(t *testing.T) {
	l, _ := domain.NewLoan(draft(1000), "2026-01-01", anyAccount)
	if _, err := l.RecordPayment(domain.PaymentDraft{ID: "p1", Amount: 600}, "2026-02-01", anyAccount); err != nil {
		t.Fatal(err)
	}
	if got := l.Remaining(); got != 400 {
		t.Fatalf("remaining = %v, want 400", got)
	}
	if _, err := l.RecordPayment(domain.PaymentDraft{ID: "p2", Amount: 401}, "2026-02-01", anyAccount); err == nil {
		t.Fatal("a payment exceeding the remaining amount should be rejected")
	}
	if _, err := l.RecordPayment(domain.PaymentDraft{ID: "p3", Amount: 400}, "2026-02-01", anyAccount); err != nil {
		t.Fatal(err)
	}
	if !l.Settled() {
		t.Fatal("should be settled")
	}
}

func TestAmendRules(t *testing.T) {
	l, _ := domain.NewLoan(draft(1000), "2026-01-01", anyAccount)
	l.RecordPayment(domain.PaymentDraft{ID: "p1", Amount: 700}, "2026-02-01", anyAccount)

	d := draft(500) // less than what has already been paid
	if err := l.Amend(d, "2026-01-01", anyAccount); err == nil {
		t.Fatal("an amount below what is already paid should be rejected")
	}
	d = draft(1500)
	d.Dir = "borrowed" // direction cannot change
	if err := l.Amend(d, "2026-01-01", anyAccount); err == nil {
		t.Fatal("changing the direction should be rejected")
	}
	d = draft(1500)
	d.Dir = ""
	if err := l.Amend(d, "2026-01-01", anyAccount); err != nil || l.Amount() != 1500 {
		t.Fatalf("amend valid gagal: %v amount=%v", err, l.Amount())
	}
}

func TestRemovePayment(t *testing.T) {
	l, _ := domain.NewLoan(draft(1000), "2026-01-01", anyAccount)
	l.RecordPayment(domain.PaymentDraft{ID: "p1", Amount: 300, EntryID: "e1"}, "2026-02-01", anyAccount)
	p, err := l.RemovePayment("p1")
	if err != nil || p.EntryID != "e1" || l.Paid() != 0 {
		t.Fatalf("removing the payment failed: %v %+v paid=%v", err, p, l.Paid())
	}
	_, err = l.RemovePayment("p1")
	wantKind(t, err, kernel.KindNotFound)
}

func TestLedgerFlows(t *testing.T) {
	lent, _ := domain.NewLoan(draft(1), "2026-01-01", anyAccount)
	if lent.OpeningFlow() != domain.Outflow || lent.PaymentFlow() != domain.Inflow {
		t.Fatal("piutang: uang keluar saat dipinjamkan, masuk saat dibayar")
	}
	d := draft(1)
	d.Dir = "borrowed"
	borrowed, _ := domain.NewLoan(d, "2026-01-01", anyAccount)
	if borrowed.OpeningFlow() != domain.Inflow || borrowed.PaymentFlow() != domain.Outflow {
		t.Fatal("hutang: uang masuk saat meminjam, keluar saat membayar")
	}
}

func TestImportIsLenientButKeepsInvariant(t *testing.T) {
	d := draft(100)
	d.Account = "hilang"
	d.Due = "2025-01-01" // before the date: allowed on import
	l, err := domain.ImportLoan(d, []domain.PaymentDraft{{ID: "p", Amount: 40}}, "2026-01-01", noAccount)
	if err != nil || l.Account() != "" {
		t.Fatalf("impor longgar gagal: %v acc=%q", err, l.Account())
	}
	if _, err := domain.ImportLoan(draft(100), []domain.PaymentDraft{{ID: "p", Amount: 101}}, "2026-01-01", anyAccount); err == nil {
		t.Fatal("total payments exceeding the amount should be rejected")
	}
}
