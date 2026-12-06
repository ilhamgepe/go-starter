// Package httpx holds the HTTP plumbing shared by all modules:
// echo setup, middleware, error handling and response helpers.
package httpx

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"time"

	"github.com/labstack/echo/v5"
	"github.com/labstack/echo/v5/middleware"

	"starter-app/internal/platform/logger"
)

type Config struct {
	Addr            string
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	ShutdownDelay   time.Duration
	RequestTimeout  time.Duration
	CORSOrigins     []string
}

// New creates an echo instance with the standard middleware stack.
func New(cfg Config, log *slog.Logger) *echo.Echo {
	e := echo.NewWithConfig(echo.Config{
		Logger:           log,
		HTTPErrorHandler: ErrorHandler,
	})

	e.Use(
		middleware.RequestIDWithConfig(middleware.RequestIDConfig{
			// Put the id in the request context so every slog.XxxContext(ctx, ...)
			// call during this request logs it (see logger.WithAttrs).
			RequestIDHandler: func(c *echo.Context, id string) {
				req := c.Request()
				c.SetRequest(req.WithContext(
					logger.WithAttrs(req.Context(), slog.String("request_id", id))))
			},
		}),
		requestLogger(log),
		middleware.Recover(), // inside the logger so panics are logged as errors
		// Deadline on the request context: a hung query is cancelled instead of
		// holding a pool connection. http.Server.WriteTimeout alone does not
		// cancel the handler's context.
		middleware.ContextTimeout(cfg.RequestTimeout),
		middleware.CORS(cfg.CORSOrigins...),
		middleware.BodyLimit(1<<20), // 1 MiB
	)
	return e
}

// Run serves until ctx is cancelled, then shuts down gracefully. It keeps
// serving for cfg.ShutdownDelay (readiness probes see 503 meanwhile, see
// app.readyz), then stops accepting new connections and waits up to
// cfg.ShutdownTimeout for in-flight requests to finish.
func Run(ctx context.Context, e *echo.Echo, cfg Config) error {
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           e,
		ReadTimeout:       cfg.ReadTimeout,
		ReadHeaderTimeout: cfg.ReadTimeout,
		WriteTimeout:      cfg.WriteTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		ErrorLog:          slog.NewLogLogger(e.Logger.Handler(), slog.LevelError),
	}

	// Bind first so a busy port fails here, before we claim to be listening.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		return fmt.Errorf("http server: %w", err)
	}
	e.Logger.Info("http server listening", "addr", ln.Addr().String())

	errCh := make(chan error, 1)
	go func() { errCh <- srv.Serve(ln) }()

	select {
	case err := <-errCh:
		return fmt.Errorf("http server: %w", err)
	case <-ctx.Done():
	}

	if cfg.ShutdownDelay > 0 {
		// The listener stays open: requests routed here before the load
		// balancer noticed the failing readiness probe are still served.
		e.Logger.Info("draining before shutdown", "delay", cfg.ShutdownDelay)
		time.Sleep(cfg.ShutdownDelay)
	}

	e.Logger.Info("shutting down http server", "reason", context.Cause(ctx), "timeout", cfg.ShutdownTimeout)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), cfg.ShutdownTimeout)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("http server: shutdown: %w", err)
	}
	e.Logger.Info("http server stopped")
	return nil
}

func requestLogger(log *slog.Logger) echo.MiddlewareFunc {
	return middleware.RequestLoggerWithConfig(middleware.RequestLoggerConfig{
		HandleError:  true, // run ErrorHandler first so the logged status is the real one
		LogLatency:   true,
		LogMethod:    true,
		LogURI:       true,
		LogRoutePath: true,
		LogStatus:    true,
		LogRemoteIP:  true,
		LogValuesFunc: func(c *echo.Context, v middleware.RequestLoggerValues) error {
			attrs := []slog.Attr{
				slog.String("method", v.Method),
				slog.String("uri", v.URI),
				slog.String("route", v.RoutePath),
				slog.Int("status", v.Status),
				slog.Duration("latency", v.Latency),
				slog.String("ip", v.RemoteIP),
			}
			level := slog.LevelInfo
			switch {
			case v.Status >= 500:
				level = slog.LevelError
			case v.Status >= 400:
				level = slog.LevelWarn
			}
			if v.Error != nil {
				attrs = append(attrs, slog.String("error", v.Error.Error()))
			}
			log.LogAttrs(c.Request().Context(), level, "http request", attrs...)
			return nil
		},
	})
}
