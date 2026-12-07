---
name: config-and-operations
description: Covers go-starter's configuration (internal/config, .env), startup and wiring in cmd/api, adding infrastructure such as Redis to a module, the HTTP middleware stack, health and readiness probes, graceful shutdown, timeouts, Docker, running migrations in production, and CI. Use when adding an env var or setting, a new middleware, a new infrastructure client, or touching deployment, Docker, Makefile or CI.
---

# Configuration and Operations

## 1. Configuration

`internal/config/config.go` holds one struct per section, each read with its own prefix:

| Section | Prefix | Example |
| --- | --- | --- |
| `App` | `APP_` | `APP_ENV=development\|staging\|production` |
| `HTTP` | `HTTP_` | `HTTP_REQUEST_TIMEOUT=8s` |
| `Log` | `LOG_` | `LOG_FORMAT=text\|json`, `LOG_LEVEL` |
| `DB` | `DB_` | `DB_URL` (required), `DB_MAX_CONNS` |
| `Redis` | `REDIS_` | `REDIS_ADDR` (required) |

`Load()` reads `.env` if present (real env vars win), parses every section, runs semantic checks, and
reports **all** problems at once using env var names.

**Adding a setting:**

1. Add a field to the right section, with `env:"NAME"` (without the prefix) and an `envDefault:"..."`, or
   with `env:"NAME,required,notEmpty"` if it has no safe default. Use real types (`time.Duration`,
   `int32`, `[]string` with `envSeparator:","`).
2. Add it to `.env.example` with a short comment (allowed values, units).
3. If it has rules that tags cannot express (one-of, cross-field, production-only), add them to
   `Config.validate`. Cross-field checks go inside `if parsedOK`.
4. Add a case to `config_test.go`.

**Adding a section:** create the struct, add a field to `Config`, and add a
`parseSection(&cfg.X, "X_", &errs)` call in `Load`.

**Modules never read the environment.** `main` loads the config and passes plain values down (the
`httpx.Config` built from `cfg.HTTP`, the pool built from `cfg.DB`). A module that needs a setting gets it
through its `Deps`.

Secrets (DB password, API keys) come from env vars only. Never commit `.env`; only `.env.example`.

## 2. Startup and Wiring (`cmd/api/main.go`)

`run` checks the arguments, loads the config, builds the logger, sets up signal handling (a second
Ctrl+C kills the process at once), then either migrates or serves. `serve` opens Postgres, then Redis,
builds Echo (`httpx.New`), calls `app.Register`, and runs `httpx.Run`. Resources are closed with `defer`
in reverse order.

**Adding an infrastructure client** follows `postgres.New` and `redis.New`:

```go
func New(ctx context.Context, cfg config.X) (*Client, error) {
	c := newClient(cfg)
	pingCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	if err := c.Ping(pingCtx); err != nil {
		_ = c.Close()
		return nil, fmt.Errorf("x: ping: %w", err)
	}
	return c, nil
}
```

Put it in `internal/platform/<name>/`. Create it in `serve` with a `defer` close, add it to `app.Deps`,
and add a check to `readyz` if the app cannot serve without it.

**Using Redis in a module:** the client already exists in `app.Deps.Redis`, but no module uses it yet.
Add `Redis *goredis.Client` to the module's `Deps`, pass `d.Redis` in `app.Register`, and store it on the
`Service`. Namespace keys by module (`post:...`), always set a TTL on cache keys, and pass the request
`ctx`.

## 3. HTTP Middleware Stack (`httpx.New`)

The order matters:

1. `RequestID`: sets `X-Request-Id` and puts `request_id` into the log context.
2. Request logger: logs one line per request, after `ErrorHandler` has set the real status.
3. `Recover`: a panic becomes a 500 and is logged (it sits inside the logger).
4. `ContextTimeout(HTTP_REQUEST_TIMEOUT)`: cancels the request context, so pgx and Redis calls stop.
   The client gets a 503 `timeout`.
5. `CORS(HTTP_CORS_ORIGINS...)`.
6. `BodyLimit(1 MiB)`.

Global middleware goes in this list, in the right position (anything that should be logged or
recovered goes after 1–3). Middleware for one module or route group, such as future auth, goes on
the group in `RegisterRoutesV1`: `r := g.Group("/posts", authMiddleware)`.

## 4. Health, Readiness and Shutdown

- `/healthz` (liveness) checks no dependencies, so a DB outage does not restart pods.
- `/readyz` (readiness) pings Postgres and Redis with a 2s timeout and returns 503 if either fails.
  Raw errors are logged, never returned.
- On SIGTERM, `/readyz` returns 503 at once. The server keeps serving for `HTTP_SHUTDOWN_DELAY`, so the
  load balancer drains the instance. Then it stops accepting connections and gives in-flight requests
  up to `HTTP_SHUTDOWN_TIMEOUT`.

Timeout rules, enforced by `Config.validate` where possible:

- `HTTP_REQUEST_TIMEOUT` < `HTTP_WRITE_TIMEOUT`, so the client still receives the 503.
- `HTTP_SHUTDOWN_DELAY` + `HTTP_SHUTDOWN_TIMEOUT` < the platform's grace period (Kubernetes: 30s).
  Use a delay of about 5s behind a load balancer, and 0 locally.
- `APP_ENV=production` rejects `HTTP_CORS_ORIGINS=*`.

Production settings: `APP_ENV=production`, `LOG_FORMAT=json`, `LOG_LEVEL=info`, explicit CORS origins,
and `HTTP_SHUTDOWN_DELAY=5s`.

## 5. Migrations in Production

Migrations are embedded in the binary, so the image migrates itself:

```sh
api migrate up       # e.g. a Kubernetes init container or a release step
api migrate status
api migrate down     # rolls back ONE migration
```

A Postgres advisory lock makes concurrent runs safe. `docker compose --profile app up --build` runs the
`migrate` service once before `api`. Once released, migrations are forward-only (see
`database-and-sqlc`).

## 6. Docker and Local Development

- `make up` / `make down`: Postgres 16 and Redis 8 with healthchecks (`docker-compose.yml`).
- `make dev`: hot reload with air (`.air.toml`). It sends SIGINT, so graceful shutdown runs on reload.
- `Dockerfile`: a multi-stage build producing a static binary on `gcr.io/distroless/static-debian12:nonroot`. The
  entrypoint is `/api`.

## 7. CI (`.github/workflows/ci.yml`)

There are four jobs: `test` (vet and `go test -race` with a Postgres service, so integration tests run),
`lint` (golangci-lint v2, config in `.golangci.yml`), `sqlc` (`sqlc diff`: generated code must match the
SQL) and `vuln` (govulncheck). `make check` runs the same locally.

When changing tool versions, keep the sqlc version in CI equal to the one in the generated file headers.
Add a linter to `.golangci.yml` only when a real bug class shows up. `//nolint` must name the linter and
give a reason.
