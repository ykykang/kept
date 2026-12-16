package main

import (
	"database/sql"
	"net/http"
	"strings"
	"unicode/utf8"
)

// Modul Hutang & Piutang: terpisah dari akun. Transaksi terkait (itype
// 'Pinjaman') hanya dibuat/diubah/dihapus oleh modul ini; tx_id tidak diekspos.

type Payment struct {
	ID     string  `json:"id"`
	Date   string  `json:"date"`
	Amount float64 `json:"amount"`
	Acc    string  `json:"acc"`
	Note   string  `json:"note"`
	TxID   string  `json:"-"`
}

type Loan struct {
	ID       string    `json:"id"`
	Person   string    `json:"person"`
	Dir      string    `json:"dir"` // lent (piutang) | borrowed (hutang)
	Amount   float64   `json:"amount"`
	Date     string    `json:"date"`
	Due      string    `json:"due"`
	Note     string    `json:"note"`
	Acc      string    `json:"acc"`
	Paid     float64   `json:"paid"`
	Payments []Payment `json:"payments"`
	TxID     string    `json:"-"`
}

const loanEps = 0.005

// ---- query ----

// queryLoans memuat loan (urut date desc) beserta payments (urut date asc).
// id kosong = semua.
func queryLoans(q execer, uid, id string) ([]Loan, error) {
	sqlQ := `SELECT id,person,dir,amount,date,due,note,acc,tx_id FROM loans WHERE user_id=?`
	args := []any{uid}
	if id != "" {
		sqlQ += ` AND id=?`
		args = append(args, id)
	}
	rows, err := q.Query(sqlQ+` ORDER BY date DESC, rowid DESC`, args...)
	if err != nil {
		return nil, err
	}
	out := []Loan{}
	for rows.Next() {
		var l Loan
		if err := rows.Scan(&l.ID, &l.Person, &l.Dir, &l.Amount, &l.Date, &l.Due, &l.Note, &l.Acc, &l.TxID); err != nil {
			rows.Close()
			return nil, err
		}
		l.Payments = []Payment{}
		out = append(out, l)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return nil, err
	}
	idx := map[string]int{}
	for i, l := range out {
		idx[l.ID] = i
	}
	prow, err := q.Query(`SELECT loan_id,id,date,amount,acc,note,tx_id FROM loan_payments WHERE user_id=? ORDER BY date, rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer prow.Close()
	for prow.Next() {
		var lid string
		var p Payment
		if err := prow.Scan(&lid, &p.ID, &p.Date, &p.Amount, &p.Acc, &p.Note, &p.TxID); err != nil {
			return nil, err
		}
		if i, ok := idx[lid]; ok {
			out[i].Payments = append(out[i].Payments, p)
			out[i].Paid += p.Amount
		}
	}
	return out, prow.Err()
}

func listLoans(q execer, uid string) ([]Loan, error) { return queryLoans(q, uid, "") }

func getLoan(q execer, uid, id string) (*Loan, error) {
	ls, err := queryLoans(q, uid, id)
	if err != nil {
		return nil, err
	}
	if len(ls) == 0 {
		return nil, &apiErr{404, "loan not found"}
	}
	return &ls[0], nil
}

// ---- validasi ----

func cleanLoan(q execer, uid string, l *Loan, strict bool) error {
	l.Person = strings.TrimSpace(l.Person)
	if l.Person == "" {
		return bad("person is required")
	}
	if utf8.RuneCountInString(l.Person) > 80 {
		return bad("person must be at most 80 characters")
	}
	if l.Dir != "lent" && l.Dir != "borrowed" {
		return bad("dir must be lent or borrowed")
	}
	if !(l.Amount > 0) {
		return bad("amount must be > 0")
	}
	if l.Date == "" {
		l.Date = today()
	}
	if !validDate(l.Date) {
		return bad("date must be in YYYY-MM-DD format")
	}
	if l.Due != "" {
		if !validDate(l.Due) {
			return bad("due must be empty or in YYYY-MM-DD format")
		}
		if strict && l.Due < l.Date {
			return bad("due cannot be before date")
		}
	}
	if utf8.RuneCountInString(l.Note) > 500 {
		return bad("note must be at most 500 characters")
	}
	if l.Acc != "" && !exists(q, uid, "accounts", l.Acc) {
		if strict {
			return bad("account not found")
		}
		l.Acc = ""
	}
	return nil
}

// ---- transaksi terkait ----

func loanTxType(dir string) string { // saat pinjaman dibuat
	if dir == "lent" {
		return "expense"
	}
	return "income"
}

func payTxType(dir string) string { // saat pembayaran
	if dir == "lent" {
		return "income"
	}
	return "expense"
}

func loanNote(dir, person string) string {
	if dir == "lent" {
		return "Pinjaman ke " + person
	}
	return "Pinjaman dari " + person
}

func payNote(dir, person string) string {
	if dir == "lent" {
		return "Pembayaran dari " + person
	}
	return "Bayar hutang ke " + person
}

// loanTxAmt: jumlah pinjaman/cicilan selalu dalam mata uang dasar; transaksi di
// akun bermata uang lain dicatat setara dalam mata uang akun itu.
func loanTxAmt(q execer, uid, acc string, amount float64) float64 {
	ac := accCurrency(q, uid, acc)
	base := userCurrency(q, uid)
	if ac == base {
		return amount
	}
	fx, err := loadFx(q, uid)
	if err != nil {
		return amount
	}
	return fx.conv(amount, base, ac)
}

func insertLoanTx(q execer, uid, id, typ, date string, amount float64, acc, note string) error {
	amount = loanTxAmt(q, uid, acc, amount)
	t := Tx{ID: id, Type: typ, Date: date, Amount: amount, Acc: acc, Itype: itypeLoan, Note: note}
	if err := validateTx(q, uid, &t); err != nil {
		return err
	}
	return insertTx(q, uid, t)
}

func deleteTxByID(q execer, uid, id string) error {
	if id == "" {
		return nil
	}
	_, err := q.Exec(`DELETE FROM transactions WHERE user_id=? AND id=?`, uid, id)
	return err
}

// ---- handler ----

func (s *server) registerLoans(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/loans", s.createLoan)
	mux.HandleFunc("PUT /api/loans/{id}", s.updateLoan)
	mux.HandleFunc("DELETE /api/loans/{id}", s.deleteLoan)
	mux.HandleFunc("POST /api/loans/{id}/payments", s.addPayment)
	mux.HandleFunc("DELETE /api/loans/{id}/payments/{pid}", s.deletePayment)
}

func isUnique(err error) bool { return err != nil && strings.Contains(err.Error(), "UNIQUE") }

func (s *server) createLoan(w http.ResponseWriter, r *http.Request) {
	var l Loan
	if !decode(w, r, &l) {
		return
	}
	if l.ID == "" {
		l.ID = newID()
	}
	var out *Loan
	err := s.inTx(func(q *sql.Tx) error {
		u := uid(r)
		if err := cleanLoan(q, u, &l, true); err != nil {
			return err
		}
		l.TxID = ""
		if l.Acc != "" {
			l.TxID = newID()
		}
		if _, err := q.Exec(`INSERT INTO loans(user_id,id,person,dir,amount,date,due,note,acc,tx_id) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			u, l.ID, l.Person, l.Dir, l.Amount, l.Date, l.Due, l.Note, l.Acc, l.TxID); err != nil {
			if isUnique(err) {
				return &apiErr{409, "id already exists"}
			}
			return err
		}
		if l.Acc != "" {
			if err := insertLoanTx(q, u, l.TxID, loanTxType(l.Dir), l.Date, l.Amount, l.Acc, loanNote(l.Dir, l.Person)); err != nil {
				return err
			}
		}
		var err error
		out, err = getLoan(q, u, l.ID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *server) updateLoan(w http.ResponseWriter, r *http.Request) {
	var in Loan
	if !decode(w, r, &in) {
		return
	}
	var out *Loan
	err := s.inTx(func(q *sql.Tx) error {
		u := uid(r)
		old, err := getLoan(q, u, r.PathValue("id"))
		if err != nil {
			return err
		}
		if in.Dir != "" && in.Dir != old.Dir {
			return bad("dir cannot be changed")
		}
		in.ID, in.Dir = old.ID, old.Dir
		if in.Date == "" {
			in.Date = old.Date
		}
		if err := cleanLoan(q, u, &in, true); err != nil {
			return err
		}
		if in.Amount < old.Paid-loanEps {
			return bad("amount cannot be less than what is already paid (%s)", rupiah(old.Paid))
		}
		txID := old.TxID
		note := loanNote(old.Dir, in.Person)
		switch {
		case in.Acc == "":
			if err := deleteTxByID(q, u, txID); err != nil {
				return err
			}
			txID = ""
		case txID != "":
			res, err := q.Exec(`UPDATE transactions SET amount=?,date=?,acc=?,note=? WHERE user_id=? AND id=?`,
				loanTxAmt(q, u, in.Acc, in.Amount), in.Date, in.Acc, note, u, txID)
			ok, err := affected(res, err)
			if err != nil {
				return err
			}
			if !ok { // tx terkait sudah dihapus manual: buat ulang
				if err := insertLoanTx(q, u, txID, loanTxType(old.Dir), in.Date, in.Amount, in.Acc, note); err != nil {
					return err
				}
			}
		default:
			txID = newID()
			if err := insertLoanTx(q, u, txID, loanTxType(old.Dir), in.Date, in.Amount, in.Acc, note); err != nil {
				return err
			}
		}
		if _, err := q.Exec(`UPDATE loans SET person=?,amount=?,date=?,due=?,note=?,acc=?,tx_id=? WHERE user_id=? AND id=?`,
			in.Person, in.Amount, in.Date, in.Due, in.Note, in.Acc, txID, u, old.ID); err != nil {
			return err
		}
		out, err = getLoan(q, u, old.ID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, out)
}

func (s *server) deleteLoan(w http.ResponseWriter, r *http.Request) {
	err := s.inTx(func(q *sql.Tx) error {
		u := uid(r)
		l, err := getLoan(q, u, r.PathValue("id"))
		if err != nil {
			return err
		}
		if err := deleteTxByID(q, u, l.TxID); err != nil {
			return err
		}
		for _, p := range l.Payments {
			if err := deleteTxByID(q, u, p.TxID); err != nil {
				return err
			}
		}
		if _, err := q.Exec(`DELETE FROM loan_payments WHERE user_id=? AND loan_id=?`, u, l.ID); err != nil {
			return err
		}
		_, err = q.Exec(`DELETE FROM loans WHERE user_id=? AND id=?`, u, l.ID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *server) addPayment(w http.ResponseWriter, r *http.Request) {
	var p Payment
	if !decode(w, r, &p) {
		return
	}
	if p.ID == "" {
		p.ID = newID()
	}
	var out *Loan
	err := s.inTx(func(q *sql.Tx) error {
		u := uid(r)
		l, err := getLoan(q, u, r.PathValue("id"))
		if err != nil {
			return err
		}
		if !(p.Amount > 0) {
			return bad("amount must be > 0")
		}
		if p.Amount > l.Amount-l.Paid+loanEps {
			return bad("payment exceeds remaining balance (%s)", rupiah(l.Amount-l.Paid))
		}
		if p.Date == "" {
			p.Date = today()
		}
		if !validDate(p.Date) {
			return bad("date must be in YYYY-MM-DD format")
		}
		if utf8.RuneCountInString(p.Note) > 500 {
			return bad("note must be at most 500 characters")
		}
		if p.Acc != "" && !exists(q, u, "accounts", p.Acc) {
			return bad("account not found")
		}
		txID := ""
		if p.Acc != "" {
			txID = newID()
		}
		if _, err := q.Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount,acc,note,tx_id) VALUES(?,?,?,?,?,?,?,?)`,
			u, p.ID, l.ID, p.Date, p.Amount, p.Acc, p.Note, txID); err != nil {
			if isUnique(err) {
				return &apiErr{409, "id already exists"}
			}
			return err
		}
		if p.Acc != "" {
			if err := insertLoanTx(q, u, txID, payTxType(l.Dir), p.Date, p.Amount, p.Acc, payNote(l.Dir, l.Person)); err != nil {
				return err
			}
		}
		out, err = getLoan(q, u, l.ID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 201, out)
}

func (s *server) deletePayment(w http.ResponseWriter, r *http.Request) {
	err := s.inTx(func(q *sql.Tx) error {
		u := uid(r)
		var txID string
		err := q.QueryRow(`SELECT tx_id FROM loan_payments WHERE user_id=? AND loan_id=? AND id=?`,
			u, r.PathValue("id"), r.PathValue("pid")).Scan(&txID)
		if err == sql.ErrNoRows {
			return &apiErr{404, "payment not found"}
		}
		if err != nil {
			return err
		}
		if err := deleteTxByID(q, u, txID); err != nil {
			return err
		}
		_, err = q.Exec(`DELETE FROM loan_payments WHERE user_id=? AND loan_id=? AND id=?`, u, r.PathValue("id"), r.PathValue("pid"))
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

// ---- impor (PUT /api/state) ----

// importLoan menyimpan loan beserta payments tertanam. tx_id dikosongkan (tx
// terkait ikut daftar tx impor, tidak dibuat ganda). seen: id yang sudah dipakai.
func importLoan(q execer, uid string, l Loan, seen map[string]bool) error {
	if l.ID == "" {
		l.ID = newID()
	}
	if seen[l.ID] {
		return bad("duplicate id: %s", l.ID)
	}
	seen[l.ID] = true
	if err := cleanLoan(q, uid, &l, false); err != nil {
		return err
	}
	paid := 0.0
	for _, p := range l.Payments {
		paid += p.Amount
	}
	if paid > l.Amount+loanEps {
		return bad("total payments exceed loan amount %s", l.ID)
	}
	if _, err := q.Exec(`INSERT INTO loans(user_id,id,person,dir,amount,date,due,note,acc,tx_id) VALUES(?,?,?,?,?,?,?,?,?,'')`,
		uid, l.ID, l.Person, l.Dir, l.Amount, l.Date, l.Due, l.Note, l.Acc); err != nil {
		return err
	}
	for _, p := range l.Payments {
		if p.ID == "" {
			p.ID = newID()
		}
		if seen["p\x00"+p.ID] {
			return bad("duplicate payment id: %s", p.ID)
		}
		seen["p\x00"+p.ID] = true
		if !(p.Amount > 0) {
			return bad("payment amount must be > 0")
		}
		if p.Date == "" {
			p.Date = today()
		}
		if !validDate(p.Date) {
			return bad("payment date must be in YYYY-MM-DD format")
		}
		if p.Acc != "" && !exists(q, uid, "accounts", p.Acc) {
			p.Acc = ""
		}
		if _, err := q.Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount,acc,note,tx_id) VALUES(?,?,?,?,?,?,?,'')`,
			uid, p.ID, l.ID, p.Date, p.Amount, p.Acc, p.Note); err != nil {
			return err
		}
	}
	return nil
}

// ---- migrasi akun 'receivable' -> loans ----

func migrateReceivables(db *sql.DB) error {
	rows, err := db.Query(`SELECT DISTINCT user_id FROM accounts WHERE type='receivable'`)
	if err != nil {
		return err
	}
	var users []string
	for rows.Next() {
		var u string
		if err := rows.Scan(&u); err != nil {
			rows.Close()
			return err
		}
		users = append(users, u)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, u := range users {
		tx, err := db.Begin()
		if err != nil {
			return err
		}
		if err := migrateReceivablesUser(tx, u); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// migrateReceivablesUser mengubah tiap akun receivable milik user menjadi 1 loan
// (lent). Transfer masuk ke R menjadi expense 'Pinjaman' dari akun asal, transfer
// keluar dari R menjadi income 'Pinjaman' ke akun tujuan, sehingga saldo akun lain
// tidak berubah. Idempotent: setelah selesai tidak ada akun receivable tersisa.
func migrateReceivablesUser(q execer, uid string) error {
	type racc struct {
		id, name, due, note string
		opening             float64
	}
	rows, err := q.Query(`SELECT id,name,opening,due,note FROM accounts WHERE user_id=? AND type='receivable' ORDER BY rowid`, uid)
	if err != nil {
		return err
	}
	var rs []racc
	for rows.Next() {
		var a racc
		if err := rows.Scan(&a.id, &a.name, &a.opening, &a.due, &a.note); err != nil {
			rows.Close()
			return err
		}
		rs = append(rs, a)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return err
	}
	for _, r := range rs {
		if err := migrateOneReceivable(q, uid, r.id, r.name, r.due, r.note, r.opening); err != nil {
			return err
		}
	}
	return nil
}

func migrateOneReceivable(q execer, uid, rid, name, due, note string, opening float64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "(tanpa nama)"
	}
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	all, err := listTx(q, uid)
	if err != nil {
		return err
	}
	var in, adj float64
	var inTxs []Tx
	var pays []Payment
	first := ""
	for _, t := range all {
		if t.Acc != rid && t.To != rid {
			continue
		}
		switch {
		case t.Type == "transfer" && t.To == rid:
			if _, err := q.Exec(`UPDATE transactions SET type='expense',to_acc=NULL,cat=NULL,itype=?,note=? WHERE user_id=? AND id=?`,
				itypeLoan, orStr(t.Note, "Pinjaman ke "+name), uid, t.ID); err != nil {
				return err
			}
			in += t.Amount
			inTxs = append(inTxs, t)
			if first == "" || t.Date < first {
				first = t.Date
			}
		case t.Type == "transfer" && t.Acc == rid:
			if _, err := q.Exec(`UPDATE transactions SET type='income',acc=?,to_acc=NULL,cat=NULL,itype=?,note=? WHERE user_id=? AND id=?`,
				t.To, itypeLoan, orStr(t.Note, "Pembayaran dari "+name), uid, t.ID); err != nil {
				return err
			}
			pays = append(pays, Payment{ID: newID(), Date: t.Date, Amount: t.Amount, Acc: t.To, Note: t.Note, TxID: t.ID})
			if first == "" || t.Date < first {
				first = t.Date
			}
		default: // income/expense langsung di akun piutang: hanya memengaruhi saldo R
			if t.Type == "income" {
				adj += t.Amount
			} else {
				adj -= t.Amount
			}
			if err := deleteTxByID(q, uid, t.ID); err != nil {
				return err
			}
		}
	}
	if _, err := q.Exec(`DELETE FROM recurring WHERE user_id=? AND (acc=? OR to_acc=?)`, uid, rid, rid); err != nil {
		return err
	}
	amount := opening + adj + in
	paid := 0.0
	for _, p := range pays {
		paid += p.Amount
	}
	if paid > amount {
		amount = paid
	}
	if amount > 0 {
		if first == "" {
			first = today()
		}
		if !validDate(due) {
			due = ""
		}
		loanID, txID, acc := newID(), "", ""
		if len(inTxs) == 1 && opening == 0 && adj == 0 && amount == in {
			txID, acc = inTxs[0].ID, inTxs[0].Acc
		}
		if _, err := q.Exec(`INSERT INTO loans(user_id,id,person,dir,amount,date,due,note,acc,tx_id) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			uid, loanID, name, "lent", amount, first, due, note, acc, txID); err != nil {
			return err
		}
		for _, p := range pays {
			if _, err := q.Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount,acc,note,tx_id) VALUES(?,?,?,?,?,?,?,?)`,
				uid, p.ID, loanID, p.Date, p.Amount, p.Acc, p.Note, p.TxID); err != nil {
				return err
			}
		}
	}
	if _, err := q.Exec(`UPDATE goals SET acc='' WHERE user_id=? AND acc=?`, uid, rid); err != nil {
		return err
	}
	_, err = q.Exec(`DELETE FROM accounts WHERE user_id=? AND id=?`, uid, rid)
	return err
}

func orStr(s, d string) string {
	if strings.TrimSpace(s) == "" {
		return d
	}
	return s
}
