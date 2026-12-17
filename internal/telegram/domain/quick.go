// Package domain is the core of the Telegram adapter context: the quick-message
// language ("makan 25rb bca"), chat linking, and the daily reminder digest.
//
// It does not import database/sql, net/http, or other contexts.
package domain

import (
	"math"
	"regexp"
	"strconv"
	"strings"
	"unicode"
)

// Account and Category are what the parser needs to know about the user's data.
type Account struct{ ID, Name string }
type Category struct{ ID, Name string }

// Quick is the result of parsing a chat message. Acc/To hold account ids and
// stay empty when no account is named in the text.
type Quick struct {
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

// parseNumber: "25.000" -> 25000, "1,5" -> 1.5 (if there is a suffix), etc.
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
		if seps > 1 { // several separators: the last one is a decimal only if it is not 3 digits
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

// findAmount returns the amount and the index of the field used (-1 if none).
// An amount with a suffix (rb/k/jt) takes priority over a plain number.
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

// matchAccount: the account with the longest name that appears (substring, case-insensitive) in text.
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

func ParseQuickText(text string, accounts []Account, categories []Category, incomeTypes []string) Quick {
	text = strings.TrimSpace(text)
	lower := strings.ToLower(text)
	res := Quick{Note: text}
	fields := strings.Fields(lower)
	amt, _ := findAmount(fields)
	if amt <= 0 {
		res.Err = "nominal tidak ditemukan. Contoh: makan 25rb bca"
		return res
	}
	res.Amount = amt
	ws := words(text)

	// transfer: "transfer X ke Y" ("ke" = "to")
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

// firstKeyword: the first alphabetic word that is not a number/account name, used to look up a category from history.
func FirstKeyword(text string, accounts []Account) string {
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
