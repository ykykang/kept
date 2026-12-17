// Package sqlite is the persistence adapter of the Preferences context.
package sqlite

import (
	"context"
	"database/sql"
	"encoding/json"
	"time"

	"kept/internal/platform/dbtx"
	"kept/internal/preferences/domain"
)

type Repository struct{ db *sql.DB }

func NewRepository(db *sql.DB) *Repository { return &Repository{db} }

var _ domain.Repository = (*Repository)(nil)

func (r *Repository) q(ctx context.Context) dbtx.Execer { return dbtx.Conn(ctx, r.db) }

func (r *Repository) Load(ctx context.Context, owner, scope string) (domain.Settings, bool, error) {
	var raw string
	err := r.q(ctx).QueryRow(`SELECT data FROM user_prefs WHERE user_id=? AND scope=?`, owner, scope).Scan(&raw)
	if err == sql.ErrNoRows {
		return domain.Settings{}, false, nil
	}
	if err != nil {
		return nil, false, err
	}
	m := domain.Settings{}
	if json.Unmarshal([]byte(raw), &m) != nil {
		m = domain.Settings{}
	}
	return m, true, nil
}

func (r *Repository) Save(ctx context.Context, owner, scope string, s domain.Settings) error {
	b, err := json.Marshal(s)
	if err != nil {
		return err
	}
	_, err = r.q(ctx).Exec(`INSERT INTO user_prefs(user_id,scope,data,updated) VALUES(?,?,?,?)
		ON CONFLICT(user_id,scope) DO UPDATE SET data=excluded.data, updated=excluded.updated`,
		owner, scope, string(b), time.Now().UTC().Format(time.RFC3339))
	return err
}
