package main

import (
	"database/sql"
	"fmt"
	"math"
	"net/http"
	"regexp"
	"strings"
)

// Modul portofolio saham. Akun bertipe "investment" = rekening dana nasabah
// (RDN) di sekuritas. Beli/jual/dividen dicatat sebagai InvEvent dan otomatis
// membuat transaksi di akun itu (supaya saldo RDN, laporan, dan snapshot
// tetap konsisten). Posisi (jumlah, harga rata-rata) dihitung dari event.
const (
	itypeBuy  = "Beli saham"
	itypeSell = "Jual saham"
	itypeDiv  = "Dividen"
)

type InvEvent struct {
	ID     string  `json:"id"`
	Kind   string  `json:"kind"` // buy | sell | dividend
	Acc    string  `json:"acc"`
	Ticker string  `json:"ticker"`
	Date   string  `json:"date"`
	Qty    float64 `json:"qty"`    // lembar
	Price  float64 `json:"price"`  // per lembar
	Fee    float64 `json:"fee"`    // komisi + pajak
	Amount float64 `json:"amount"` // total uang yang berpindah (diisi server; dividen: input)
	Note   string  `json:"note"`
	TxID   string  `json:"txId"`
}

type InvPrice struct {
	Ticker string  `json:"ticker"`
	Price  float64 `json:"price"`
	Date   string  `json:"date"`
}

var tickerRe = regexp.MustCompile(`^[A-Z0-9][A-Z0-9.\-]{0,11}$`)

func isTradeItype(s string) bool { return s == itypeBuy || s == itypeSell }

func listInvEvents(q execer, uid string) ([]InvEvent, error) {
	rows, err := q.Query(`SELECT id,kind,acc,ticker,date,qty,price,fee,amount,note,tx_id FROM inv_events WHERE user_id=? ORDER BY date, rowid`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvEvent{}
	for rows.Next() {
		var e InvEvent
		if err := rows.Scan(&e.ID, &e.Kind, &e.Acc, &e.Ticker, &e.Date, &e.Qty, &e.Price, &e.Fee, &e.Amount, &e.Note, &e.TxID); err != nil {
			return nil, err
		}
		out = append(out, e)
	}
	return out, rows.Err()
}

func listInvPrices(q execer, uid string) ([]InvPrice, error) {
	rows, err := q.Query(`SELECT ticker,price,date FROM inv_prices WHERE user_id=? ORDER BY ticker`, uid)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []InvPrice{}
	for rows.Next() {
		var p InvPrice
		if err := rows.Scan(&p.Ticker, &p.Price, &p.Date); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}

func insertInvEvent(q execer, uid string, e InvEvent) error {
	_, err := q.Exec(`INSERT INTO inv_events(user_id,id,kind,acc,ticker,date,qty,price,fee,amount,note,tx_id) VALUES(?,?,?,?,?,?,?,?,?,?,?,?)`,
		uid, e.ID, e.Kind, e.Acc, e.Ticker, e.Date, e.Qty, e.Price, e.Fee, e.Amount, e.Note, e.TxID)
	return err
}

func upsertInvPrice(q execer, uid string, p InvPrice) error {
	_, err := q.Exec(`INSERT INTO inv_prices(user_id,ticker,price,date) VALUES(?,?,?,?)
		ON CONFLICT(user_id,ticker) DO UPDATE SET price=excluded.price,date=excluded.date`, uid, p.Ticker, p.Price, p.Date)
	return err
}

// heldQty = lembar yang dipegang di akun+ticker (beli - jual), opsional tanpa satu event.
func heldQty(q execer, uid, acc, ticker, skipID string) float64 {
	var n float64
	q.QueryRow(`SELECT COALESCE(SUM(CASE kind WHEN 'buy' THEN qty WHEN 'sell' THEN -qty ELSE 0 END),0)
		FROM inv_events WHERE user_id=? AND acc=? AND ticker=? AND id<>?`, uid, acc, ticker, skipID).Scan(&n)
	return n
}

func round2(v float64) float64 { return math.Round(v*100) / 100 }

func validateInvEvent(q execer, uid string, e *InvEvent) error {
	e.Ticker = strings.ToUpper(strings.TrimSpace(e.Ticker))
	e.Note = strings.TrimSpace(e.Note)
	if len(e.Note) > 200 {
		return bad("note too long")
	}
	if e.Kind != "buy" && e.Kind != "sell" && e.Kind != "dividend" {
		return bad("kind must be buy, sell, or dividend")
	}
	if !tickerRe.MatchString(e.Ticker) {
		return bad("invalid ticker")
	}
	if !validDate(e.Date) {
		return bad("date must be in YYYY-MM-DD format")
	}
	var typ string
	if err := q.QueryRow(`SELECT type FROM accounts WHERE user_id=? AND id=?`, uid, e.Acc).Scan(&typ); err != nil {
		return bad("account not found")
	}
	if typ != "investment" {
		return bad("account must be an investment (RDN) account")
	}
	if accCurrency(q, uid, e.Acc) != "IDR" {
		return bad("IDX stocks can only be recorded in an IDR RDN account")
	}
	if e.Fee < 0 || e.Fee > 1e12 {
		return bad("invalid fee")
	}
	if e.Kind == "dividend" {
		if !(e.Amount > 0) || e.Amount > 1e13 {
			return bad("dividend amount must be greater than 0")
		}
		e.Qty, e.Price, e.Fee = 0, 0, 0
		return nil
	}
	if !(e.Qty > 0) || e.Qty > 1e12 || !(e.Price > 0) || e.Price > 1e10 {
		return bad("quantity and price must be greater than 0")
	}
	gross := e.Qty * e.Price
	if e.Kind == "buy" {
		e.Amount = round2(gross + e.Fee)
	} else {
		e.Amount = round2(gross - e.Fee)
		if e.Amount <= 0 {
			return bad("fee exceeds sale proceeds")
		}
		if heldQty(q, uid, e.Acc, e.Ticker, e.ID) < e.Qty-1e-9 {
			return bad("sell quantity exceeds shares held")
		}
	}
	return nil
}

func eventTx(e InvEvent) Tx {
	t := Tx{ID: newID(), Date: e.Date, Amount: e.Amount, Acc: e.Acc}
	switch e.Kind {
	case "buy":
		t.Type, t.Itype = "expense", itypeBuy
		t.Note = fmt.Sprintf("Beli %s %s @ %s", trimNum(e.Qty), e.Ticker, trimNum(e.Price))
	case "sell":
		t.Type, t.Itype = "income", itypeSell
		t.Note = fmt.Sprintf("Jual %s %s @ %s", trimNum(e.Qty), e.Ticker, trimNum(e.Price))
	default:
		t.Type, t.Itype = "income", itypeDiv
		t.Note = "Dividen " + e.Ticker
	}
	if e.Note != "" {
		t.Note += " · " + e.Note
	}
	return t
}

func trimNum(v float64) string {
	return strings.TrimRight(strings.TrimRight(fmt.Sprintf("%.4f", v), "0"), ".")
}

// txLinked: transaksi ini dibuat modul investasi, hanya boleh diubah lewat sana.
func txLinked(q execer, uid, txID string) bool {
	var n int
	q.QueryRow(`SELECT COUNT(*) FROM inv_events WHERE user_id=? AND tx_id=?`, uid, txID).Scan(&n)
	return n > 0
}

func (s *server) registerInvest(mux *http.ServeMux) {
	mux.HandleFunc("POST /api/invest/events", func(w http.ResponseWriter, r *http.Request) {
		var e InvEvent
		if !decode(w, r, &e) {
			return
		}
		e.ID = newID()
		err := s.inTx(func(q *sql.Tx) error {
			if err := validateInvEvent(q, uid(r), &e); err != nil {
				return err
			}
			t := eventTx(e)
			if err := validateTx(q, uid(r), &t); err != nil {
				return err
			}
			if err := insertTx(q, uid(r), t); err != nil {
				return err
			}
			e.TxID = t.ID
			return insertInvEvent(q, uid(r), e)
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 201, e)
	})
	mux.HandleFunc("DELETE /api/invest/events/{id}", func(w http.ResponseWriter, r *http.Request) {
		id := r.PathValue("id")
		err := s.inTx(func(q *sql.Tx) error {
			var e InvEvent
			err := q.QueryRow(`SELECT kind,acc,ticker,qty,tx_id FROM inv_events WHERE user_id=? AND id=?`, uid(r), id).
				Scan(&e.Kind, &e.Acc, &e.Ticker, &e.Qty, &e.TxID)
			if err != nil {
				return &apiErr{404, "not found"}
			}
			if e.Kind == "buy" && heldQty(q, uid(r), e.Acc, e.Ticker, id) < 0 {
				// sisa event tanpa pembelian ini membuat posisi negatif
				return &apiErr{409, "this purchase is already used by a sale; delete the sale first"}
			}
			if _, err := q.Exec(`DELETE FROM inv_events WHERE user_id=? AND id=?`, uid(r), id); err != nil {
				return err
			}
			return deleteTxByID(q, uid(r), e.TxID)
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("PUT /api/invest/prices/{ticker}", func(w http.ResponseWriter, r *http.Request) {
		var p InvPrice
		if !decode(w, r, &p) {
			return
		}
		p.Ticker = strings.ToUpper(strings.TrimSpace(r.PathValue("ticker")))
		if !tickerRe.MatchString(p.Ticker) {
			writeErr(w, bad("invalid ticker"))
			return
		}
		if p.Price < 0 || p.Price > 1e10 {
			writeErr(w, bad("invalid price"))
			return
		}
		if p.Date == "" {
			p.Date = today()
		}
		if !validDate(p.Date) {
			writeErr(w, bad("date must be in YYYY-MM-DD format"))
			return
		}
		err := s.inTx(func(q *sql.Tx) error {
			if p.Price == 0 {
				_, err := q.Exec(`DELETE FROM inv_prices WHERE user_id=? AND ticker=?`, uid(r), p.Ticker)
				return err
			}
			return upsertInvPrice(q, uid(r), p)
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, p)
	})
}

// holdingValue = nilai posisi per akun pada tanggal end (inklusif): biaya perolehan
// (rata-rata bergerak) atau, bila market=true, harga terakhir × lembar (fallback ke biaya).
func holdingValue(events []InvEvent, prices map[string]float64, end string, market bool) map[string]float64 {
	type pos struct{ qty, cost float64 }
	ps := map[string]*pos{}
	for _, e := range events {
		if e.Date > end || e.Kind == "dividend" {
			continue
		}
		k := e.Acc + "\x00" + e.Ticker
		p := ps[k]
		if p == nil {
			p = &pos{}
			ps[k] = p
		}
		if e.Kind == "buy" {
			p.qty += e.Qty
			p.cost += e.Amount
		} else if p.qty > 0 {
			avg := p.cost / p.qty
			p.qty -= e.Qty
			p.cost -= avg * e.Qty
			if p.qty < 1e-9 {
				p.qty, p.cost = 0, 0
			}
		}
	}
	out := map[string]float64{}
	for k, p := range ps {
		if p.qty <= 0 {
			continue
		}
		acc, ticker, _ := strings.Cut(k, "\x00")
		v := p.cost
		if pr, ok := prices[ticker]; market && ok {
			v = pr * p.qty
		}
		out[acc] += v
	}
	return out
}
