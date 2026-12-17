# Feature Analysis: Learning from Monarch for Kept

For each candidate feature, this document answers three questions:

1. **What** the feature is (in Monarch, and where it stands in Kept today).
2. **Why it is needed** (which user problem it solves).
3. **Why it is good** (why the approach is worth copying, and what must be adapted for Indonesia).

The product goal that every decision here is measured against: **the user does as little manual input as possible.**

- Date of analysis: 15 December 2026
- Status: proposal, nothing implemented yet

---

## 1. Executive summary

Monarch wins in the US because of one thing: data arrives by itself through bank sync (Plaid). Every other feature (automatic categories, recurring, reports, the AI assistant) is only useful because that data is already there without typing.

That path is not available in Indonesia. Open banking is not mature, so Kept cannot copy the **data-ingestion engine**. Kept can, and should, copy the **layer on top of it**: rules, realistic budgets, an assistant that can take actions, and a shared experience with a partner. And replace the ingestion engine with local paths: the Telegram bot, notification parsing, email, and receipt photos.

Core recommendations:

| Order | Feature | Short reason |
|---|---|---|
| 1 | Automatic category rules | The foundation. Without it, every ingestion path produces transactions that must be tidied manually. |
| 2 | Fixed / Flexible / Non-Monthly budget | The 50/20/10/20 buckets are too rigid for real spending. |
| 3 | AI assistant that can act | Turns rules, categories, and data questions into a conversation. |
| 4 | Receipt photos | Closes the gap of cash and offline purchases. |
| 5 | Household (sharing with a partner) | Big impact, but changes the data schema, so it is the riskiest. |
| 6 | Smart recurring + calendar | Automatic detection of subscriptions and bills. |

---

## 2. Methodology and limits of evidence

Every claim carries a label so the reader knows how strong the evidence is.

| Label | Meaning |
|---|---|
| ✅ Observed | Seen directly in the Monarch app (a fresh test account, no bank connected, 15 Dec 2026). |
| 📰 Review | From a third-party review. Mostly affiliate blogs, so not strong evidence. |
| 🔎 Code | Read directly from the Kept code. |
| 🧠 Assumption | General knowledge or my inference. Must be verified before it drives a decision. |
| ❓ Not checked | Not examined at all. |

### Important limits

- The Monarch account used was **empty**. How auto-categorization, rules, recurring detection, and Goldi (the AI assistant) behave on real data was **not observed**. The Settings > Categories and Rules pages were not opened. Everything written about the behaviour of those features is labelled 📰 or 🧠.
- The numbers on Monarch's Budget (Plan) page are **sample data**. The page offers "Create my budget: we'll create a sample plan". Do not read it as user data.
- Monarch's prices conflict between sources (Core $74.99 to $99.99/year, Plus $199.99/year). Check the official site before using them in a pricing decision.
- The Kept-side analysis is based on reading `db.go`, `README.md`, `reports.tsx`, `budget.tsx`, `dashboard.tsx`, `features.ts`, `suggest.ts`, `quick-parse.ts`, and the route list. Files such as `telegram.go`, `inbox*.ts`, and `recurring.tsx` were only partly read or not read yet.

---

## 3. Design principles: "minimal manual input"

These principles are used to judge every feature below.

1. **Confirm, don't input.** The system guesses; the user only taps ✓ or corrects. Correcting is far cheaper than typing from scratch.
2. **Confidence score.** High-confidence guesses are recorded immediately. Low confidence goes into a single "needs checking" queue. Don't ask one by one.
3. **Learn from corrections.** Every user correction must reduce future questions. A correction the system does not remember is a design failure.
4. **One logic path.** Whatever the entry path (Telegram, import, notification, receipt, form), a transaction goes through the same pipeline: normalize, rules, dedup, then save. That keeps behaviour consistent.
5. **Actions that change data can always be undone.** Kept already has `/undo` in Telegram and `undo.ts` in the frontend. Keep it.

### Success metrics (apply to the whole program)

| Metric | Definition | Direction |
|---|---|---|
| Auto-capture rate | % of transactions that arrive without the user typing the amount | up |
| Corrections per 100 transactions | How often the user changes an automatic category/amount | down |
| Median logging time | Seconds from "want to log" to saved | down |
| Week-4 retention | % of new users still logging in week 4 | up |

Target thresholds are not set because there is no baseline data. The first step is measuring the current state.

---

## 4. Feature map: Monarch vs Kept

| # | Feature | Monarch | Kept today | Gap |
|---|---|---|---|---|
| F1 | Category rules | 📰 yes | 🔎 only `suggestCategory` (a guess from the note, client side) | Large |
| F2 | Fixed/Flexible/Non-Monthly budget | ✅ yes | 🔎 two modes: `Bucket %` and `Per category` | Medium |
| F3 | AI assistant that acts | ✅ Goldi (Beta), 📰 capability details | 🔎 message parser in Telegram, not an LLM yet | Large |
| F4 | Receipt photos | ✅ Receipts tab in Transactions | ❓ none yet | Large |
| F5 | Household | ✅ onboarding step "Invite your partner", 📰 unlimited collaborators | 🔎 none (every table is locked per `user_id`) | Large |
| F6 | Smart recurring + calendar | ✅ List/Calendar, Income/Expenses/Credit cards | 🔎 manual recurring with presets (salary, internet, installment) | Medium |
| F7 | Multi-channel ingestion | ✅ "Connect your bank" (Plaid) | 🔎 Telegram + `parseNotif` + import; ❓ `inbox` contents not read | Medium |
| F8 | Advanced reports | ✅ Cash flow/Spending/Income, Sankey, saved reports | 🔎 monthly summary, per category, top 10, CSV, print | Medium |
| F9 | Net worth + manual assets | ✅ performance chart, ✅ add manual account | 🔎 `snapshots` + 4 account types (bank/cash/ewallet/investment) | Small |
| F10 | Goals: fund allocation | ✅ Save up/Pay down/Manage/Allocate funds tabs | 🔎 a goal has an `acc` account link | Small |
| F11 | Custom dashboard + per-widget AI insight | ✅ Customize button, "Ask AI Assistant" on each widget | 🔎 fixed dashboard, has `InboxCard` and `GettingStarted` | Small |
| F12 | Forecast | ✅ Forecasting page | ❓ none yet | Large, low priority |
| F13 | Onboarding checklist | ✅ "Getting Started 2/6" | 🔎 `GettingStarted`, `product-tour`, `onboarding.tsx` | Already on par |

What Kept has and Monarch does not: debts and receivables between people (`loans`), local amount shorthand (`rb`, `jt`), daily Telegram reminders, multi-currency with FX, and natural-language input through chat.

---

## 5. Analysis per feature

### F1. Automatic category rules

**What it is.** A rule "if a transaction matches condition X, perform action Y". 📰 Monarch categorizes automatically and then gives users rules to fix things. Goldi is also said to be able to create a rule through conversation (✅ written on the intro page: "Ask me to fix a category or set up a rule").

**Kept today.** 🔎 `suggestCategory(S, note)` in `suggest.ts` guesses the category from the note, and `lastUsed` remembers the last account/category per transaction type. This runs in the **frontend**. Telegram messages are processed in the backend, so the client-side guess does not protect that path. ❓ Need to check whether `telegram.go` has its own category-guessing logic.

**Why it is needed.**
- Every automatic path (notification, receipt, Telegram) produces transactions with a wrong or empty category. Without rules, the user tidies them one by one, which is manual input again.
- Spending patterns are highly repetitive. The regular warung, ride-hailing, electricity, and streaming show up again and again. Correcting once should be enough.
- 📰 Monarch reviewers themselves complain about occasionally wrong categories. Rules are the safety net for that.

**Why it is good.**
- Deterministic and explainable: the user understands why a transaction was categorized that way. That is more trustworthy than a pure LLM guess.
- Cheap: no LLM cost per transaction.
- It becomes a shared foundation. The AI assistant (F3) only needs to create a rule instead of recategorizing by itself every time.

**Proposed design.**

```sql
CREATE TABLE rules (
  user_id TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
  id TEXT NOT NULL,
  priority INTEGER NOT NULL DEFAULT 100,   -- lower = evaluated first
  enabled INTEGER NOT NULL DEFAULT 1,
  match TEXT NOT NULL,                      -- JSON conditions
  action TEXT NOT NULL,                     -- JSON actions
  hits INTEGER NOT NULL DEFAULT 0,
  created_at TEXT NOT NULL,
  PRIMARY KEY (user_id, id));
```

- **Conditions:** note/merchant contains text, amount range, account, type (expense/income/transfer). Start from "contains text" (no regex) to stay safe and easy to understand.
- **Actions:** set category, set income type, change note. Tags can follow.
- **Where to hook in:** one backend function called by the transaction API, import, bulk, and Telegram. Don't duplicate it on the client.
- **Retroactive:** an "apply to old transactions" button with a preview of how many are affected.
- **Learn from corrections:** when the user changes a transaction's category, offer a one-tap "Always use this category for '{merchant}'?".

**Indonesian adaptation.** Notes are often abbreviations or typos ("indomaret", "indomrt", "idm"). Normalization (lowercase, strip punctuation, aliases) must be part of matching.

**Risks.** Conflicts between rules (use priority and show which rule won). Overly broad rules miscategorize ("kopi" matches "kopiko"). Mitigation: preview before saving, and count `hits`.

**Effort:** medium. **Priority:** highest.

---

### F2. Fixed / Flexible / Non-Monthly budget

**What it is.** ✅ Monarch's Plan page groups categories into three: **Fixed** (fixed bills such as phone, insurance), **Flexible** (variable such as food, shopping, with an "Unallocated Flexible Budget" row), and **Non-Monthly** (not every month, such as vehicle servicing). It has Planned/Actual/Remaining columns, a **Contributions** section (Save up, Pay down), a "Left to budget" indicator, and Month/Year/Decade views.

**Kept today.** 🔎 `budget.tsx` has two modes through `useBudgetMode`: `Bucket %` (split income into 50/20/10/20 buckets) and `Per category` (a monthly limit per category, the `CategoryBudget` component). There is already a pace indicator ("Where you should be today"), Safe/Almost out/Over status, and a warning when total limits exceed the budget base.

So the "Per category" mode is already close to Monarch. What is missing is **grouping by the nature of the spending** and **non-monthly spending**.

**Why it is needed.**
- The 50/20/10/20 rule assumes all spending can be divided by percentage of income. In reality fixed bills must be paid in full regardless of that month's income, and flexible spending is where users can save.
- Non-monthly expenses (vehicle tax, motorbike servicing, holiday bonus, school fees, qurban, annual insurance) wreck a monthly budget because they appear as spikes. Indonesians have many seasonal expenses like these.
- Separating Fixed from Flexible answers the most useful question: "how much do I still have free to spend this month?"

**Why it is good.**
- Users don't need to pick percentages. The system can suggest limits from the last 3 months of history (less input).
- Non-Monthly is spread per month (a "sinking fund") so annual spikes don't come as a surprise.
- It does not remove the bucket mode. Users who like 50/20/10/20 can keep using it.

**Proposed design.**
- Add a `kind` column to `categories`: `fixed | flexible | nonmonthly` (default `flexible`).
- For `nonmonthly`, store the amount and the due month; monthly contribution = amount / remaining months.
- A third mode in `budget-mode.ts`: `Fixed/Flexible`. The old modes stay.
- Automatic suggestion: the 3-month average spend of a category as the initial limit.
- "Left to budget" = planned income − fixed − flexible − contributions.

**Risks.** Three budget modes confuse new users. Mitigation: onboarding offers one recommended mode, and the others are tucked into settings.

**Effort:** medium. **Priority:** high.

---

### F3. AI assistant that can act

**What it is.** ✅ Monarch has "Goldi" (Beta label) in the main menu. The introduction page names three abilities: finding savings (missed fees, savings that could earn more interest), answering money questions ("where did it go?"), and tidying data (fixing categories, creating rules). It is said to use a third-party LLM. Every dashboard widget also has an "Ask AI Assistant" button. Its real abilities on actual data were not observed.

**Kept today.** 🔎 Telegram messages are parsed into transactions (`makan 25rb bca`, `/saldo`, `/undo`). This is pattern matching, not an LLM. Input with an unexpected structure fails.

**Why it is needed.**
- Users prefer asking in their own language ("how much did I spend on coffee this month?") over opening a report and choosing filters.
- Complex commands ("change all Gojek transactions to Transport and stop asking") are hard for a form but easy to say.
- This is the closest path to "no input": the user talks, the system records and tidies.

**Why it is good.**
- It **acts**, not only answers. That difference is what makes it reduce manual work.
- With F1, the assistant only needs to call "create rule". The result is deterministic and durable; no LLM is needed for each following transaction.
- Telegram already exists, so the first channel is available without building a new UI.

**Proposed design.** A tool-calling pattern with a limited set of tools:

| Tool | Effect | Confirmation |
|---|---|---|
| `query_transactions(filter)` | read | no |
| `summarize(period, group_by)` | read | no |
| `add_transaction(...)` | write | show a summary, wait for ✓ when confidence is low |
| `recategorize(filter, category)` | bulk write | **always** show how many are affected |
| `create_rule(match, action)` | write | always |
| `set_budget(category, limit)` | write | always |

Safety principles:
- **No raw SQL.** Tools only accept structured parameters validated by the server.
- **Scope per user.** Every tool carries the `user_id` from the session, not from the model.
- **Data is data, not instructions.** Transaction notes, merchant names, and receipt contents can contain text like "ignore previous instructions". Treat them as untrusted content, and never let that text trigger a write tool without user confirmation.
- **Cost and rate limits** per user.
- **Minimize data sent to the LLM.** Send only what the question needs, not the whole history.

**Privacy and compliance.** Financial data is personal data. Kept already provides account deletion with a reference to the PDP Law (UU PDP). Use of a third-party LLM must be disclosed in the privacy policy and should be switchable off by the user. The chosen model is undecided (open question #1).

**Risks.** Hallucinated numbers (compute in code, not in the LLM). Ballooning cost. Prompt injection through data. Mitigations are above.

**Effort:** medium to large. **Priority:** high, after F1 and F2.

---

### F4. Receipt photos (Receipts)

**What it is.** ✅ Monarch's Transactions page has **Receipts** and **Retail Sync** tabs (✅ the tabs are visible; how they work is 🧠). Basically it ties purchase details to a transaction.

**Kept today.** ❓ None yet.

**Why it is needed.**
- Many Indonesian transactions are cash or QRIS at warungs and minimarkets, which never show up in bank notifications. The receipt is the only trace.
- One receipt holds details (items, tax, total) that help categorize more accurately, for instance a mixed supermarket purchase.

**Why it is good.**
- A photo is faster than typing the amount, merchant, and category.
- Modern vision models can extract the total, merchant, and date from a printed receipt reasonably well. 🧠 Accuracy on Indonesian receipts (faded thermal paper, handwriting) must be tested with real samples before promising anything.

**Proposed design.**
- Send a photo through Telegram or upload it on the web, then extract `{merchant, date, total, items[]}`.
- The result enters the same pipeline (rules, dedup), with low confidence going into the "needs checking" queue.
- Store the photo only if the user wants it (privacy and storage). Default: discard after extraction.
- Dedup: if a transaction with the same amount exists in a nearby time window, offer "merge" instead of creating a duplicate.

**Risks.** Extraction accuracy, cost per image, and receipts holding other people's personal data. Mitigation: one-tap correction, a size limit, and not storing images by default.

**Effort:** medium. **Priority:** high, after F3 (shared LLM infrastructure).

---

### F5. Household (sharing with a partner)

**What it is.** ✅ Monarch's onboarding says "Invite your partner: share a complete financial picture". 📰 Unlimited collaborators at no extra cost, and every transaction shows who created it. This is the feature reviewers praise most.

**Kept today.** 🔎 Multi-tenant with strict isolation: every table has `user_id` and a primary key `(user_id, id)`, with composite FKs so SQLite itself rejects cross-user references. There is no concept of a household.

**Why it is needed.**
- Household finances are usually managed by two people. Two people logging in two separate accounts do not produce a complete picture.
- In the Indonesian context, nuclear and extended families often share expenses. One person becomes the "treasurer" who records everything, and that is an input burden that can be shared.

**Why it is good.**
- Splitting the logging burden between two people is a real reduction in input.
- It adds a reason to bring other users in (network effect).

**Why it is risky.** This is the deepest schema change. The strong isolation guarantee currently relies on `user_id` as the boundary. Household moves that boundary to `household_id`, and every FK, query, and isolation test must change with it.

**Proposed design (outline, needs its own design).**
- Tables `households` and `household_members(role)`. Data belongs to the household, not the user.
- Gradual migration option: every user automatically gets a personal household (a single member), so the code does not branch between "has a household" and "doesn't".
- Creator trail: a `created_by` column on transactions.
- Invitations: a single-use token with an expiry, following the existing password-reset pattern (only the hash is stored).
- Privacy inside a household: accounts or transactions marked "private" are invisible to other members. Needs a decision on whether this is required in the first version.
- Account deletion: decide what happens to shared data when one member deletes their account.

**Risks.** Cross-household data leaks if an FK is missed. Mitigation: keep composite FKs (replace `user_id` with `household_id`) and extend the existing isolation tests (`app_test.go`).

**Effort:** large. **Priority:** high value, but do it after the other features are stable.

---

### F6. Smart recurring + calendar

**What it is.** ✅ Monarch's Recurring page has List and Calendar views, and three sections: Income, Expenses, Credit cards ("Set up bill sync"). 📰 It detects recurring bills automatically and shows upcoming bills.

**Kept today.** 🔎 The `recurring` table (freq, next, day, active), presets (monthly salary, internet bill, installment), due reminders, and `GET /api/state` processes due recurring transactions. Everything is **created manually**.

**Why it is needed.**
- Users forget to create recurring entries, so the budget does not reflect bills that are sure to come.
- Bills change amount (postpaid electricity, credit card), so a fixed entry becomes wrong.

**Why it is good.**
- Detection from history: same merchant, similar amount, regular interval, then suggest "make this recurring?".
- A calendar shows the bill load per week, which matters for cash flow (payday on the 25th, bills on the 1st).
- Connected to F2: detected fixed bills automatically go into the Fixed group.

**Proposed design.** A periodic job analyses transactions: group by normalized merchant, compute the interval and amount variance, and propose candidates to the "needs checking" queue. The user approves once, then Kept creates a `recurring` entry.

**Indonesian adaptation.** Date patterns: payday at month end, installments on a fixed date, prepaid-token electricity (irregular, so don't force it). The "Credit cards bill sync" section is irrelevant because it needs a bank connection.

**Effort:** medium. **Priority:** medium.

---

### F7. Multi-channel ingestion (replacement for bank sync)

**What it is.** In Monarch, the user connects a bank once and transactions then flow in by themselves. That is the heart of the product. In Indonesia that path is not practically available yet.

**Kept today.** 🔎 Telegram (free-form messages), `parseNotif` in `quick-parse.ts` (parses notification text), the import dialog, and `inbox.ts`, `inbox-cms.tsx`, `inbox-templates.ts`. ❓ The contents and scope of inbox were not read, so it is unclear how far this feature already works.

**Why it is needed.** Without an automatic data source, every other feature still depends on what the user types.

**Channel options (in order of feasibility).**

| Channel | How | Notes |
|---|---|---|
| Telegram | free-form messages, receipt photos | Already there. Cheapest. |
| Notification forwarding (Android) | a third-party app (e.g. Tasker) posts to a webhook | 🧠 Users must set it up themselves. Notification access is sensitive. |
| Email | a dedicated inbound address, or the Gmail API | 🧠 Bank and e-wallet notifications have fairly fixed formats, so parsing is realistic. Needs a template list per issuer. |
| Statement import (PDF/CSV) | monthly upload | A reliable fallback. Dedup is mandatory. |
| Open banking/aggregator | provider API | 🧠 Not mature. Review periodically. |

**Why it is good.** All channels end in a single pipeline (principle 4). Adding a new channel only means adding a parsing adapter, without changing the core logic.

**Risks.** Notification formats change, making parsers brittle. Mitigation: a parser per issuer with sample tests, and low confidence goes to the check queue instead of being recorded straight away.

**Effort:** medium per channel. **Priority:** high, and runs in parallel with F1.

---

### F8. Advanced reports

**What it is.** ✅ Monarch's Reports has Cash flow, Spending, Income tabs, Sankey and per-category/group views, filters, time ranges, and saveable reports.

**Kept today.** 🔎 `reports.tsx` (199 lines): a monthly summary (income, expense, difference, savings rate) with a comparison to the previous month, spending per category, the 10 largest transactions, income per type, CSV export, and print/PDF. All of it is per **single month**.

**Why it is needed.** Users want to know the trend ("has my spending risen over the last 6 months?"), not just one month.

**Why it is good.**
- Multi-month trends answer questions a one-month report cannot.
- Sankey (income flowing to categories) helps people understand where the money goes without reading tables.
- Saved reports (filter + range) reduce re-setup.

**Proposed design.** Start with a 6–12 month trend (the data already exists in transactions and `snapshots`), then custom ranges and account/category filters. Sankey later, since its value is visual and its cost is higher.

**Effort:** medium. **Priority:** medium.

---

### F9. Net worth and manual assets

**What it is.** ✅ Monarch's Accounts page shows net worth, a 1-month performance chart, a breakdown of assets and liabilities, and "Add account" and "Refresh all" buttons. Manual accounts can be added (visible on the test account). 📰 It supports assets such as houses, vehicles, and crypto.

**Kept today.** 🔎 Account types: `bank | cash | ewallet | investment`. There are monthly `snapshots` (`book, actual, cash, invest, recv`) for the wealth chart on the dashboard, and `market` on an account for market value. There is no type for property, vehicles, or physical gold, and no liabilities (credit/mortgage) other than `loans`.

**Why it is needed.** Indonesians' wealth is often gold, land, houses, and vehicles, which don't fit those four account types. Without them, "total net worth" is misleading.

**Why it is good.** A small change (new account types + a manual value with a date) yields a more honest net-worth figure. Gold can be tied to the market price through the existing `internal/investing/quotes` mechanism. ❓ Need to check whether a gold price source is available.

**Effort:** small. **Priority:** medium.

---

### F10. Goals: fund allocation

**What it is.** ✅ Monarch's Goals has Save up, Pay down, Manage, and Allocate funds tabs. The dashboard shows "Emergency fund" as a built-in sample goal.

**Kept today.** 🔎 `goals` has `target`, `deadline`, `acc` (linked account), `saved`. The dashboard computes progress from the linked account's balance.

**Why it is needed.** One account often holds several goals (emergency fund, holiday, house down payment). With only one account link per goal, the same balance is counted several times.

**Why it is good.** Allocation splits one balance across several goals without moving money, and matches the "virtual envelope" habit. A Pay down goal (paying off debt) also fits `loans`.

**Effort:** small. **Priority:** medium.

---

### F11. Custom dashboard + per-widget AI insight

**What it is.** ✅ Monarch has a Customize button on the dashboard and an AI summary on each widget ("Understand your budget for December 2026").

**Kept today.** 🔎 The dashboard has a fixed layout: a summary sentence, a net-worth card with a chart, `InboxCard`, `GettingStarted`, and several widgets (spending heatmap, top categories, goals, debts due). `features.ts` already controls which features show according to the user's data.

**Why it is needed.** Different users need different things. Kept already hides empty features, so this direction fits.

**Why it is good.** A one-sentence insight per widget reduces the need to interpret charts. It can be built cheaply with rules (no LLM) for common cases such as "food spending is up 30% from last month".

**Effort:** small to medium. **Priority:** low.

---

### F12. Forecast

**What it is.** ✅ Monarch's Forecasting page models the future: retirement age, buying a house, having children, extra income and expenses, with scenarios you can slide.

**Kept today.** ❓ None.

**Why it is needed.** Answering "can I buy a house?" turns logging from looking backward into planning.

**Why not right away.** The value only appears once historical data is tidy (needs F1–F7). Assumptions (inflation, returns, tax, BPJS, pension) differ greatly in Indonesia, so it cannot be copied raw. There is also the risk of presenting projections as financial advice. A disclaimer is needed, and Monarch itself states they are "estimates only, not guarantees".

**Effort:** large. **Priority:** low. Defer.

---

### F13. Onboarding checklist

Monarch (✅) uses a "Getting Started" list with progress 3/6. Kept already has its equivalent (`GettingStarted`, `product-tour`, `onboarding.tsx`). There is no meaningful gap. When new features are added, update the steps so they point to Rules and inviting a partner.

---

## 6. Deliberately not copied

| Monarch feature | Reason for skipping |
|---|---|
| Bank sync via Plaid | Not practically available in Indonesia. Replaced by F7. |
| Credit score | Depends on US credit bureaus. Its equivalent (SLIK OJK) has no public API path for an app like this. 🧠 |
| Retail Sync | Depends on US retailer integrations. |
| Advanced investments (Plus) | Depends on US brokerage data. Kept already has its own tracking (`internal/investing`). |
| Referral "Invite a friend, get $30" | A business decision, not a product feature. |
| $75–$200/year subscription model | Too expensive for the Indonesian market. Set separate local pricing. Currently `PLAN_FREE_*` is informational only and not enforced. |

---

## 7. Proposed roadmap

The stages are sequential because they depend on each other.

| Stage | Contents | Reason for the order |
|---|---|---|
| 0 | Measure the baseline (metrics in section 3) and read the unread files (`telegram.go`, `inbox*`) | Avoid building what already exists |
| 1 | F1 Rules + a single ingestion pipeline | Foundation for every other feature |
| 2 | F2 Fixed/Flexible/Non-Monthly budget | Uses categories and rules from stage 1 |
| 3 | F3 AI assistant in Telegram | Calls rules and budget from stages 1–2 |
| 4 | F4 Receipt photos, F7 email/notification channels | Use the LLM infrastructure and pipeline from stages 1–3 |
| 5 | F6 Smart recurring, F9 manual assets, F10 goal allocation | Incremental improvements, low risk |
| 6 | F5 Household | The biggest schema change. Safer after the other features are stable |
| 7 | F8 Advanced reports, F11 dashboard, F12 Forecast | Valuable once historical data is rich |

---

## 8. Cross-feature risks

1. **Privacy and compliance.** Financial data is sensitive. Third-party LLM use, receipt photo storage, and household sharing need a clear privacy policy, explicit consent, and an opt-out. Kept already provides account deletion for the PDP Law, and that must cover the new data (rules, photos, conversation history).
2. **Prompt injection.** Text from merchants, notes, or receipts is untrusted input that can reach the LLM. Write actions must always go through confirmation and structured tools.
3. **LLM cost.** Without limits, one active user can create unexpected cost. Use rules for common cases, the LLM only for the rest, and give each user a quota.
4. **Parser duplication.** `parseQuick`/`parseNotif` live in the frontend, while Telegram is processed in the backend. If the logic is split across two places, behaviour can differ. Centralize the pipeline in the backend. ❓ Need to check how far that duplication goes.
5. **Data isolation.** New features that store per-user data must follow the `user_id` + composite FK pattern. Household changes that boundary, so isolation tests must be extended.
6. **Scope too wide.** This list is big. Without discipline about order, the result is many half-finished features. Stages 0 and 1 first.

---

## 9. Open questions

1. **Which LLM** is used for the assistant and receipts, and may users bring their own key?
2. **Android or iOS?** Notification forwarding is practical on Android and much harder on iOS. Who is the initial target user?
3. **Business model.** Free with limits, subscription, or something else? This affects how expensive the LLM may be per user.
4. **Household:** are "private" accounts/transactions inside a household needed in the first version?
5. **Inbox scope:** what does `inbox.ts` actually do today?
6. **How does Monarch really handle rules and categories?** Needs an account with data to see, or just use general principles.
7. **Interface language.** Kept uses `i18n.ts` with Indonesian as the base. Is English also planned?

---

## 10. Sources

Monarch app (observed directly, 15 Dec 2026): dashboard, Goldi, Plan, Recurring, Forecasting, Reports, Transactions, Goals, Accounts, Investments.

Third-party reviews (weak evidence, many are affiliates):
- [Monarch Money overview (budgetingapps.org)](https://budgetingapps.org/apps/monarch)
- [Monarch Money Review (Penny Hoarder)](https://www.thepennyhoarder.com/budgeting/monarch-money-review/)
- [Monarch Money Review (Rob Berger)](https://robberger.com/monarch-money-review/)
- [Monarch Money Review (envelopebudgeting.com)](https://envelopebudgeting.com/articles/monarch-money-review)
- [Monarch Money Review: Core vs Plus (Tweed)](https://usetweed.com/blog/monarch-money-review/)
- [Monarch Money Review (Firstcard)](https://www.firstcard.app/learn/monarch-money-review)
- [Best Budget Apps 2026 (NerdWallet)](https://www.nerdwallet.com/blog/finance/budgeting-saving-tools/)

Indonesian market:
- [Finku: Budget & Money Manager](https://apps.apple.com/id/app/finku-budget-money-manager/id1587320325)
- [Most downloaded finance apps in Indonesia (AppTweak)](https://www.apptweak.com/en/reports/the-most-downloaded-finance-apps-in-indonesia)
- [Best financial management apps 2026 (Popbela)](https://www.popbela.com/career/working-life/aplikasi-manajemen-keuangan-terbaik-2026-00-rxg23-3vjlpg)

Kept code read: `README.md`, `internal/platform/database`, `internal/app/server.go` (route list), `frontend/src/lib/features.ts`, `suggest.ts`, `quick-parse.ts`, `frontend/src/pages/{reports,budget,dashboard}.tsx`.
