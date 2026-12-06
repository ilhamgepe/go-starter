// Package config loads application configuration from environment variables
// (optionally seeded from a .env file).
package config

import (
	"errors"
	"fmt"
	"io/fs"
	"reflect"
	"slices"
	"strings"
	"time"

	"github.com/caarlos0/env/v11"
	"github.com/joho/godotenv"
)

// Config is grouped in sections; each section is read with its own prefix
// (see Load), e.g. HTTP.ReadTimeout <- HTTP_READ_TIMEOUT.
type Config struct {
	App   App
	HTTP  HTTP
	Log   Log
	DB    DB
	Redis Redis
}

type App struct {
	Name string `env:"NAME" envDefault:"go-starter"`
	Env  string `env:"ENV" envDefault:"development"` // development | staging | production
}

type HTTP struct {
	Addr            string        `env:"ADDR" envDefault:":8080"`
	ReadTimeout     time.Duration `env:"READ_TIMEOUT" envDefault:"10s"`
	WriteTimeout    time.Duration `env:"WRITE_TIMEOUT" envDefault:"10s"`
	IdleTimeout     time.Duration `env:"IDLE_TIMEOUT" envDefault:"60s"`
	ShutdownTimeout time.Duration `env:"SHUTDOWN_TIMEOUT" envDefault:"15s"`
	// ShutdownDelay is how long /readyz reports 503 before the server stops
	// accepting connections, so the load balancer can take this instance out
	// of rotation first. 0 in development; ~5s behind Kubernetes or a LB.
	ShutdownDelay time.Duration `env:"SHUTDOWN_DELAY" envDefault:"0s"`
	// RequestTimeout cancels the request context (and so DB/Redis calls made
	// with it). Keep it below WriteTimeout so the client still gets the 503.
	RequestTimeout time.Duration `env:"REQUEST_TIMEOUT" envDefault:"8s"`
	CORSOrigins    []string      `env:"CORS_ORIGINS" envSeparator:"," envDefault:"*"`
}

type Log struct {
	Format string `env:"FORMAT" envDefault:"text"` // text | json
	Level  string `env:"LEVEL" envDefault:"info"`  // debug | info | warn | error
}

type DB struct {
	URL      string `env:"URL,required,notEmpty"`
	MaxConns int32  `env:"MAX_CONNS" envDefault:"10"`
	MinConns int32  `env:"MIN_CONNS" envDefault:"2"`
}

type Redis struct {
	Addr     string `env:"ADDR,required,notEmpty"`
	Password string `env:"PASSWORD"`
	DB       int    `env:"DB" envDefault:"0"`
}

// Load reads .env (if present) and parses the environment into Config.
// All problems are collected and returned together, so they can be fixed in one go.
func Load() (Config, error) {
	if err := godotenv.Load(); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return Config{}, fmt.Errorf("config: load .env: %w", err)
	}

	var (
		cfg  Config
		errs []error
	)
	parseSection(&cfg.App, "APP_", &errs)
	parseSection(&cfg.HTTP, "HTTP_", &errs)
	parseSection(&cfg.Log, "LOG_", &errs)
	parseSection(&cfg.DB, "DB_", &errs)
	parseSection(&cfg.Redis, "REDIS_", &errs)
	parsedOK := len(errs) == 0
	errs = append(errs, cfg.validate(parsedOK)...)

	if len(errs) > 0 {
		return Config{}, fmt.Errorf("config: invalid configuration:\n%w", errors.Join(errs...))
	}
	return cfg, nil
}

// parseSection parses one config section and appends every problem to errs.
// caarlos0/env reports parse errors by Go field name; they are rewritten to
// the env var name so the message is actionable.
func parseSection[T any](dst *T, prefix string, errs *[]error) {
	err := env.ParseWithOptions(dst, env.Options{Prefix: prefix})
	if err == nil {
		return
	}
	agg, ok := errors.AsType[env.AggregateError](err)
	if !ok {
		*errs = append(*errs, err)
		return
	}
	for _, e := range agg.Errors {
		if pe, ok := errors.AsType[env.ParseError](e); ok {
			if f, found := reflect.TypeFor[T]().FieldByName(pe.Name); found {
				key, _, _ := strings.Cut(f.Tag.Get("env"), ",")
				e = fmt.Errorf("%s%s: %w", prefix, key, pe.Err)
			}
		}
		*errs = append(*errs, e)
	}
}

// validate holds semantic rules that struct tags cannot express.
// Cross-field rules only run when parsing succeeded, to avoid noise from
// zero values of fields that failed to parse.
func (c Config) validate(parsedOK bool) []error {
	var errs []error
	oneOf := func(key, val string, allowed ...string) {
		if !slices.Contains(allowed, val) {
			errs = append(errs, fmt.Errorf(`%s: must be one of %v, got %q`, key, allowed, val))
		}
	}
	oneOf("APP_ENV", c.App.Env, "development", "staging", "production")
	oneOf("LOG_FORMAT", c.Log.Format, "text", "json")
	oneOf("LOG_LEVEL", c.Log.Level, "debug", "info", "warn", "error")
	if c.IsProduction() && slices.Contains(c.HTTP.CORSOrigins, "*") {
		errs = append(errs, errors.New("HTTP_CORS_ORIGINS: must list explicit origins in production, not *"))
	}
	if parsedOK {
		if c.DB.MinConns > c.DB.MaxConns {
			errs = append(errs, fmt.Errorf("DB_MIN_CONNS (%d) must be <= DB_MAX_CONNS (%d)", c.DB.MinConns, c.DB.MaxConns))
		}
		if c.HTTP.ShutdownDelay < 0 {
			errs = append(errs, fmt.Errorf("HTTP_SHUTDOWN_DELAY: must be >= 0, got %s", c.HTTP.ShutdownDelay))
		}
		if c.HTTP.RequestTimeout <= 0 {
			errs = append(errs, fmt.Errorf("HTTP_REQUEST_TIMEOUT: must be > 0, got %s", c.HTTP.RequestTimeout))
		} else if c.HTTP.WriteTimeout > 0 && c.HTTP.RequestTimeout >= c.HTTP.WriteTimeout {
			errs = append(errs, fmt.Errorf("HTTP_REQUEST_TIMEOUT (%s) must be < HTTP_WRITE_TIMEOUT (%s)", c.HTTP.RequestTimeout, c.HTTP.WriteTimeout))
		}
	}
	return errs
}

func (c Config) IsProduction() bool { return c.App.Env == "production" }
