package main

import (
	"fmt"
	"testing"
)

// BenchmarkState mengukur GET /api/state dengan 20.000 transaksi.
func BenchmarkState(b *testing.B) {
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
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		a.req(A, "GET", "/api/state", nil)
	}
}
