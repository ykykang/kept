package domain

import (
	"crypto/rand"
	"strings"
	"time"
)

// LinkCodeTTL is how long a code stays valid.
const LinkCodeTTL = 15 * time.Minute

const linkAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789"

// NewLinkCode returns a random 8-character code (no look-alike characters).
func NewLinkCode() (string, error) {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	for i := range b {
		b[i] = linkAlphabet[int(b[i])%len(linkAlphabet)]
	}
	return string(b), nil
}

// NormalizeCode makes what the user typed comparable to a stored code.
func NormalizeCode(s string) string { return strings.ToUpper(strings.TrimSpace(s)) }
