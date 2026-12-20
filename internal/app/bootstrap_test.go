package app

import (
	"encoding/json"
	"reflect"
	"strings"
	"testing"
	"time"

	"kept/internal/platform/kernel"
)

func TestBootstrapIsBoundedAndNeverNull(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	raw := a.expect(200, A, "GET", "/api/v1/bootstrap", nil)

	got := decodeInto[map[string]json.RawMessage](t, raw)
	for _, k := range []string{"accounts", "recurring", "buckets", "categories", "incomeTypes", "goals", "loans", "fxManual"} {
		if v := strings.TrimSpace(string(got[k])); !strings.HasPrefix(v, "[") {
			t.Errorf("%s = %s, want a JSON array (never null)", k, v)
		}
	}
	for _, k := range []string{"budgetBase", "fx"} {
		if v := strings.TrimSpace(string(got[k])); !strings.HasPrefix(v, "{") {
			t.Errorf("%s = %s, want a JSON object (never null)", k, v)
		}
	}
	// what grows with history must not be here
	for _, k := range []string{"tx", "invEvents", "invPrices", "snapshots"} {
		if _, ok := got[k]; ok {
			t.Errorf("bootstrap carries %q, which grows with history", k)
		}
	}
	if string(got["currency"]) != `"IDR"` {
		t.Errorf("currency = %s", got["currency"])
	}
	if len(decodeInto[[]any](t, string(got["buckets"]))) == 0 {
		t.Error("a new user should have the seeded buckets")
	}
}

// Everything bootstrap shares with the legacy state must be identical, so a client can move over without a visible change.
func TestBootstrapMatchesLegacyState(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "expense", "date": "2026-01-03", "amount": 200, "acc": "bca"})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g1", "name": "Trip", "target": 5000})
	a.expect(200, A, "PUT", "/api/v1/budgets/2026-01", map[string]any{"amount": 99})

	boot := decodeInto[map[string]any](t, a.expect(200, A, "GET", "/api/v1/bootstrap", nil))
	state := decodeInto[map[string]any](t, a.expect(200, A, "GET", "/api/v1/export", nil))
	for _, k := range []string{"recurring", "buckets", "categories", "incomeTypes", "budgetBase", "goals", "loans", "currency", "fx", "fxManual", "fxUpdated"} {
		if !reflect.DeepEqual(boot[k], state[k]) {
			t.Errorf("%s differs:\n bootstrap %v\n state     %v", k, boot[k], state[k])
		}
	}
	if len(state["tx"].([]any)) != 1 {
		t.Fatalf("test setup: state has %v transactions", state["tx"])
	}
}

func TestBootstrapAccountsCarryServerBalance(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "income", "date": "2026-01-02", "amount": 500, "acc": "bca"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t2", "type": "expense", "date": "2026-01-03", "amount": 200, "acc": "bca"})

	var b struct {
		Accounts []struct {
			ID      string  `json:"id"`
			Balance float64 `json:"balance"`
			InUse   bool    `json:"inUse"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(a.expect(200, A, "GET", "/api/v1/bootstrap", nil)), &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Accounts) != 1 || b.Accounts[0].Balance != 1300 || !b.Accounts[0].InUse {
		t.Fatalf("accounts = %+v, want one account with balance 1300 in use", b.Accounts)
	}
}

func TestBootstrapIncludesDueRecurring(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/recurring-rules", map[string]any{"id": "r", "type": "expense", "amount": 5, "acc": "x", "freq": "daily",
		"next": time.Now().AddDate(0, 0, -2).Format(kernel.DateLayout), "active": true})

	// bootstrap is the first read after the rule came due: its balance must already include the 3 occurrences
	var b struct {
		Accounts []struct {
			Balance float64 `json:"balance"`
		} `json:"accounts"`
	}
	if err := json.Unmarshal([]byte(a.expect(200, A, "GET", "/api/v1/bootstrap", nil)), &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Accounts) != 1 || b.Accounts[0].Balance != -15 {
		t.Fatalf("balance after 3 due recurring expenses = %+v, want -15", b.Accounts)
	}
}

func TestBootstrapIsPrivateAndReadOnly(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	B := a.register("b@example.com", "B")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "secret", "name": "Secret", "type": "bank"})

	if body := a.expect(200, B, "GET", "/api/v1/bootstrap", nil); strings.Contains(body, "Secret") {
		t.Fatalf("user B sees user A's data: %s", body)
	}
	if st, _, _ := a.do(newClient(), "GET", "/api/v1/bootstrap", nil, true); st != 401 {
		t.Errorf("anonymous bootstrap = %d, want 401", st)
	}

	changes := func() (n int) { a.s.db.QueryRow(`SELECT total_changes()`).Scan(&n); return }
	before := changes()
	a.expect(200, A, "GET", "/api/v1/bootstrap", nil)
	if after := changes(); after != before {
		t.Fatalf("bootstrap wrote %d rows", after-before)
	}
}
