package domain_test

import (
	"encoding/json"
	"testing"

	"kept/internal/preferences/domain"
)

func set(kv map[string]string) domain.Settings {
	s := domain.Settings{}
	for k, v := range kv {
		s[k] = json.RawMessage(v)
	}
	return s
}

func TestValidate(t *testing.T) {
	ok := []struct {
		scope string
		kv    map[string]string
	}{
		{"general", map[string]string{"lang": `"en"`, "cycleDay": `15`, "onboarded": `true`}},
		{"features", map[string]string{"goals": `false`}},
		{"accounts", map[string]string{"themes": `{"a":1}`}},
		{"general", map[string]string{"lang": `null`}},
	}
	for _, c := range ok {
		if err := domain.Validate(c.scope, set(c.kv)); err != nil {
			t.Errorf("%s %v: %v", c.scope, c.kv, err)
		}
	}
	bad := []struct {
		scope string
		kv    map[string]string
	}{
		{"nope", map[string]string{"a": `1`}},
		{"general", map[string]string{"unknown": `1`}},
		{"general", map[string]string{"lang": `"fr"`}},
		{"general", map[string]string{"cycleDay": `29`}},
		{"general", map[string]string{"onboarded": `"yes"`}},
		{"accounts", map[string]string{"themes": `"text"`}},
	}
	for _, c := range bad {
		if domain.Validate(c.scope, set(c.kv)) == nil {
			t.Errorf("%s %v should be rejected", c.scope, c.kv)
		}
	}
}

func TestMergeDeletesOnNull(t *testing.T) {
	got := domain.Merge(set(map[string]string{"a": `1`, "b": `2`}), set(map[string]string{"b": `null`, "c": `3`}))
	if _, has := got["b"]; has || string(got["a"]) != "1" || string(got["c"]) != "3" {
		t.Fatalf("merge = %v", got)
	}
}

func TestUpgradeLegacyKeys(t *testing.T) {
	f := domain.Upgrade("features", set(map[string]string{"pinjaman": `true`, "goals": `false`}))
	if string(f["loans"]) != "true" || f["pinjaman"] != nil {
		t.Fatalf("features = %v", f)
	}
	tour := domain.Upgrade("tour", set(map[string]string{"seen": `{"akun":true}`}))
	if string(tour["seen"]) != `{"accounts":true}` {
		t.Fatalf("tour = %s", tour["seen"])
	}
}
