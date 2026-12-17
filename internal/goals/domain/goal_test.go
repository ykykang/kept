package domain_test

import (
	"testing"

	"kept/internal/goals/domain"
)

func TestGoalRules(t *testing.T) {
	has := func(id string) bool { return id == "acc" }
	ok := domain.Goal{ID: "g", Name: "Emergency fund", Target: 100, Deadline: "2026-12-31", Acc: "acc", Saved: 10}
	if err := ok.Validate(has); err != nil {
		t.Fatal(err)
	}
	cases := map[string]func(*domain.Goal){
		"blank name":      func(g *domain.Goal) { g.Name = "  " },
		"zero target":     func(g *domain.Goal) { g.Target = 0 },
		"negative saved":  func(g *domain.Goal) { g.Saved = -1 },
		"bad deadline":    func(g *domain.Goal) { g.Deadline = "soon" },
		"unknown account": func(g *domain.Goal) { g.Acc = "nope" },
	}
	for name, mutate := range cases {
		g := ok
		mutate(&g)
		if g.Validate(has) == nil {
			t.Errorf("%s should be rejected", name)
		}
	}
	free := domain.Goal{Name: "Trip", Target: 5}
	if err := free.Validate(has); err != nil {
		t.Fatalf("a goal without deadline or account is valid: %v", err)
	}
}
