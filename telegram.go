package main

import (
	"bytes"
	"crypto/rand"
	"crypto/subtle"
	"database/sql"
	"encoding/json"
	"fmt"
	"io"
	"log"
	"math"
	"net/http"
	"os"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode"
)

// ---- parser pesan cepat (fungsi murni) ----

// QuickResult: hasil parseQuickText. Acc/To berisi id akun; kosong bila tidak ditemukan di teks.
type QuickResult struct {
	Type   string // income | expense | transfer
	Amount float64
	Acc    string
	To     string
	Cat    string
	Itype  string
	Note   string
	Err    string
}

var amountRe = regexp.MustCompile(`^(?:rp\.?)?(\d[\d.,]*)(rb|ribu|k|jt|juta)?$`)

func suffixMul(s string) float64 {
	switch s {
	case "rb", "ribu", "k":
		return 1e3
	case "jt", "juta":
		return 1e6
	}
	return 1
}

// parseNumber: "25.000" -> 25000, "1,5" -> 1.5 (jika ada sufiks), dst.
func parseNumber(num string, hasSuffix bool) (float64, bool) {
	num = strings.TrimRight(num, ".,")
	if num == "" {
		return 0, false
	}
	seps := strings.Count(num, ".") + strings.Count(num, ",")
	if seps > 0 {
		last := strings.LastIndexAny(num, ".,")
		frac := num[last+1:]
		thousands := len(frac) == 3 && !hasSuffix
		if seps > 1 { // beberapa pemisah: yang terakhir desimal hanya jika bukan 3 digit
			thousands = len(frac) == 3
		}
		if thousands {
			num = strings.NewReplacer(".", "", ",", "").Replace(num)
		} else {
			head := strings.NewReplacer(".", "", ",", "").Replace(num[:last])
			num = head + "." + frac
		}
	}
	v, err := strconv.ParseFloat(num, 64)
	if err != nil || math.IsInf(v, 0) || math.IsNaN(v) {
		return 0, false
	}
	return v, true
}

// findAmount mengembalikan nominal dan indeks field yang dipakai (-1 bila tidak ada).
// Nominal dengan sufiks (rb/k/jt) diutamakan atas angka polos.
func findAmount(fields []string) (float64, int) {
	plain, plainIdx := 0.0, -1
	for i, f := range fields {
		m := amountRe.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		suf := m[2]
		if suf == "" && i+1 < len(fields) {
			switch fields[i+1] {
			case "rb", "ribu", "k", "jt", "juta":
				suf = fields[i+1]
			}
		}
		v, ok := parseNumber(m[1], suf != "")
		if !ok {
			continue
		}
		v *= suffixMul(suf)
		if v <= 0 {
			continue
		}
		if suf != "" {
			return math.Round(v), i
		}
		if plainIdx < 0 {
			plain, plainIdx = v, i
		}
	}
	return math.Round(plain), plainIdx
}

func words(s string) []string {
	return strings.FieldsFunc(strings.ToLower(s), func(r rune) bool { return !unicode.IsLetter(r) && !unicode.IsDigit(r) })
}

func hasWord(ws []string, set ...string) bool {
	for _, w := range ws {
		for _, k := range set {
			if w == k {
				return true
			}
		}
	}
	return false
}

// matchAccount: akun dengan nama terpanjang yang muncul (substring, case-insensitive) di text.
func matchAccount(lower string, accounts []Account) string {
	best, bl := "", 0
	for _, a := range accounts {
		n := strings.ToLower(strings.TrimSpace(a.Name))
		if n != "" && strings.Contains(lower, n) && len(n) > bl {
			best, bl = a.ID, len(n)
		}
	}
	return best
}

func parseQuickText(text string, accounts []Account, categories []Category, incomeTypes []string) QuickResult {
	text = strings.TrimSpace(text)
	lower := strings.ToLower(text)
	res := QuickResult{Note: text}
	fields := strings.Fields(lower)
	amt, _ := findAmount(fields)
	if amt <= 0 {
		res.Err = "nominal tidak ditemukan. Contoh: makan 25rb bca"
		return res
	}
	res.Amount = amt
	ws := words(text)

	// transfer: "transfer X ke Y"
	if len(ws) > 0 && hasWord(ws[:1], "transfer", "tf", "pindah") {
		res.Type = "transfer"
		padded := " " + strings.Join(strings.Fields(lower), " ") + " "
		if i := strings.Index(padded, " ke "); i >= 0 {
			res.Acc = matchAccount(padded[:i], accounts)
			res.To = matchAccount(padded[i+4:], accounts)
		}
		if res.Acc == "" || res.To == "" || res.Acc == res.To {
			res.Err = "format transfer: transfer 1jt bca ke stockbit (nama akun harus sama dengan di aplikasi)"
		}
		return res
	}

	res.Acc = matchAccount(lower, accounts)
	if hasWord(ws, "gaji", "masuk", "income", "dividen", "terima", "pemasukan") {
		res.Type = "income"
		res.Itype = "Lainnya"
		for _, it := range incomeTypes {
			if n := strings.ToLower(strings.TrimSpace(it)); n != "" && strings.Contains(lower, n) {
				res.Itype = it
				break
			}
		}
		if res.Itype == "Lainnya" {
			for _, kw := range []string{"gaji", "dividen"} {
				if !hasWord(ws, kw) {
					continue
				}
				for _, it := range incomeTypes {
					if strings.EqualFold(it, kw) {
						res.Itype = it
					}
				}
			}
		}
		return res
	}
	res.Type = "expense"
	bl := 0
	for _, c := range categories {
		n := strings.ToLower(strings.TrimSpace(c.Name))
		if n != "" && strings.Contains(lower, n) && len(n) > bl {
			res.Cat, bl = c.ID, len(n)
		}
	}
	return res
}

// firstKeyword: kata huruf pertama yang bukan angka/nama akun, untuk mencari kategori dari riwayat.
func firstKeyword(text string, accounts []Account) string {
	for _, w := range words(text) {
		if len([]rune(w)) < 3 || amountRe.MatchString(w) {
			continue
		}
		skip := false
		for _, a := range accounts {
			if strings.EqualFold(a.Name, w) {
				skip = true
			}
		}
		if !skip && !hasWord([]string{w}, "rb", "ribu", "jt", "juta", "ke") {
			return w
		}
	}
	return ""
}

func rupiah(v float64) string {
	n := int64(math.Round(math.Abs(v)))
	s := strconv.FormatInt(n, 10)
	var parts []string
	for len(s) > 3 {
		parts = append([]string{s[len(s)-3:]}, parts...)
		s = s[:len(s)-3]
	}
	parts = append([]string{s}, parts...)
	out := "Rp" + strings.Join(parts, ".")
	if v < 0 {
		out = "-" + out
	}
	return out
}

// money memformat nominal dalam mata uang tertentu (IDR tetap "Rp1.000").
func money(v float64, cur string) string {
	if cur == "" || cur == "IDR" {
		return rupiah(v)
	}
	d := currencies[cur].dec
	return fmt.Sprintf("%s %s", cur, strconv.FormatFloat(v, 'f', d, 64))
}

// ---- HTTP ke Telegram (bisa di-mock) ----

var telegramHTTP = &http.Client{Timeout: 10 * time.Second}

// telegramSend mengirim pesan ke chat lewat Bot API; var agar bisa diganti di tes.
var telegramSend = func(token, chatID, text string) error {
	body, _ := json.Marshal(map[string]string{"chat_id": chatID, "text": text})
	res, err := telegramHTTP.Post("https://api.telegram.org/bot"+token+"/sendMessage", "application/json", bytes.NewReader(body))
	if err != nil {
		return err
	}
	defer res.Body.Close()
	io.Copy(io.Discard, io.LimitReader(res.Body, 1<<16))
	if res.StatusCode/100 != 2 {
		return fmt.Errorf("telegram sendMessage status %d", res.StatusCode)
	}
	return nil
}

func tgConfigured() bool {
	return os.Getenv("TELEGRAM_BOT_TOKEN") != "" && os.Getenv("TELEGRAM_WEBHOOK_SECRET") != ""
}

func reply(chatID, text string) {
	tok := os.Getenv("TELEGRAM_BOT_TOKEN")
	if tok == "" {
		return
	}
	if err := telegramSend(tok, chatID, text); err != nil {
		log.Printf("telegram reply gagal: %v", err)
	}
}

// ---- endpoint sesi ----

const linkAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

func newLinkCode() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = linkAlphabet[int(b[i])%len(linkAlphabet)]
	}
	return string(b), nil
}

func (s *server) telegramLink(w http.ResponseWriter, r *http.Request) {
	code, err := newLinkCode()
	if err != nil {
		writeErr(w, err)
		return
	}
	exp := time.Now().Add(15 * time.Minute).UTC().Format(time.RFC3339)
	_, err = s.db.Exec(`INSERT INTO telegram_links(user_id,link_code,code_expires_at) VALUES(?,?,?)
		ON CONFLICT(user_id) DO UPDATE SET link_code=excluded.link_code, code_expires_at=excluded.code_expires_at`, uid(r), code, exp)
	if err != nil {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"code": code, "botUsername": os.Getenv("TELEGRAM_BOT_USERNAME"), "configured": tgConfigured()})
}

func (s *server) telegramStatus(w http.ResponseWriter, r *http.Request) {
	var chat sql.NullString
	err := s.db.QueryRow(`SELECT chat_id FROM telegram_links WHERE user_id=?`, uid(r)).Scan(&chat)
	if err != nil && err != sql.ErrNoRows {
		writeErr(w, err)
		return
	}
	writeJSON(w, 200, map[string]any{"configured": tgConfigured(), "linked": chat.Valid, "botUsername": os.Getenv("TELEGRAM_BOT_USERNAME")})
}

func (s *server) telegramUnlink(w http.ResponseWriter, r *http.Request) {
	if _, err := s.db.Exec(`DELETE FROM telegram_links WHERE user_id=?`, uid(r)); err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

// ---- webhook ----

type tgUpdate struct {
	Message *struct {
		Text string `json:"text"`
		Chat struct {
			ID int64 `json:"id"`
		} `json:"chat"`
	} `json:"message"`
}

var tgMu sync.Mutex // serialisasi pemrosesan pesan bot (urutan /undo, dll.)

func (s *server) telegramWebhook(w http.ResponseWriter, r *http.Request) {
	secret := os.Getenv("TELEGRAM_WEBHOOK_SECRET")
	if secret == "" || subtle.ConstantTimeCompare([]byte(r.PathValue("secret")), []byte(secret)) != 1 {
		writeJSON(w, 404, map[string]string{"error": "endpoint not found"})
		return
	}
	var up tgUpdate
	if err := json.NewDecoder(r.Body).Decode(&up); err == nil && up.Message != nil && up.Message.Text != "" {
		tgMu.Lock()
		s.handleBotMessage(strconv.FormatInt(up.Message.Chat.ID, 10), up.Message.Text)
		tgMu.Unlock()
	}
	w.WriteHeader(200) // selalu 2xx agar Telegram tidak mengulang
}

const botHelp = "Kirim pesan seperti:\n• makan 25rb bca\n• gaji 12jt\n• transfer 1jt bca ke stockbit\n\nPerintah: /saldo, /undo"

func (s *server) handleBotMessage(chatID, text string) {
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
	var userID string
	err := s.db.QueryRow(`SELECT user_id FROM telegram_links WHERE chat_id=?`, chatID).Scan(&userID)
	if err != nil && err != sql.ErrNoRows {
		log.Printf("telegram: %v", err)
		return
	}
	linked := err == nil

	if cmd == "/start" || cmd == "/link" {
		if arg != "" {
			reply(chatID, s.botLink(chatID, arg))
			return
		}
		if !linked {
			reply(chatID, "Halo! Buat kode tautan di aplikasi (Pengaturan > Telegram), lalu kirim: /start KODE")
			return
		}
		reply(chatID, "Akun sudah tertaut.\n\n"+botHelp)
		return
	}
	if !linked {
		reply(chatID, "Chat ini belum tertaut. Buat kode di aplikasi (Pengaturan > Telegram), lalu kirim: /start KODE")
		return
	}
	switch cmd {
	case "/saldo":
		reply(chatID, s.botBalances(userID))
	case "/undo":
		reply(chatID, s.botUndo(userID))
	case "/help":
		reply(chatID, botHelp)
	default:
		if cmd != "" {
			reply(chatID, "Perintah tidak dikenal.\n\n"+botHelp)
			return
		}
		reply(chatID, s.botRecord(userID, text))
	}
}

func (s *server) botLink(chatID, code string) string {
	code = strings.ToUpper(strings.TrimSpace(code))
	var userID string
	err := s.inTx(func(tx *sql.Tx) error {
		var exp string
		if err := tx.QueryRow(`SELECT user_id,code_expires_at FROM telegram_links WHERE link_code=?`, code).Scan(&userID, &exp); err != nil {
			return err
		}
		if t, err := time.Parse(time.RFC3339, exp); err != nil || time.Now().After(t) {
			return sql.ErrNoRows
		}
		if _, err := tx.Exec(`DELETE FROM telegram_links WHERE chat_id=? AND user_id<>?`, chatID, userID); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE telegram_links SET chat_id=?, linked_at=?, link_code=NULL, code_expires_at=NULL WHERE user_id=?`,
			chatID, time.Now().UTC().Format(time.RFC3339), userID)
		return err
	})
	if err == sql.ErrNoRows {
		return "Kode tidak valid atau kedaluwarsa. Buat kode baru di aplikasi."
	}
	if err != nil {
		log.Printf("telegram link: %v", err)
		return "Terjadi kesalahan, coba lagi."
	}
	return "Berhasil ditautkan!\n\n" + botHelp
}

func (s *server) botRecord(userID, text string) string {
	accs, err := listAccounts(s.db, userID)
	if err != nil {
		log.Printf("telegram: %v", err)
		return "Terjadi kesalahan, coba lagi."
	}
	if len(accs) == 0 {
		return "Belum ada akun. Tambahkan akun dulu di aplikasi."
	}
	var cats []Category
	rows, err := s.db.Query(`SELECT id,name,bucket_id FROM categories WHERE user_id=?`, userID)
	if err == nil {
		for rows.Next() {
			var c Category
			rows.Scan(&c.ID, &c.Name, &c.Bucket)
			cats = append(cats, c)
		}
		rows.Close()
	}
	var its []string
	rows, err = s.db.Query(`SELECT name FROM income_types WHERE user_id=?`, userID)
	if err == nil {
		for rows.Next() {
			var n string
			rows.Scan(&n)
			its = append(its, n)
		}
		rows.Close()
	}
	res := parseQuickText(text, accs, cats, its)
	if res.Err != "" {
		return res.Err
	}
	if res.Type != "transfer" && res.Acc == "" {
		s.db.QueryRow(`SELECT acc FROM transactions WHERE user_id=? ORDER BY date DESC, rowid DESC LIMIT 1`, userID).Scan(&res.Acc)
		if res.Acc == "" {
			res.Acc = accs[0].ID
		}
	}
	if res.Type == "expense" && res.Cat == "" {
		if kw := firstKeyword(text, accs); kw != "" {
			s.db.QueryRow(`SELECT cat FROM transactions WHERE user_id=? AND type='expense' AND cat IS NOT NULL AND cat<>'' AND instr(lower(note),?)>0 ORDER BY date DESC, rowid DESC LIMIT 1`,
				userID, kw).Scan(&res.Cat)
		}
	}
	note := res.Note
	if r := []rune(note); len(r) > 200 {
		note = string(r[:200])
	}
	t := Tx{ID: newID(), Type: res.Type, Date: today(), Amount: res.Amount, Acc: res.Acc, To: res.To, Cat: res.Cat, Itype: res.Itype, Note: note}
	err = s.inTx(func(tx *sql.Tx) error {
		if err := validateTx(tx, userID, &t); err != nil {
			return err
		}
		if err := insertTx(tx, userID, t); err != nil {
			return err
		}
		_, err := tx.Exec(`INSERT INTO telegram_tx(user_id,tx_id) VALUES(?,?)`, userID, t.ID)
		return err
	})
	if err != nil {
		var ae *apiErr
		if ok := asAPIErr(err, &ae); ok {
			return "Gagal mencatat: " + ae.Msg
		}
		log.Printf("telegram record: %v", err)
		return "Terjadi kesalahan, coba lagi."
	}
	return "Tercatat: " + describeTx(t, accs, cats)
}

func asAPIErr(err error, target **apiErr) bool {
	ae, ok := err.(*apiErr)
	if ok {
		*target = ae
	}
	return ok
}

func describeTx(t Tx, accs []Account, cats []Category) string {
	accName := func(id string) string {
		for _, a := range accs {
			if a.ID == id {
				return a.Name
			}
		}
		return id
	}
	cur := "IDR"
	for _, a := range accs {
		if a.ID == t.Acc {
			cur = a.Currency
		}
	}
	parts := []string{}
	switch t.Type {
	case "income":
		parts = append(parts, "Pemasukan "+money(t.Amount, cur), t.Itype, accName(t.Acc))
	case "transfer":
		parts = append(parts, "Transfer "+money(t.Amount, cur), accName(t.Acc)+" → "+accName(t.To))
	default:
		parts = append(parts, "Pengeluaran "+money(t.Amount, cur))
		for _, c := range cats {
			if c.ID == t.Cat {
				parts = append(parts, c.Name)
			}
		}
		parts = append(parts, accName(t.Acc))
	}
	return strings.Join(parts, " · ")
}

func (s *server) botBalances(userID string) string {
	accs, err := listAccounts(s.db, userID)
	if err != nil {
		log.Printf("telegram: %v", err)
		return "Terjadi kesalahan, coba lagi."
	}
	if len(accs) == 0 {
		return "Belum ada akun."
	}
	bal := map[string]float64{}
	for _, a := range accs {
		bal[a.ID] = a.Opening
	}
	rows, err := s.db.Query(`SELECT type,amount,acc,COALESCE(to_acc,''),to_amt FROM transactions WHERE user_id=?`, userID)
	if err == nil {
		for rows.Next() {
			var typ, acc, to string
			var amt, toAmt float64
			rows.Scan(&typ, &amt, &acc, &to, &toAmt)
			switch typ {
			case "income":
				bal[acc] += amt
			case "expense":
				bal[acc] -= amt
			case "transfer":
				bal[acc] -= amt
				bal[to] += recvAmt(Tx{Amount: amt, ToAmount: toAmt})
			}
		}
		rows.Close()
	}
	base := userCurrency(s.db, userID)
	fx, _ := loadFx(s.db, userID)
	var sb strings.Builder
	sb.WriteString("Saldo akun:")
	total := 0.0
	for _, a := range accs {
		fmt.Fprintf(&sb, "\n• %s: %s", a.Name, money(bal[a.ID], a.Currency))
		total += fx.conv(bal[a.ID], a.Currency, base)
	}
	fmt.Fprintf(&sb, "\nTotal: %s", money(total, base))
	return sb.String()
}

func (s *server) botUndo(userID string) string {
	var seq int64
	var txID string
	if err := s.db.QueryRow(`SELECT seq,tx_id FROM telegram_tx WHERE user_id=? ORDER BY seq DESC LIMIT 1`, userID).Scan(&seq, &txID); err != nil {
		return "Tidak ada transaksi dari bot yang bisa dibatalkan."
	}
	err := s.inTx(func(tx *sql.Tx) error {
		if _, err := tx.Exec(`DELETE FROM transactions WHERE user_id=? AND id=?`, userID, txID); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM telegram_tx WHERE seq=?`, seq)
		return err
	})
	if err != nil {
		log.Printf("telegram undo: %v", err)
		return "Terjadi kesalahan, coba lagi."
	}
	return "Transaksi terakhir dibatalkan."
}
