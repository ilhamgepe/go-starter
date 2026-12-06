package postgres

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/jackc/pgx/v5/stdlib"
	"github.com/pressly/goose/v3"
	"github.com/pressly/goose/v3/lock"
)

// MigrateCommands are the commands Migrate accepts.
var MigrateCommands = []string{"up", "down", "status"}

// Migrate runs a goose command (up | down | status) with the migrations in
// fsys. A Postgres advisory lock is held while it runs, so replicas that all
// migrate on start do not race each other.
func Migrate(ctx context.Context, pool *pgxpool.Pool, fsys fs.FS, command string, log *slog.Logger) (err error) {
	locker, err := lock.NewPostgresSessionLocker()
	if err != nil {
		return fmt.Errorf("migrate: create locker: %w", err)
	}
	db := stdlib.OpenDBFromPool(pool) // closing it leaves the pool open
	defer func() { err = errors.Join(err, db.Close()) }()

	p, err := goose.NewProvider(goose.DialectPostgres, db, fsys, goose.WithSessionLocker(locker))
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}

	switch command {
	case "up":
		res, err := p.Up(ctx)
		for _, r := range res {
			log.InfoContext(ctx, "migration applied", "file", r.Source.Path, "duration", r.Duration)
		}
		if err != nil {
			return fmt.Errorf("migrate up: %w", err)
		}
		if len(res) == 0 {
			log.InfoContext(ctx, "database is up to date")
		}
	case "down":
		r, err := p.Down(ctx)
		if err != nil {
			return fmt.Errorf("migrate down: %w", err)
		}
		log.InfoContext(ctx, "migration rolled back", "file", r.Source.Path, "duration", r.Duration)
	case "status":
		st, err := p.Status(ctx)
		if err != nil {
			return fmt.Errorf("migrate status: %w", err)
		}
		for _, s := range st {
			attrs := []any{"file", s.Source.Path, "state", s.State}
			if !s.AppliedAt.IsZero() {
				attrs = append(attrs, "applied_at", s.AppliedAt)
			}
			log.InfoContext(ctx, "migration", attrs...)
		}
	default:
		return fmt.Errorf("migrate: unknown command %q, want one of %v", command, MigrateCommands)
	}
	return nil
}
