package main

import (
	"database/sql"
	"net/http"
	"strings"
)

// ---- goals ----

type Goal struct {
	ID       string  `json:"id"`
	Name     string  `json:"name"`
	Target   float64 `json:"target"`
	Deadline string  `json:"deadline"`
	Acc      string  `json:"acc"`
	Saved    float64 `json:"saved"`
	Note     string  `json:"note"`
}

// Catatan: goals.acc sengaja tanpa FK ke accounts (SET NULL pada FK komposit
// akan menulis NULL ke user_id). Integritas dijaga di validateGoal dan
// deleteAccount (mengosongkan acc); isolasi user tetap lewat filter user_id.
func validateGoal(q execer, uid string, g *Goal) error {
	if strings.TrimSpace(g.Name) == "" {
		return bad("goal name is required")
	}
	if !(g.Target > 0) {
		return bad("target must be > 0")
	}
	if g.Saved < 0 {
		return bad("saved cannot be negative")
	}
	if g.Deadline != "" && !validDate(g.Deadline) {
		return bad("deadline must be empty or in YYYY-MM-DD format")
	}
	if g.Acc != "" && !exists(q, uid, "accounts", g.Acc) {
		return bad("account not found")
	}
	return nil
}

func insertGoal(q execer, uid string, g Goal) error {
	_, err := q.Exec(`INSERT INTO goals(user_id,id,name,target,deadline,acc,saved,note) VALUES(?,?,?,?,?,?,?,?)`,
		uid, g.ID, g.Name, g.Target, g.Deadline, g.Acc, g.Saved, g.Note)
	return err
}

func updateGoal(q execer, uid string, g Goal) (bool, error) {
	r, err := q.Exec(`UPDATE goals SET name=?,target=?,deadline=?,acc=?,saved=?,note=? WHERE user_id=? AND id=?`,
		g.Name, g.Target, g.Deadline, g.Acc, g.Saved, g.Note, uid, g.ID)
	return affected(r, err)
}

func listGoals(q execer, uid string) ([]Goal, error) {
	rows, err := q.Query(`SELECT id,name,target,deadline,acc,saved,note FROM goals WHERE user_id=? ORDER BY rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Goal{}
	for rows.Next() {
		var g Goal
		if err := rows.Scan(&g.ID, &g.Name, &g.Target, &g.Deadline, &g.Acc, &g.Saved, &g.Note); err != nil {
			return nil, err
		}
		out = append(out, g)
	}
	return out, rows.Err()
}

// ---- snapshots ----

type Snapshot struct {
	Month  string  `json:"month"`
	Book   float64 `json:"book"`
	Actual float64 `json:"actual"`
	Cash   float64 `json:"cash"`
	Invest float64 `json:"invest"`
	Recv   float64 `json:"recv"`
}

func listSnapshots(q execer, uid string) ([]Snapshot, error) {
	rows, err := q.Query(`SELECT month,book,actual,cash,invest,recv FROM snapshots WHERE user_id=? ORDER BY month`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Snapshot{}
	for rows.Next() {
		var s Snapshot
		if err := rows.Scan(&s.Month, &s.Book, &s.Actual, &s.Cash, &s.Invest, &s.Recv); err != nil {
			return nil, err
		}
		out = append(out, s)
	}
	return out, rows.Err()
}

func txEffect(bal map[string]float64, t Tx) {
	switch t.Type {
	case "income":
		bal[t.Acc] += t.Amount
	case "expense":
		bal[t.Acc] -= t.Amount
	case "transfer":
		bal[t.Acc] -= t.Amount
		bal[t.To] += recvAmt(t)
	}
}

// loanRecv: sisa piutang (lent) dikurangi sisa hutang (borrowed) per tanggal end.
func loanRecv(loans []Loan, end string) float64 {
	r := 0.0
	for _, l := range loans {
		if l.Date > end {
			continue
		}
		rem := l.Amount
		for _, p := range l.Payments {
			if p.Date <= end {
				rem -= p.Amount
			}
		}
		if l.Dir == "borrowed" {
			rem = -rem
		}
		r += rem
	}
	return r
}

// makeSnapshot menjumlahkan kekayaan dalam mata uang dasar: fx mengubah saldo
// tiap akun dari mata uang akunnya (saham IDX selalu di akun IDR).
func makeSnapshot(month string, accs []Account, bal map[string]float64, book, market map[string]float64, recv float64, fx Fx, base string) Snapshot {
	sn := Snapshot{Month: month, Recv: recv, Book: recv, Actual: recv}
	for _, a := range accs {
		c := func(v float64) float64 { return fx.conv(v, a.Currency, base) }
		b := c(a.Opening + bal[a.ID])
		sn.Book += b + c(book[a.ID])
		sn.Actual += b + c(market[a.ID])
		switch a.Type {
		case "investment":
			sn.Invest += b + c(book[a.ID])
		default:
			sn.Cash += b
		}
	}
	return sn
}

// syncSnapshots mengisi snapshot bulan lampau yang belum ada (maks 36 bulan,
// INSERT OR IGNORE), meng-upsert snapshot bulan berjalan, lalu memuat ulang
// st.Snapshots. Harus dijalankan dalam transaksi.
func syncSnapshots(q execer, uid string, st *State) error {
	cur := today()[:7]
	base := userCurrency(q, uid)
	fx, err := loadFx(q, uid)
	if err != nil {
		return err
	}
	if len(st.Tx) > 0 {
		// tx sudah terurut menurut tanggal (listTx)
		first := st.Tx[0].Date[:7]
		if first < cur {
			bal := map[string]float64{}
			i := 0
			y, m := atoiMonth(first)
			for n := 0; n < 600; n++ {
				month := fmtMonth(y, m)
				if month >= cur {
					break
				}
				end := month + "-31"
				for i < len(st.Tx) && st.Tx[i].Date <= end {
					txEffect(bal, st.Tx[i])
					i++
				}
				if monthsBetween(month, cur) <= 36 {
					sn := makeSnapshot(month, st.Accounts, bal, holdingValue(st.InvEvents, nil, end, false), holdingValue(st.InvEvents, nil, end, false), loanRecv(st.Loans, end), fx, base)
					if _, err := q.Exec(`INSERT OR IGNORE INTO snapshots(user_id,month,book,actual,cash,invest,recv) VALUES(?,?,?,?,?,?,?)`,
						uid, month, sn.Book, sn.Actual, sn.Cash, sn.Invest, sn.Recv); err != nil {
						return err
					}
				}
				m++
				if m > 12 {
					m, y = 1, y+1
				}
			}
		}
	}
	bal := map[string]float64{}
	for _, t := range st.Tx {
		txEffect(bal, t)
	}
	sn := makeSnapshot(cur, st.Accounts, bal, holdingValue(st.InvEvents, nil, "9999-12-31", false), holdingValue(st.InvEvents, priceMap(st.InvPrices), "9999-12-31", true), loanRecv(st.Loans, "9999-12-31"), fx, base)
	if _, err := q.Exec(`INSERT INTO snapshots(user_id,month,book,actual,cash,invest,recv) VALUES(?,?,?,?,?,?,?)
		ON CONFLICT(user_id,month) DO UPDATE SET book=excluded.book,actual=excluded.actual,cash=excluded.cash,invest=excluded.invest,recv=excluded.recv`,
		uid, cur, sn.Book, sn.Actual, sn.Cash, sn.Invest, sn.Recv); err != nil {
		return err
	}
	st.Snapshots, err = listSnapshots(q, uid)
	return err
}

func atoiMonth(s string) (int, int) {
	y, m := 0, 0
	for _, c := range s[:4] {
		y = y*10 + int(c-'0')
	}
	for _, c := range s[5:7] {
		m = m*10 + int(c-'0')
	}
	return y, m
}

func fmtMonth(y, m int) string {
	d := []byte("0000-00")
	for i := 3; i >= 0; i-- {
		d[i] = byte('0' + y%10)
		y /= 10
	}
	d[5], d[6] = byte('0'+m/10), byte('0'+m%10)
	return string(d)
}

func monthsBetween(a, b string) int {
	ya, ma := atoiMonth(a)
	yb, mb := atoiMonth(b)
	return (yb-ya)*12 + mb - ma
}

// ---- adjust ----

func accountBalance(q execer, uid, id string) (float64, error) {
	var b float64
	err := q.QueryRow(`SELECT (SELECT opening FROM accounts WHERE user_id=?1 AND id=?2)
	 + COALESCE((SELECT SUM(CASE WHEN type='income' AND acc=?2 THEN amount
	     WHEN type='expense' AND acc=?2 THEN -amount
	     WHEN type='transfer' AND acc=?2 THEN -amount
	     WHEN type='transfer' AND to_acc=?2 THEN (CASE WHEN to_amt>0 THEN to_amt ELSE amount END) ELSE 0 END)
	   FROM transactions WHERE user_id=?1),0)`, uid, id).Scan(&b)
	return b, err
}

func (s *server) adjustAccount(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Balance *float64 `json:"balance"`
		Date    string   `json:"date"`
		Note    string   `json:"note"`
	}
	if !decode(w, r, &body) {
		return
	}
	if body.Balance == nil {
		writeErr(w, bad("balance is required"))
		return
	}
	if body.Date == "" {
		body.Date = today()
	}
	id := r.PathValue("id")
	var tx Tx
	adjusted := false
	err := s.inTx(func(q *sql.Tx) error {
		if !exists(q, uid(r), "accounts", id) {
			return &apiErr{404, "account not found"}
		}
		bal, err := accountBalance(q, uid(r), id)
		if err != nil {
			return err
		}
		diff := *body.Balance - bal
		// toleransi pembulatan floating point
		if diff > -0.005 && diff < 0.005 {
			return nil
		}
		tx = Tx{ID: newID(), Type: "income", Date: body.Date, Acc: id, Itype: "Penyesuaian", Note: body.Note}
		if diff < 0 {
			tx.Type = "expense"
			diff = -diff
		}
		tx.Amount = diff
		if tx.Note == "" {
			tx.Note = "Penyesuaian saldo"
		}
		if err := validateTx(q, uid(r), &tx); err != nil {
			return err
		}
		adjusted = true
		return insertTx(q, uid(r), tx)
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	if !adjusted {
		writeJSON(w, 200, map[string]any{"adjusted": false})
		return
	}
	writeJSON(w, 201, map[string]any{"adjusted": true, "tx": tx})
}

// ---- bulk ----

func (s *server) bulkTx(w http.ResponseWriter, r *http.Request) {
	var items []Tx
	if !decode(w, r, &items) {
		return
	}
	if len(items) > 5000 {
		writeErr(w, bad("at most 5000 transactions per request"))
		return
	}
	err := s.inTx(func(q *sql.Tx) error {
		for i, t := range items {
			t.ID = newID()
			if err := validateTxManual(q, uid(r), &t); err != nil {
				return bad("row %d: %s", i+1, err.Error())
			}
			if err := insertTx(q, uid(r), t); err != nil {
				return bad("row %d: %s", i+1, err.Error())
			}
		}
		return nil
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, map[string]int{"created": len(items)})
}

// ---- gzip untuk GET /api/state ----

func priceMap(ps []InvPrice) map[string]float64 {
	m := make(map[string]float64, len(ps))
	for _, p := range ps {
		m[p.Ticker] = p.Price
	}
	return m
}
