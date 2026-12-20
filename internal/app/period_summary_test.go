package app

import (
	"reflect"
	"strings"
	"testing"
)

type v1Period struct {
	Income            float64            `json:"income"`
	BudgetIncome      float64            `json:"budgetIncome"`
	IncomeByType      map[string]float64 `json:"incomeByType"`
	ActiveDays        []string           `json:"activeDays"`
	Expense           float64            `json:"expense"`
	SpentByCategory   map[string]float64 `json:"spentByCategory"`
	ExpenseByCategory map[string]float64 `json:"expenseByCategory"`
	ExpenseByDay      map[string]float64 `json:"expenseByDay"`
	Largest           []Tx               `json:"largest"`
	Count             int                `json:"count"`
}

// The numbers here are exactly what the client used to compute from the whole transaction list
// (monthIncome, budgetIncome, monthExpense, spendByCat, the daily chart and the "biggest" list).
func TestV1PeriodSummary(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "cash", "name": "Cash", "type": "cash"})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "usd", "name": "USD", "type": "bank", "currency": "USD"})
	a.expect(204, A, "PUT", "/api/v1/fx-rates/USD", map[string]any{"rate": 16000})
	cats := decodeInto[[]struct {
		ID string `json:"id"`
	}](t, a.expect(200, A, "GET", "/api/v1/categories", nil))
	if len(cats) < 2 {
		t.Fatalf("expected seeded categories, got %v", cats)
	}
	food, fun := cats[0].ID, cats[1].ID

	add := func(id, typ, date string, amount float64, acc string, extra map[string]any) {
		body := map[string]any{"id": id, "type": typ, "date": date, "amount": amount, "acc": acc}
		for k, v := range extra {
			body[k] = v
		}
		a.expect(201, A, "POST", "/api/v1/transactions", body)
	}
	add("salary", "income", "2026-01-01", 1000, "bca", map[string]any{"itype": "Gaji"})
	add("div", "income", "2026-01-02", 200, "bca", map[string]any{"itype": "Dividen"})
	add("e1", "expense", "2026-01-05", 100, "bca", map[string]any{"cat": food})
	add("e2", "expense", "2026-01-05", 50, "cash", nil)                       // uncategorised, same day as e1
	add("e3", "expense", "2026-01-09", 10, "usd", map[string]any{"cat": fun}) // 10 USD = 160,000
	add("x1", "transfer", "2026-01-10", 30, "bca", map[string]any{"to": "cash", "cat": fun})
	add("x2", "transfer", "2026-01-10", 99, "bca", map[string]any{"to": "cash"}) // no category: counts nowhere
	add("feb", "expense", "2026-02-01", 7, "bca", map[string]any{"cat": food})   // another period
	a.expect(201, A, "POST", "/api/v1/accounts/bca/adjustments", map[string]any{"balance": 12345, "date": "2026-01-11"})

	get := func(q string) v1Period {
		return decodeInto[v1Period](t, a.expect(200, A, "GET", "/api/v1/summary?"+q, nil))
	}
	jan := get("from=2026-01-01&to=2026-01-31")

	if jan.Income != 1200 || jan.BudgetIncome != 1000 {
		t.Errorf("income/budgetIncome = %v/%v, want 1200/1000 (dividends are not budget income)", jan.Income, jan.BudgetIncome)
	}
	if want := 100.0 + 50 + 160000; jan.Expense != want {
		t.Errorf("expense = %v, want %v (adjustment and transfers are not expense)", jan.Expense, want)
	}
	if jan.IncomeByType["Gaji"] != 1000 || jan.IncomeByType["Dividen"] != 200 || len(jan.IncomeByType) != 2 {
		t.Errorf("incomeByType = %v", jan.IncomeByType)
	}
	if two := get("from=2026-01-01&to=2026-01-31&top=2"); len(two.Largest) != 2 || two.Largest[0].ID != "e3" {
		t.Errorf("top=2 largest = %+v", two.Largest)
	}
	if all := get("from=2026-01-01&to=2026-01-31&top=50"); len(all.Largest) != 3 { // capped by what exists (and by MaxLargest)
		t.Errorf("top=50 largest = %d, want the 3 expenses there are", len(all.Largest))
	}
	if st, body := a.req(A, "GET", "/api/v1/summary?top=zero", nil); st != 400 || decodeInto[apiErr](t, body).Code != "invalid_limit" {
		t.Errorf("bad top: %d %s", st, body)
	}
	if jan.SpentByCategory[food] != 100 || jan.SpentByCategory[fun] != 160000+30 {
		t.Errorf("spentByCategory = %v: a categorised transfer counts, an uncategorised one does not", jan.SpentByCategory)
	}
	if _, bad := jan.SpentByCategory[""]; bad {
		t.Errorf("spentByCategory has an uncategorised key: %v", jan.SpentByCategory)
	}
	if jan.ExpenseByCategory[food] != 100 || jan.ExpenseByCategory[fun] != 160000 || jan.ExpenseByCategory[""] != 50 {
		t.Errorf("expenseByCategory = %v: expenses only, uncategorised under \"\"", jan.ExpenseByCategory)
	}
	if jan.ExpenseByDay["2026-01-05"] != 150 || jan.ExpenseByDay["2026-01-09"] != 160000 || len(jan.ExpenseByDay) != 2 {
		t.Errorf("expenseByDay = %v", jan.ExpenseByDay)
	}
	// the balance adjustment on the 11th is made by the system, so it is not a day the user recorded something
	if want := []string{"2026-01-01", "2026-01-02", "2026-01-05", "2026-01-09", "2026-01-10"}; !reflect.DeepEqual(jan.ActiveDays, want) {
		t.Errorf("activeDays = %v, want %v", jan.ActiveDays, want)
	}
	// biggest first, compared in the base currency: 10 USD beats 100 IDR
	if len(jan.Largest) != 3 || jan.Largest[0].ID != "e3" || jan.Largest[1].ID != "e1" || jan.Largest[2].ID != "e2" {
		t.Errorf("largest = %+v, want e3, e1, e2", jan.Largest)
	}
	if jan.Count != 8 { // everything dated in January, adjustment included
		t.Errorf("count = %d, want 8", jan.Count)
	}

	if got := get("from=2026-01-01&to=2026-01-31&account=usd"); got.Expense != 160000 || got.Income != 0 {
		t.Errorf("account filter: expense %v income %v", got.Expense, got.Income)
	}
	if feb := get("from=2026-02-01&to=2026-02-28"); feb.Expense != 7 || feb.Count != 1 || len(feb.Largest) != 1 {
		t.Errorf("february = %+v", feb)
	}

	// an empty period, and a user with nothing, answer zeros and empty collections (never null)
	empty := a.expect(200, A, "GET", "/api/v1/summary?from=2030-01-01&to=2030-01-31", nil)
	for _, frag := range []string{`"incomeByType":{}`, `"activeDays":[]`, `"spentByCategory":{}`, `"expenseByCategory":{}`, `"expenseByDay":{}`, `"largest":[]`, `"count":0`} {
		if !strings.Contains(empty, frag) {
			t.Errorf("empty period = %s, want it to contain %s", empty, frag)
		}
	}
	if st, body := a.req(A, "GET", "/api/v1/summary?from=bad", nil); st != 400 || decodeInto[apiErr](t, body).Code != "invalid_date" {
		t.Errorf("bad date: %d %s", st, body)
	}

	// another user's data never shows up
	B := a.register("b@example.com", "B")
	if got := decodeInto[v1Period](t, a.expect(200, B, "GET", "/api/v1/summary?from=2026-01-01&to=2026-01-31", nil)); got.Expense != 0 || got.Count != 0 {
		t.Errorf("tenant leak: %+v", got)
	}
}
