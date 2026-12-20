package app

import "testing"

type goalProgressRow struct {
	ID       string  `json:"id"`
	Saved    float64 `json:"saved"`
	Progress float64 `json:"progress"`
	Deposits int     `json:"deposits"`
}

// The numbers are what the client's goalProgress() used to compute from the whole transaction list.
func TestGoalProgressIsComputedByTheServer(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 10000})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "jago", "name": "Jago", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "usd", "name": "USD", "type": "bank", "currency": "USD", "opening": 100})
	a.expect(204, A, "PUT", "/api/v1/fx-rates/USD", map[string]any{"rate": 16000})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g1", "name": "Emergency", "target": 5000, "acc": "jago", "saved": 100})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g2", "name": "Trip", "target": 100})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "empty", "name": "Nothing yet", "target": 1})

	add := func(id, typ string, amount float64, acc, to, goal string, extra map[string]any) {
		body := map[string]any{"id": id, "type": typ, "date": "2026-01-02", "amount": amount, "acc": acc, "goal": goal}
		if to != "" {
			body["to"] = to
		}
		for k, v := range extra {
			body[k] = v
		}
		a.expect(201, A, "POST", "/api/v1/transactions", body)
	}
	add("in", "income", 50, "jago", "", "g1", nil)                                   // +50
	add("out", "expense", 20, "bca", "", "g1", nil)                                  // -20
	add("dep", "transfer", 300, "bca", "jago", "g1", nil)                            // +300 (into the goal's account)
	add("wd", "transfer", 70, "jago", "bca", "g1", nil)                              // -70 (a withdrawal from the goal's account)
	add("fx", "transfer", 1, "usd", "jago", "g1", map[string]any{"toAmount": 15000}) // +15000 received in IDR, not the 1 USD sent
	add("t2", "income", 10, "usd", "", "g2", nil)                                    // +10 USD = 160000
	add("untagged", "income", 999, "bca", "", "", nil)

	byID := func() map[string]goalProgressRow {
		var list []goalProgressRow
		for _, g := range decodeInto[[]goalProgressRow](t, a.expect(200, A, "GET", "/api/v1/goals", nil)) {
			list = append(list, g)
		}
		m := map[string]goalProgressRow{}
		for _, g := range list {
			m[g.ID] = g
		}
		return m
	}
	got := byID()
	if want := 100.0 + 50 - 20 + 300 - 70 + 15000; got["g1"].Progress != want || got["g1"].Deposits != 5 {
		t.Errorf("g1 = %+v, want progress %v and 5 deposits", got["g1"], want)
	}
	if got["g2"].Progress != 160000 || got["g2"].Deposits != 1 {
		t.Errorf("g2 = %+v, want 160000 and 1 deposit (10 USD in the base currency)", got["g2"])
	}
	if got["empty"].Progress != 0 || got["empty"].Deposits != 0 {
		t.Errorf("empty = %+v", got["empty"])
	}

	// never below zero: spend more than the goal holds
	add("big", "expense", 1e6, "bca", "", "g2", nil)
	if g := byID()["g2"]; g.Progress != 0 || g.Deposits != 2 {
		t.Errorf("g2 after overspending = %+v, want progress 0 (floored) and 2 deposits", g)
	}

	// the bootstrap carries the same numbers
	boot := decodeInto[struct {
		Goals []goalProgressRow `json:"goals"`
	}](t, a.expect(200, A, "GET", "/api/v1/bootstrap", nil))
	for _, g := range boot.Goals {
		if want := byID()[g.ID]; g != want {
			t.Errorf("bootstrap goal %s = %+v, want %+v", g.ID, g, want)
		}
	}

	// another user never sees these totals
	B := a.register("b@example.com", "B")
	if rows := decodeInto[[]goalProgressRow](t, a.expect(200, B, "GET", "/api/v1/goals", nil)); len(rows) != 0 {
		t.Errorf("tenant leak: %+v", rows)
	}
}
