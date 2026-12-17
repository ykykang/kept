package mail

import "testing"

func TestBareAddr(t *testing.T) {
	for in, want := range map[string]string{"Kept <hi@kept.app>": "hi@kept.app", " a@b.c ": "a@b.c"} {
		if got := bareAddr(in); got != want {
			t.Errorf("bareAddr(%q) = %q, want %q", in, got, want)
		}
	}
}
