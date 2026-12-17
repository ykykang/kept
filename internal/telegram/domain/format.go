package domain

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// Rupiah formats an amount as "Rp1.234.567".
func Rupiah(v float64) string {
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

// Money formats an amount in a currency (IDR stays "Rp1.000"); decimals is
// the number of fraction digits of that currency.
func Money(v float64, cur string, decimals int) string {
	if cur == "" || cur == "IDR" {
		return Rupiah(v)
	}
	return fmt.Sprintf("%s %s", cur, strconv.FormatFloat(v, 'f', decimals, 64))
}
