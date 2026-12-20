// Package app holds the Investing context's use cases.
package app

import (
	"context"
	"sync"

	"kept/internal/investing/domain"
	"kept/internal/platform/kernel"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// Entry is a ledger record arising from an event (anti-corruption layer: this
// context never sees the ledger's own transaction model).
type Entry struct {
	ID      string
	Flow    domain.Flow
	Kind    domain.Kind
	Date    string
	Amount  float64
	Account string
	Note    string
}

// Ledger is the port to the Ledger context.
type Ledger interface {
	Account(ctx context.Context, owner, id string) (domain.AccountInfo, bool)
	Record(ctx context.Context, owner string, e Entry) error
	// Remove deletes a ledger record; an empty id is ignored.
	Remove(ctx context.Context, owner, entryID string) error
}

// Quotes is the port to a market-data provider (delayed prices, not realtime).
type Quotes interface {
	Quote(ctx context.Context, ticker string) (price float64, date string, err error)
}

type Service struct {
	uow    UnitOfWork
	repo   domain.Repository
	ledger Ledger
	quotes Quotes
	newID  func() string
	today  func() string
}

func NewService(uow UnitOfWork, repo domain.Repository, ledger Ledger, quotes Quotes, newID, today func() string) *Service {
	return &Service{uow: uow, repo: repo, ledger: ledger, quotes: quotes, newID: newID, today: today}
}

// UseQuotes swaps the market-data provider (alternative provider, tests).
func (s *Service) UseQuotes(q Quotes) { s.quotes = q }

// accounts and position answer the domain's questions for one request.
type accounts struct {
	ctx   context.Context
	owner string
	s     *Service
}

func (a accounts) Account(id string) (domain.AccountInfo, bool) {
	return a.s.ledger.Account(a.ctx, a.owner, id)
}

type position struct {
	ctx   context.Context
	owner string
	s     *Service
}

func (p position) Held(acc, ticker, skip string) float64 {
	return p.s.repo.Held(p.ctx, p.owner, acc, ticker, skip)
}

// Record validates an event and saves it together with its ledger entry.
func (s *Service) Record(ctx context.Context, owner string, in EventView) (EventView, error) {
	e := in.domain()
	e.ID = s.newID()
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if err := e.Validate(accounts{ctx, owner, s}, position{ctx, owner, s}); err != nil {
			return err
		}
		e.TxID = s.newID()
		if err := s.ledger.Record(ctx, owner, entryOf(e)); err != nil {
			return err
		}
		return s.repo.InsertEvent(ctx, owner, e)
	})
	return eventView(e), err
}

func entryOf(e domain.Event) Entry {
	return Entry{ID: e.TxID, Flow: e.Flow(), Kind: e.Kind, Date: e.Date, Amount: e.Amount, Account: e.Acc, Note: e.LedgerNote()}
}

// Remove deletes an event and its ledger entry.
func (s *Service) Remove(ctx context.Context, owner, id string) error {
	return s.uow.Do(ctx, func(ctx context.Context) error {
		e, err := s.repo.GetEvent(ctx, owner, id)
		if err != nil {
			return err
		}
		if err := e.EnsureRemovable(s.repo.Held(ctx, owner, e.Acc, e.Ticker, id)); err != nil {
			return err
		}
		if err := s.repo.DeleteEvent(ctx, owner, id); err != nil {
			return err
		}
		return s.ledger.Remove(ctx, owner, e.TxID)
	})
}

// SetPrice stores a manual price; a price of 0 removes it.
func (s *Service) SetPrice(ctx context.Context, owner string, in PriceView) (PriceView, error) {
	p := in.domain()
	if err := p.Normalize(s.today()); err != nil {
		return PriceView{}, err
	}
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		if p.Price == 0 {
			return s.repo.DeletePrice(ctx, owner, p.Ticker)
		}
		return s.repo.UpsertPrice(ctx, owner, p)
	})
	return priceView(p), err
}

// Quote returns the latest market price of one ticker (to fill the buy/sell form).
func (s *Service) Quote(ctx context.Context, ticker string) (PriceView, error) {
	if !domain.ValidTicker(ticker) {
		return PriceView{}, kernel.Invalid("invalid ticker")
	}
	p, d, err := s.quotes.Quote(ctx, ticker)
	if err != nil {
		return PriceView{}, kernel.Unavailable("price for %s not found", ticker)
	}
	return PriceView{Ticker: ticker, Price: p, Date: d}, nil
}

// RefreshResult reports which prices were updated and which tickers failed.
type RefreshResult struct {
	Updated []PriceView `json:"updated"`
	Failed  []string    `json:"failed"`
}

const (
	maxRefreshTickers = 40
	quoteConcurrency  = 6
)

// RefreshPrices fetches the latest price of every held ticker and stores them.
func (s *Service) RefreshPrices(ctx context.Context, owner string) (RefreshResult, error) {
	held, err := s.repo.HeldTickers(ctx, owner)
	if err != nil {
		return RefreshResult{}, err
	}
	if len(held) > maxRefreshTickers {
		held = held[:maxRefreshTickers]
	}
	got := make([]PriceView, len(held))
	ok := make([]bool, len(held))
	var wg sync.WaitGroup
	sem := make(chan struct{}, quoteConcurrency)
	for i, t := range held {
		wg.Add(1)
		go func() {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			if p, d, err := s.quotes.Quote(ctx, t); err == nil {
				got[i], ok[i] = PriceView{Ticker: t, Price: p, Date: d}, true
			}
		}()
	}
	wg.Wait()
	res := RefreshResult{Updated: []PriceView{}, Failed: []string{}}
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		for i, t := range held {
			if !ok[i] {
				res.Failed = append(res.Failed, t)
				continue
			}
			if err := s.repo.UpsertPrice(ctx, owner, got[i].domain()); err != nil {
				return err
			}
			res.Updated = append(res.Updated, got[i])
		}
		return nil
	})
	return res, err
}

// Import stores events and prices from a state import. Events are trusted
// (their amounts and ledger links come with the imported transaction list);
// only the account and kind are checked.
func (s *Service) Import(ctx context.Context, owner string, events []EventView, prices []PriceView) error {
	for _, v := range events {
		e := v.domain()
		if e.ID == "" {
			e.ID = s.newID()
		}
		if _, ok := s.ledger.Account(ctx, owner, e.Acc); !ok ||
			(e.Kind != domain.Buy && e.Kind != domain.Sell && e.Kind != domain.Dividend) {
			return kernel.Invalid("invalid investment event")
		}
		if err := s.repo.InsertEvent(ctx, owner, e); err != nil {
			return err
		}
	}
	for _, p := range prices {
		if err := s.repo.UpsertPrice(ctx, owner, p.domain()); err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) Events(ctx context.Context, owner string) ([]EventView, error) {
	l, err := s.repo.ListEvents(ctx, owner)
	out := make([]EventView, len(l))
	for i, e := range l {
		out[i] = eventView(e)
	}
	return out, err
}

func (s *Service) Prices(ctx context.Context, owner string) ([]PriceView, error) {
	l, err := s.repo.ListPrices(ctx, owner)
	out := make([]PriceView, len(l))
	for i, p := range l {
		out[i] = priceView(p)
	}
	return out, err
}

// Portfolio works out the owner's positions from all events and the last prices. year ("2026") decides
// which dividends count as this year's.
func (s *Service) Portfolio(ctx context.Context, owner, year string) (PortfolioView, error) {
	events, err := s.repo.ListEvents(ctx, owner)
	if err != nil {
		return PortfolioView{}, err
	}
	list, err := s.repo.ListPrices(ctx, owner)
	if err != nil {
		return PortfolioView{}, err
	}
	prices := make(map[string]domain.Price, len(list))
	for _, p := range list {
		prices[p.Ticker] = p
	}
	pf := domain.BuildPortfolio(events, prices, year)
	out := PortfolioView{Positions: positionViews(pf.Positions), Open: positionViews(pf.Open), ByAcc: make(map[string]AccountTotalView, len(pf.ByAcc))}
	for acc, t := range pf.ByAcc {
		out.ByAcc[acc] = AccountTotalView{Value: t.Value, Cost: t.Cost, PL: t.PL}
	}
	return out, nil
}

// ManagesTx tells Ledger that a transaction was created by an event, so it
// cannot be edited manually.
func (s *Service) ManagesTx(ctx context.Context, owner, txID string) bool {
	return s.repo.ManagesTx(ctx, owner, txID)
}

// UsesAccount tells Ledger that an account is referenced by events, so its
// currency cannot change.
func (s *Service) UsesAccount(ctx context.Context, owner, accountID string) bool {
	return s.repo.UsesAccount(ctx, owner, accountID)
}
