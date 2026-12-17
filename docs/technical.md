# Kept: technical notes

A multi-tenant personal-finance app: Go backend (stdlib `net/http`) + SQLite (modernc.org/sqlite, no CGO), with the frontend in `web/` (embedded via `go:embed`).

For the backend's internal structure (bounded contexts, layers, migration status) see [architecture.md](architecture.md).

## Running

    go run ./cmd/kept

Open http://localhost:8080. Users sign up themselves (`POST /api/auth/register`); every account has its own isolated data and is seeded with 50/20/10/20 buckets, categories, and default income types.

Environment:

| Var | Default | Purpose |
|---|---|---|
| `PORT` | 8080 | HTTP port |
| `DB_PATH` | `data/kept.db` | SQLite file; the folder is created if missing. All database files (`-wal`, `-shm`, `.bak`) stay in it |
| `COOKIE_SECURE` | (empty) | `1` = the session cookie is always `Secure` (required in production) |
| `TRUST_PROXY` | (empty) | `1` = trust `X-Forwarded-For` (last entry) for the rate-limit IP and `X-Forwarded-Proto` for the Secure flag. Enable only behind a trusted reverse proxy |
| `APP_BASE_URL` | `http://localhost:8080` | base for links in emails (`/?reset=<token>`, `/?verify=<token>`) |
| `SMTP_HOST`, `SMTP_PORT`, `SMTP_USER`, `SMTP_PASS`, `MAIL_FROM` | (empty) | SMTP (port 587 = STARTTLS, 465 = implicit TLS). When `SMTP_HOST` is empty, emails (including links) are only printed to the server log |
| `TELEGRAM_BOT_TOKEN`, `TELEGRAM_WEBHOOK_SECRET`, `TELEGRAM_BOT_USERNAME` | (empty) | Telegram bot; without a secret the webhook returns 404 |
| `REMINDER_TZ` | `Asia/Jakarta` | time zone of the daily Telegram reminder (see Debts & receivables) |
| `PLAN_FREE_MAX_ACCOUNTS`, `PLAN_FREE_MAX_TX_PER_MONTH` | 0 (unlimited) | free-plan limits; currently informational only in `GET /api/plan` (not enforced) |

If `DB_PATH` holds the old single-user schema (no `user_id`), the file is moved to `<DB_PATH>.bak` and a new DB is created (a warning is logged; old data is not migrated).

## Auth

- Passwords: argon2id (m=64MiB, t=2, p=2, random 16-byte salt), stored as a PHC string. Length 8-128 characters.
- Sessions: random 32-byte token; the DB stores only its SHA-256. The `session` cookie (HttpOnly, SameSite=Lax, Path=/, Secure over HTTPS or with `COOKIE_SECURE=1`) is valid for 30 days (not sliding). Expired sessions are purged every 10 minutes.
- A failed login is always `401 {"error":"wrong email or password"}`, and still computes a dummy hash.
- In-memory rate limit: 10 attempts / 15 minutes per IP and per email for login and register, and per user for change-password / delete-account; past the limit -> 429. (State is lost on restart and not shared between instances.)
- Endpoints:
  - `POST /api/auth/register {email,password,name}` -> 201 `{user}` + cookie (409 if the email exists)
  - `POST /api/auth/login {email,password}` -> 200 `{user}` + cookie
  - `POST /api/auth/logout` -> 204
  - `GET /api/auth/me` -> 200 `{user}` / 401
  - `POST /api/auth/password {current,new}` -> 204; all of the user's other sessions are revoked (wrong current password -> 403)
  - `DELETE /api/auth/account {password}` -> 204; deletes the user and all their data (right to erasure)
- Every `/api/*` route except register/login/logout requires a session, otherwise `401 {"error":"unauthorized"}`.
- CSRF: any method other than GET/HEAD under `/api/` requires the header `X-Requested-With: keuangan`, otherwise 403.
- Body limit: 5 MB for `PUT /api/state`, 64 KB for everything else (413).
- Every successful `GET /api/*` carries an `ETag` + `Cache-Control: private, no-cache`; a matching `If-None-Match` is answered with `304` and no body. Bodies >= 1 KB are gzipped when the client supports it.
- Per-user settings, split by area: `GET /api/prefs/{scope}` -> `{data,exists}` (`exists=false` = never saved; the client uses it for a one-time migration from localStorage), `PUT /api/prefs/{scope} {data}` merges keys (a `null` value deletes). Scopes: general, features, budget, accounts, transactions, dashboard, tour, email; keys and types are validated (`internal/preferences/domain`).
- Code map: see [architecture.md](architecture.md). Middleware (ETag/gzip, security headers, logging) lives in `internal/platform/httpx`; the CSRF/session guard in `internal/app/middleware.go`; the state read model in `internal/app/state.go`.

## Password reset, email verification, plan

- `POST /api/auth/forgot {email}` -> always 204 (does not leak whether the email exists); random 32-byte token (only its SHA-256 is stored), valid for 1 hour, sent as `${APP_BASE_URL}/?reset=<token>`. Rate limit 5/hour per IP+email (429).
- `POST /api/auth/reset {token,password}` -> 204; all of the user's sessions are revoked. A wrong/used/expired token -> 400 `invalid or expired link`.
- Register sends a verification email (24 hours, `/?verify=<token>`). `POST /api/auth/verify {token}` (public) -> 204/400. `POST /api/auth/resend-verification` (session) -> 204, 409 if already verified, 3/hour per user. Verification does not block usage.
- User JSON: `{id,email,name,verified,plan}`. `GET /api/plan` -> `{plan,limits:{accounts,transactionsPerMonth},usage:{accounts,transactionsThisMonth}}` (0 = unlimited; not enforced yet).
- These endpoints are public but still require the `X-Requested-With` header.

## Telegram bot

1. Create a bot through @BotFather and set `TELEGRAM_BOT_TOKEN`, `TELEGRAM_BOT_USERNAME`, and `TELEGRAM_WEBHOOK_SECRET` (a long random string of letters/digits/`_`/`-`).
2. Register the webhook (the URL must be public HTTPS):

        curl -X POST "https://api.telegram.org/bot<TOKEN>/setWebhook" \
          -d "url=https://DOMAIN/api/telegram/webhook/<TELEGRAM_WEBHOOK_SECRET>"

3. In the app: `POST /api/telegram/link` (session) returns `{code,botUsername,configured}` (8-character code, valid for 15 minutes); send `/start <code>` to the bot. `GET /api/telegram/status` and `DELETE /api/telegram/link` show the status / unlink.
4. Free-form messages are recorded as transactions: `makan 25rb bca`, `gaji 12jt`, `bensin 50.000 cash`, `transfer 1jt bca ke stockbit` (the parser understands Indonesian). Commands: `/saldo` (balances), `/undo` (delete the last transaction created through the bot).
- The webhook (`POST /api/telegram/webhook/{secret}`) has no session and no CSRF header; it is protected by the secret in the path (compared in constant time).

## Data isolation

Every data table has a `user_id` (FK `ON DELETE CASCADE`) and a composite primary key `(user_id, id)`. Relations between tables (transaction -> account/category, category -> bucket) use composite FKs, so SQLite itself rejects cross-user references; every query is also filtered by `user_id`. Seed ids (`need`, `cat_makan`, ...) are the same for every user, which is safe because they are unique per user.

## Data API (unchanged)

- `GET /api/state` (processes the user's due recurring transactions), `PUT /api/state` (replace all of the user's data)
- `POST /api/{accounts|transactions|recurring|buckets|categories}`, `PUT|DELETE /api/{...}/{id}`
- `PUT /api/income-types`, `PUT|DELETE /api/budget-base/{YYYY-MM}`

## Debts & receivables

A module separate from accounts (tables `loans`, `loan_payments`). `GET /api/state` includes `loans` (ordered by `date` desc):
`{id,person,dir(lent|borrowed),amount,date,due,note,acc,paid,payments:[{id,date,amount,acc,note}]}`; `paid` is computed by the server and the internal `tx_id` is not exposed. `PUT /api/state` (import) also carries `loans` (payments nested; the related transactions come with the `tx` list and are not created twice).

- `POST /api/loans {id?,person,dir,amount,date?,due?,note?,acc?}` -> 201 loan. When `acc` is set, a transaction with `itype='Pinjaman'` is created (lent = expense from acc, borrowed = income to acc) in the same DB transaction.
- `PUT /api/loans/{id}` (`dir` cannot change; `amount` cannot be < `paid`; the related tx is updated/created/deleted following `acc`)
- `DELETE /api/loans/{id}` -> 204 (deletes the payments and all related tx)
- `POST /api/loans/{id}/payments {id?,date?,amount,acc?,note?}` -> 201 full loan; `amount` must be <= the remaining amount, otherwise 400 "payment exceeds remaining balance"; when `acc` is set it creates a tx (lent = income, borrowed = expense)
- `DELETE /api/loans/{id}/payments/{pid}` -> 204 (the related tx is deleted)

A loan owned by another user -> 404. The `Pinjaman` itype is system-only: POST/PUT `/api/transactions`, bulk, and recurring reject it (400); a state import may carry it. The `Pinjaman` and `Penyesuaian` income types cannot be added through `PUT /api/income-types`. Net-worth snapshot: `recv` = remaining receivables - remaining debts from `loans`, `book` = cash + invest + recv.

Accounts of type `receivable` can no longer be created (400 "use the Loans menu"). Existing `receivable` accounts are migrated once at startup (and automatically on a `PUT /api/state` import) into 1 `lent` loan per account: a transfer into the receivable account becomes a `Pinjaman` expense from the source account, a transfer out becomes a `Pinjaman` income to the destination account (real account balances do not change) and becomes a payment; the opening balance is added to `amount`; the account, the recurring transactions that point at it, and `goal.acc` references are cleaned up.

Telegram reminders: when `TELEGRAM_BOT_TOKEN` is set, a goroutine checks every hour and, once per day per user (deduplicated in the `reminders_sent` table) when local time >= 08:00 (zone `REMINDER_TZ`), sends 1 message to the linked chat listing unsettled loans due today/tomorrow/overdue ("Tagih ..." for receivables, "Bayar hutang ke ..." for debts) and active recurring transactions due today/tomorrow. With nothing to report, no message is sent.

Errors: `{"error":"message"}` with status 400/401/403/404/409/413/429.

## Security headers / CSP

`X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, `Referrer-Policy: same-origin`, and
`Content-Security-Policy: default-src 'self'; script-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'self'; form-action 'self'`.
The frontend is prebuilt (Vite), so there are no inline scripts or CDNs. `style-src 'unsafe-inline'` is still needed because React/Sonner use the `style` attribute. If the console shows a CSP violation, adjust `SecurityHeaders` (`internal/platform/httpx/middleware.go`).

## Production

- Put it behind an HTTPS reverse proxy (Caddy/nginx) and set `COOKIE_SECURE=1` (and `TRUST_PROXY=1` if the proxy fills in `X-Forwarded-For`). Never expose the Go port directly to the internet.
- The proxy should also add HSTS.
- Back up the SQLite file regularly (`DB_PATH`, including `-wal`), e.g. with `sqlite3 .backup`.
- Tests: `go vet ./... && go test ./...`.

## Frontend

The source is in `frontend/` (Vite + React + TypeScript + Tailwind v4 + shadcn/ui). The build output is written to `web/` and embedded by Go.

```bash
cd frontend && npm install
npm run dev      # dev server :5173, proxies /api to :8080 (run `go run ./cmd/kept` in another terminal)
npm run build    # writes to ../web, then rebuild/restart the Go server
```
