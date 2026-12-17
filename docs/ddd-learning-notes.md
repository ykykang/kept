# DDD learning notes, from refactoring Kept

These notes were written while migrating the Kept backend to DDD. Every example comes from
this repo, so you can open the code next to them. Order: the way of thinking first, then the
code patterns, then the traps found along the way.

Code references:
- `internal/lending/` the first finished context (an aggregate with clear invariants).
- `internal/ledger/` the core domain (accounts, transactions, recurring, budget).
- `internal/platform/` shared kernel and common infrastructure.

---

## 1. Why DDD, and when NOT to use it

DDD pays off when **business rules are many and change often**. Real business rules in Kept:
- A debt payment may not exceed the remaining debt.
- A transaction of type "Pinjaman" (loan) cannot be created manually, only by the debts & receivables feature.
- A cross-currency transfer needs a received amount computed from the exchange rate.
- A recurring transaction on the 31st must land on 28/29 February.

Before the refactor these rules were scattered across HTTP handlers, SQL queries, and helper
functions in a single `package main`. Afterwards each rule has one home and can be tested
without a database.

**When it is not needed:** parts that just store and fetch data without rules (in Kept:
`preferences`). Full DDD there only adds files. Declining DDD for that part is the correct DDD decision.

---

## 2. Strategic DDD: splitting the problem

### Subdomains: parts of the business, grouped by value

| Kind | Meaning | In Kept |
|---|---|---|
| Core | The reason this app exists | Ledger: accounts, transactions, budget |
| Supporting | Important but not the differentiator | Lending, Investing, Goals, Currency |
| Generic | Problems every app has | Identity, email, preferences |

Core gets the most attention. Generic should be kept as simple as possible or bought off the shelf.

### Bounded context: a boundary inside which one term has one meaning

"Loan" in **Lending** is an aggregate with payments and a remaining balance. In **Ledger**,
"Loan" is just a label (`itype`) on a transaction. Two meanings means two contexts. Forcing one
model to serve both makes that model bloated.

### Context map: who may know whom

```
lending ─┐
investing ├──▶ ledger ──▶ currency
goals ────┘
```

An arrow means "depends on". Golden rule: **no circular arrows**. The old code broke it
(`store.go` called `listLoans` and `listGoals`, while loans called `insertTx` owned by store).
That is why this refactor matters.

### Deciding questions: "which context does this belong to?"

1. Does it have business rules of its own? If not, don't make it a context (plain CRUD).
2. If this feature were deleted, would the others keep working? Yes means supporting; no means core.
3. Must it always be consistent with the rest within one database transaction? Then it is the same context.
4. Does the term mean something else elsewhere? Then it is a separate context.
5. Is the dependency arrow circular? Then something is in the wrong place.

### Mapping of Kept's features

| Feature | Home | Reason |
|---|---|---|
| Accounts, transactions, recurring, buckets, categories | ledger | one DB transaction, bound by FKs |
| Debts & receivables | lending | its own rules (remaining balance, payments) |
| Stocks, prices | investing | its own rules |
| Savings goals | goals | its own rules |
| Exchange rates and currencies | currency | used by many contexts |
| Login, sessions, password reset | identity | generic |
| Telegram bot | adapter, not a context | just another entry point into use cases |
| Daily reminders | adapter + query | reads data, no rules of its own |
| UI preferences | plain CRUD | no business rules |
| Net worth, `/api/state` | read model | combines many contexts |

---

## 3. Tactical DDD: patterns inside the code

Layout of one context:

```
domain/   pure business rules (no database/sql, net/http, other contexts)
app/      use cases; orchestrate domain, repositories, and ports
sqlite/   persistence adapter
rest/     HTTP adapter
```

Import direction: `rest → app → domain ← sqlite`. The domain imports nobody.

### Entity

An object with an identity (`ID`). Two `Account`s with the same name but different IDs are
different objects. Example: `ledger/domain.Account`, `Transaction`.

### Value object

An object without identity, defined by its value, immutable. Example: `lending/domain.Direction`
(`Lent`/`Borrowed`) and `Flow` (`Inflow`/`Outflow`). Two `Lent` values are the same thing.

### Aggregate and aggregate root

A cluster of objects treated as one unit. Changes only go through the **root**, so invariants
cannot be broken from outside.

`Loan` is a root with `Payment`s inside. Note that its fields are private:

```go
type Loan struct { id string; amount float64; payments []Payment; ... }
func (l *Loan) RecordPayment(d PaymentDraft, ...) (Payment, error)  // the only way
```

There is no way to add a `Payment` without passing the "may not exceed the remaining balance"
check. If the fields were public, anyone could do `loan.Payments = append(...)` and the invariant
would be broken.

A pragmatic note: `Account`, `Bucket`, and `Category` in Ledger are **not** fully encapsulated
(public fields). The reason: they have no invariants that involve other objects, only field
validation. Full encapsulation there just adds getters. Rule of thumb:
**encapsulation should be proportional to the invariants being protected**.

### Repository

An interface for a "collection of aggregates" from the domain's point of view. **The interface
lives in the domain**, the SQL implementation in `sqlite/`.

```go
// domain/repository.go
type Repository interface { Get(ctx, owner, id) (*Loan, error); Update(...); ... }
// sqlite/repository.go
type Repository struct{ db *sql.DB }   // implementation
```

A fair question: "we will never switch to MongoDB, so why an interface?" The honest answer:
the main benefit is not swapping databases, but (a) the domain can be tested without a DB,
and (b) the dependency direction is inverted so SQL does not leak into business rules.
What is deliberately **not** done here: abstractions beneath the repository (query builders,
an ORM, generic adapters). The repository contains SQLite SQL directly.

### Application service (use case)

It orchestrates; it does not decide rules. Example `lending/app.Service.AddPayment`: fetch the
`Loan` from the repository, call `loan.RecordPayment(...)` (the rule is in the domain), save,
then ask Ledger to record the money movement. If there is an `if` about a business rule in
here, that is a sign it should move to the domain.

### Domain service / specification

A rule that needs information from outside the object. `Transaction.Validate(ref References)`:
the domain asks "does this account exist?", "does this category exist?", but does not care where
the answer comes from. The application layer supplies `References` from repositories. The
result is that the rules stay pure and can be tested with fakes (see `ledger/domain/domain_test.go`).

### Port and adapter (hexagonal)

A port is an interface a context needs from the outside world. An adapter is its implementation.

- Lending needs Ledger: port `lending/app.Ledger`, adapter in `lending_glue.go`.
- Ledger needs exchange rates: port `ledger/app.Currencies`, adapter in `ledger_glue.go`.

A port is defined by **the one that needs it**, in the needer's vocabulary. Lending says
"record an inflow/outflow entry", not "insert into the transactions table".

### Anti-corruption layer

An adapter that translates between two models so one model is not polluted by the other.
`lendingLedger` translates `lendingapp.Entry{Flow: Outflow}` into
`Tx{Type: "expense", Itype: "Pinjaman"}`. Lending never knows the string `"Pinjaman"`.

### Unit of work

One use case = one database transaction, even when it touches several contexts.
`platform/dbtx.UnitOfWork.Do` opens a transaction and stores it in the `context.Context`.
Repositories call `dbtx.Conn(ctx, db)` and automatically join the same transaction.
Result: creating a loan (Lending) + recording its transaction (Ledger) is atomic, and neither
context knows about `sql.Tx`.

### Domain event (simple form)

`ledger/app.AccountRemovalListener`: when an account is deleted, Ledger notifies listeners,
and Goals detaches its references to that account. It is dispatched synchronously inside the
same transaction. Ledger does not need to know Goals exists. This form is enough for a
monolith; no message broker is needed.

A richer example is Currency's `BaseChange`. Changing the base currency must rescale amounts in
Ledger, Lending and Goals and reset Networth. Currency raises one event with the factor and the
decimals; each interested context registers a listener, and all of them run inside the same
transaction. Currency imports none of them. Adding a new context that stores money means adding
one listener, not editing Currency. Identity does the same with registration: it only exposes
`OnRegistered`, and the composition root connects Ledger's `SeedDefaults` to it.

### Shared kernel

A small amount of deliberately shared code: `platform/kernel` (error kinds), `platform/dbtx`,
`platform/httpx`. It must stay small and stable. Every addition affects all contexts.

### Semantic errors

The domain must not know HTTP. It returns `kernel.Invalid / NotFound / Conflict`. Only
`platform/httpx.WriteErr` maps them to 400/404/409. Changing the transport (e.g. gRPC or the
Telegram bot) does not touch the business rules.

### DTO

Structs with JSON tags live in `app/dto.go`, not in the domain. The domain has no `json` tags.
Conversion from domain to DTO happens in a single file. If the API shape changes, the domain
does not.

---

## 4. Migration strategy: strangler

Rewriting everything at once is risky. What is used here:

1. Keep all the old tests as a safety net.
2. Move **one context** to `internal/<name>`.
3. Legacy code that still calls it is connected through **type aliases** and **thin adapters**
   (example: `type Account = ledgerapp.AccountDTO` in `store.go`).
4. Run the whole test suite. Green, then move on to the next context.
5. Adapters and aliases disappear as the contexts they bridge are moved.

Chosen order: platform, Lending (the clearest aggregate, good for learning), then Ledger (the
core, used by everything). The reverse order (Ledger first) would force Lending to be written twice.

Final order: platform, Lending, Ledger, Currency, Investing, Goals + Networth, Identity,
Telegram, Preferences, and finally the leftovers (database schema, receivable migration, state
read model). Legacy `package main` became `internal/app`, which ends as the composition root.

### Composition root

The one place allowed to know every context. It creates the services, plugs the adapters between
them, registers listeners and routes, and starts the server. Everything else depends on
interfaces it owns. A good sign: when `internal/app` shrank to wiring, glue adapters and the
integration tests, the migration was done.

---

## 5. Traps found along the way

- **Import cycles.** Legacy code called itself in circles (`store.go` to `loans.go` to
  `store.go`). Go forbids packages importing each other. This is not an annoyance; the compiler
  forces the context map to be acyclic. The fix is port + adapter, not a direct import.
- **One database schema, many contexts.** Composite foreign keys bind tables across contexts.
  For now repositories may still run SQL that touches neighbouring tables (e.g. `DeleteCategory`
  clears `cat` on transactions). This is a conscious compromise and is documented; if the
  contexts ever get separate databases, this is the first thing to replace with an event.
- **Transaction context via `context.Context`.** Convenient, but easy to get wrong if a function
  forgets to pass `ctx` along. Rule: every repository method takes `ctx` as its first argument.
- **Don't return domain objects to HTTP.** The domain has private fields and no JSON tags.
  Always go through a DTO.
- **Validation in two places is normal, but tell the kinds apart.** Is the JSON well-formed?
  That is transport. "Payment exceeds the remaining balance"? That is the domain.
- **Error messages are part of the API contract.** Tests and the frontend depend on the message
  text. During the refactor messages were preserved exactly; changing one is an API change.
- **Mutual dependencies need late binding.** Investing needs Ledger to record a trade, and Ledger
  needs Investing to know whether a transaction is managed by a trade. Neither may import the
  other. Ledger exposes `UseInvestments(...)` with a no-op default, and the composition root
  connects them after both exist.
- **A read model is not a context.** Net-worth snapshots and `GET /api/state` combine data
  from many contexts. Networth's domain only knows how to add things up; the composition root
  collects the inputs. Do not give it repositories of other contexts.
- **Generic CRUD deserves one helper.** `httpx.Collection` registers POST/PUT/DELETE for any
  resource from three use-case functions, so Ledger and Goals handlers stay tiny.
- **Auth is a bounded context too.** Identity owns users, sessions, password reset and email
  tokens. Other contexts only receive an owner id through the request context.
- **Keep the legacy DB conversions out of the contexts.** The old "receivable account to loan"
  conversion is a data migration; it lives in `platform/database` next to the schema.
- **Domain tests become cheap.** `lending/domain/loan_test.go` and `ledger/domain/domain_test.go`
  run without a database or HTTP, in milliseconds. That is one of the most noticeable payoffs.

---

## 6. Short glossary

| Term | One-sentence meaning |
|---|---|
| Ubiquitous language | Terms in the code match terms in the business (`Settled`, `OpeningFlow`) |
| Bounded context | The boundary within which one model and its terms apply |
| Aggregate | A group of objects that is consistent as one unit |
| Aggregate root | The one and only entry point to an aggregate |
| Invariant | A rule that must always hold (payments ≤ remaining) |
| Repository | A collection of aggregates from the domain's point of view |
| Port | An interface a context needs |
| Adapter | An implementation of a port (SQLite, HTTP, another context) |
| ACL | A translator between models so they do not pollute each other |
| Unit of work | One use case, one transaction |
| Shared kernel | A small amount of deliberately shared code |
| Read model | A combined view of data for reading, without business rules |

---

## 7. Further reading

- Eric Evans, *Domain-Driven Design* (the blue book). Heavy; read the strategic parts first.
- Vaughn Vernon, *Domain-Driven Design Distilled*. Short, good for beginners.
- Three Dots Labs, *Go Domain-Driven Design* (articles and the wild-workouts repo). Idiomatic DDD in Go.
- Alistair Cockburn, "Hexagonal Architecture". The origin of ports and adapters.
