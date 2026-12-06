package postgres

import (
	"context"

	"github.com/jackc/pgx/v5"
)

// Beginner is a *pgxpool.Pool, or a pgx.Tx (InTx inside InTx makes a savepoint).
type Beginner interface {
	Begin(ctx context.Context) (pgx.Tx, error)
}

// InTx runs fn in a transaction. It commits when fn returns a nil error and
// rolls back otherwise, also when fn panics. fn's error is returned as is, so
// errs kinds (NotFound, Conflict, ...) still reach the HTTP layer.
//
// With sqlc, build the module's queries on the transaction:
//
//	post, err := postgres.InTx(ctx, s.db, func(tx pgx.Tx) (Post, error) {
//		q := s.q.WithTx(tx)
//		// ... several q.Xxx calls: all or nothing
//	})
//
// For another isolation level, use pgx.BeginTxFunc directly.
func InTx[T any](ctx context.Context, db Beginner, fn func(tx pgx.Tx) (T, error)) (T, error) {
	var out T
	err := pgx.BeginFunc(ctx, db, func(tx pgx.Tx) error {
		var err error
		out, err = fn(tx)
		return err
	})
	if err != nil {
		var zero T
		return zero, err
	}
	return out, nil
}
