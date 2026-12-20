package app

import (
	"context"
	"testing"
	"time"
)

// A request that only reads (session lookup, GET /api/auth/me) must not wait for the
// writer connection: it runs on the reader pool. Holding the single writer connection
// here would deadlock the request if it still queued behind it.
func TestReadsDoNotNeedTheWriterConnection(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")

	conn, err := a.s.db.Conn(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()

	done := make(chan int, 1)
	go func() { st, _ := a.req(A, "GET", "/api/auth/me", nil); done <- st }()
	select {
	case st := <-done:
		if st != 200 {
			t.Fatalf("GET /api/auth/me = %d, want 200", st)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("GET /api/auth/me is blocked behind the writer connection")
	}
}

// Reading the state again with nothing changed must not write: derived snapshots are
// only stored when they differ from what is already stored.
func TestStateReadIsWriteFreeWhenNothingChanged(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"id": "", "type": "expense", "date": "2026-01-05", "amount": 50, "acc": "bca"})
	a.state(A) // first read stores the derived snapshots

	changes := func() (n int) {
		// the writer pool has exactly one connection, so this counts all committed writes
		if err := a.s.db.QueryRow(`SELECT total_changes()`).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	before := changes()
	a.state(A)
	a.state(A)
	if after := changes(); after != before {
		t.Fatalf("GET /api/v1/export wrote %d rows with no data change", after-before)
	}

	// a real change is picked up by the next read
	a.expect(201, A, "POST", "/api/transactions", map[string]any{"id": "", "type": "expense", "date": "2026-01-06", "amount": 25, "acc": "bca"})
	st := a.state(A)
	if len(st.Snapshots) == 0 {
		t.Fatal("no snapshots after a change")
	}
}
