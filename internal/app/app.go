// Package app is the composition root: it builds every module, wires their
// dependencies together and registers their routes.
package app

import (
	"context"
	"net/http"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"
	goredis "github.com/redis/go-redis/v9"

	"starter-app/internal/modules/post"
	"starter-app/internal/modules/user"
)

// Deps is the shared infrastructure, opened once in cmd/api and handed to
// the modules that need it.
type Deps struct {
	DB    *pgxpool.Pool
	Redis *goredis.Client
	// ShuttingDown is closed when the process starts shutting down; from then
	// on /readyz reports 503 so no new traffic is routed here.
	ShuttingDown <-chan struct{}
}

// Register builds all modules and mounts them on e.
//
// To add a module (copy the shape of internal/modules/post):
//  1. db/migrations/NNNNN_<module>_<table>.sql and db/queries/<module>/<table>.sql
//  2. an entry in sqlc.yaml, then `make sqlc`
//  3. internal/modules/<module>/: <module>.go, module.go, service.go, handler.go
//  4. build it below, after the modules it depends on, and mount its routes on v1
func Register(e *echo.Echo, d Deps) {
	userMod := user.New(user.Deps{DB: d.DB})
	postMod := post.New(post.Deps{
		DB:    d.DB,
		Users: userMod.Service(), // post -> user
	})

	e.GET("/healthz", healthz)
	e.GET("/readyz", readyz(d))

	api := e.Group("/api")

	// Each API version gets its own group, and each module registers the
	// routes it offers in that version. To ship v2, add a RegisterRoutesV2
	// to the modules whose contract changes and mount them here: v1 keeps
	// serving unchanged next to it.
	v1 := api.Group("/v1")
	userMod.RegisterRoutesV1(v1)
	postMod.RegisterRoutesV1(v1)
}

// healthz is the liveness probe: the process is up and serving HTTP.
// It deliberately checks no dependencies, so a database outage does not get
// the pod restarted.
func healthz(c *echo.Context) error {
	return c.JSON(http.StatusOK, map[string]string{"status": "ok"})
}

// readyz is the readiness probe: it reports whether postgres and redis are
// reachable, so traffic is only routed here when they are. Once shutdown has
// started it fails right away, while the server keeps serving for
// HTTP_SHUTDOWN_DELAY, so the load balancer drains this instance before the
// listener closes.
func readyz(d Deps) echo.HandlerFunc {
	return func(c *echo.Context) error {
		select {
		case <-d.ShuttingDown:
			return c.JSON(http.StatusServiceUnavailable, map[string]string{"status": "shutting_down"})
		default:
		}

		ctx, cancel := context.WithTimeout(c.Request().Context(), 2*time.Second)
		defer cancel()

		checks := map[string]string{"postgres": "ok", "redis": "ok"}
		status := http.StatusOK
		// The raw error can name hosts, ports or users: log it, never return it.
		fail := func(name string, err error) {
			checks[name], status = "unavailable", http.StatusServiceUnavailable
			c.Logger().WarnContext(ctx, "readiness check failed", "check", name, "error", err)
		}
		if err := d.DB.Ping(ctx); err != nil {
			fail("postgres", err)
		}
		if err := d.Redis.Ping(ctx).Err(); err != nil {
			fail("redis", err)
		}
		return c.JSON(status, checks)
	}
}
