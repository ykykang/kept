package domain_test

import (
	"strings"
	"testing"

	"kept/internal/identity/domain"
)

func TestValidation(t *testing.T) {
	if domain.ValidateEmail("a@b.co") != nil || domain.ValidateEmail("a@b") == nil || domain.ValidateEmail("a b@c.d") == nil {
		t.Fatal("email rules")
	}
	if domain.ValidateEmail(strings.Repeat("a", 250)+"@b.co") == nil {
		t.Fatal("email too long")
	}
	if domain.ValidateName("Ani") != nil || domain.ValidateName("") == nil || domain.ValidateName(strings.Repeat("x", 101)) == nil {
		t.Fatal("name rules")
	}
	if domain.ValidatePassword("12345678") != nil || domain.ValidatePassword("1234567") == nil || domain.ValidatePassword(strings.Repeat("x", 129)) == nil {
		t.Fatal("password rules")
	}
}

func TestTokens(t *testing.T) {
	a, _ := domain.NewToken()
	b, _ := domain.NewToken()
	if a == b || domain.HashToken(a) == a || domain.HashToken(a) != domain.HashToken(a) {
		t.Fatal("tokens must be random and hashed deterministically")
	}
	if domain.ValidTokenShape("") || domain.ValidTokenShape(strings.Repeat("x", 129)) || !domain.ValidTokenShape(a) {
		t.Fatal("token shape")
	}
	if domain.NewUserID() == domain.NewUserID() {
		t.Fatal("user ids must differ")
	}
}

func TestPlanLimits(t *testing.T) {
	free := domain.Limits{Accounts: 3, TransactionsPerMonth: 100}
	if got := domain.PlanLimits(domain.PlanFree, free); got != free {
		t.Fatalf("free = %+v", got)
	}
	if got := domain.PlanLimits(domain.PlanPro, free); got != (domain.Limits{}) {
		t.Fatalf("pro is unlimited, got %+v", got)
	}
}
