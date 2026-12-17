package domain_test

import (
	"strings"
	"testing"

	"kept/internal/telegram/domain"
)

func TestParseQuickText(t *testing.T) {
	accs := []domain.Account{{ID: "a1", Name: "BCA"}, {ID: "a2", Name: "Cash"}, {ID: "a3", Name: "Stockbit"}}
	cats := []domain.Category{{ID: "cat_makan", Name: "Makan"}, {ID: "cat_transport", Name: "Transport"}}
	its := []string{"Gaji", "Dividen", "Lainnya"}
	cases := []struct {
		in           string
		typ          string
		amount       float64
		acc, to, cat string
		itype        string
		wantErr      bool
	}{
		{"makan 25rb bca", "expense", 25000, "a1", "", "cat_makan", "", false},
		{"Makan siang 1,5jt BCA", "expense", 1500000, "a1", "", "cat_makan", "", false},
		{"bensin 25.000 cash", "expense", 25000, "a2", "", "", "", false},
		{"bensin 50k", "expense", 50000, "", "", "", "", false},
		{"kopi 2500000", "expense", 2500000, "", "", "", "", false},
		{"makan 2 porsi 40 rb", "expense", 40000, "", "", "cat_makan", "", false},
		{"transfer 1jt bca ke stockbit", "transfer", 1000000, "a1", "a3", "", "", false},
		{"transfer 1jt bca", "transfer", 1000000, "a1", "", "", "", true},
		{"gaji 12jt", "income", 12000000, "", "", "", "Gaji", false},
		{"dividen BBCA 300rb bca", "income", 300000, "a1", "", "", "Dividen", false},
		{"terima hadiah 100rb", "income", 100000, "", "", "", "Lainnya", false},
		{"halo", "", 0, "", "", "", "", true},
	}
	for _, c := range cases {
		r := domain.ParseQuickText(c.in, accs, cats, its)
		if (r.Err != "") != c.wantErr {
			t.Errorf("%q: err=%q", c.in, r.Err)
			continue
		}
		if c.wantErr {
			continue
		}
		if r.Type != c.typ || r.Amount != c.amount || r.Acc != c.acc || r.To != c.to || r.Cat != c.cat || r.Itype != c.itype || r.Note != c.in {
			t.Errorf("%q: %+v", c.in, r)
		}
	}
}

func TestFirstKeyword(t *testing.T) {
	accs := []domain.Account{{ID: "a1", Name: "BCA"}}
	if got := domain.FirstKeyword("25rb bca kopi susu", accs); got != "kopi" {
		t.Fatalf("keyword = %q", got)
	}
	if got := domain.FirstKeyword("25rb bca", accs); got != "" {
		t.Fatalf("no keyword expected, got %q", got)
	}
}

func TestMoney(t *testing.T) {
	if domain.Rupiah(1234567) != "Rp1.234.567" || domain.Rupiah(-500) != "-Rp500" {
		t.Fatal("rupiah")
	}
	if domain.Money(1000, "IDR", 0) != "Rp1.000" || domain.Money(12.5, "USD", 2) != "USD 12.50" {
		t.Fatal("money")
	}
}

func TestLinkCode(t *testing.T) {
	c, err := domain.NewLinkCode()
	if err != nil || len(c) != 8 || strings.ContainsAny(c, "01OIl") {
		t.Fatalf("code = %q, %v", c, err)
	}
	if domain.NormalizeCode("  ab12 ") != "AB12" {
		t.Fatal("normalize")
	}
}

func TestBuildReminder(t *testing.T) {
	money := func(v float64, cur string) string { return domain.Money(v, cur, 0) }
	got, err := domain.BuildReminder("2026-06-10", nil, nil, money)
	if err != nil || got != "" {
		t.Fatalf("empty digest expected, got %q %v", got, err)
	}
	dues := []domain.Due{
		{Dir: "lent", Person: "Budi", Remaining: 1000, Currency: "IDR", Date: "2026-06-10"},
		{Dir: "borrowed", Person: "Ani", Remaining: 2500, Currency: "IDR", Date: "2026-06-11"},
		{Dir: "lent", Person: "Cici", Remaining: 200, Currency: "IDR", Date: "2026-06-01"},
		{Dir: "lent", Person: "Jauh", Remaining: 100, Currency: "IDR", Date: "2026-06-20"},
		{Dir: "lent", Person: "TanpaDue", Remaining: 100, Currency: "IDR"},
	}
	sched := []domain.Scheduled{
		{Type: "expense", Note: "Listrik", Amount: 50000, Currency: "IDR", Next: "2026-06-11"},
		{Type: "expense", Note: "Jauh", Amount: 1, Currency: "IDR", Next: "2026-06-15"},
	}
	got, err = domain.BuildReminder("2026-06-10", dues, sched, money)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"Tagih Budi Rp1.000 (jatuh tempo 2026-06-10)", "Bayar hutang ke Ani Rp2.500",
		"Tagih Cici Rp200", "Terlewat", "hari ini", "besok", "Listrik Rp50.000 (besok)"} {
		if !strings.Contains(got, want) {
			t.Fatalf("missing %q in:\n%s", want, got)
		}
	}
	for _, no := range []string{"Jauh", "TanpaDue"} {
		if strings.Contains(got, no) {
			t.Fatalf("unexpected %q in:\n%s", no, got)
		}
	}
	if _, err := domain.BuildReminder("not-a-date", nil, nil, money); err == nil {
		t.Fatal("bad date must fail")
	}
}
