package app

import (
	"fmt"
	"net/http"
	"testing"
)

// seedHeavy creates a user with 20,000 transactions.
func seedHeavy(b *testing.B) (*tc, *http.Client) {
	t := &testing.T{}
	a := newApp(t, 1_000_000)
	A := a.register("bench@example.com", "B")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank"})
	var id string
	a.s.db.QueryRow(`SELECT id FROM users LIMIT 1`).Scan(&id)
	tx, _ := a.s.db.Begin()
	for i := 0; i < 20000; i++ {
		tx.Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,itype,note) VALUES(?,?,?,?,?,?,?,?)`,
			id, fmt.Sprintf("t%d", i), "expense", fmt.Sprintf("2026-%02d-%02d", i%12+1, i%28+1), 1000+i, "bca", "", "makan siang")
	}
	tx.Commit()
	return a, A
}

// BenchmarkState measures GET /api/v1/export with 20,000 transactions.
func BenchmarkState(b *testing.B) {
	a, A := seedHeavy(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.req(A, "GET", "/api/v1/export", nil)
	}
}

// BenchmarkV1Page measures the first page of GET /api/v1/transactions with the same
// 20,000 transactions: the cost no longer depends on how much history there is.
func BenchmarkV1Page(b *testing.B) {
	a, A := seedHeavy(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.req(A, "GET", "/api/v1/transactions", nil)
	}
}

// BenchmarkV1Accounts measures GET /api/v1/accounts (balances computed in SQL).
func BenchmarkV1Accounts(b *testing.B) {
	a, A := seedHeavy(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.req(A, "GET", "/api/v1/accounts", nil)
	}
}

// BenchmarkV1Bootstrap measures GET /api/v1/bootstrap with the same 20,000 transactions:
// the data every screen needs, at a cost that does not grow with history (balances are one SQL aggregate).
func BenchmarkV1Bootstrap(b *testing.B) {
	a, A := seedHeavy(b)
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.req(A, "GET", "/api/v1/bootstrap", nil)
	}
}
