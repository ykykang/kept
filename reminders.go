package main

import (
	"context"
	"database/sql"
	"fmt"
	"log"
	"os"
	"strings"
	"time"
	_ "time/tzdata"
)

const reminderHour = 8

func reminderLoc() *time.Location {
	name := env("REMINDER_TZ", "Asia/Jakarta")
	loc, err := time.LoadLocation(name)
	if err != nil {
		log.Printf("REMINDER_TZ %q tidak valid (%v), pakai UTC+7", name, err)
		return time.FixedZone("WIB", 7*3600)
	}
	return loc
}

// runReminders mengecek tiap jam; pengingat dikirim sekali per hari per user
// setelah jam lokal >= 08:00.
func runReminders(ctx context.Context, s *server) {
	loc := reminderLoc()
	tick := func() {
		defer func() {
			if p := recover(); p != nil {
				log.Printf("reminders panic: %v", p)
			}
		}()
		remindersTick(s.db, time.Now(), loc)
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

// remindersTick mengirim pengingat ke semua user dengan chat tertaut; mengembalikan jumlah pesan terkirim.
func remindersTick(db *sql.DB, now time.Time, loc *time.Location) int {
	token := os.Getenv("TELEGRAM_BOT_TOKEN")
	local := now.In(loc)
	if token == "" || local.Hour() < reminderHour {
		return 0
	}
	day := local.Format(dateFmt)
	rows, err := db.Query(`SELECT user_id,chat_id FROM telegram_links WHERE chat_id IS NOT NULL AND chat_id<>''`)
	if err != nil {
		log.Printf("reminders: %v", err)
		return 0
	}
	type target struct{ uid, chat string }
	var ts []target
	for rows.Next() {
		var t target
		if err := rows.Scan(&t.uid, &t.chat); err == nil {
			ts = append(ts, t)
		}
	}
	rows.Close()
	sent := 0
	for _, t := range ts {
		if exists2(db, `SELECT COUNT(*) FROM reminders_sent WHERE user_id=? AND day=?`, t.uid, day) {
			continue
		}
		msg, err := collectReminders(db, t.uid, day)
		if err != nil {
			log.Printf("reminders %s: %v", t.uid, err)
			continue
		}
		if msg == "" {
			continue
		}
		if err := telegramSend(token, t.chat, msg); err != nil {
			log.Printf("reminders kirim gagal: %v", err)
			continue
		}
		if _, err := db.Exec(`INSERT OR IGNORE INTO reminders_sent(user_id,day) VALUES(?,?)`, t.uid, day); err != nil {
			log.Printf("reminders: %v", err)
		}
		sent++
	}
	return sent
}

func exists2(q execer, query string, args ...any) bool {
	var n int
	q.QueryRow(query, args...).Scan(&n)
	return n > 0
}

// collectReminders menyusun pesan pengingat (string kosong = tidak ada isi).
// today berformat YYYY-MM-DD.
func collectReminders(q execer, userID, today string) (string, error) {
	td, err := time.Parse(dateFmt, today)
	if err != nil {
		return "", err
	}
	tomorrow := td.AddDate(0, 0, 1).Format(dateFmt)
	base := userCurrency(q, userID)
	loans, err := listLoans(q, userID)
	if err != nil {
		return "", err
	}
	var late, now, next []string
	for _, l := range loans {
		rem := l.Amount - l.Paid
		if rem <= loanEps || l.Due == "" || l.Due > tomorrow {
			continue
		}
		var line string
		if l.Dir == "lent" {
			line = fmt.Sprintf("• Tagih %s %s (jatuh tempo %s)", l.Person, money(rem, base), l.Due)
		} else {
			line = fmt.Sprintf("• Bayar hutang ke %s %s (jatuh tempo %s)", l.Person, money(rem, base), l.Due)
		}
		switch {
		case l.Due < today:
			late = append(late, line)
		case l.Due == today:
			now = append(now, line)
		default:
			next = append(next, line)
		}
	}
	recs, err := listRecurring(q, userID)
	if err != nil {
		return "", err
	}
	var rec []string
	for _, r := range recs {
		if !r.Active || (r.Next != today && r.Next != tomorrow) {
			continue
		}
		when := "hari ini"
		if r.Next == tomorrow {
			when = "besok"
		}
		label := map[string]string{"income": "Pemasukan", "expense": "Pengeluaran", "transfer": "Transfer"}[r.Type]
		name := strings.TrimSpace(r.Note)
		if name != "" {
			name = " " + name
		}
		rec = append(rec, fmt.Sprintf("• %s%s %s (%s)", label, name, money(r.Amount, accCurrency(q, userID, r.Acc)), when))
	}
	if len(late)+len(now)+len(next)+len(rec) == 0 {
		return "", nil
	}
	var sb strings.Builder
	sb.WriteString("Pengingat keuangan " + today)
	for _, g := range []struct {
		title string
		lines []string
	}{{"Terlewat jatuh tempo:", late}, {"Jatuh tempo hari ini:", now}, {"Jatuh tempo besok:", next}, {"Transaksi berulang:", rec}} {
		if len(g.lines) == 0 {
			continue
		}
		sb.WriteString("\n\n" + g.title + "\n" + strings.Join(g.lines, "\n"))
	}
	return sb.String(), nil
}
