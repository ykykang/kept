package app

import (
	"context"
	"encoding/json"
	"kept/internal/platform/database"
	"reflect"
	"strings"
	"testing"
	"time"

	lendingapp "kept/internal/lending/app"
)

func balances(st State) map[string]float64 {
	bal := map[string]float64{}
	for _, a := range st.Accounts {
		bal[a.ID] = a.Opening
	}
	for _, t := range st.Tx {
		txEffect(bal, t)
	}
	return bal
}

func parseLoan(t *testing.T, b string) lendingapp.LoanView {
	t.Helper()
	var l lendingapp.LoanView
	if err := json.Unmarshal([]byte(b), &l); err != nil {
		t.Fatal(err)
	}
	return l
}

func findLoan(st State, id string) *lendingapp.LoanView {
	for i := range st.Loans {
		if st.Loans[i].ID == id {
			return &st.Loans[i]
		}
	}
	return nil
}

func TestLoansCRUDAndTx(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("l1@example.com", "A")
	B := a.register("l2@example.com", "B")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, B, "POST", "/api/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 0})

	// validation
	for _, bad := range []map[string]any{
		{"person": " ", "dir": "lent", "amount": 10},
		{"person": strings.Repeat("x", 81), "dir": "lent", "amount": 10},
		{"person": "Budi", "dir": "x", "amount": 10},
		{"person": "Budi", "dir": "lent", "amount": 0},
		{"person": "Budi", "dir": "lent", "amount": 10, "date": "2026-02-01", "due": "2026-01-01"},
		{"person": "Budi", "dir": "lent", "amount": 10, "due": "bukan"},
		{"person": "Budi", "dir": "lent", "amount": 10, "acc": "tidakada"},
	} {
		a.expect(400, A, "POST", "/api/loans", bad)
	}

	// lent with an account: expense from bca
	l := parseLoan(t, a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l1", "person": " Budi ", "dir": "lent", "amount": 300, "date": "2026-01-10", "due": "2026-02-10", "acc": "bca"}))
	if l.Person != "Budi" || l.Paid != 0 || l.Payments == nil {
		t.Fatalf("loan: %+v", l)
	}
	a.expect(409, A, "POST", "/api/loans", map[string]any{"id": "l1", "person": "X", "dir": "lent", "amount": 1})
	st := a.state(A)
	if bal := balances(st)["bca"]; bal != 700 {
		t.Fatalf("balance after lent: %v", bal)
	}
	var ltx *Tx
	for i := range st.Tx {
		if st.Tx[i].Itype == "Pinjaman" {
			ltx = &st.Tx[i]
		}
	}
	if ltx == nil || ltx.Type != "expense" || ltx.Acc != "bca" || ltx.Note != "Pinjaman ke Budi" || ltx.Date != "2026-01-10" || ltx.Cat != "" {
		t.Fatalf("tx lent: %+v", ltx)
	}
	if raw := a.expect(200, A, "GET", "/api/v1/export", nil); strings.Contains(raw, "tx_id") || strings.Contains(raw, "txId") {
		t.Fatal("tx_id bocor")
	}

	// borrowed with an account: income to bca
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l2", "person": "Ani", "dir": "borrowed", "amount": 500, "date": "2026-01-20", "acc": "bca"})
	// without an account: no tx
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l3", "person": "Cici", "dir": "borrowed", "amount": 50, "date": "2026-03-01"})
	st = a.state(A)
	if bal := balances(st)["bca"]; bal != 1200 || len(st.Tx) != 2 {
		t.Fatalf("balance/tx: %v %d", bal, len(st.Tx))
	}
	if len(st.Loans) != 3 || st.Loans[0].ID != "l3" || st.Loans[2].ID != "l1" {
		t.Fatalf("urutan: %+v", st.Loans)
	}

	// isolation
	if len(a.state(B).Loans) != 0 {
		t.Fatal("loan bocor")
	}
	a.expect(404, B, "PUT", "/api/loans/l1", map[string]any{"person": "Z", "amount": 5})
	a.expect(404, B, "DELETE", "/api/loans/l1", nil)
	a.expect(404, B, "POST", "/api/loans/l1/payments", map[string]any{"amount": 1})
	a.expect(404, B, "DELETE", "/api/loans/l1/payments/x", nil)
	a.expect(400, B, "POST", "/api/loans", map[string]any{"person": "Z", "dir": "lent", "amount": 5, "acc": "bca2"})

	// payments
	a.expect(400, A, "POST", "/api/loans/l1/payments", map[string]any{"amount": 0})
	if b := a.expect(400, A, "POST", "/api/loans/l1/payments", map[string]any{"amount": 301}); !strings.Contains(b, "exceeds remaining") {
		t.Fatal(b)
	}
	p := parseLoan(t, a.expect(201, A, "POST", "/api/loans/l1/payments", map[string]any{"id": "p1", "amount": 100, "date": "2026-01-15", "acc": "bca"}))
	if p.Paid != 100 || len(p.Payments) != 1 || p.Payments[0].ID != "p1" {
		t.Fatalf("payment: %+v", p)
	}
	a.expect(409, A, "POST", "/api/loans/l1/payments", map[string]any{"id": "p1", "amount": 1})
	st = a.state(A)
	if bal := balances(st)["bca"]; bal != 1300 {
		t.Fatalf("balance after payment: %v", bal)
	}
	var ptx *Tx
	for i := range st.Tx {
		if st.Tx[i].Note == "Pembayaran dari Budi" {
			ptx = &st.Tx[i]
		}
	}
	if ptx == nil || ptx.Type != "income" || ptx.Itype != "Pinjaman" {
		t.Fatalf("tx payment: %+v", ptx)
	}
	// borrowed: pay -> expense
	a.expect(201, A, "POST", "/api/loans/l2/payments", map[string]any{"amount": 200, "acc": "bca"})
	if bal := balances(a.state(A))["bca"]; bal != 1100 {
		t.Fatalf("balance after paying a debt: %v", bal)
	}
	a.expect(400, A, "POST", "/api/loans/l1/payments", map[string]any{"amount": 201}) // 200 remaining

	// PUT: dir cannot change, amount < paid is rejected
	a.expect(400, A, "PUT", "/api/loans/l1", map[string]any{"person": "Budi", "dir": "borrowed", "amount": 300})
	a.expect(400, A, "PUT", "/api/loans/l1", map[string]any{"person": "Budi", "amount": 99, "date": "2026-01-10", "acc": "bca"})
	l = parseLoan(t, a.expect(200, A, "PUT", "/api/loans/l1", map[string]any{"person": "Budi S", "dir": "lent", "amount": 400, "date": "2026-01-11", "acc": "bca", "note": "n"}))
	if l.Amount != 400 || l.Paid != 100 || l.Note != "n" {
		t.Fatalf("put: %+v", l)
	}
	st = a.state(A)
	if bal := balances(st)["bca"]; bal != 1000 { // 1000-400+100+500-200
		t.Fatalf("balance after put: %v", bal)
	}
	for _, x := range st.Tx {
		if x.Itype == "Pinjaman" && x.Type == "expense" && x.Note == "Pinjaman ke Budi S" && (x.Amount != 400 || x.Date != "2026-01-11") {
			t.Fatalf("tx did not follow: %+v", x)
		}
	}
	// acc -> '' deletes the tx; '' -> account creates a tx
	a.expect(200, A, "PUT", "/api/loans/l1", map[string]any{"person": "Budi S", "amount": 400, "acc": ""})
	if n := len(a.state(A).Tx); n != 3 {
		t.Fatalf("tx after acc was cleared: %d", n)
	}
	a.expect(200, A, "PUT", "/api/loans/l3", map[string]any{"person": "Cici", "amount": 50, "acc": "bca"})
	st = a.state(A)
	if n := len(st.Tx); n != 4 || balances(st)["bca"] != 1450 {
		t.Fatalf("tx created when acc was set: %d %v", n, balances(st)["bca"])
	}

	// deleting a payment deletes its tx
	a.expect(404, A, "DELETE", "/api/loans/l1/payments/nope", nil)
	a.expect(204, A, "DELETE", "/api/loans/l1/payments/p1", nil)
	st = a.state(A)
	if len(findLoan(st, "l1").Payments) != 0 || len(st.Tx) != 3 {
		t.Fatalf("hapus payment: %+v %d", st.Loans, len(st.Tx))
	}

	// deleting a loan cleans up all related tx
	a.expect(201, A, "POST", "/api/loans/l2/payments", map[string]any{"amount": 10, "acc": "bca"})
	a.expect(204, A, "DELETE", "/api/loans/l2", nil)
	st = a.state(A)
	if findLoan(st, "l2") != nil {
		t.Fatal("loan was not deleted")
	}
	for _, x := range st.Tx {
		if strings.Contains(x.Note, "Ani") {
			t.Fatalf("leftover tx: %+v", x)
		}
	}
	var n int
	a.s.db.QueryRow(`SELECT COUNT(*) FROM loan_payments WHERE loan_id='l2'`).Scan(&n)
	if n != 0 {
		t.Fatal("payments tersisa")
	}
}

func TestPinjamanManualRejected(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("pj@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	tx := map[string]any{"type": "income", "date": "2026-01-01", "amount": 5, "acc": "x", "itype": "Pinjaman"}
	a.expect(400, A, "POST", "/api/transactions", tx)
	a.expect(400, A, "POST", "/api/transactions/bulk", []any{tx})
	tx["itype"] = "Lainnya"
	tx["id"] = "t1"
	a.expect(201, A, "POST", "/api/transactions", tx)
	tx["itype"] = "Pinjaman"
	a.expect(400, A, "PUT", "/api/transactions/t1", tx)
	a.expect(400, A, "PUT", "/api/income-types", []string{"Gaji", "pinjaman"})
	a.expect(400, A, "PUT", "/api/income-types", []string{"Penyesuaian"})
	a.expect(200, A, "PUT", "/api/income-types", []string{"Gaji"})
	// import may carry Pinjaman
	a.expect(200, A, "POST", "/api/v1/imports", State{
		Accounts: []Account{{ID: "x", Name: "X", Type: "bank"}},
		Tx:       []Tx{{ID: "t", Type: "income", Date: "2026-01-01", Amount: 5, Acc: "x", Itype: "Pinjaman"}},
	})
	// a new receivable account is rejected
	if b := a.expect(400, A, "POST", "/api/accounts", map[string]any{"name": "P", "type": "receivable"}); !strings.Contains(b, "Loans menu") {
		t.Fatal(b)
	}
	a.expect(400, A, "PUT", "/api/accounts/x", map[string]any{"name": "P", "type": "receivable"})
}

func TestSnapshotRecvFromLoans(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("sr@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/loans", map[string]any{"person": "P", "dir": "lent", "amount": 300, "acc": "x"})
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "b", "person": "Q", "dir": "borrowed", "amount": 100})
	a.expect(201, A, "POST", "/api/loans/b/payments", map[string]any{"amount": 40})
	st := a.state(A)
	last := st.Snapshots[len(st.Snapshots)-1]
	// cash 700, recv = 300 - (100-40) = 240
	if last.Cash != 700 || last.Recv != 240 || last.Book != 940 || last.Actual != 940 {
		t.Fatalf("snapshot: %+v", last)
	}
}

func TestMigrateReceivable(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("mg@example.com", "A")
	B := a.register("mg2@example.com", "B")
	uidA := ""
	a.s.db.QueryRow(`SELECT id FROM users WHERE email='mg@example.com'`).Scan(&uidA)
	db := a.s.db
	exec := func(q string, args ...any) {
		t.Helper()
		if _, err := db.Exec(q, args...); err != nil {
			t.Fatal(err)
		}
	}
	for _, u := range []string{uidA} {
		exec(`INSERT INTO accounts(user_id,id,name,type,opening) VALUES(?,?,?,?,?)`, u, "bca", "BCA", "bank", 1000)
		exec(`INSERT INTO accounts(user_id,id,name,type,opening) VALUES(?,?,?,?,?)`, u, "cash", "Tunai", "cash", 50)
		exec(`INSERT INTO accounts(user_id,id,name,type,opening,due,note) VALUES(?,?,?,?,?,?,?)`, u, "rec", "Budi", "receivable", 100, "2026-05-01", "catatan")
		exec(`INSERT INTO accounts(user_id,id,name,type,opening) VALUES(?,?,?,?,?)`, u, "rec2", "Kosong", "receivable", 0)
		exec(`INSERT INTO goals(user_id,id,name,target,acc) VALUES(?,?,?,?,?)`, u, "g", "G", 10, "rec")
		for _, x := range [][]any{
			{"t1", "transfer", "2026-01-05", 300, "bca", "rec", "kasih"},
			{"t2", "transfer", "2026-01-06", 200, "cash", "rec", ""},
			{"t3", "transfer", "2026-02-01", 150, "rec", "bca", "cicilan"},
			{"t4", "transfer", "2026-02-02", 50, "rec", "cash", ""},
			{"t5", "income", "2026-02-03", 5, "bca", nil, ""},
		} {
			exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,to_acc,note) VALUES(?,?,?,?,?,?,?,?)`, uidA, x[0], x[1], x[2], x[3], x[4], x[5], x[6])
		}
	}
	// tx directly on the receivable account + recurring that points at R
	exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,note) VALUES(?,?,?,?,?,?,?)`, uidA, "t6", "income", "2026-03-01", 20, "rec", "bunga")
	exec(`INSERT INTO recurring(user_id,id,type,amount,acc,to_acc,freq,next) VALUES(?,?,?,?,?,?,?,?)`, uidA, "r1", "transfer", 1, "bca", "rec", "monthly", "2099-01-01")

	before := map[string]float64{}
	{
		st, _ := a.s.loadState(context.Background(), uidA)
		for k, v := range balances(*st) {
			before[k] = v
		}
	}
	if err := database.MigrateReceivables(db); err != nil {
		t.Fatal(err)
	}
	if err := database.MigrateReceivables(db); err != nil { // idempotent
		t.Fatal(err)
	}
	st, _ := a.s.loadState(context.Background(), uidA)
	after := balances(*st)
	for _, id := range []string{"bca", "cash"} {
		if before[id] != after[id] {
			t.Fatalf("balance of %s changed: %v -> %v", id, before[id], after[id])
		}
	}
	if len(st.Accounts) != 2 {
		t.Fatalf("receivable account remains: %+v", st.Accounts)
	}
	if st.Goals[0].Acc != "" || len(st.Recurring) != 0 {
		t.Fatalf("goal/recurring: %+v %+v", st.Goals, st.Recurring)
	}
	if len(st.Loans) != 1 {
		t.Fatalf("loans: %+v", st.Loans)
	}
	l := st.Loans[0]
	// amount = opening 100 + in 500 + income langsung 20 = 620; paid 200
	if l.Person != "Budi" || l.Dir != "lent" || l.Amount != 620 || l.Paid != 200 || l.Due != "2026-05-01" || l.Note != "catatan" || l.Date != "2026-01-05" || len(l.Payments) != 2 {
		t.Fatalf("loan: %+v", l)
	}
	if l.Payments[0].Account != "bca" || l.Payments[0].Amount != 150 || l.Payments[1].Account != "cash" {
		t.Fatalf("payments: %+v", l.Payments)
	}
	byID := map[string]Tx{}
	for _, x := range st.Tx {
		byID[x.ID] = x
	}
	if x := byID["t1"]; x.Type != "expense" || x.Itype != "Pinjaman" || x.Acc != "bca" || x.Note != "kasih" || x.To != "" {
		t.Fatalf("t1: %+v", x)
	}
	if x := byID["t2"]; x.Note != "Pinjaman ke Budi" {
		t.Fatalf("t2: %+v", x)
	}
	if x := byID["t3"]; x.Type != "income" || x.Acc != "bca" || x.Itype != "Pinjaman" {
		t.Fatalf("t3: %+v", x)
	}
	if _, ok := byID["t6"]; ok {
		t.Fatal("tx directly on the receivable was not deleted")
	}
	// delete loan -> the tx related to payments disappears (linked); an incoming tx with amount >1 is not linked
	a.expect(204, A, "DELETE", "/api/loans/"+l.ID, nil)
	if _, ok := func() (Tx, bool) {
		s := a.state(A)
		for _, x := range s.Tx {
			if x.ID == "t3" {
				return x, true
			}
		}
		return Tx{}, false
	}(); ok {
		t.Fatal("payment tx was not deleted")
	}
	_ = B
}

func TestMigrateReceivableSingleLinked(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("mg3@example.com", "A")
	u := ""
	a.s.db.QueryRow(`SELECT id FROM users`).Scan(&u)
	db := a.s.db
	db.Exec(`INSERT INTO accounts(user_id,id,name,type,opening) VALUES(?,'b','B','bank',100),(?,'r','R','receivable',0)`, u, u)
	db.Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,to_acc) VALUES(?,'t','transfer','2026-01-01',60,'b','r')`, u)
	db.Exec(`INSERT INTO transactions(user_id,id,type,date,amount,acc,to_acc) VALUES(?,'t2','transfer','2026-01-02',80,'r','b')`, u)
	if err := database.MigrateReceivables(db); err != nil {
		t.Fatal(err)
	}
	st := a.state(A)
	l := st.Loans[0]
	// payments (80) > amount (60) -> amount is raised
	if l.Amount != 80 || l.Paid != 80 || l.Account != "" {
		t.Fatalf("%+v", l)
	}
	if balances(st)["b"] != 120 {
		t.Fatal(balances(st))
	}
	// state import with a receivable account is converted
	in := State{
		Accounts: []Account{{ID: "b", Name: "B", Type: "bank", Opening: 10}, {ID: "r", Name: "Siti", Type: "receivable", Opening: 25}},
		Tx:       []Tx{{ID: "x", Type: "transfer", Date: "2026-01-01", Amount: 5, Acc: "b", To: "r"}},
	}
	a.expect(200, A, "POST", "/api/v1/imports", in)
	st = a.state(A)
	if len(st.Accounts) != 1 || len(st.Loans) != 1 || st.Loans[0].Person != "Siti" || st.Loans[0].Amount != 30 || balances(st)["b"] != 5 {
		t.Fatalf("impor receivable: %+v", st)
	}
}

func TestLoansStateRoundtrip(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("rtl@example.com", "A")
	a.expect(201, A, "POST", "/api/accounts", map[string]any{"id": "x", "name": "X", "type": "bank", "opening": 100})
	a.expect(201, A, "POST", "/api/loans", map[string]any{"id": "l", "person": "P", "dir": "lent", "amount": 50, "date": "2026-01-01", "due": "2026-02-01", "acc": "x", "note": "n"})
	a.expect(201, A, "POST", "/api/loans/l/payments", map[string]any{"id": "p", "amount": 20, "date": "2026-01-05", "acc": "x", "note": "pn"})
	st := a.state(A)
	nTx := len(st.Tx)
	a.expect(200, A, "POST", "/api/v1/imports", st)
	st2 := a.state(A)
	if len(st2.Tx) != nTx { // no duplicate tx
		t.Fatalf("tx ganda: %d vs %d", len(st2.Tx), nTx)
	}
	if !reflect.DeepEqual(st.Loans, st2.Loans) {
		t.Fatalf("loans beda:\n%+v\n%+v", st.Loans, st2.Loans)
	}
	// tx_id is empty after import
	var cnt int
	a.s.db.QueryRow(`SELECT COUNT(*) FROM loans WHERE tx_id<>''`).Scan(&cnt)
	if cnt != 0 {
		t.Fatal("tx_id was not cleared")
	}
	// payments exceeding amount are rejected
	bad := st
	bad.Loans = []lendingapp.LoanView{{ID: "z", Person: "Z", Dir: "lent", Amount: 5, Date: "2026-01-01", Payments: []lendingapp.PaymentView{{ID: "q", Date: "2026-01-02", Amount: 6}}}}
	a.expect(400, A, "POST", "/api/v1/imports", bad)
	if len(a.state(A).Loans) != 1 {
		t.Fatal("rollback impor gagal")
	}
	// deleting a user cleans up loans
	a.expect(204, A, "DELETE", "/api/auth/account", map[string]any{"password": "password123"})
	a.s.db.QueryRow(`SELECT COUNT(*) FROM loans`).Scan(&cnt)
	if cnt != 0 {
		t.Fatal("loans tersisa")
	}
}

func TestCollectReminders(t *testing.T) {
	a := newApp(t, 1000)
	a.register("rm@example.com", "A")
	u := ""
	a.s.db.QueryRow(`SELECT id FROM users`).Scan(&u)
	db := a.s.db
	ins := func(id, person, dir string, amt float64, due string) {
		t.Helper()
		if _, err := db.Exec(`INSERT INTO loans(user_id,id,person,dir,amount,date,due) VALUES(?,?,?,?,?,'2026-01-01',?)`, u, id, person, dir, amt, due); err != nil {
			t.Fatal(err)
		}
	}
	if m, err := a.s.telegram.Reminder(context.Background(), u, "2026-06-10"); err != nil || m != "" {
		t.Fatalf("kosong: %q %v", m, err)
	}
	ins("a", "Budi", "lent", 1000, "2026-06-10")
	ins("b", "Ani", "borrowed", 2500, "2026-06-11")
	ins("c", "Cici", "lent", 300, "2026-06-01")
	ins("d", "Lunas", "lent", 100, "2026-06-10")
	ins("e", "Jauh", "lent", 100, "2026-06-20")
	ins("f", "TanpaDue", "lent", 100, "")
	db.Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount) VALUES(?,?,?,?,?)`, u, "p", "d", "2026-02-01", 100)
	db.Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount) VALUES(?,?,?,?,?)`, u, "p2", "c", "2026-02-01", 100)
	db.Exec(`INSERT INTO accounts(user_id,id,name,type) VALUES(?,'x','X','bank')`, u)
	db.Exec(`INSERT INTO recurring(user_id,id,type,amount,acc,note,freq,next,active) VALUES(?,'r1','expense',50000,'x','Listrik','monthly','2026-06-11',1)`, u)
	db.Exec(`INSERT INTO recurring(user_id,id,type,amount,acc,note,freq,next,active) VALUES(?,'r2','expense',1,'x','NonAktif','monthly','2026-06-10',0)`, u)
	db.Exec(`INSERT INTO recurring(user_id,id,type,amount,acc,note,freq,next,active) VALUES(?,'r3','expense',1,'x','Jauh','monthly','2026-06-15',1)`, u)
	m, err := a.s.telegram.Reminder(context.Background(), u, "2026-06-10")
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{
		"Tagih Budi Rp1.000 (jatuh tempo 2026-06-10)",
		"Bayar hutang ke Ani Rp2.500",
		"Tagih Cici Rp200 (jatuh tempo 2026-06-01)",
		"Terlewat", "hari ini", "besok", "Listrik Rp50.000 (besok)",
	} {
		if !strings.Contains(m, want) {
			t.Fatalf("does not contain %q:\n%s", want, m)
		}
	}
	for _, no := range []string{"Lunas", "Jauh", "TanpaDue", "NonAktif"} {
		if strings.Contains(m, no) {
			t.Fatalf("should not contain %q:\n%s", no, m)
		}
	}
}

func TestRemindersTickDedupe(t *testing.T) {
	a := newApp(t, 1000)
	sent, mu := mockTelegram(t, a)
	a.register("rt1@example.com", "A")
	a.register("rt2@example.com", "B")
	rows, _ := a.s.db.Query(`SELECT id FROM users ORDER BY email`)
	var us []string
	for rows.Next() {
		var u string
		rows.Scan(&u)
		us = append(us, u)
	}
	rows.Close()
	db := a.s.db
	db.Exec(`INSERT INTO telegram_links(user_id,chat_id) VALUES(?,?)`, us[0], "111")
	db.Exec(`INSERT INTO telegram_links(user_id,chat_id) VALUES(?,?)`, us[1], "222")
	loc, _ := time.LoadLocation("Asia/Jakarta")
	day := time.Date(2026, 6, 10, 0, 0, 0, 0, loc)
	db.Exec(`INSERT INTO loans(user_id,id,person,dir,amount,date,due) VALUES(?,'a','Budi','lent',100,'2026-01-01','2026-06-10')`, us[0])
	// user 2 has no content -> not sent

	if n := a.s.telegram.RemindersTick(context.Background(), day.Add(7*time.Hour), loc); n != 0 { // 07:00 local
		t.Fatalf("terlalu pagi: %d", n)
	}
	if n := a.s.telegram.RemindersTick(context.Background(), day.Add(8*time.Hour), loc); n != 1 {
		t.Fatalf("kirim: %d", n)
	}
	if n := a.s.telegram.RemindersTick(context.Background(), day.Add(9*time.Hour), loc); n != 0 { // dedupe
		t.Fatalf("dedupe: %d", n)
	}
	mu.Lock()
	if len(*sent) != 1 || (*sent)[0].chat != "111" || !strings.Contains((*sent)[0].text, "Tagih Budi") {
		t.Fatalf("sent: %+v", *sent)
	}
	mu.Unlock()
	// next day: overdue loan -> sent again
	if n := a.s.telegram.RemindersTick(context.Background(), day.AddDate(0, 0, 1).Add(10*time.Hour), loc); n != 1 {
		t.Fatalf("hari berikutnya: %d", n)
	}
}
