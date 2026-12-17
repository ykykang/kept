// Package quotes contains market-data providers for the Investing context.
package quotes

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"sync"
	"time"
)

// Func fetches the latest price and its date for an IDX ticker.
type Func func(ctx context.Context, ticker string) (price float64, date string, err error)

var client = &http.Client{Timeout: 8 * time.Second}

// Yahoo fetches delayed IDX prices from the unofficial Yahoo Finance chart
// endpoint. It is reached through Func so a licensed provider can replace it.
func Yahoo(ctx context.Context, ticker string) (float64, string, error) {
	req, err := http.NewRequestWithContext(ctx, "GET", "https://query1.finance.yahoo.com/v8/finance/chart/"+ticker+".JK?range=1d&interval=1d", nil)
	if err != nil {
		return 0, "", err
	}
	req.Header.Set("User-Agent", "Mozilla/5.0")
	resp, err := client.Do(req)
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
		return 0, "", fmt.Errorf("price unavailable")
	}
	m := out.Chart.Result[0].Meta
	date := time.Now().Format("2006-01-02")
	if m.Time > 0 {
		date = time.Unix(m.Time, 0).In(time.FixedZone("WIB", 7*3600)).Format("2006-01-02")
	}
	return m.Price, date, nil
}

type entry struct {
	price float64
	date  string
	err   error
	at    time.Time
}

// Cached wraps a Func with a 60-second cache (also for failures) so the
// provider is not flooded.
type Cached struct {
	fetch Func
	mu    sync.Mutex
	cache map[string]entry
}

func NewCached(f Func) *Cached { return &Cached{fetch: f, cache: map[string]entry{}} }

// Quote implements the Investing context's Quotes port.
func (c *Cached) Quote(ctx context.Context, ticker string) (float64, string, error) {
	c.mu.Lock()
	e, ok := c.cache[ticker]
	c.mu.Unlock()
	if ok && time.Since(e.at) < time.Minute {
		return e.price, e.date, e.err
	}
	p, d, err := c.fetch(ctx, ticker)
	c.mu.Lock()
	if len(c.cache) > 2000 {
		c.cache = map[string]entry{}
	}
	c.cache[ticker] = entry{p, d, err, time.Now()}
	c.mu.Unlock()
	return p, d, err
}
