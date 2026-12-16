package main

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"time"
)

// Pengaturan per pengguna, dipisah menurut area (scope) agar tiap halaman hanya
// memuat dan menulis miliknya sendiri. Nilai disimpan sebagai JSON; kunci dan
// tipenya dibatasi per scope supaya klien tidak bisa menyimpan data sembarang.

type prefKind int

const (
	pkBool prefKind = iota
	pkEnum
	pkInt
	pkJSON // objek atau array, dibatasi ukurannya
)

type prefRule struct {
	kind     prefKind
	enum     []string
	min, max int
	maxBytes int
}

var prefSchema = map[string]map[string]prefRule{
	// dipakai kerangka aplikasi, dimuat saat masuk
	"general": {
		"lang":        {kind: pkEnum, enum: []string{"id", "en"}},
		"theme":       {kind: pkEnum, enum: []string{"system", "light", "dark"}},
		"cycleDay":    {kind: pkInt, min: 1, max: 28},
		"onboarded":   {kind: pkBool},
		"notifSeen":   {kind: pkJSON, maxBytes: 8 << 10},
		"hideAmounts": {kind: pkBool},
	},
	"features": {
		"budget": {kind: pkBool}, "goals": {kind: pkBool}, "loans": {kind: pkBool},
		"investments": {kind: pkBool}, "recurring": {kind: pkBool}, "reports": {kind: pkBool},
	},
	"budget":       {"mode": {kind: pkEnum, enum: []string{"bucket", "kategori"}}},
	"accounts":     {"themes": {kind: pkJSON, maxBytes: 8 << 10}},
	"transactions": {"last": {kind: pkJSON, maxBytes: 4 << 10}},
	"dashboard":    {"startedHidden": {kind: pkBool}},
	"tour":         {"done": {kind: pkBool}, "seen": {kind: pkJSON, maxBytes: 2 << 10}},
	"email": {
		"templates": {kind: pkJSON, maxBytes: 40 << 10},
		"rules":     {kind: pkJSON, maxBytes: 16 << 10},
	},
}

func (r prefRule) check(raw json.RawMessage) error {
	switch r.kind {
	case pkBool:
		var v bool
		if json.Unmarshal(raw, &v) != nil {
			return bad("value must be true or false")
		}
	case pkEnum:
		var v string
		if json.Unmarshal(raw, &v) != nil {
			return bad("value must be a string")
		}
		for _, e := range r.enum {
			if e == v {
				return nil
			}
		}
		return bad("unknown value")
	case pkInt:
		var v int
		if json.Unmarshal(raw, &v) != nil || v < r.min || v > r.max {
			return bad("number must be between %d and %d", r.min, r.max)
		}
	case pkJSON:
		if len(raw) > r.maxBytes {
			return bad("data too large")
		}
		var v any
		if json.Unmarshal(raw, &v) != nil {
			return bad("invalid JSON")
		}
		switch v.(type) {
		case map[string]any, []any:
		default:
			return bad("must be an object or array")
		}
	}
	return nil
}

// legacyNames: nama lama (Indonesia) -> nama baru (Inggris) untuk kunci fitur dan halaman.
var legacyNames = map[string]string{
	"transaksi": "transactions", "akun": "accounts", "pinjaman": "loans", "investasi": "investments",
	"tujuan": "goals", "berulang": "recurring", "laporan": "reports", "setting": "settings", "profil": "profile",
}

// upgradePref menamai ulang kunci lama saat dibaca, sehingga data tersimpan
// sebelum penggantian nama tetap terbaca. Nilai baru ditulis saat PUT berikutnya.
func upgradePref(scope string, m map[string]json.RawMessage) map[string]json.RawMessage {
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

func loadPref(q execer, userID, scope string) (map[string]json.RawMessage, bool, error) {
	var raw string
	err := q.QueryRow(`SELECT data FROM user_prefs WHERE user_id=? AND scope=?`, userID, scope).Scan(&raw)
	if err == sql.ErrNoRows {
		return map[string]json.RawMessage{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	m := map[string]json.RawMessage{}
	if json.Unmarshal([]byte(raw), &m) != nil {
		m = map[string]json.RawMessage{}
	}
	return upgradePref(scope, m), true, nil
}

func (s *server) registerPrefs(mux *http.ServeMux) {
	mux.HandleFunc("GET /api/prefs/{scope}", func(w http.ResponseWriter, r *http.Request) {
		scope := r.PathValue("scope")
		if _, ok := prefSchema[scope]; !ok {
			writeErr(w, &apiErr{404, "unknown settings scope"})
			return
		}
		m, exists, err := loadPref(s.db, uid(r), scope)
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"data": m, "exists": exists})
	})

	// PUT menggabungkan kunci yang dikirim; nilai null menghapus kunci itu.
	mux.HandleFunc("PUT /api/prefs/{scope}", func(w http.ResponseWriter, r *http.Request) {
		scope := r.PathValue("scope")
		schema, ok := prefSchema[scope]
		if !ok {
			writeErr(w, &apiErr{404, "unknown settings scope"})
			return
		}
		var in struct {
			Data map[string]json.RawMessage `json:"data"`
		}
		if !decode(w, r, &in) {
			return
		}
		for k, v := range in.Data {
			rule, ok := schema[k]
			if !ok {
				writeErr(w, bad("unknown key: %s", k))
				return
			}
			if string(v) == "null" {
				continue
			}
			if err := rule.check(v); err != nil {
				writeErr(w, bad("%s: %v", k, err))
				return
			}
		}
		var out map[string]json.RawMessage
		err := s.inTx(func(q *sql.Tx) error {
			m, _, err := loadPref(q, uid(r), scope)
			if err != nil {
				return err
			}
			for k, v := range in.Data {
				if string(v) == "null" {
					delete(m, k)
				} else {
					m[k] = v
				}
			}
			b, err := json.Marshal(m)
			if err != nil {
				return err
			}
			_, err = q.Exec(`INSERT INTO user_prefs(user_id,scope,data,updated) VALUES(?,?,?,?)
				ON CONFLICT(user_id,scope) DO UPDATE SET data=excluded.data, updated=excluded.updated`,
				uid(r), scope, string(b), time.Now().UTC().Format(time.RFC3339))
			out = m
			return err
		})
		if err != nil {
			writeErr(w, err)
			return
		}
		writeJSON(w, 200, map[string]any{"data": out, "exists": true})
	})
}
