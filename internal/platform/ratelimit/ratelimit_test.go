package ratelimit_test

import (
	"testing"
	"time"

	"kept/internal/platform/ratelimit"
)

func TestLimiter(t *testing.T) {
	l := ratelimit.New(2, 50*time.Millisecond)
	if !l.Allow("a") || !l.Allow("a") || l.Allow("a") {
		t.Fatal("third attempt must be rejected")
	}
	if !l.Allow("b") {
		t.Fatal("keys are independent")
	}
	time.Sleep(60 * time.Millisecond)
	if !l.Allow("a") {
		t.Fatal("window should have passed")
	}
	l.Prune()
}
