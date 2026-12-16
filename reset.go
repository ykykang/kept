package main

import (
	"database/sql"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	resetTTL    = time.Hour
	verifyTTL   = 24 * time.Hour
	invalidLink = "invalid or expired link"
)

var (
	extraLimMu sync.Mutex
	extraLims  = map[*server]*[2]*limiter{}
)

// extraLimiters: limiter forgot (5/jam per IP+email) dan resend (3/jam per user), per server.
func (s *server) extraLimiters() (forgot, resend *limiter) {
	extraLimMu.Lock()
	defer extraLimMu.Unlock()
	l := extraLims[s]
	if l == nil {
		l = &[2]*limiter{newLimiter(5, time.Hour), newLimiter(3, time.Hour)}
		extraLims[s] = l
	}
	return l[0], l[1]
}

func tooMany(w http.ResponseWriter) {
	w.Header().Set("Retry-After", "3600")
	writeJSON(w, 429, map[string]string{"error": "too many attempts, try again later"})
}

func createVerification(q execer, userID string) (string, error) {
	tok, err := newToken()
	if err != nil {
		return "", err
	}
	now := time.Now()
	q.Exec(`DELETE FROM email_verifications WHERE user_id=? AND (expires_at<=? OR used_at IS NOT NULL)`, userID, now.Unix())
	_, err = q.Exec(`INSERT INTO email_verifications(token_hash,user_id,expires_at) VALUES(?,?,?)`,
		hashToken(tok), userID, now.Add(verifyTTL).Unix())
	return tok, err
}

func (s *server) forgotPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Email string }
	if !decode(w, r, &in) {
		return
	}
	email := strings.TrimSpace(in.Email)
	fl, _ := s.extraLimiters()
	if !fl.allow("forgot:" + clientIP(r) + ":" + strings.ToLower(email)) {
		tooMany(w)
		return
	}
	var id string
	err := s.db.QueryRow(`SELECT id FROM users WHERE email=?`, email).Scan(&id)
	if err == nil {
		tok, terr := newToken()
		if terr == nil {
			now := time.Now()
			s.db.Exec(`DELETE FROM password_resets WHERE user_id=? AND (expires_at<=? OR used_at IS NOT NULL)`, id, now.Unix())
			if _, terr = s.db.Exec(`INSERT INTO password_resets(token_hash,user_id,expires_at) VALUES(?,?,?)`,
				hashToken(tok), id, now.Add(resetTTL).Unix()); terr == nil {
				sendResetMail(email, tok)
			}
		}
	}
	w.WriteHeader(204)
}

func (s *server) resetPassword(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token, Password string }
	if !decode(w, r, &in) {
		return
	}
	if err := validPassword(in.Password); err != nil {
		writeErr(w, err)
		return
	}
	if len(in.Token) == 0 || len(in.Token) > 128 {
		writeErr(w, bad(invalidLink))
		return
	}
	hash, err := hashPassword(in.Password)
	if err != nil {
		writeErr(w, err)
		return
	}
	th := hashToken(in.Token)
	err = s.inTx(func(tx *sql.Tx) error {
		now := time.Now().Unix()
		var userID string
		if err := tx.QueryRow(`SELECT user_id FROM password_resets WHERE token_hash=? AND used_at IS NULL AND expires_at>?`, th, now).Scan(&userID); err != nil {
			if err == sql.ErrNoRows {
				return bad(invalidLink)
			}
			return err
		}
		if _, err := tx.Exec(`UPDATE password_resets SET used_at=? WHERE user_id=? AND used_at IS NULL`, now, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(`UPDATE users SET password_hash=? WHERE id=?`, hash, userID); err != nil {
			return err
		}
		_, err := tx.Exec(`DELETE FROM sessions WHERE user_id=?`, userID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *server) verifyEmail(w http.ResponseWriter, r *http.Request) {
	var in struct{ Token string }
	if !decode(w, r, &in) {
		return
	}
	if len(in.Token) == 0 || len(in.Token) > 128 {
		writeErr(w, bad(invalidLink))
		return
	}
	th := hashToken(in.Token)
	err := s.inTx(func(tx *sql.Tx) error {
		now := time.Now()
		var userID string
		if err := tx.QueryRow(`SELECT user_id FROM email_verifications WHERE token_hash=? AND used_at IS NULL AND expires_at>?`, th, now.Unix()).Scan(&userID); err != nil {
			if err == sql.ErrNoRows {
				return bad(invalidLink)
			}
			return err
		}
		if _, err := tx.Exec(`UPDATE email_verifications SET used_at=? WHERE token_hash=?`, now.Unix(), th); err != nil {
			return err
		}
		_, err := tx.Exec(`UPDATE users SET verified_at=? WHERE id=? AND verified_at IS NULL`, now.UTC().Format(time.RFC3339), userID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	w.WriteHeader(204)
}

func (s *server) resendVerification(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	if u.Verified {
		writeJSON(w, 409, map[string]string{"error": "email already verified"})
		return
	}
	_, rl := s.extraLimiters()
	if !rl.allow("resend:" + u.ID) {
		tooMany(w)
		return
	}
	var tok string
	err := s.inTx(func(tx *sql.Tx) error {
		var err error
		tok, err = createVerification(tx, u.ID)
		return err
	})
	if err != nil {
		writeErr(w, err)
		return
	}
	sendVerificationMail(u.Email, u.Name, tok)
	w.WriteHeader(204)
}

// ---- paket (informasi saja, belum ada enforcement) ----

func envInt(k string) int {
	n, err := strconv.Atoi(strings.TrimSpace(env(k, "")))
	if err != nil || n < 0 {
		return 0
	}
	return n
}

func (s *server) planInfo(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r)
	var accs, txs int
	month := time.Now().Format("2006-01")
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM accounts WHERE user_id=?`, u.ID).Scan(&accs); err != nil {
		writeErr(w, err)
		return
	}
	if err := s.db.QueryRow(`SELECT COUNT(*) FROM transactions WHERE user_id=? AND date>=? AND date<?`, u.ID, month+"-01", month+"-32").Scan(&txs); err != nil {
		writeErr(w, err)
		return
	}
	limits := map[string]int{"accounts": 0, "transactionsPerMonth": 0}
	if u.Plan != "pro" {
		limits["accounts"] = envInt("PLAN_FREE_MAX_ACCOUNTS")
		limits["transactionsPerMonth"] = envInt("PLAN_FREE_MAX_TX_PER_MONTH")
	}
	writeJSON(w, 200, map[string]any{"plan": u.Plan, "limits": limits,
		"usage": map[string]int{"accounts": accs, "transactionsThisMonth": txs}})
}
