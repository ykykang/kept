// Package domain is the core of the Preferences context: per-user settings,
// split by area (scope) so each page loads and writes only its own.
//
// Values are JSON; keys and their types are restricted per scope so clients
// cannot store arbitrary data. This is a supporting context with little
// behaviour: its rules are the schema and the merge semantics.
//
// It does not import database/sql, net/http, or other contexts.
package domain

import (
	"encoding/json"

	"kept/internal/platform/kernel"
)

// Settings is one scope's key/value data.
type Settings map[string]json.RawMessage

type kind int

const (
	boolean kind = iota
	enum
	integer
	document // object or array, size limited
)

type rule struct {
	kind     kind
	enum     []string
	min, max int
	maxBytes int
}

var schema = map[string]map[string]rule{
	// used by the app shell, loaded on entry
	"general": {
		"lang":        {kind: enum, enum: []string{"id", "en"}},
		"theme":       {kind: enum, enum: []string{"system", "light", "dark"}},
		"cycleDay":    {kind: integer, min: 1, max: 28},
		"onboarded":   {kind: boolean},
		"notifSeen":   {kind: document, maxBytes: 8 << 10},
		"hideAmounts": {kind: boolean},
	},
	"features": {
		"budget": {kind: boolean}, "goals": {kind: boolean}, "loans": {kind: boolean},
		"investments": {kind: boolean}, "recurring": {kind: boolean}, "reports": {kind: boolean},
	},
	"budget":       {"mode": {kind: enum, enum: []string{"bucket", "kategori"}}},
	"accounts":     {"themes": {kind: document, maxBytes: 8 << 10}},
	"transactions": {"last": {kind: document, maxBytes: 4 << 10}},
	"dashboard":    {"startedHidden": {kind: boolean}},
	"tour":         {"done": {kind: boolean}, "seen": {kind: document, maxBytes: 2 << 10}},
	"email": {
		"templates": {kind: document, maxBytes: 40 << 10},
		"rules":     {kind: document, maxBytes: 16 << 10},
	},
}

func (r rule) check(raw json.RawMessage) error {
	switch r.kind {
	case boolean:
		var v bool
		if json.Unmarshal(raw, &v) != nil {
			return kernel.Invalid("value must be true or false")
		}
	case enum:
		var v string
		if json.Unmarshal(raw, &v) != nil {
			return kernel.Invalid("value must be a string")
		}
		for _, e := range r.enum {
			if e == v {
				return nil
			}
		}
		return kernel.Invalid("unknown value")
	case integer:
		var v int
		if json.Unmarshal(raw, &v) != nil || v < r.min || v > r.max {
			return kernel.Invalid("number must be between %d and %d", r.min, r.max)
		}
	case document:
		if len(raw) > r.maxBytes {
			return kernel.Invalid("data too large")
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return kernel.Invalid("invalid JSON")
		}
		switch v.(type) {
		case map[string]any, []any:
		default:
			return kernel.Invalid("must be an object or array")
		}
	}
	return nil
}

// Validate checks a change set for a scope. A null value (delete) is always allowed.
func Validate(scope string, changes Settings) error {
	rules, ok := schema[scope]
	if !ok {
		return kernel.NotFound("unknown settings scope")
	}
	for k, v := range changes {
		r, ok := rules[k]
		if !ok {
			return kernel.Invalid("unknown key: %s", k)
		}
		if string(v) == "null" {
			continue
		}
		if err := r.check(v); err != nil {
			return kernel.Invalid("%s: %v", k, err)
		}
	}
	return nil
}

// Merge applies a change set: keys sent replace the stored ones, a null value
// deletes the key.
func Merge(current, changes Settings) Settings {
	if current == nil {
		current = Settings{}
	}
	for k, v := range changes {
		if string(v) == "null" {
			delete(current, k)
		} else {
			current[k] = v
		}
	}
	return current
}

// legacyNames: old (Indonesian) name -> new (English) name for feature and page keys.
var legacyNames = map[string]string{
	"transaksi": "transactions", "akun": "accounts", "pinjaman": "loans", "investasi": "investments",
	"tujuan": "goals", "berulang": "recurring", "laporan": "reports", "setting": "settings", "profil": "profile",
}

// Upgrade renames old keys when read, so data saved before the rename is still
// readable. The new value is written on the next update.
func Upgrade(scope string, m Settings) Settings {
	switch scope {
	case "features":
		for old, nu := range legacyNames {
			if v, ok := m[old]; ok {
				if _, has := m[nu]; !has {
					m[nu] = v
				}
				delete(m, old)
			}
		}
	case "tour":
		var seen map[string]bool
		if json.Unmarshal(m["seen"], &seen) == nil && seen != nil {
			for old, nu := range legacyNames {
				if v, ok := seen[old]; ok {
					seen[nu] = v
					delete(seen, old)
				}
			}
			if b, err := json.Marshal(seen); err == nil {
				m["seen"] = b
			}
		}
	}
	return m
}
