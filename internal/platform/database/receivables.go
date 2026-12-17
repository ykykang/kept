package database

import (
	"database/sql"
	"strings"

	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// itypeLoan is the stored value Ledger uses for loan-related transactions.
// It is data written to the database, so it stays as is.
const itypeLoan = "Pinjaman"

// MigrateReceivables converts the legacy 'receivable' accounts of every user
// into loans. Idempotent: no receivable accounts remain once finished.
func MigrateReceivables(db *sql.DB) error {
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
		if err := MigrateReceivablesUser(tx, u); err != nil {
			tx.Rollback()
			return err
		}
		if err := tx.Commit(); err != nil {
			return err
		}
	}
	return nil
}

// MigrateReceivablesUser turns each of a user's receivable accounts into one
// loan (lent). A transfer into the receivable becomes a loan expense from the
// source account; a transfer out of it becomes a loan income to the
// destination account, so other accounts' balances do not change.
func MigrateReceivablesUser(q dbtx.Execer, uid string) error {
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

type receivableTx struct {
	id, typ, date, acc, to, note string
	amount                       float64
}

type receivablePayment struct {
	id, date, acc, note, txID string
	amount                    float64
}

func receivableTxs(q dbtx.Execer, uid, rid string) ([]receivableTx, error) {
	rows, err := q.Query(`SELECT id,type,date,amount,acc,COALESCE(to_acc,''),note FROM transactions
		WHERE user_id=? AND (acc=? OR to_acc=?) ORDER BY date, rowid`, uid, rid, rid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []receivableTx
	for rows.Next() {
		var t receivableTx
		if err := rows.Scan(&t.id, &t.typ, &t.date, &t.amount, &t.acc, &t.to, &t.note); err != nil {
			return nil, err
		}
		out = append(out, t)
	}
	return out, rows.Err()
}

func migrateOneReceivable(q dbtx.Execer, uid, rid, name, due, note string, opening float64) error {
	name = strings.TrimSpace(name)
	if name == "" {
		name = "(tanpa nama)"
	}
	if r := []rune(name); len(r) > 80 {
		name = string(r[:80])
	}
	all, err := receivableTxs(q, uid, rid)
	if err != nil {
		return err
	}
	var in, adj float64
	var inTxs []receivableTx
	var pays []receivablePayment
	first := ""
	for _, t := range all {
		switch {
		case t.typ == "transfer" && t.to == rid:
			if _, err := q.Exec(`UPDATE transactions SET type='expense',to_acc=NULL,cat=NULL,itype=?,note=? WHERE user_id=? AND id=?`,
				itypeLoan, orStr(t.note, "Pinjaman ke "+name), uid, t.id); err != nil {
				return err
			}
			in += t.amount
			inTxs = append(inTxs, t)
			if first == "" || t.date < first {
				first = t.date
			}
		case t.typ == "transfer" && t.acc == rid:
			if _, err := q.Exec(`UPDATE transactions SET type='income',acc=?,to_acc=NULL,cat=NULL,itype=?,note=? WHERE user_id=? AND id=?`,
				t.to, itypeLoan, orStr(t.note, "Pembayaran dari "+name), uid, t.id); err != nil {
				return err
			}
			pays = append(pays, receivablePayment{id: kernel.NewID(), date: t.date, amount: t.amount, acc: t.to, note: t.note, txID: t.id})
			if first == "" || t.date < first {
				first = t.date
			}
		default: // direct income/expense on the receivable account: only affects its balance
			if t.typ == "income" {
				adj += t.amount
			} else {
				adj -= t.amount
			}
			if _, err := q.Exec(`DELETE FROM transactions WHERE user_id=? AND id=?`, uid, t.id); err != nil {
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
		paid += p.amount
	}
	if paid > amount {
		amount = paid
	}
	if amount > 0 {
		if first == "" {
			first = kernel.Today()
		}
		if !kernel.ValidDate(due) {
			due = ""
		}
		loanID, txID, acc := kernel.NewID(), "", ""
		if len(inTxs) == 1 && opening == 0 && adj == 0 && amount == in {
			txID, acc = inTxs[0].id, inTxs[0].acc
		}
		if _, err := q.Exec(`INSERT INTO loans(user_id,id,person,dir,amount,date,due,note,acc,tx_id) VALUES(?,?,?,?,?,?,?,?,?,?)`,
			uid, loanID, name, "lent", amount, first, due, note, acc, txID); err != nil {
			return err
		}
		for _, p := range pays {
			if _, err := q.Exec(`INSERT INTO loan_payments(user_id,id,loan_id,date,amount,acc,note,tx_id) VALUES(?,?,?,?,?,?,?,?)`,
				uid, p.id, loanID, p.date, p.amount, p.acc, p.note, p.txID); err != nil {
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
