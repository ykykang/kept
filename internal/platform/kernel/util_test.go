package kernel_test

import (
	"testing"

	"kept/internal/platform/kernel"
)

func TestUtil(t *testing.T) {
	if len(kernel.NewID()) != 8 || kernel.NewID() == kernel.NewID() {
		t.Fatal("ids must be 8 hex chars and random")
	}
	if !kernel.ValidDate("2026-02-28") || kernel.ValidDate("2026-02-30") || kernel.ValidDate("x") {
		t.Fatal("date validation")
	}
	if !kernel.ValidDate(kernel.Today()) {
		t.Fatal("today must be valid")
	}
}
