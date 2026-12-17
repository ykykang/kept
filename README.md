<p align="center">
  <img src="docs/logo.svg" alt="Kept logo" width="96" height="96">
</p>

<h1 align="center">Kept</h1>

<p align="center">
  A money app that works for you.<br>
  Log your spending in one line, and let Kept do the rest.
</p>

---

## Why Kept?

Most money apps ask you to do a lot: pick a category, choose an account, fill in five fields. So people quit after a week.

Kept is built for people who would rather not. Type a short note, paste a bank notification, or just message a Telegram bot. Kept figures out the amount, the category, and the account. You check it, and you're done.

## What you can do

- **Log without thinking.** Type `lunch 25k bca` or paste a banking notification. Kept understands shorthand like `25rb` and `8.5jt`.
- **Budget your way.** Split your income into percentage buckets (50/20/10/20 by default), or set a limit for each category.
- **Chat with a bot.** Send expenses to Kept on Telegram, check your balance, or undo the last entry.
- **Keep track of who owes what.** Money you lent and money you borrowed, with reminders when something is due.
- **Reach your goals.** Set a target and watch the progress bar grow every time you save.
- **Never miss a bill.** Salary, subscriptions, and installments are logged automatically on schedule.
- **Follow your investments.** Record buys, sells, and dividends for your stocks, with current prices and gain or loss per position.
- **Use more than one currency.** Rupiah, dollars, and 20 currencies in total, with automatic exchange rates.
- **See the big picture.** One total across every bank and e-wallet, plus reports, a spending calendar, and CSV export.
- **Use it in English or Indonesian.** It also installs on your phone like a regular app.

## Your data stays yours

Kept never connects to your bank account. You log things yourself, or paste the notification text. Every account has its own separate data, and you can delete your account and everything in it at any time.

## Try it

You need [Go](https://go.dev/dl/) installed. Then:

```
go run ./cmd/kept
```

Open http://localhost:8080, sign up, and start logging.

## Learn more

Setup options, the Telegram bot, email, security, and running Kept in production are covered in [docs/technical.md](docs/technical.md).

## Status

Kept is still young and changing quickly. Everything core is free to use for now.
