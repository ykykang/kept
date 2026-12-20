# Backend review: bottlenecks and API design

Senior-engineer review of the Kept backend after the DDD restructure. Every performance
claim below was **measured**, not guessed: 8-core laptop, one user with 20,000 transactions
(a heavy but realistic multi-year ledger), `go test` load harness against the real HTTP
stack and a real on-disk SQLite file.

## 1. Summary

The domain structure is healthy. The problems are in the **data access path** and the
**shape of the API**:

1. The whole app is served from one connection, so one heavy request stalls everyone.
   (Fixed in this change.)
2. `GET /api/state` returns *everything*, on every read and after every write. Cost grows
   linearly with the user's history, forever. (Open: needs an API change, see section 4.)
3. The API contract is stringly typed (errors are matched by regex on English text),
   has no versioning, paging, partial update or concurrency control.

## 2. Measurements

### Before and after (this change)

| Scenario | Before | After |
|---|---|---|
| Light user `GET /api/auth/me` while one heavy user hammers `GET /api/state` (6 parallel loops, 20k tx), p50 | 224 ms | < 1 ms |
| same, p99 | **950 ms** | **2 ms** |
| Same load with 5k tx, p99 | 159 ms | 2 ms |
| Heavy user `GET /api/state` throughput (20k tx) | 19.5 req/s | 24.5 req/s |
| `GET /api/state` with no data change: write transactions per call | 1 (+ commit) | 0 |

### Cost of one `GET /api/state` (20k transactions)

| Part | Time |
|---|---|
| Reading `transactions` (20,000 rows) | 62 ms (≈2.7 µs/row, the driver, not the index: dropping `ORDER BY` saves 7 ms, selecting 4 of 13 columns saves 30 ms) |
| JSON encoding | 12 ms |
| Net-worth snapshot sync | 2-4 ms |
| Recurring materialization | 0.1-0.2 ms |
| ETag (sha256) + gzip of the 3.4 MB body | the rest of the ≈104 ms |
| Payload | 174 KB (1k tx) → 865 KB (5k) → 3.4 MB (20k) |
| Allocations | 58 MB and 500k allocs per request |

### Other

| Operation | Time |
|---|---|
| `PUT /api/state` (import) with 20k transactions | 1.3 s, holding the only write connection |
| Login (argon2id, 64 MiB) | ≈75 ms CPU each; already bounded by a semaphore (4), so not a finding |

## 3. Findings

### Fixed in this change

**F1 (P0) Head-of-line blocking from a single connection.** `SetMaxOpenConns(1)` serialised
every query of every user, including the per-request session lookup. A 100 ms state read
made every other request wait; with a few heavy users p99 of trivial endpoints reached
a second. Fix: a **writer pool** (1 connection, unchanged rule: never open a second query
while a `*sql.Rows` is open) plus a **reader pool** (`database.OpenReader`, 2-8
connections, `query_only`). WAL lets readers run in parallel with the writer and with each
other, and `dbtx.UnitOfWork.View` runs a use case in one read transaction, so a state read
also sees one *consistent* snapshot (before, it was consistent only because everything
was serialised).

**F2 (P0) A GET that writes.** `GET /api/state` ran `ProcessDue` and an unconditional
upsert of the current net-worth snapshot inside a write transaction: every read was a
write commit that blocked all other work. Now: due recurring items are materialised in a
short write of their own (≈0.2 ms, only writes if something is due); the heavy load runs on
the reader pool; `networth.Sync` reads first and writes only when a snapshot is missing or
changed. Covered by `TestStateReadIsWriteFreeWhenNothingChanged` and
`TestReadsDoNotNeedTheWriterConnection`.

**F3 (P1) `synchronous=FULL` in WAL mode.** The default fsyncs on every commit. Set to
`NORMAL` (also `temp_store=MEMORY`, 16 MB page cache per connection). In WAL mode this
cannot corrupt the file; the only trade-off is that a power cut (not an app crash) may
lose the last few commits. Use Litestream or a backup job if that is not acceptable.

**F4 (P1) Missing foreign-key indexes.** Composite foreign keys `(user_id, to_acc)` and
`(user_id, cat)` are checked on every parent delete; without an index each account or
category delete scanned all of the user's transactions. Added `idx_tx_to`, `idx_tx_cat`.

**F5 (P2) No graceful shutdown.** `ListenAndServe` was killed mid-request and the WAL
was left behind.
`Run` now handles SIGINT/SIGTERM: stop accepting, drain in-flight requests (15 s), close
the pools so SQLite checkpoints. The same context stops the Telegram reminder loop.

### Open, ranked

**O1 (P0, needs API change) Everything on every read, and after every write.**
The frontend's `mutate()` does the write and then `GET /api/state`. Adding one coffee
therefore moves 3.4 MB (for a 20k-tx user) and costs ≈100 ms of server CPU. Cost is
O(total history), the user's own success makes the app slower, and the server cannot
cache or skip any part of it. F1 stops it hurting *other* users, but not the heavy user.
Section 4 is the fix.

**O2 (P1) Stringly-typed error contract.** The server sends `{"error": "<English text>"}`
and `frontend/src/lib/api-errors.ts` translates it with ~110 regexes. Any wording change on
the server silently breaks the translation. Return a stable `code` and `params`.

**O3 (P1) Telegram webhook.** `HandleMessage` takes one **global** mutex and sends the
reply (an outbound HTTP call, up to 10 s) while holding it, so one slow chat delays every
other user's messages. There is no `update_id` de-duplication, so a Telegram retry can
record a transaction twice. Fix: acknowledge immediately, process per chat (keyed worker
or a small queue), de-duplicate on `update_id` (keep the last N ids, or a table with a TTL).

**O4 (P1) Money as `float64` / `REAL`.** Amounts are summed in floating point and stored
as `REAL`. Rupiah hides it, but with USD/EUR and conversions `0.1 + 0.2` style drift will
appear in balances and in snapshot equality. Move to integer minor units
(`amount_minor INTEGER` + currency exponent) before there is much data to migrate. This is
a correctness issue, not a performance one, and it gets more expensive every month.

**O5 (P2) Migrations are `CREATE IF NOT EXISTS` plus column probes.** There is no version
number, so there is no way to run "migration 7 once", to order changes, or to know what a
production database looks like. Use `PRAGMA user_version` with a numbered list of steps
(a 40-line runner; no library needed).

**O6 (P2) Import is row-by-row through use cases.** 1.3 s for 20k transactions while it
holds the writer. Fine for a rare operation; if it grows, add a bulk path with one
prepared statement and move big imports to a background job (`POST /imports` → `202`).

**O7 (P2) Single process.** Rate limiter, quote cache and the Telegram mutex live in
memory, so the app cannot run as two replicas. That is fine for SQLite (one writer anyway).
Move to Postgres only when one of these becomes true: more than ≈50 sustained writes/s,
a need for more than one app instance, or a recovery objective SQLite + Litestream cannot meet.
Until then SQLite on one box is the right choice and far cheaper to run.

## 4. API design

### What is wrong today

| Issue | Evidence | Consequence |
|---|---|---|
| God resource | `GET /api/state` returns 16 collections; `PUT /api/state` replaces everything | O(N) reads; import and "reset" are a PUT on a read model |
| No partial update | `PUT` carries the full object (frontend sends `{...src, ...changes}`) | two tabs overwrite each other's fields silently (lost update) |
| No concurrency control | no `ETag`/`If-Match` on writes | same |
| No paging or filtering | `transactions` is returned whole | payload grows without bound |
| Inconsistent paths | `/api/invest/events`, `/api/income-types`, `/api/budget-base/{month}`, `/api/fx/{cur}`, `/api/currency`, `/api/plan`, account management under `/api/auth/*` | hard to guess, hard to document |
| Inconsistent success codes | `adjust` answers 200 or 201 with different bodies; creates return 201 without `Location` | clients special-case |
| Errors are prose | see O2 | translation by regex |
| No versioning | all under `/api/` | any change is a breaking change |
| Create is not idempotent | `POST` with `id: ""` makes a new row on every retry | double-click or network retry duplicates a transaction |

### Target shape (`/api/v1`)

Resource-oriented, one concern per endpoint, small things bundled, big things paged.

| Endpoint | Purpose |
|---|---|
| `GET /api/v1/bootstrap` | the **bounded** data every screen needs: user, plan, prefs, accounts, buckets, categories, goals, loans, currency + FX, income types. Small by construction (tens of rows), cacheable, ETag from a per-user revision |
| `GET /api/v1/transactions?from=&to=&acc=&type=&q=&limit=&cursor=` | keyset paging on `(date, id)`, newest first. Default window = current + previous month |
| `POST/GET/PATCH/DELETE /api/v1/transactions/{id}` | `PATCH` sends only changed fields; `If-Match: <rev>` → `412` on a stale write; client-generated ids make `POST` idempotent (`409` with the existing resource on replay) |
| `GET /api/v1/summary?month=YYYY-MM` | server-side aggregates (spent per category, income, savings, budget status) so the dashboard no longer needs the whole history |
| `GET /api/v1/reports/...` | the same, for longer ranges (cash-flow, net-worth series) |
| `GET /api/v1/networth/snapshots` | already stored; just expose it |
| `POST /api/v1/imports` / `GET /api/v1/export` | replace `PUT/GET /api/state`; import may return `202` + job id when large |
| `GET /api/v1/changes?since=<rev>` | optional: everything that changed since a revision, for cheap sync and multi-tab freshness |

Conventions for the whole surface:

- **Writes return the changed resource and the new `rev`** (`{"data": {...}, "rev": 1234}`), so the client updates its cache and does **not** refetch the world.
- **Per-user revision.** One integer incremented in the same transaction as any write. It gives `ETag`s that are decided *before* loading anything (an unchanged `bootstrap` costs one indexed read), `If-Match`, and `changes?since=`.
- **Errors** (RFC 9457 `problem+json` subset): `{"code": "account_in_use", "message": "...", "params": {"count": 3}, "fields": {"amount": "must_be_positive"}}`. The frontend keys translations on `code`.
- Consistent kebab-case plural nouns; commands that are not CRUD stay as `POST /resource/{id}/<verb>` (`adjust`, `payments`).
- `Location` on `201`; `204` on delete; `Retry-After` on `429` (already done).

### Status (what exists now)

Done in code, backend only (the frontend does not use it yet): the error `code`/`params` contract on every
response, and `/api/v1` for accounts (with server-computed balance), transactions (keyset paging and filters),
recurring rules, buckets, categories, income types, budgets, goals, loans, currency and FX, and preferences. Reference:
`docs/technical.md`, section "API v1". Measured on the 20k-transaction user:

| Request | Time | Allocations |
|---|---|---|
| `GET /api/state` | 65 ms | 58 MB |
| `GET /api/v1/transactions` (first page, 50 rows) | 0.5 ms | 0.2 MB |
| `GET /api/v1/accounts` (balances for all accounts) | 15 ms | 25 KB |

**Bootstrap (migration step 3, read side).** `GET /api/v1/bootstrap` returns everything the screens need that does not grow with
history; accounts come with server-computed balances. Same 20k-transaction user: 26 ms / 0.3 MB / 903 allocations, against 107 ms / 62 MB /
521k allocations for `GET /api/state`. The frontend loads it at start and after every change (it replaced `/api/state`; see below).
Code: `internal/app/bootstrap.go`, tests in `bootstrap_test.go`.

**First frontend slice: the Transactions page.** It no longer reads `S.tx`: the period (`periodStart`/`periodEnd` of the
selected month, so custom cycle days still work) and account go to the server as `from`/`to`/`account`; type and search are
server-side too (search is debounced); the header totals come from `transactions/summary`; the list pages with "Load more";
CSV export follows the cursor to fetch every matching row. Code: `frontend/src/lib/ledger.ts` (`useTxList`, `useTxSummary`,
`fetchAllTx`). The global `/api/state` still loads for the other pages, so the *page* is on v1 but the app-wide cost only drops
when the last consumer of `S.tx` moves (dashboard, budget, reports, accounts, goals, recurring, investments, quick-add).

**`/api/state` retired.** The last consumers of `S.tx`, `S.snapshots`, `S.invEvents` and `S.invPrices` moved to server-side read
models, and `GET`/`PUT /api/state` were removed. What replaced the client-side arithmetic (`calc.ts`):

| Was computed in the browser from every transaction | Now |
|---|---|
| Month income/expense, budget income, spend per category, daily spend, biggest expenses, income by type, streak days | `GET /api/v1/summary?from&to[&account][&top]` |
| Goal progress and deposit count | `progress`, `deposits` on each goal in `bootstrap` (server sums the goal's flows) |
| Net worth, monthly snapshots | `GET /api/v1/networth` (the stored history is refreshed by that read, in a short write before the snapshot opens) |
| Positions, P/L, dividends, event list | `GET /api/v1/investments` (`investing/domain/portfolio.go`) |
| Account balances | `balance` on each account in `bootstrap` |
| Open an old transaction, "any transactions yet?" | `GET /api/v1/transactions/{id}`, `transactionCount` in `bootstrap` |
| Backup and restore | `GET /api/v1/export`, `POST /api/v1/imports` (all or nothing), `DELETE /api/v1/data` (reset) |

Two things are still approximated on purpose: category suggestions and favourites learn from the newest 300 transactions (not all of them),
and the "days in a row" streak looks back 90 days. Both are bounded so the cost does not grow with history.

Known limits of what is built: `accounts` still aggregates every transaction in SQL (O(N) but cheap and allocation-free; keep
a materialised balance column only if it shows up in a profile); `/api/v1` has no `rev`/`If-Match`/`PATCH` yet (steps 2 and 5
below); net-worth snapshots are only refreshed by `GET /api/state`, so they are deliberately **not** exposed in v1 until their
refresh has a home of its own; investments, `reports/monthly`, `/me` and export/import are the next block.

### Migration without a big bang

The legacy `/api/*` keeps working while v1 is added next to it; each step ships on its own and keeps the app green.

1. **Error codes** (additive): add `code`/`params` next to `error`; switch `api-errors.ts` to codes; remove the regexes. *Small, no risk.*
2. **Per-user `rev`** + early `304` on `bootstrap`/`state`. Mutations return `rev`. *Small.*
3. **Split read**: `bootstrap` + paged `transactions`. Frontend keeps the full list **only** on screens that truly need it (ledger list is paged; search is server-side).
4. **`summary`/`reports` endpoints** and move `lib/calc.ts` aggregations that need all history to the server. *This is the real cost of the whole plan: the dashboard currently computes everything client-side from the full list, so paging is only possible once those aggregates have a server home.*
5. **PATCH + If-Match**, client-generated ids.
6. Retire `GET/PUT /api/state` last.

Order of value per effort: 1 → 2 → 3/4 → 5. After step 3 the per-request cost stops growing with history, which is the one structural problem this review found that tuning cannot fix.

## 5. What was changed in code

| Area | Change |
|---|---|
| `platform/dbtx` | `UnitOfWork.Read` + `View` (read-only transaction on the reader pool; joins an outer transaction) |
| `platform/database` | `OpenReader`; pragmas `synchronous(NORMAL)`, `temp_store(MEMORY)`, `cache_size`; indexes `idx_tx_to`, `idx_tx_cat` |
| `networth/app` | `Sync` reads first, writes only when something changed |
| `identity/app` | `Authenticate` uses `View` (session lookup off the writer) |
| `ledger`, `goals`, `lending`, `currency`, `preferences` (`rest`) | `RegisterV1`: the `/api/v1` routes; ledger gained `AccountsWithBalance` and `TransactionPage` (domain `TxQuery`/`TxCursor`, SQL `Balances`/`Page`) |
| `platform/kernel`, `platform/httpx` | `Error.Code`/`Params`, `kernel.WithCode`, one error body shape, `httpx.WriteCode`; gzip writers pooled (a fresh one allocates ~800 KB per response) |
| `app/middleware.go` | `serveSnapshot`: v1 GETs run in a read-only snapshot |
| `app/server.go` | `getState` = short write (due recurring) → read-pool snapshot → conditional snapshot write; `Run` handles SIGINT/SIGTERM with graceful drain |
| tests | `concurrency_test.go` (reads do not need the writer; a state read with no change writes nothing) |

## 6. How to re-measure

`go test ./internal/app -run '^$' -bench BenchmarkState -benchmem` measures one heavy state read.
The contention numbers came from a throwaway harness: N goroutines looping `GET /api/state`
for a 20k-transaction user while a second user times `GET /api/auth/me`; rebuild it when
changing the data path, and compare p99 of the *light* user (that is the number that tells
you whether one tenant can still hurt the others).
