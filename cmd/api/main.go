// Command api runs the HTTP server, or applies database migrations.
//
//	api                         serve HTTP (same as `api serve`)
//	api migrate up|down|status  apply, roll back one, or list migrations
package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"slices"
	"syscall"

	"starter-app/db"
	"starter-app/internal/app"
	"starter-app/internal/config"
	"starter-app/internal/platform/httpx"
	"starter-app/internal/platform/logger"
	"starter-app/internal/platform/postgres"
	"starter-app/internal/platform/redis"
)

const usage = `usage:
  api                          serve HTTP (same as "api serve")
  api migrate up|down|status   apply all, roll back one, or list migrations`

func main() {
	if err := run(os.Args[1:]); err != nil {
		slog.Error("fatal", "error", err)
		os.Exit(1)
	}
}

func run(args []string) error {
	// Validate arguments before touching config, so typos fail fast.
	cmd := "serve"
	if len(args) > 0 {
		cmd = args[0]
	}
	switch {
	case cmd == "serve" && len(args) <= 1:
	case cmd == "migrate" && len(args) == 2 && slices.Contains(postgres.MigrateCommands, args[1]):
	default:
		fmt.Fprintln(os.Stderr, usage)
		os.Exit(2)
	}

	cfg, err := config.Load()
	if err != nil {
		// Logger is not configured yet; print the full multi-line report.
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
	log := logger.New(cfg.Log.Format, cfg.Log.Level)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	// After the first signal, restore default handling so a second
	// Ctrl+C / SIGTERM kills the process immediately.
	context.AfterFunc(ctx, stop)

	if cmd == "migrate" {
		return migrate(ctx, cfg, log, args[1])
	}
	return serve(ctx, cfg, log)
}

func migrate(ctx context.Context, cfg config.Config, log *slog.Logger, command string) error {
	pool, err := postgres.New(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer pool.Close()
	return postgres.Migrate(ctx, pool, db.Migrations(), command, log)
}

func serve(ctx context.Context, cfg config.Config, log *slog.Logger) (err error) {
	log.Info("starting", "app", cfg.App.Name, "env", cfg.App.Env)

	// Registered first so it runs last, after every resource below is closed.
	defer func() {
		if err == nil {
			log.Info("shutdown gracefully")
		}
	}()

	pool, err := postgres.New(ctx, cfg.DB)
	if err != nil {
		return err
	}
	defer func() {
		pool.Close()
		log.Info("postgres connection pool closed")
	}()

	rdb, err := redis.New(ctx, cfg.Redis)
	if err != nil {
		return err
	}
	defer func() {
		if cerr := rdb.Close(); cerr != nil {
			err = errors.Join(err, fmt.Errorf("redis: close: %w", cerr))
			return
		}
		log.Info("redis client closed")
	}()

	httpCfg := httpx.Config{
		Addr:            cfg.HTTP.Addr,
		ReadTimeout:     cfg.HTTP.ReadTimeout,
		WriteTimeout:    cfg.HTTP.WriteTimeout,
		IdleTimeout:     cfg.HTTP.IdleTimeout,
		ShutdownTimeout: cfg.HTTP.ShutdownTimeout,
		ShutdownDelay:   cfg.HTTP.ShutdownDelay,
		RequestTimeout:  cfg.HTTP.RequestTimeout,
		CORSOrigins:     cfg.HTTP.CORSOrigins,
	}
	e := httpx.New(httpCfg, log)
	app.Register(e, app.Deps{DB: pool, Redis: rdb, ShuttingDown: ctx.Done()})

	return httpx.Run(ctx, e, httpCfg)
}
