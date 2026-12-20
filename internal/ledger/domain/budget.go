package domain

import (
	"regexp"
	"strings"

	"kept/internal/platform/kernel"
)

// Bucket is a budget pocket: a percentage of income (e.g. 50/20/10/20).
type Bucket struct {
	ID   string
	Name string
	Pct  float64
}

func (b *Bucket) Validate() error {
	if b.Name == "" {
		return kernel.Invalid("bucket name is required")
	}
	if b.Pct < 0 {
		return kernel.Invalid("pct cannot be negative")
	}
	return nil
}

// Category groups transactions into a Bucket and may have a monthly limit.
type Category struct {
	ID     string
	Name   string
	Bucket string
	Limit  float64 // monthly spending limit, 0 = no limit
}

func (c *Category) Validate(bucketExists func(id string) bool) error {
	if c.Name == "" {
		return kernel.Invalid("category name is required")
	}
	if !bucketExists(c.Bucket) {
		return kernel.WithCode(kernel.Invalid("bucket not found"), "bucket_not_found")
	}
	if c.Limit < 0 || c.Limit > 1e13 {
		return kernel.Invalid("invalid category limit")
	}
	return nil
}

// IsReservedIncomeType: income type names that only the system may use.
func IsReservedIncomeType(n string) bool {
	n = strings.TrimSpace(n)
	for _, r := range []string{ItypeLoan, ItypeAdjustment, ItypeBuy, ItypeSell} {
		if strings.EqualFold(n, r) {
			return true
		}
	}
	return false
}

// NormalizeIncomeTypes validates the list of income types and drops duplicates
// (the first occurrence is kept).
func NormalizeIncomeTypes(names []string) ([]string, error) {
	seen := map[string]bool{}
	out := make([]string, 0, len(names))
	for _, n := range names {
		if n == "" {
			return nil, kernel.Invalid("income type name cannot be empty")
		}
		if IsReservedIncomeType(n) {
			return nil, kernel.Invalid("income type '%s' is reserved by the system", n)
		}
		if seen[n] {
			continue
		}
		seen[n] = true
		out = append(out, n)
	}
	return out, nil
}

var monthRe = regexp.MustCompile(`^\d{4}-(0[1-9]|1[0-2])$`)

// ValidMonth checks the YYYY-MM month format.
func ValidMonth(m string) bool { return monthRe.MatchString(m) }

// DefaultBuckets and DefaultCategories are the starting budget of a new user
// (the 50/20/10/20 rule).
func DefaultBuckets() []Bucket {
	return []Bucket{{"need", "Need", 50}, {"want", "Want", 20}, {"sosial", "Sosial", 10}, {"goal", "Goal", 20}}
}

func DefaultCategories() []Category {
	return []Category{
		{"cat_makan", "Makan", "need", 0}, {"cat_transport", "Transport", "need", 0},
		{"cat_tagihan", "Tagihan", "need", 0}, {"cat_tempat", "Tempat tinggal", "need", 0},
		{"cat_hiburan", "Hiburan", "want", 0}, {"cat_belanja", "Belanja", "want", 0},
		{"cat_donasi", "Donasi", "sosial", 0}, {"cat_hadiah", "Hadiah", "sosial", 0},
		{"cat_investasi", "Investasi / Tabungan", "goal", 0}, {"cat_darurat", "Dana darurat", "goal", 0},
	}
}

func DefaultIncomeTypes() []string {
	return []string{"Gaji", "Dividen", "Capital Gain", "Trading", "Lainnya"}
}
