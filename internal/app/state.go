package app

import (
	"context"

	goalsapp "kept/internal/goals/app"
	investingapp "kept/internal/investing/app"
	ledgerapp "kept/internal/ledger/app"
	ledgerdomain "kept/internal/ledger/domain"
	lendingapp "kept/internal/lending/app"
	networthapp "kept/internal/networth/app"
	"kept/internal/platform/database"
	"kept/internal/platform/dbtx"
	"kept/internal/platform/kernel"
)

// Ledger types as the State read model exposes them.
type (
	Account   = ledgerapp.AccountDTO
	Tx        = ledgerapp.TxDTO
	Recurring = ledgerapp.RecurringDTO
	Bucket    = ledgerapp.BucketDTO
	Category  = ledgerapp.CategoryDTO
)

// State is a full copy of one user's data, drawn from every context: the format of a backup file
// (GET /api/v1/export, POST /api/v1/imports).
type State struct {
	Accounts    []Account                  `json:"accounts"`
	Tx          []Tx                       `json:"tx"`
	Recurring   []Recurring                `json:"recurring"`
	Buckets     []Bucket                   `json:"buckets"`
	Categories  []Category                 `json:"categories"`
	IncomeTypes []string                   `json:"incomeTypes"`
	BudgetBase  map[string]float64         `json:"budgetBase"`
	Goals       []goalsapp.GoalView        `json:"goals"`
	Snapshots   []networthapp.SnapshotView `json:"snapshots"`
	Loans       []lendingapp.LoanView      `json:"loans"`
	InvEvents   []investingapp.EventView   `json:"invEvents"`
	InvPrices   []investingapp.PriceView   `json:"invPrices"`
	Currency    string                     `json:"currency"`
	Fx          map[string]float64         `json:"fx"`
	FxManual    []string                   `json:"fxManual"`
	FxUpdated   string                     `json:"fxUpdated"`
}

func (srv *server) loadState(ctx context.Context, uid string) (*State, error) {
	s := &State{}
	var err error
	if s.Accounts, err = srv.ledger.Accounts(ctx, uid); err != nil {
		return nil, err
	}
	if s.Tx, err = srv.ledger.Transactions(ctx, uid); err != nil {
		return nil, err
	}
	if s.Recurring, err = srv.ledger.Recurrings(ctx, uid); err != nil {
		return nil, err
	}
	if s.Buckets, err = srv.ledger.Buckets(ctx, uid); err != nil {
		return nil, err
	}
	if s.Categories, err = srv.ledger.Categories(ctx, uid); err != nil {
		return nil, err
	}
	if s.IncomeTypes, err = srv.ledger.IncomeTypes(ctx, uid); err != nil {
		return nil, err
	}
	if s.BudgetBase, err = srv.ledger.BudgetBase(ctx, uid); err != nil {
		return nil, err
	}
	if s.Goals, err = srv.goals.List(ctx, uid); err != nil {
		return nil, err
	}
	if s.Snapshots, err = srv.networth.List(ctx, uid); err != nil {
		return nil, err
	}
	if s.Loans, err = srv.lending.List(ctx, uid); err != nil {
		return nil, err
	}
	if s.InvEvents, err = srv.investing.Events(ctx, uid); err != nil {
		return nil, err
	}
	if s.InvPrices, err = srv.investing.Prices(ctx, uid); err != nil {
		return nil, err
	}
	s.Currency = srv.currency.Base(ctx, uid)
	fx, err := srv.currency.Rates(ctx, uid)
	if err != nil {
		return nil, err
	}
	s.Fx, s.FxManual, s.FxUpdated = fx.Rates, fx.Manual, fx.Updated
	return s, nil
}

// replaceState deletes all of the user's data and then imports s. Must run in a transaction.
func (srv *server) replaceState(ctx context.Context, uid string, s *State) error {
	q := dbtx.Conn(ctx, srv.db)
	for _, t := range []string{"inv_events", "inv_prices", "transactions", "recurring", "categories", "buckets", "accounts", "income_types", "budget_base", "goals", "snapshots", "loan_payments", "loans"} {
		if _, err := q.Exec(`DELETE FROM `+t+` WHERE user_id=?`, uid); err != nil {
			return err
		}
	}
	if err := srv.currency.ImportBase(ctx, uid, s.Currency); err != nil {
		return err
	}
	hasRecv := false
	ids := map[string]map[string]bool{"a": {}, "b": {}, "c": {}, "t": {}, "r": {}, "g": {}, "l": {}}
	chk := func(kind, id string) error {
		if ids[kind][id] {
			return kernel.Invalid("duplicate id: %s", id)
		}
		ids[kind][id] = true
		return nil
	}
	for _, b := range s.Buckets {
		if b.ID == "" {
			b.ID = kernel.NewID()
		}
		if err := chk("b", b.ID); err != nil {
			return err
		}
		if _, err := srv.ledger.CreateBucket(ctx, uid, b); err != nil {
			return err
		}
	}
	for _, c := range s.Categories {
		if c.ID == "" {
			c.ID = kernel.NewID()
		}
		if err := chk("c", c.ID); err != nil {
			return err
		}
		if _, err := srv.ledger.CreateCategory(ctx, uid, c); err != nil {
			return err
		}
	}
	for _, a := range s.Accounts {
		if a.ID == "" {
			a.ID = kernel.NewID()
		}
		if err := chk("a", a.ID); err != nil {
			return err
		}
		if _, err := srv.ledger.ImportAccount(ctx, uid, a); err != nil {
			return err
		}
		hasRecv = hasRecv || a.Type == "receivable"
	}
	if err := srv.goals.Import(ctx, uid, s.Goals, ids["g"]); err != nil {
		return err
	}
	for _, t := range s.Tx {
		if t.ID == "" {
			t.ID = kernel.NewID()
		}
		if err := chk("t", t.ID); err != nil {
			return err
		}
		if _, err := srv.ledger.Record(ctx, uid, t); err != nil {
			return err
		}
	}
	if err := srv.investing.Import(ctx, uid, s.InvEvents, s.InvPrices); err != nil {
		return err
	}
	for _, r := range s.Recurring {
		if r.ID == "" {
			r.ID = kernel.NewID()
		}
		if err := chk("r", r.ID); err != nil {
			return err
		}
		if _, err := srv.ledger.CreateRecurring(ctx, uid, r); err != nil {
			return err
		}
	}
	if err := srv.lending.Import(ctx, uid, s.Loans, ids["l"]); err != nil {
		return err
	}
	var its []string
	for _, n := range s.IncomeTypes {
		if !ledgerdomain.IsReservedIncomeType(n) { // an old export may contain types that are now reserved
			its = append(its, n)
		}
	}
	if err := srv.ledger.SetIncomeTypes(ctx, uid, its); err != nil {
		return err
	}
	if hasRecv {
		// legacy receivable accounts are converted to loans (other accounts' balances do not change)
		if err := database.MigrateReceivablesUser(q, uid); err != nil {
			return err
		}
	}
	return srv.ledger.ImportBudgetBase(ctx, uid, s.BudgetBase)
}
