package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Harga saham IDX terkini (tertunda, bukan realtime). Sumber: endpoint chart
// Yahoo Finance (tidak resmi). Diakses lewat satu fungsi supaya mudah diganti
// dengan penyedia berlisensi dan dipalsukan di test.
var fetchQuote = yahooQuote

var quoteClient = &http.Client{Timeout: 8 * time.Second}

func yahooQuote(ctx context.Context, ticker string) (float64, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://query1.finance.yahoo.com/v8/finance/chart/"+ticker+".JK?range=1d&interval=1d", nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := quoteClient.Do(req)
	if err != nil {
		return 0, "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != 200 {
		return 0, "", fmt.Errorf("status %d", resp.StatusCode)
	}
	var out struct {
		Chart struct {
			Result []struct {
				Meta struct {
					Price float64 `json:"regularMarketPrice"`
					Time  int64   `json:"regularMarketTime"`
				} `json:"meta"`
			} `json:"result"`
		} `json:"chart"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&out); err != nil {
		return 0, "", err
	}
	if len(out.Chart.Result) == 0 || out.Chart.Result[0].Meta.Price <= 0 {
		return 0, "", fmt.Errorf("harga tidak tersedia")
	}
	m := out.Chart.Result[0].Meta
	date := today()
	if m.Time > 0 {
		date = time.Unix(m.Time, 0).In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
	}
	return m.Price, date, nil
}

type cachedQuote struct {
	price float64
	date  string
	err   error
	at    time.Time
}

var (
	quoteMu    sync.Mutex
	quoteCache = map[string]cachedQuote{}
)

// quoteOf memakai cache 60 detik (juga untuk kegagalan) agar penyedia tidak dibanjiri.
func quoteOf(ctx context.Context, ticker string) (float64, string, error) {
	quoteMu.Lock()
	c, ok := quoteCache[ticker]
	quoteMu.Unlock()
	if ok && time.Since(c.at) < time.Minute {
		return c.price, c.date, c.err
	}
	p, d, err := fetchQuote(ctx, ticker)
	quoteMu.Lock()
	if len(quoteCache) > 2000 {
		quoteCache = map[string]cachedQuote{}
	}
	quoteCache[ticker] = cachedQuote{p, d, err, time.Now()}
	quoteMu.Unlock()
	return p, d, err
}

func (s *server) registerQuotes(mux *http.ServeMux) {
	// Harga terkini satu saham (untuk mengisi form beli/jual).
	mux.HandleFunc("GET /api/invest/quote/{ticker}", func(w http.ResponseWriter, r *http.Request) {
		t := r.PathValue("ticker")
		if !tickerRe.MatchString(t) {
			writeErr(w, bad("invalid ticker"))
			return
		}
		p, d, err := quoteOf(r.Context(), t)
		if err != nil {
			writeErr(w, &apiErr{502, "price for " + t + " not found"})
			return
		}
		writeJSON(w, 200, InvPrice{Ticker: t, Price: p, Date: d})
	})
	// Perbarui harga semua saham yang sedang dipegang.
	mux.HandleFunc("POST /api/invest/prices/refresh", func(w http.ResponseWriter, r *http.Request) {
		rows, err := s.db.Query(`SELECT ticker FROM inv_events WHERE user_id=? AND kind<>'dividend'
			GROUP BY acc, ticker HAVING SUM(CASE kind WHEN 'buy' THEN qty ELSE -qty END) > 0.000001`, uid(r))
		if err != nil {
			writeErr(w, err)
			return
		}
		seen := map[string]bool{}
		var tickers []string
		for rows.Next() {
			var t string
			if rows.Scan(&t) == nil && !seen[t] && len(tickers) < 40 {
				seen[t] = true
				tickers = append(tickers, t)
			}
		}
		rows.Close()
		got := make([]InvPrice, len(tickers))
		okAt := make([]bool, len(tickers))
		var wg sync.WaitGroup
		sem := make(chan struct{}, 6)
		for i, t := range tickers {
			wg.Add(1)
			go func() {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				if p, d, err := quoteOf(r.Context(), t); err == nil {
					got[i], okAt[i] = InvPrice{Ticker: t, Price: p, Date: d}, true
				}
			}()
		}
		wg.Wait()
		updated, failed := []InvPrice{}, []string{}
		err = s.inTx(func(q *sql.Tx) error {
			for i, t := range tickers {
				if !okAt[i] {
					failed = append(failed, t)
					continue
				}
				if err := upsertInvPrice(q, uid(r), got[i]); err != nil {
					return err
				}
				updated = append(updated, got[i])
			}
			return nil
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"updated": updated, "failed": failed})
	})
}
