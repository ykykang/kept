package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"net/http"
	"sort"
	"time"
)

// Mata uang yang didukung. per = kurs cadangan (satuan per 1 USD) dipakai bila
// kurs terbaru belum pernah diambil; dec = jumlah desimal tampilan/pembulatan.
var currencies = map[string]struct {
	per float64
	dec int
}{
	"IDR": {16300, 0}, "USD": {1, 2}, "EUR": {0.92, 2}, "SGD": {1.35, 2}, "MYR": {4.5, 2},
	"JPY": {150, 0}, "GBP": {0.79, 2}, "AUD": {1.52, 2}, "SAR": {3.75, 2}, "CNY": {7.2, 2},
	"KRW": {1350, 0}, "THB": {35, 2}, "AED": {3.67, 2}, "HKD": {7.8, 2}, "INR": {83, 2},
	"CHF": {0.88, 2}, "CAD": {1.37, 2}, "NZD": {1.65, 2}, "PHP": {57, 2}, "VND": {25000, 0},
}

func validCurrency(c string) bool { _, ok := currencies[c]; return ok }

func roundCur(v float64, cur string) float64 {
	p := math.Pow(10, float64(currencies[cur].dec))
	return math.Round(v*p) / p
}

// Fx: kurs efektif per 1 USD untuk semua mata uang yang didukung.
type Fx struct {
	Rates   map[string]float64 `json:"rates"`
	Manual  []string           `json:"manual"`
	Updated string             `json:"updated"`
}

func loadFx(q execer, uid string) (Fx, error) {
	fx := Fx{Rates: map[string]float64{}, Manual: []string{}}
	for c, v := range currencies {
		fx.Rates[c] = v.per
	}
	rows, err := q.Query(`SELECT cur,per_usd,manual,updated FROM fx_rates WHERE user_id=?`, uid)
	if err != nil {
		return fx, err
	}
	defer rows.Close()
	manual := map[string]float64{}
	for rows.Next() {
		var c, upd string
		var p float64
		var man bool
		if err := rows.Scan(&c, &p, &man, &upd); err != nil {
			return fx, err
		}
		if !validCurrency(c) || p <= 0 {
			continue
		}
		if man {
			manual[c] = p // per_usd menyimpan kurs manual: mata uang dasar per 1 unit
		} else {
			fx.Rates[c] = p
			if upd > fx.Updated {
				fx.Updated = upd
			}
		}
	}
	if err := rows.Err(); err != nil {
		return fx, err
	}
	// kurs manual dinyatakan terhadap mata uang dasar, jadi tetap utuh walau kurs otomatis berubah
	base := userCurrency(q, uid)
	for c, rate := range manual {
		if c != base {
			fx.Rates[c] = fx.Rates[base] / rate
			fx.Manual = append(fx.Manual, c)
		}
	}
	sort.Strings(fx.Manual)
	return fx, nil
}

// conv mengonversi jumlah antar mata uang lewat USD, dibulatkan sesuai mata uang tujuan.
func (fx Fx) conv(amt float64, from, to string) float64 {
	if from == to || amt == 0 {
		return amt
	}
	return roundCur(amt/fx.Rates[from]*fx.Rates[to], to)
}

func userCurrency(q execer, uid string) string {
	c := "IDR"
	q.QueryRow(`SELECT currency FROM users WHERE id=?`, uid).Scan(&c)
	if !validCurrency(c) {
		return "IDR"
	}
	return c
}

func accCurrency(q execer, uid, acc string) string {
	c := "IDR"
	q.QueryRow(`SELECT currency FROM accounts WHERE user_id=? AND id=?`, uid, acc).Scan(&c)
	return c
}

// normalizeFx merapikan kolom mata uang sebuah transaksi: transfer antar mata
// uang berbeda butuh jumlah terima (diisi dari kurs bila kosong), dan nominal
// asli (mis. belanja USD di akun IDR) hanya disimpan bila memang berbeda.
func normalizeFx(q execer, uid string, t *Tx) error {
	if t.ToAmount < 0 || t.OrigAmount < 0 || t.ToAmount > 1e13 || t.OrigAmount > 1e13 {
		return bad("invalid quantity")
	}
	ac := accCurrency(q, uid, t.Acc)
	if t.OrigCur != "" && !validCurrency(t.OrigCur) {
		return bad("unsupported currency")
	}
	if t.OrigCur == "" || t.OrigCur == ac || t.OrigAmount == 0 || t.Type == "transfer" {
		t.OrigCur, t.OrigAmount = "", 0
	}
	if t.Type != "transfer" {
		t.ToAmount = 0
		return nil
	}
	tc := accCurrency(q, uid, t.To)
	if tc == ac {
		t.ToAmount = 0
		return nil
	}
	if t.ToAmount == 0 {
		fx, err := loadFx(q, uid)
		if err != nil {
			return err
		}
		t.ToAmount = fx.conv(t.Amount, ac, tc)
	}
	return nil
}

// recvAmt: jumlah yang masuk ke akun tujuan sebuah transfer.
func recvAmt(t Tx) float64 {
	if t.ToAmount > 0 {
		return t.ToAmount
	}
	return t.Amount
}

var fxClient = &http.Client{Timeout: 8 * time.Second}

// fetchRates mengambil kurs terbaru (satuan per 1 USD). Diakses lewat variabel
// supaya bisa diganti penyedia lain dan dipalsukan di test.
var fetchRates = func(ctx context.Context) (map[string]float64, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://open.er-api.com/v6/latest/USD", nil)
	if err != nil {
		return nil, err
	}
	resp, err := fxClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return nil, fmt.Errorf("status %d", resp.StatusCode)
	}
	var out struct {
		Result string             `json:"result"`
		Rates  map[string]float64 `json:"rates"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return nil, err
	}
	if out.Result != "success" || len(out.Rates) == 0 {
		return nil, fmt.Errorf("kurs tidak tersedia")
	}
	return out.Rates, nil
}

func (s *server) registerCurrency(mux *http.ServeMux) {
	// Ganti mata uang dasar: angka yang berdiri sendiri (budget, batas kategori,
	// tujuan, pinjaman) ikut dikonversi; saldo akun tetap dalam mata uang akunnya.
	mux.HandleFunc("PUT /api/currency", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Currency string `json:"currency"`
		}
		if !decode(w, r, &in) {
			return
		}
		if !validCurrency(in.Currency) {
			writeErr(w, bad("unsupported currency"))
			return
		}
		err := s.inTx(func(q *sql.Tx) error {
			old := userCurrency(q, uid(r))
			if old == in.Currency {
				return nil
			}
			fx, err := loadFx(q, uid(r))
			if err != nil {
				return err
			}
			k := fx.Rates[in.Currency] / fx.Rates[old]
			dec := math.Pow(10, float64(currencies[in.Currency].dec))
			for _, st := range []string{
				`UPDATE categories SET limit_amt=ROUND(limit_amt*?*?)/? WHERE user_id=?`,
				`UPDATE budget_base SET amount=ROUND(amount*?*?)/? WHERE user_id=?`,
				`UPDATE goals SET target=ROUND(target*?*?)/?, saved=ROUND(saved*?*?)/? WHERE user_id=?`,
				`UPDATE loans SET amount=ROUND(amount*?*?)/? WHERE user_id=?`,
				`UPDATE loan_payments SET amount=ROUND(amount*?*?)/? WHERE user_id=?`,
			} {
				var args []any
				if st[:12] == "UPDATE goals" {
					args = []any{k, dec, dec, k, dec, dec, uid(r)}
				} else {
					args = []any{k, dec, dec, uid(r)}
				}
				if _, err := q.Exec(st, args...); err != nil {
					return err
				}
			}
			// kurs manual dinyatakan terhadap mata uang dasar lama
			if _, err := q.Exec(`DELETE FROM fx_rates WHERE user_id=? AND manual=1`, uid(r)); err != nil {
				return err
			}
			// riwayat kekayaan bulanan dihitung ulang dalam mata uang baru
			if _, err := q.Exec(`DELETE FROM snapshots WHERE user_id=?`, uid(r)); err != nil {
				return err
			}
			_, err = q.Exec(`UPDATE users SET currency=? WHERE id=?`, in.Currency, uid(r))
			return err
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(204)
	})
	// Kurs manual: rate = jumlah mata uang dasar per 1 unit cur. 0 = hapus (kembali otomatis).
	mux.HandleFunc("PUT /api/fx/{cur}", func(w http.ResponseWriter, r *http.Request) {
		var in struct {
			Rate float64 `json:"rate"`
		}
		if !decode(w, r, &in) {
			return
		}
		cur := r.PathValue("cur")
		if !validCurrency(cur) {
			writeErr(w, bad("unsupported currency"))
			return
		}
		if in.Rate < 0 || in.Rate > 1e12 {
			writeErr(w, bad("invalid exchange rate"))
			return
		}
		err := s.inTx(func(q *sql.Tx) error {
			base := userCurrency(q, uid(r))
			if cur == base {
				return bad("base currency rate is always 1")
			}
			if in.Rate == 0 {
				_, err := q.Exec(`DELETE FROM fx_rates WHERE user_id=? AND cur=?`, uid(r), cur)
				return err
			}
			_, err := q.Exec(`INSERT INTO fx_rates(user_id,cur,per_usd,manual,updated) VALUES(?,?,?,1,?)
				ON CONFLICT(user_id,cur) DO UPDATE SET per_usd=excluded.per_usd,manual=1,updated=excluded.updated`,
				uid(r), cur, in.Rate, today())
			return err
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		w.WriteHeader(204)
	})
	mux.HandleFunc("POST /api/fx/refresh", func(w http.ResponseWriter, r *http.Request) {
		rates, err := fetchRates(r.Context())
		if err != nil {
			writeErr(w, &apiErr{502, "failed to fetch latest exchange rates"})
			return
		}
		n := 0
		err = s.inTx(func(q *sql.Tx) error {
			for c := range currencies {
				p := rates[c]
				if p <= 0 {
					continue
				}
				// kurs manual tidak ditimpa
				if _, err := q.Exec(`INSERT INTO fx_rates(user_id,cur,per_usd,manual,updated) VALUES(?,?,?,0,?)
					ON CONFLICT(user_id,cur) DO UPDATE SET per_usd=excluded.per_usd,updated=excluded.updated WHERE manual=0`,
					uid(r), c, p, today()); err != nil {
					return err
				}
				n++
			}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]int{"updated": n})
	})
}
