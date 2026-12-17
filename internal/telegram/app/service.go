// Package app holds the Telegram context's use cases: linking a chat to a
// user, recording transactions from chat messages, and the daily reminder.
package app

import (
	"context"
	"errors"
	"fmt"
	"log"
	"strings"
	"sync"
	"time"

	"kept/internal/platform/kernel"
	"kept/internal/telegram/domain"
)

// UnitOfWork wraps several steps in a single transaction.
type UnitOfWork interface {
	Do(ctx context.Context, fn func(ctx context.Context) error) error
}

// Account is an account as the bot sees it.
type Account struct {
	ID, Name, Currency string
	Opening            float64
}

// Entry is a transaction the bot records.
type Entry struct {
	ID, Type, Date            string
	Amount                    float64
	Acc, To, Cat, Itype, Note string
}

// Movement is the effect of one transaction on balances; Received is what the
// destination account of a transfer gets.
type Movement struct {
	Type, Acc, To    string
	Amount, Received float64
}

// Ledger is the port to the Ledger context.
type Ledger interface {
	Accounts(ctx context.Context, owner string) ([]Account, error)
	Categories(ctx context.Context, owner string) ([]domain.Category, error)
	IncomeTypes(ctx context.Context, owner string) ([]string, error)
	// LastAccount is the account of the latest transaction ("" if none).
	LastAccount(ctx context.Context, owner string) string
	// CategoryFor is the category of the latest expense whose note mentions keyword.
	CategoryFor(ctx context.Context, owner, keyword string) string
	Record(ctx context.Context, owner string, e Entry) (Entry, error)
	Remove(ctx context.Context, owner, txID string) error
	Movements(ctx context.Context, owner string) ([]Movement, error)
	// Scheduled lists the active recurring transactions.
	Scheduled(ctx context.Context, owner string) ([]domain.Scheduled, error)
}

// Lending is the port to the Lending context.
type Lending interface {
	// Dues lists unpaid loans that have a due date.
	Dues(ctx context.Context, owner string) ([]domain.Due, error)
}

// Currencies is the port to the Currency context.
type Currencies interface {
	Base(ctx context.Context, owner string) string
	Decimals(currency string) int
	Convert(ctx context.Context, owner string, amount float64, from, to string) float64
}

// Bot sends messages to a chat.
type Bot interface {
	Send(token, chatID, text string) error
}

// Config holds deployment settings; functions follow environment changes.
type Config struct {
	Token    func() string
	Secret   func() string
	Username func() string
}

type Service struct {
	uow        UnitOfWork
	repo       domain.Repository
	ledger     Ledger
	lending    Lending
	currencies Currencies
	cfg        Config
	newID      func() string
	today      func() string

	mu  sync.RWMutex
	bot Bot

	serial sync.Mutex // keeps bot messages in order (/undo after a record)
}

func NewService(uow UnitOfWork, repo domain.Repository, ledger Ledger, lending Lending, cur Currencies, bot Bot, cfg Config, newID, today func() string) *Service {
	return &Service{uow: uow, repo: repo, ledger: ledger, lending: lending, currencies: cur, bot: bot, cfg: cfg, newID: newID, today: today}
}

// UseBot swaps the Bot API client (tests).
func (s *Service) UseBot(b Bot) { s.mu.Lock(); s.bot = b; s.mu.Unlock() }

func (s *Service) send(chat, text string) error {
	s.mu.RLock()
	b := s.bot
	s.mu.RUnlock()
	return b.Send(s.cfg.Token(), chat, text)
}

func (s *Service) configured() bool { return s.cfg.Token() != "" && s.cfg.Secret() != "" }

// ---- linking (called from the app, signed-in user) ----

type LinkView struct {
	Code        string `json:"code"`
	BotUsername string `json:"botUsername"`
	Configured  bool   `json:"configured"`
}

type StatusView struct {
	Configured  bool   `json:"configured"`
	Linked      bool   `json:"linked"`
	BotUsername string `json:"botUsername"`
}

func (s *Service) LinkCode(ctx context.Context, owner string) (LinkView, error) {
	code, err := domain.NewLinkCode()
	if err != nil {
		return LinkView{}, err
	}
	if err := s.repo.SaveCode(ctx, owner, code, time.Now().Add(domain.LinkCodeTTL)); err != nil {
		return LinkView{}, err
	}
	return LinkView{code, s.cfg.Username(), s.configured()}, nil
}

func (s *Service) Status(ctx context.Context, owner string) (StatusView, error) {
	linked, err := s.repo.Linked(ctx, owner)
	return StatusView{s.configured(), linked, s.cfg.Username()}, err
}

func (s *Service) Unlink(ctx context.Context, owner string) error { return s.repo.Unlink(ctx, owner) }

// ---- webhook ----

// SecretOK reports whether the webhook secret matches the configured one.
func (s *Service) SecretOK(secret string) bool {
	want := s.cfg.Secret()
	return want != "" && constantTimeEqual(secret, want)
}

const botHelp = "Kirim pesan seperti:\n• makan 25rb bca\n• gaji 12jt\n• transfer 1jt bca ke stockbit\n\nPerintah: /saldo, /undo"

const errRetry = "Terjadi kesalahan, coba lagi."

// HandleMessage processes one chat message and replies in the chat. Bot
// replies are user-facing copy and intentionally stay in Indonesian.
func (s *Service) HandleMessage(ctx context.Context, chat, text string) {
	s.serial.Lock()
	defer s.serial.Unlock()
	s.reply(chat, s.answer(ctx, chat, text))
}

func (s *Service) reply(chat, text string) {
	if text == "" || s.cfg.Token() == "" {
		return
	}
	if err := s.send(chat, text); err != nil {
		log.Printf("telegram reply failed: %v", err)
	}
}

func (s *Service) answer(ctx context.Context, chat, text string) string {
	text = strings.TrimSpace(text)
	var cmd, arg string
	if strings.HasPrefix(text, "/") {
		f := strings.Fields(text)
		cmd = strings.ToLower(f[0])
		if i := strings.Index(cmd, "@"); i >= 0 {
			cmd = cmd[:i]
		}
		if len(f) > 1 {
			arg = f[1]
		}
	}
	owner, linked, err := s.repo.OwnerOfChat(ctx, chat)
	if err != nil {
		log.Printf("telegram: %v", err)
		return ""
	}
	if cmd == "/start" || cmd == "/link" {
		switch {
		case arg != "":
			return s.link(ctx, chat, arg)
		case !linked:
			return "Halo! Buat kode tautan di aplikasi (Pengaturan > Telegram), lalu kirim: /start KODE"
		}
		return "Akun sudah tertaut.\n\n" + botHelp
	}
	if !linked {
		return "Chat ini belum tertaut. Buat kode di aplikasi (Pengaturan > Telegram), lalu kirim: /start KODE"
	}
	switch cmd {
	case "/saldo":
		return s.balances(ctx, owner)
	case "/undo":
		return s.undo(ctx, owner)
	case "/help":
		return botHelp
	case "":
		return s.record(ctx, owner, text)
	}
	return "Perintah tidak dikenal.\n\n" + botHelp
}

func (s *Service) link(ctx context.Context, chat, code string) string {
	code = domain.NormalizeCode(code)
	var ok bool
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		var err error
		_, ok, err = s.repo.ClaimCode(ctx, code, chat, time.Now())
		return err
	})
	if err != nil {
		log.Printf("telegram link: %v", err)
		return errRetry
	}
	if !ok {
		return "Kode tidak valid atau kedaluwarsa. Buat kode baru di aplikasi."
	}
	return "Berhasil ditautkan!\n\n" + botHelp
}

func (s *Service) money(ctx context.Context, owner string) domain.MoneyFn {
	return func(v float64, cur string) string { return domain.Money(v, cur, s.currencies.Decimals(cur)) }
}

func (s *Service) record(ctx context.Context, owner, text string) string {
	accs, err := s.ledger.Accounts(ctx, owner)
	if err != nil {
		log.Printf("telegram: %v", err)
		return errRetry
	}
	if len(accs) == 0 {
		return "Belum ada akun. Tambahkan akun dulu di aplikasi."
	}
	cats, _ := s.ledger.Categories(ctx, owner)
	its, _ := s.ledger.IncomeTypes(ctx, owner)
	names := make([]domain.Account, len(accs))
	for i, a := range accs {
		names[i] = domain.Account{ID: a.ID, Name: a.Name}
	}
	res := domain.ParseQuickText(text, names, cats, its)
	if res.Err != "" {
		return res.Err
	}
	if res.Type != "transfer" && res.Acc == "" {
		if res.Acc = s.ledger.LastAccount(ctx, owner); res.Acc == "" {
			res.Acc = accs[0].ID
		}
	}
	if res.Type == "expense" && res.Cat == "" {
		if kw := domain.FirstKeyword(text, names); kw != "" {
			res.Cat = s.ledger.CategoryFor(ctx, owner, kw)
		}
	}
	note := res.Note
	if r := []rune(note); len(r) > 200 {
		note = string(r[:200])
	}
	e := Entry{ID: s.newID(), Type: res.Type, Date: s.today(), Amount: res.Amount, Acc: res.Acc, To: res.To,
		Cat: res.Cat, Itype: res.Itype, Note: note}
	err = s.uow.Do(ctx, func(ctx context.Context) error {
		rec, err := s.ledger.Record(ctx, owner, e)
		if err != nil {
			return err
		}
		e = rec
		return s.repo.LogTx(ctx, owner, e.ID)
	})
	if err != nil {
		var ke *kernel.Error
		if errors.As(err, &ke) {
			return "Gagal mencatat: " + ke.Msg
		}
		log.Printf("telegram record: %v", err)
		return errRetry
	}
	return "Tercatat: " + s.describe(ctx, owner, e, accs, cats)
}

func (s *Service) describe(ctx context.Context, owner string, e Entry, accs []Account, cats []domain.Category) string {
	name := func(id string) string {
		for _, a := range accs {
			if a.ID == id {
				return a.Name
			}
		}
		return id
	}
	cur := "IDR"
	for _, a := range accs {
		if a.ID == e.Acc {
			cur = a.Currency
		}
	}
	money := s.money(ctx, owner)
	var parts []string
	switch e.Type {
	case "income":
		parts = append(parts, "Pemasukan "+money(e.Amount, cur), e.Itype, name(e.Acc))
	case "transfer":
		parts = append(parts, "Transfer "+money(e.Amount, cur), name(e.Acc)+" → "+name(e.To))
	default:
		parts = append(parts, "Pengeluaran "+money(e.Amount, cur))
		for _, c := range cats {
			if c.ID == e.Cat {
				parts = append(parts, c.Name)
			}
		}
		parts = append(parts, name(e.Acc))
	}
	return strings.Join(parts, " · ")
}

func (s *Service) balances(ctx context.Context, owner string) string {
	accs, err := s.ledger.Accounts(ctx, owner)
	if err != nil {
		log.Printf("telegram: %v", err)
		return errRetry
	}
	if len(accs) == 0 {
		return "Belum ada akun."
	}
	bal := map[string]float64{}
	for _, a := range accs {
		bal[a.ID] = a.Opening
	}
	moves, _ := s.ledger.Movements(ctx, owner)
	for _, m := range moves {
		switch m.Type {
		case "income":
			bal[m.Acc] += m.Amount
		case "expense":
			bal[m.Acc] -= m.Amount
		case "transfer":
			bal[m.Acc] -= m.Amount
			bal[m.To] += m.Received
		}
	}
	base := s.currencies.Base(ctx, owner)
	money := s.money(ctx, owner)
	var sb strings.Builder
	sb.WriteString("Saldo akun:")
	total := 0.0
	for _, a := range accs {
		fmt.Fprintf(&sb, "\n• %s: %s", a.Name, money(bal[a.ID], a.Currency))
		total += s.currencies.Convert(ctx, owner, bal[a.ID], a.Currency, base)
	}
	fmt.Fprintf(&sb, "\nTotal: %s", money(total, base))
	return sb.String()
}

func (s *Service) undo(ctx context.Context, owner string) string {
	var found bool
	err := s.uow.Do(ctx, func(ctx context.Context) error {
		txID, ok, err := s.repo.PopTx(ctx, owner)
		if err != nil || !ok {
			return err
		}
		found = true
		return s.ledger.Remove(ctx, owner, txID)
	})
	if err != nil {
		log.Printf("telegram undo: %v", err)
		return errRetry
	}
	if !found {
		return "Tidak ada transaksi dari bot yang bisa dibatalkan."
	}
	return "Transaksi terakhir dibatalkan."
}

// ---- reminders ----

// Reminder builds the digest for a user (empty = nothing to say). day is YYYY-MM-DD.
func (s *Service) Reminder(ctx context.Context, owner, day string) (string, error) {
	dues, err := s.lending.Dues(ctx, owner)
	if err != nil {
		return "", err
	}
	sched, err := s.ledger.Scheduled(ctx, owner)
	if err != nil {
		return "", err
	}
	return domain.BuildReminder(day, dues, sched, s.money(ctx, owner))
}

// RemindersTick sends the daily reminder to every user with a linked chat, once
// per day and only from 08:00 local time. It returns the number of messages sent.
func (s *Service) RemindersTick(ctx context.Context, now time.Time, loc *time.Location) int {
	token := s.cfg.Token()
	local := now.In(loc)
	if token == "" || local.Hour() < domain.ReminderHour {
		return 0
	}
	day := local.Format(domain.DateFmt)
	targets, err := s.repo.Targets(ctx)
	if err != nil {
		log.Printf("reminders: %v", err)
		return 0
	}
	sent := 0
	for _, t := range targets {
		if s.repo.ReminderSent(ctx, t.Owner, day) {
			continue
		}
		msg, err := s.Reminder(ctx, t.Owner, day)
		if err != nil {
			log.Printf("reminders %s: %v", t.Owner, err)
			continue
		}
		if msg == "" {
			continue
		}
		if err := s.send(t.Chat, msg); err != nil {
			log.Printf("reminders send failed: %v", err)
			continue
		}
		if err := s.repo.MarkReminderSent(ctx, t.Owner, day); err != nil {
			log.Printf("reminders: %v", err)
		}
		sent++
	}
	return sent
}

// RunReminders checks every hour until ctx is done.
func (s *Service) RunReminders(ctx context.Context, loc *time.Location) {
	tick := func() {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("reminders panic: %v", p)
			}
		}()
		s.RemindersTick(ctx, time.Now(), loc)
	}
	tick()
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			tick()
		}
	}
}
