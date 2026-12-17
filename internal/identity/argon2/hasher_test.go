package argon2_test

import (
	"testing"

	"kept/internal/identity/argon2"
)

func TestHasher(t *testing.T) {
	var h argon2.Hasher
	h1, _ := h.Hash("rahasia123")
	h2, _ := h.Hash("rahasia123")
	if h1 == h2 || !h.Verify("rahasia123", h1) || h.Verify("rahasia124", h1) || h.Verify("x", "garbage") {
		t.Fatal("wrong hashing")
	}
}
