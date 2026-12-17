// Package dbtx provides a unit of work on top of database/sql.
//
// The transaction is carried through the context. Repositories and adapters just call
// Conn(ctx): inside Do they automatically use the same transaction, so
// a use case touching several contexts stays atomic.
package dbtx

import (
	"context"
	"database/sql"
)

// Execer is the shared part of *sql.DB and *sql.Tx.
type Execer interface {
	Exec(query string, args ...any) (sql.Result, error)
	Query(query string, args ...any) (*sql.Rows, error)
	QueryRow(query string, args ...any) *sql.Row
}

type ctxKey struct{}

// With attaches an existing connection/transaction to the context. Used by legacy
// code that already holds its own transaction.
func With(ctx context.Context, q Execer) context.Context {
	return context.WithValue(ctx, ctxKey{}, q)
}

// Conn returns the active transaction from the context, or fallback when there is none.
func Conn(ctx context.Context, fallback Execer) Execer {
	if q, ok := ctx.Value(ctxKey{}).(Execer); ok {
		return q
	}
	return fallback
}

// UnitOfWork runs a function inside a single transaction.
type UnitOfWork struct{ DB *sql.DB }

// Do commits if fn succeeds, rolls back on error. If the context is already inside
// a transaction, fn joins that transaction (no nested transactions).
func (u UnitOfWork) Do(ctx context.Context, fn func(ctx context.Context) error) error {
	if _, ok := ctx.Value(ctxKey{}).(Execer); ok {
		return fn(ctx)
	}
	tx, err := u.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(With(ctx, tx)); err != nil {
		return err
	}
	return tx.Commit()
}
