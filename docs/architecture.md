# Architecture

The backend follows classic DDD, one bounded context per package. It was migrated step by step
(strangler pattern); the app kept running and every test stayed green at each stage.

The concepts and the reasoning behind the decisions are explained in
[ddd-learning-notes.md](ddd-learning-notes.md).

## Grouping

```
CORE
  ledger        accounts, transactions, recurring, buckets, categories, budget

SUPPORTING (use ledger through ports)
  lending       debts & receivables
  investing     stocks, events, prices
  goals         savings goals
  currency      currencies and exchange rates

GENERIC
  identity      users, sessions, password reset, email verification, plan

NOT contexts
  telegram      adapter (another entry point into the use cases)
  preferences   plain CRUD with a schema
  networth      read model (net-worth snapshots); GET /api/state combines all contexts
```

Dependency direction between contexts (never circular):

```
lending ─┐
investing ├──▶ ledger ──▶ currency
goals ────┘
telegram (adapter) ──▶ ledger, lending, currency
networth (read model) ◀── fed by ledger, investing, lending, currency
identity  ── stands alone (notifies others through listeners)
```

## Status

Every context is migrated. All tests stay green.

| Context | Package | Notes |
|---|---|---|
| ledger | `internal/ledger` | core |
| lending | `internal/lending` | |
| currency | `internal/currency` | raises the `BaseChange` event |
| investing | `internal/investing` | quotes provider in `investing/quotes` |
| goals | `internal/goals` | |
| networth | `internal/networth` | read model: monthly snapshots (`domain` builds them from inputs) |
| identity | `internal/identity` | argon2 hasher in `identity/argon2`, mail in `identity/mail` |
| telegram | `internal/telegram` | adapter: Bot API client in `telegram/bot` |
| preferences | `internal/preferences` | scope/key schema and merge rules |
| platform | `internal/platform` | `kernel`, `dbtx`, `httpx`, `database`, `ratelimit` |

## Repository layout

```
cmd/kept/            entry point (calls app.Run)
embed.go             go:embed of the built frontend (web/)
internal/app/        composition root: wiring, routes, middleware, *_glue.go adapters, the State read model
internal/<context>/  domain, app, sqlite, rest (+ small adapters such as argon2, mail, bot, quotes)
internal/platform/   shared kernel and infrastructure (no business rules)
frontend/            React + Vite source
```

`internal/app` is the only package that knows every context. It builds each service, connects
the ports between contexts with anti-corruption adapters (`*_glue.go`), registers the routes and
runs the middleware. It also holds the integration tests, which exercise the whole system over HTTP.

## Layout of one context (example: `internal/ledger`)

```
domain/   Entities, aggregates, business rules, Repository interfaces.
          Imports neither database/sql, net/http, nor other contexts.
app/      Use cases (Service), DTOs, and ports to other contexts.
sqlite/   Repository implementation (persistence adapter).
rest/     HTTP handlers (transport adapter).
```

```
rest ──▶ app ──▶ domain ◀── sqlite
```

## Rules

1. Business rules live only in `domain`. If a business `if` shows up in `app` or `rest`, move it.
2. Contexts never import each other's `domain`. They talk through ports in `app` and adapters.
3. Domain errors use `kernel.Error`. The mapping to HTTP status codes lives only in `platform/httpx`.
4. One use case = one transaction (`uow.Do`). Repositories take their connection from `dbtx.Conn(ctx, ...)`.
5. The domain has no JSON tags. The API shape lives in the DTOs (`app/dto.go`).
6. Code, comments, and docs are written in English.

## Adapters between contexts (`internal/app/*_glue.go`)

A context never imports another. Where it needs something, it declares a port in its `app`
package, and the composition root implements it by calling the other context's service.

| File | Port implemented | Translates |
|---|---|---|
| `lending_glue.go` | Lending needs Ledger | loan entry to ledger transaction (converted to the account's currency) |
| `investing_glue.go` | Investing needs Ledger | buy/sell/dividend to ledger transaction and itype |
| `goals_glue.go` | Goals needs account lookup; Networth inputs | goal account check; snapshot inputs from all contexts |
| `telegram_glue.go` | Telegram needs Ledger, Lending, Currency | chat commands to use cases; loans/recurring to reminders |
| `ledger_glue.go` | wiring of Ledger | |
| `identity_glue.go`, `currency_glue.go` | wiring | environment settings |

Domain events and listeners wired in `server.go`: Currency's `BaseChange` rescales Ledger,
Lending and Goals and resets Networth; Ledger's account-removed listener detaches Goals; Identity's
registration listener seeds Ledger's defaults.

## Known compromises

- The State read model (`GET/PUT /api/state`) lives in `internal/app/state.go`. Replacing all of a
  user's data on import runs a `DELETE` over the context tables directly.
- Repositories may run SQL touching neighbouring tables because there is one database with
  composite foreign keys. Deleting a user (`identity/sqlite`) lists the tables other contexts own.
- Stored values that are data, not code, stay Indonesian (default category names, the `Pinjaman`
  and `Penyesuaian` itypes, bot replies, email bodies).
