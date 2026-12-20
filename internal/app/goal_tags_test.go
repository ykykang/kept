package app

import (
	"context"
	"encoding/json"
	"net/http"
	"testing"
)

// goalSetup registers a user with two accounts and one goal.
func goalSetup(t *testing.T) (*tc, *http.Client) {
	t.Helper()
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "jago", "name": "Jago", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g1", "name": "Dana darurat", "target": 5000, "acc": "jago"})
	return a, A
}

func TestTransactionGoalTag(t *testing.T) {
	a, A := goalSetup(t)

	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "transfer", "date": "2026-01-02", "amount": 300, "acc": "bca", "to": "jago", "goal": "g1"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t2", "type": "income", "date": "2026-01-03", "amount": 50, "acc": "jago", "goal": "g1"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t3", "type": "expense", "date": "2026-01-04", "amount": 10, "acc": "bca"})

	got := map[string]string{}
	for _, x := range a.state(A).Tx {
		got[x.ID] = x.Goal
	}
	if got["t1"] != "g1" || got["t2"] != "g1" || got["t3"] != "" {
		t.Fatalf("goal tags = %v, want t1 and t2 tagged, t3 not", got)
	}

	// the tag survives an update and can be removed
	a.expect(200, A, "PUT", "/api/v1/transactions/t3", map[string]any{"type": "expense", "date": "2026-01-04", "amount": 10, "acc": "bca", "goal": "g1"})
	a.expect(200, A, "PUT", "/api/v1/transactions/t1", map[string]any{"type": "transfer", "date": "2026-01-02", "amount": 300, "acc": "bca", "to": "jago", "goal": ""})
	got = map[string]string{}
	for _, x := range a.state(A).Tx {
		got[x.ID] = x.Goal
	}
	if got["t3"] != "g1" || got["t1"] != "" {
		t.Fatalf("after update goal tags = %v", got)
	}
}

func TestTransactionGoalMustExistAndBelongToOwner(t *testing.T) {
	a, A := goalSetup(t)
	B := a.register("b@example.com", "B")
	a.expect(201, B, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank"})

	for name, cl := range map[string]*http.Client{"unknown goal": A, "someone else's goal": B} {
		body := map[string]any{"type": "income", "date": "2026-01-02", "amount": 5, "acc": "bca", "goal": "g1"}
		if cl == A {
			body["goal"] = "nope"
		}
		res := decodeInto[apiErr](t, a.expect(400, cl, "POST", "/api/v1/transactions", body))
		if res.Code != "goal_not_found" {
			t.Errorf("%s: code = %q, want goal_not_found", name, res.Code)
		}
	}
}

func TestDeletingGoalKeepsTransactionsButDropsTag(t *testing.T) {
	a, A := goalSetup(t)
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "transfer", "date": "2026-01-02", "amount": 300, "acc": "bca", "to": "jago", "goal": "g1"})
	a.expect(204, A, "DELETE", "/api/v1/goals/g1", nil)

	st := a.state(A)
	if len(st.Tx) != 1 || st.Tx[0].Goal != "" {
		t.Fatalf("after deleting the goal: %+v, want the transaction kept with no tag", st.Tx)
	}
}

func TestGoalTagRoundTripsThroughImport(t *testing.T) {
	a, A := goalSetup(t)
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "transfer", "date": "2026-01-02", "amount": 300, "acc": "bca", "to": "jago", "goal": "g1"})

	exported := a.expect(200, A, "GET", "/api/v1/export", nil)
	B := a.register("b@example.com", "B")
	a.expect(200, B, "POST", "/api/v1/imports", json.RawMessage(exported))
	st := a.state(B)
	if len(st.Tx) != 1 || st.Tx[0].Goal != "g1" || len(st.Goals) != 1 {
		t.Fatalf("imported state: tx=%+v goals=%+v", st.Tx, st.Goals)
	}
}

// A goal linked to an account used to show the account's whole balance. The migration pins
// that amount as the goal's starting amount, once.
func TestAdoptBalancesCapturesLinkedAccountBalanceOnce(t *testing.T) {
	a, A := goalSetup(t)
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "debt", "name": "Overdrawn", "type": "bank", "opening": -200})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "transfer", "date": "2026-01-02", "amount": 300, "acc": "bca", "to": "jago"})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g2", "name": "Overdrawn goal", "target": 100, "acc": "debt"})
	a.expect(201, A, "POST", "/api/v1/goals", map[string]any{"id": "g3", "name": "Manual", "target": 100, "saved": 7})

	// pretend these goals predate the change
	if _, err := a.s.db.Exec(`UPDATE goals SET migrated=0`); err != nil {
		t.Fatal(err)
	}
	if err := a.s.goals.AdoptBalances(context.Background()); err != nil {
		t.Fatal(err)
	}
	saved := func() map[string]float64 {
		out := map[string]float64{}
		for _, g := range a.state(A).Goals {
			out[g.ID] = g.Saved
		}
		return out
	}
	got := saved()
	if got["g1"] != 300 || got["g2"] != 0 || got["g3"] != 7 {
		t.Fatalf("starting amounts = %v, want g1 300 (Jago balance), g2 0 (negative balance), g3 7 (manual, untouched)", got)
	}

	// a second run, after the balance moved, must not change anything
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t2", "type": "income", "date": "2026-01-03", "amount": 999, "acc": "jago"})
	if err := a.s.goals.AdoptBalances(context.Background()); err != nil {
		t.Fatal(err)
	}
	if again := saved(); again["g1"] != 300 {
		t.Fatalf("second run changed g1 to %v", again["g1"])
	}
}

func TestRecurringGoalTagCarriesToGeneratedTransactions(t *testing.T) {
	a, A := goalSetup(t)

	// unknown goal is rejected like on a transaction
	res := decodeInto[apiErr](t, a.expect(400, A, "POST", "/api/v1/recurring-rules", map[string]any{"id": "r0", "type": "transfer", "amount": 100, "acc": "bca", "to": "jago", "freq": "monthly", "next": "2026-01-01", "active": true, "goal": "nope"}))
	if res.Code != "goal_not_found" {
		t.Fatalf("code = %q, want goal_not_found", res.Code)
	}

	// a rule that is already due produces tagged transactions the next time state is read
	a.expect(201, A, "POST", "/api/v1/recurring-rules", map[string]any{"id": "r1", "type": "transfer", "amount": 100, "acc": "bca", "to": "jago", "freq": "monthly", "next": "2026-01-01", "day": 1, "active": true, "goal": "g1"})
	st := a.state(A)
	var made int
	for _, x := range st.Tx {
		if x.Rid == "r1" {
			made++
			if x.Goal != "g1" {
				t.Fatalf("generated transaction %s has goal %q, want g1", x.ID, x.Goal)
			}
		}
	}
	if made == 0 {
		t.Fatal("the due rule generated no transactions")
	}

	// deleting the goal clears the tag on the rule as well
	a.expect(204, A, "DELETE", "/api/v1/goals/g1", nil)
	if got := a.state(A).Recurring; len(got) != 1 || got[0].Goal != "" {
		t.Fatalf("rule after deleting the goal = %+v, want its goal cleared", got)
	}
}
