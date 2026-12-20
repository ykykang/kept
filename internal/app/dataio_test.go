package app

import (
	"encoding/json"
	"reflect"
	"testing"

	"kept/internal/platform/kernel"
)

func TestV1ExportImportRoundtripAndReset(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("src@example.com", "A")
	today := kernel.Today()
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "rdn", "name": "RDN", "type": "investment", "opening": 5000000})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g1", "name": "Trip", "target": 500, "acc": "bca"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "income", "date": today, "amount": 500, "acc": "bca", "goal": "g1"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t2", "type": "expense", "date": today, "amount": 20, "acc": "bca", "note": "lunch"})
	a.expect(201, A, "POST", "/api/v1/recurring-rules", map[string]any{"id": "r1", "type": "expense", "amount": 5, "acc": "bca", "freq": "monthly", "next": "2099-01-01", "active": true})
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l1", "person": "Budi", "dir": "lent", "amount": 100, "date": today, "acc": "bca"})
	a.expect(201, A, "POST", "/api/invest/events", map[string]any{"kind": "buy", "acc": "rdn", "ticker": "BBCA", "date": today, "qty": 100, "price": 9000})
	a.expect(200, A, "PUT", "/api/v1/budgets/2026-01", map[string]any{"amount": 99})

	file := a.expect(200, A, "GET", "/api/v1/export", nil)

	// import into a different, empty account
	B := a.register("dst@example.com", "B")
	var res ImportResult
	if err := json.Unmarshal([]byte(a.expect(200, B, "POST", "/api/v1/imports", json.RawMessage(file))), &res); err != nil {
		t.Fatal(err)
	}
	// the loan brought its own ledger entry along, so the counts are of what the file held
	src := decodeInto[State](t, file)
	if res.Accounts != len(src.Accounts) || res.Transactions != len(src.Tx) || res.Goals != 1 || res.Loans != 1 || res.Recurring != 1 {
		t.Errorf("import result = %+v for a file with %d accounts and %d transactions", res, len(src.Accounts), len(src.Tx))
	}
	got := decodeInto[State](t, a.expect(200, B, "GET", "/api/v1/export", nil))
	got.Snapshots, src.Snapshots = nil, nil // rebuilt on demand, not part of the data
	if !reflect.DeepEqual(got, src) {
		t.Errorf("export after import differs from the original:\n got  %+v\n want %+v", got, src)
	}
	// the original owner's data is untouched
	if again := decodeInto[State](t, a.expect(200, A, "GET", "/api/v1/export", nil)); len(again.Tx) != len(src.Tx) {
		t.Errorf("importing into B changed A: %d transactions", len(again.Tx))
	}

	// a bad file changes nothing (all or nothing)
	bad := map[string]any{"accounts": []map[string]any{{"id": "dup", "name": "X", "type": "bank"}, {"id": "dup", "name": "Y", "type": "bank"}}}
	if st, _ := a.req(B, "POST", "/api/v1/imports", bad); st != 400 {
		t.Errorf("duplicate ids imported with status %d, want 400", st)
	}
	if kept := decodeInto[State](t, a.expect(200, B, "GET", "/api/v1/export", nil)); len(kept.Tx) != len(src.Tx) || len(kept.Accounts) != len(src.Accounts) {
		t.Errorf("a failed import damaged the data: %d accounts, %d transactions", len(kept.Accounts), len(kept.Tx))
	}

	// reset leaves a fresh account with the default setup
	a.expect(204, B, "DELETE", "/api/v1/data", nil)
	boot := decodeInto[struct {
		Accounts         []any    `json:"accounts"`
		Buckets          []any    `json:"buckets"`
		Categories       []any    `json:"categories"`
		IncomeTypes      []string `json:"incomeTypes"`
		Goals            []any    `json:"goals"`
		TransactionCount int      `json:"transactionCount"`
		Currency         string   `json:"currency"`
	}](t, a.expect(200, B, "GET", "/api/v1/bootstrap", nil))
	if len(boot.Accounts) != 0 || len(boot.Goals) != 0 || boot.TransactionCount != 0 || boot.Currency != "IDR" {
		t.Errorf("after reset: %+v", boot)
	}
	if len(boot.Buckets) == 0 || len(boot.Categories) == 0 || len(boot.IncomeTypes) == 0 {
		t.Errorf("reset did not restore the defaults: %d buckets, %d categories, %d income types", len(boot.Buckets), len(boot.Categories), len(boot.IncomeTypes))
	}
	// and A still has everything
	if n := decodeInto[struct {
		N int `json:"transactionCount"`
	}](t, a.expect(200, A, "GET", "/api/v1/bootstrap", nil)).N; n == 0 {
		t.Error("resetting B wiped A")
	}
}

func TestV1ExportImportNeedSession(t *testing.T) {
	a := newApp(t, 1000)
	anon := newClient()
	for _, c := range []struct{ method, path string }{{"GET", "/api/v1/export"}, {"POST", "/api/v1/imports"}, {"DELETE", "/api/v1/data"}} {
		if st, _, _ := a.do(anon, c.method, c.path, map[string]any{}, true); st != 401 {
			t.Errorf("%s %s without a session = %d, want 401", c.method, c.path, st)
		}
	}
}
