package postgres_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"starter-app/internal/platform/postgres"
	"starter-app/internal/platform/postgres/pgtest"
)

func TestInTx(t *testing.T) {
	pool := pgtest.New(t)
	ctx := t.Context()
	if _, err := pool.Exec(ctx, "CREATE TABLE tx_test (v int NOT NULL)"); err != nil {
		t.Fatal(err)
	}
	insert := func(tx pgx.Tx, v int) {
		t.Helper()
		if _, err := tx.Exec(ctx, "INSERT INTO tx_test (v) VALUES ($1)", v); err != nil {
			t.Fatal(err)
		}
	}

	t.Run("commits and returns the value", func(t *testing.T) {
		truncate(t, pool)
		got, err := postgres.InTx(ctx, pool, func(tx pgx.Tx) (string, error) {
			insert(tx, 1)
			insert(tx, 2)
			return "ok", nil
		})
		if err != nil || got != "ok" {
			t.Fatalf("InTx = %q, %v", got, err)
		}
		if n := count(t, pool); n != 2 {
			t.Fatalf("rows = %d, want 2", n)
		}
	})

	t.Run("rolls back on error and returns it unwrapped", func(t *testing.T) {
		truncate(t, pool)
		boom := errors.New("boom")
		got, err := postgres.InTx(ctx, pool, func(tx pgx.Tx) (string, error) {
			insert(tx, 1)
			return "partial", boom
		})
		if !errors.Is(err, boom) || got != "" {
			t.Fatalf("InTx = %q, %v; want zero value and boom", got, err)
		}
		if n := count(t, pool); n != 0 {
			t.Fatalf("rows = %d, want 0", n)
		}
	})

	t.Run("rolls back on panic", func(t *testing.T) {
		truncate(t, pool)
		func() {
			defer func() { _ = recover() }()
			_, _ = postgres.InTx(ctx, pool, func(tx pgx.Tx) (int, error) {
				insert(tx, 1)
				panic("boom")
			})
		}()
		if n := count(t, pool); n != 0 {
			t.Fatalf("rows = %d, want 0", n)
		}
	})

	t.Run("nested call is a savepoint", func(t *testing.T) {
		truncate(t, pool)
		_, err := postgres.InTx(ctx, pool, func(tx pgx.Tx) (int, error) {
			insert(tx, 1)
			_, _ = postgres.InTx(ctx, tx, func(inner pgx.Tx) (int, error) {
				insert(inner, 2)
				return 0, errors.New("undo inner only")
			})
			return 0, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		if n := count(t, pool); n != 1 {
			t.Fatalf("rows = %d, want 1 (outer kept, inner rolled back)", n)
		}
	})
}

func truncate(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), "TRUNCATE tx_test"); err != nil {
		t.Fatal(err)
	}
}

func count(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), "SELECT count(*) FROM tx_test").Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}
