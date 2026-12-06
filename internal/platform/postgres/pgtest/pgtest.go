// Package pgtest gives integration tests a real Postgres database: fresh,
// migrated, and dropped when the test ends.
//
// Tests that call New are skipped unless TEST_DB_URL is set (`make test` sets
// it from DB_URL; CI runs a postgres service). The role in TEST_DB_URL must be
// allowed to CREATE DATABASE.
package pgtest

import (
	"context"
	"crypto/rand"
	"io"
	"log/slog"
	"os"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"starter-app/db"
	"starter-app/internal/platform/postgres"
)

// EnvURL names the env var holding the connection URL of the test server.
const EnvURL = "TEST_DB_URL"

// New creates an empty database, applies every migration and returns a pool
// connected to it. Each call gets its own database, so tests and packages can
// run in parallel without seeing each other's rows.
func New(t testing.TB) *pgxpool.Pool {
	t.Helper()
	url := os.Getenv(EnvURL)
	if url == "" {
		t.Skip(EnvURL + " is not set: skipping integration test (`make test` sets it)")
	}
	ctx := t.Context()

	admin, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatalf("pgtest: connect: %v", err)
	}
	name := "test_" + rand.Text()
	ident := pgx.Identifier{name}.Sanitize()
	if _, err := admin.Exec(ctx, "CREATE DATABASE "+ident); err != nil {
		_ = admin.Close(context.Background())
		t.Fatalf("pgtest: create database: %v", err)
	}
	// Registered first, so it runs after the pool below is closed.
	t.Cleanup(func() {
		ctx := context.Background() // t.Context() is already cancelled here
		if _, err := admin.Exec(ctx, "DROP DATABASE IF EXISTS "+ident+" WITH (FORCE)"); err != nil {
			t.Errorf("pgtest: drop database %s: %v", name, err)
		}
		_ = admin.Close(ctx)
	})

	cfg, err := pgxpool.ParseConfig(url)
	if err != nil {
		t.Fatalf("pgtest: parse %s: %v", EnvURL, err)
	}
	cfg.ConnConfig.Database = name
	pool, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("pgtest: open pool: %v", err)
	}
	t.Cleanup(pool.Close)

	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	if err := postgres.Migrate(ctx, pool, db.Migrations(), "up", quiet); err != nil {
		t.Fatalf("pgtest: %v", err)
	}
	return pool
}
