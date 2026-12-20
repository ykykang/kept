package app

import (
	"encoding/json"
	"fmt"
	"net/url"
	"strings"
	"testing"
	"time"

	"kept/internal/platform/kernel"
)

type apiErr struct {
	Error  string         `json:"error"`
	Code   string         `json:"code"`
	Params map[string]any `json:"params"`
}

func decodeInto[T any](t *testing.T, body string) T {
	t.Helper()
	var v T
	if err := json.Unmarshal([]byte(body), &v); err != nil {
		t.Fatalf("decode %q: %v", body, err)
	}
	return v
}

type v1Page struct {
	Items      []Tx   `json:"items"`
	NextCursor string `json:"nextCursor"`
}

func TestV1AccountsHaveServerComputedBalance(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank", "opening": 1000})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "cash", "name": "Cash", "type": "cash"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "income", "date": "2026-01-02", "amount": 500, "acc": "bca"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t2", "type": "expense", "date": "2026-01-03", "amount": 200, "acc": "bca"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t3", "type": "transfer", "date": "2026-01-04", "amount": 100, "acc": "bca", "to": "cash"})

	var list []struct {
		ID      string  `json:"id"`
		Balance float64 `json:"balance"`
	}
	if err := json.Unmarshal([]byte(a.expect(200, A, "GET", "/api/v1/accounts", nil)), &list); err != nil {
		t.Fatal(err)
	}
	got := map[string]float64{}
	for _, x := range list {
		got[x.ID] = x.Balance
	}
	if got["bca"] != 1200 || got["cash"] != 100 {
		t.Fatalf("balances = %v, want bca 1200 and cash 100", got)
	}

	// the single-account balance used by adjustments must agree with the bulk query
	for id, want := range got {
		res := decodeInto[map[string]any](t, a.expect(200, A, "POST", "/api/v1/accounts/"+id+"/adjustments", map[string]any{"balance": want}))
		if res["adjusted"] != false {
			t.Errorf("account %s: bulk balance %v disagrees with Balance()", id, want)
		}
	}
}

func TestV1TransactionsPaging(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "cash", "name": "Cash", "type": "cash"})
	const n = 25
	for i := 0; i < n; i++ {
		typ, note := "expense", "lunch"
		if i%5 == 0 {
			typ, note = "income", "salary 50%_bonus"
		}
		acc := "bca"
		if i%2 == 0 {
			acc = "cash"
		}
		// several rows share a date so the id tie-break is exercised
		a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": fmt.Sprintf("t%02d", i), "type": typ,
			"date": fmt.Sprintf("2026-01-%02d", i/3+1), "amount": 10 + i, "acc": acc, "note": note})
	}

	// walk every page: no duplicates, no gaps, strictly newest first. Within one date the
	// order is the recording order, newest first (ids here were created in ascending order).
	var all []Tx
	cursor, pages := "", 0
	for {
		q := url.Values{"limit": {"10"}}
		if cursor != "" {
			q.Set("cursor", cursor)
		}
		p := decodeInto[v1Page](t, a.expect(200, A, "GET", "/api/v1/transactions?"+q.Encode(), nil))
		all = append(all, p.Items...)
		pages++
		if p.NextCursor == "" {
			break
		}
		if len(p.Items) != 10 {
			t.Fatalf("a non-last page has %d items", len(p.Items))
		}
		cursor = p.NextCursor
		if pages > 5 {
			t.Fatal("paging does not terminate")
		}
	}
	if len(all) != n || pages != 3 {
		t.Fatalf("got %d items in %d pages, want %d in 3", len(all), pages, n)
	}
	seen := map[string]bool{}
	for i, x := range all {
		if seen[x.ID] {
			t.Fatalf("duplicate %s across pages", x.ID)
		}
		seen[x.ID] = true
		if i > 0 {
			prev := all[i-1]
			if x.Date > prev.Date || (x.Date == prev.Date && x.ID >= prev.ID) {
				t.Fatalf("order broken at %d: %s/%s after %s/%s", i, x.Date, x.ID, prev.Date, prev.ID)
			}
		}
	}

	count := func(query string) int {
		return len(decodeInto[v1Page](t, a.expect(200, A, "GET", "/api/v1/transactions?limit=200&"+query, nil)).Items)
	}
	if c := count("type=income"); c != 5 {
		t.Errorf("type=income: %d, want 5", c)
	}
	if c := count("account=bca"); c != 12 {
		t.Errorf("account=bca: %d, want 12", c)
	}
	if c := count("q=" + url.QueryEscape("50%_")); c != 5 { // LIKE wildcards in the text are literal
		t.Errorf("q with wildcards: %d, want 5", c)
	}
	if c := count("q=LUNCH"); c != 20 {
		t.Errorf("q is case-insensitive: %d, want 20", c)
	}
	if c := count("from=2026-01-04&to=2026-01-05"); c != 6 {
		t.Errorf("date range: %d, want 6", c)
	}
	if c := count("account=bca&type=income&from=2026-01-01"); c != 2 {
		t.Errorf("combined filters: %d, want 2", c)
	}
	// default page size applies and the cap is enforced
	if got := len(decodeInto[v1Page](t, a.expect(200, A, "GET", "/api/v1/transactions", nil)).Items); got != n {
		t.Errorf("default page returned %d, want all %d (< 50)", got, n)
	}
}

func TestV1ValidationErrorsHaveCodes(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	for _, c := range []struct {
		path, code string
	}{
		{"/api/v1/transactions?cursor=garbage", "invalid_cursor"},
		{"/api/v1/transactions?limit=0", "invalid_limit"},
		{"/api/v1/transactions?limit=abc", "invalid_limit"},
		{"/api/v1/transactions?from=yesterday", "invalid_date"},
		{"/api/v1/transactions?type=gift", "invalid_type"},
	} {
		st, body := a.req(A, "GET", c.path, nil)
		e := decodeInto[apiErr](t, body)
		if st != 400 || e.Code != c.code || e.Error == "" {
			t.Errorf("%s: %d %+v, want 400 %s", c.path, st, e, c.code)
		}
	}

	st, body := a.req(A, "POST", "/api/v1/transactions", map[string]any{"type": "expense", "date": "2026-01-01", "amount": 0, "acc": "x"})
	if e := decodeInto[apiErr](t, body); st != 400 || e.Code != "amount_not_positive" {
		t.Errorf("zero amount: %d %+v, want code amount_not_positive", st, e)
	}
	st, body = a.req(A, "POST", "/api/v1/transactions", map[string]any{"type": "expense", "date": "2026-01-01", "amount": 5, "acc": "nope"})
	if e := decodeInto[apiErr](t, body); st != 400 || e.Code != "account_not_found" {
		t.Errorf("unknown account: %d %+v, want code account_not_found", st, e)
	}

	// replaying a create with the same client id is a conflict with a stable code
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	st, body = a.req(A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	if e := decodeInto[apiErr](t, body); st != 409 || e.Code != "id_exists" {
		t.Errorf("duplicate id: %d %+v, want 409 id_exists", st, e)
	}

	// an account still in use cannot be deleted
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t", "type": "expense", "date": "2026-01-01", "amount": 5, "acc": "x"})
	st, body = a.req(A, "DELETE", "/api/v1/accounts/x", nil)
	if e := decodeInto[apiErr](t, body); st != 409 || e.Code != "account_in_use" {
		t.Errorf("delete account in use: %d %+v", st, e)
	}
}

func TestV1RequiresSessionAndCSRFHeader(t *testing.T) {
	a := newApp(t, 1000)
	anon := newClient()
	st, body, _ := a.do(anon, "GET", "/api/v1/accounts", nil, true)
	if e := decodeInto[apiErr](t, body); st != 401 || e.Code != "unauthorized" {
		t.Errorf("anonymous GET: %d %+v", st, e)
	}
	A := a.register("a@example.com", "A")
	st, body, _ = a.do(A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"}, false)
	if e := decodeInto[apiErr](t, body); st != 403 || e.Code != "csrf_header_required" {
		t.Errorf("write without CSRF header: %d %+v", st, e)
	}
	st, body = a.req(A, "GET", "/api/v1/nothing", nil)
	if e := decodeInto[apiErr](t, body); st != 404 || e.Code != "endpoint_not_found" {
		t.Errorf("unknown v1 route: %d %+v", st, e)
	}
}

func TestV1TenantIsolation(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	B := a.register("b@example.com", "B")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank", "opening": 5})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t", "type": "income", "date": "2026-01-01", "amount": 5, "acc": "x"})
	if got := decodeInto[v1Page](t, a.expect(200, B, "GET", "/api/v1/transactions", nil)); len(got.Items) != 0 {
		t.Errorf("B sees A's transactions: %+v", got.Items)
	}
	if got := decodeInto[[]map[string]any](t, a.expect(200, B, "GET", "/api/v1/accounts", nil)); len(got) != 0 {
		t.Errorf("B sees A's accounts: %v", got)
	}
}

func TestV1CollectionsListAsArrays(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	for _, p := range []string{"accounts", "recurring-rules", "goals", "loans", "income-types", "buckets", "categories"} {
		body := strings.TrimSpace(a.expect(200, A, "GET", "/api/v1/"+p, nil))
		if !strings.HasPrefix(body, "[") {
			t.Errorf("GET /api/v1/%s = %s, want a JSON array (never null)", p, body)
		}
	}
	if body := strings.TrimSpace(a.expect(200, A, "GET", "/api/v1/budgets", nil)); !strings.HasPrefix(body, "{") {
		t.Errorf("budgets = %s, want an object", body)
	}
	cur := decodeInto[map[string]any](t, a.expect(200, A, "GET", "/api/v1/currency", nil))
	if cur["base"] != "IDR" || cur["rates"] == nil {
		t.Errorf("currency = %v", cur)
	}
	a.expect(200, A, "PUT", "/api/v1/budgets/2026-01", map[string]any{"amount": 99})
	if b := decodeInto[map[string]float64](t, a.expect(200, A, "GET", "/api/v1/budgets", nil)); b["2026-01"] != 99 {
		t.Errorf("budgets = %v", b)
	}
}

func TestV1DueRecurringAppearBeforeTheFirstRead(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/recurring-rules", map[string]any{"id": "r", "type": "expense", "amount": 5, "acc": "x", "freq": "daily",
		"next": time.Now().AddDate(0, 0, -2).Format(kernel.DateLayout), "active": true})
	if got := decodeInto[v1Page](t, a.expect(200, A, "GET", "/api/v1/transactions", nil)); len(got.Items) != 3 {
		t.Fatalf("due recurring not materialised on read: %d items, want 3", len(got.Items))
	}
	var acc []struct {
		Balance float64 `json:"balance"`
	}
	json.Unmarshal([]byte(a.expect(200, A, "GET", "/api/v1/accounts", nil)), &acc)
	if len(acc) != 1 || acc[0].Balance != -15 {
		t.Errorf("balance after 3 recurring expenses = %+v, want -15", acc)
	}
}

func TestV1ReadsDoNotWrite(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "x", "name": "X", "type": "bank"})
	changes := func() (n int) { a.s.db.QueryRow(`SELECT total_changes()`).Scan(&n); return }
	before := changes()
	for _, p := range []string{"accounts", "transactions", "buckets", "goals", "loans", "currency", "recurring-rules"} {
		a.expect(200, A, "GET", "/api/v1/"+p, nil)
	}
	if after := changes(); after != before {
		t.Fatalf("v1 reads wrote %d rows", after-before)
	}
}

func TestV1SearchMatchesNamesLikeTheOldClientSearch(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "Tabungan BCA", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "dana", "name": "Dompet Dana", "type": "ewallet"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t1", "type": "expense", "date": "2026-01-01", "amount": 5, "acc": "bca", "cat": "cat_makan", "note": "nasi"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t2", "type": "transfer", "date": "2026-01-02", "amount": 7, "acc": "bca", "to": "dana"})
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t3", "type": "income", "date": "2026-01-03", "amount": 9, "acc": "dana", "itype": "Gaji", "note": "january"})

	var cat Category
	for _, c := range decodeInto[[]Category](t, a.expect(200, A, "GET", "/api/v1/categories", nil)) {
		if c.ID == "cat_makan" {
			cat = c
		}
	}
	if cat.Name == "" {
		t.Fatal("default category cat_makan missing")
	}
	ids := func(q string) string {
		p := decodeInto[v1Page](t, a.expect(200, A, "GET", "/api/v1/transactions?q="+url.QueryEscape(q), nil))
		var out []string
		for _, x := range p.Items {
			out = append(out, x.ID)
		}
		return strings.Join(out, ",")
	}
	for _, c := range []struct{ q, want string }{
		{"nasi", "t1"},                    // note
		{strings.ToUpper(cat.Name), "t1"}, // category name, any case
		{"tabungan", "t2,t1"},             // source account name
		{"dompet", "t3,t2"},               // destination account name and source account name
		{"gaji", "t3"},                    // income type
		{"nothing-matches-this", ""},      // no match
		{"  nasi  ", "t1"},                // surrounding spaces are ignored
	} {
		if got := ids(c.q); got != c.want {
			t.Errorf("q=%q: %q, want %q", c.q, got, c.want)
		}
	}
}

type v1Summary struct {
	Income, Expense float64
	Count, Total    int
}

func TestV1Summary(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "bca", "name": "BCA", "type": "bank"})
	a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": "usd", "name": "USD", "type": "bank", "currency": "USD"})
	a.expect(204, A, "PUT", "/api/v1/fx-rates/USD", map[string]any{"rate": 16000})
	add := func(id, typ, date string, amount float64, acc string, extra map[string]any) {
		body := map[string]any{"id": id, "type": typ, "date": date, "amount": amount, "acc": acc}
		for k, v := range extra {
			body[k] = v
		}
		a.expect(201, A, "POST", "/api/v1/transactions", body)
	}
	add("i1", "income", "2026-01-05", 1000, "bca", nil)
	add("e1", "expense", "2026-01-06", 300, "bca", nil)
	add("e2", "expense", "2026-01-07", 10, "usd", nil) // 10 USD = 160,000 in the base currency
	add("x1", "transfer", "2026-01-08", 50, "bca", map[string]any{"to": "usd"})
	add("e3", "expense", "2026-02-01", 7, "bca", nil) // another period
	a.expect(201, A, "POST", "/api/v1/accounts/bca/adjustments", map[string]any{"balance": 12345, "date": "2026-01-09"})

	sum := func(q string) v1Summary {
		return decodeInto[v1Summary](t, a.expect(200, A, "GET", "/api/v1/transactions/summary?"+q, nil))
	}
	jan := sum("from=2026-01-01&to=2026-01-31")
	// the balance adjustment and the transfer are not income or expense
	if jan.Income != 1000 || jan.Expense != 300+160000 {
		t.Errorf("january income/expense = %v/%v, want 1000/160300", jan.Income, jan.Expense)
	}
	if jan.Count != 5 || jan.Total != 6 { // i1, e1, e2, x1 and the adjustment; e3 is in February
		t.Errorf("january count/total = %d/%d, want 5/6", jan.Count, jan.Total)
	}
	if got := sum("from=2026-01-01&to=2026-01-31&account=usd"); got.Expense != 160000 || got.Income != 0 {
		t.Errorf("account filter: %+v", got)
	}
	if got := sum("from=2026-01-01&to=2026-01-31&type=income"); got.Income != 1000 || got.Count != 2 { // the adjustment is an income row but earns nothing
		t.Errorf("type filter: %+v", got)
	}
	if got := sum(""); got.Total != 6 || got.Count != 6 {
		t.Errorf("no filter: %+v", got)
	}
	if st, body := a.req(A, "GET", "/api/v1/transactions/summary?from=bad", nil); st != 400 || decodeInto[apiErr](t, body).Code != "invalid_date" {
		t.Errorf("bad date: %d %s", st, body)
	}
	// a new user sees zero, never an error
	B := a.register("b@example.com", "B")
	if got := decodeInto[v1Summary](t, a.expect(200, B, "GET", "/api/v1/transactions/summary", nil)); got != (v1Summary{}) {
		t.Errorf("empty user: %+v", got)
	}
}

func TestV1AccountsReportUsage(t *testing.T) {
	a := newApp(t, 1000)
	A := a.register("a@example.com", "A")
	for _, id := range []string{"src", "dst", "sched", "idle"} {
		a.expect(201, A, "POST", "/api/v1/accounts", map[string]any{"id": id, "name": id, "type": "bank"})
	}
	a.expect(201, A, "POST", "/api/v1/transactions", map[string]any{"id": "t", "type": "transfer", "date": "2026-01-01", "amount": 5, "acc": "src", "to": "dst"})
	a.expect(201, A, "POST", "/api/v1/recurring-rules", map[string]any{"id": "r", "type": "expense", "amount": 1, "acc": "sched", "freq": "monthly", "next": "2999-01-01", "active": true})

	used := map[string]bool{}
	for _, x := range decodeInto[[]struct {
		ID    string `json:"id"`
		InUse bool   `json:"inUse"`
	}](t, a.expect(200, A, "GET", "/api/v1/accounts", nil)) {
		used[x.ID] = x.InUse
	}
	want := map[string]bool{"src": true, "dst": true, "sched": true, "idle": false} // destination and schedule count too
	for id, w := range want {
		if used[id] != w {
			t.Errorf("inUse[%s] = %v, want %v", id, used[id], w)
		}
	}
	// inUse agrees with what the delete rule enforces
	a.expect(204, A, "DELETE", "/api/v1/accounts/idle", nil)
	for _, id := range []string{"src", "dst", "sched"} {
		if st, _ := a.req(A, "DELETE", "/api/v1/accounts/"+id, nil); st != 409 {
			t.Errorf("deleting in-use account %s: %d, want 409", id, st)
		}
	}
}
