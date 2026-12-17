package kernel

import (
	"crypto/rand"
	"encoding/hex"
	"time"
)

// DateLayout is the layout of every date in the system (YYYY-MM-DD).
const DateLayout = "2006-01-02"

// NewID returns a short random id. Ids are only unique per owner.
func NewID() string {
	b := make([]byte, 4)
	rand.Read(b)
	return hex.EncodeToString(b)
}

// Today is the current local date as YYYY-MM-DD.
func Today() string { return time.Now().Format(DateLayout) }

// ValidDate reports whether s is a real YYYY-MM-DD date.
func ValidDate(s string) bool {
	_, err := time.Parse(DateLayout, s)
	return err == nil
}
