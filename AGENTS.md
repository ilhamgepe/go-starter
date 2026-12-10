# go-starter

Modular monolith JSON API: Go 1.27 · Echo v5 · Postgres 16 (pgx v5) · Redis 8 · sqlc · goose · slog.
The Go module path is `starter-app`.

**Status: in development.** The schema may still change freely (see Database below).

## Project Layout

| Path | What lives there |
| --- | --- |
| `cmd/api/main.go` | Entrypoint: `api` serves HTTP, `api migrate up\|down\|status` runs the embedded migrations |
| `internal/app/app.go` | Composition root: builds every module, wires cross-module deps, mounts routes, `/healthz`, `/readyz` |
| `internal/config/` | Env config by section (`APP_`, `HTTP_`, `LOG_`, `DB_`, `REDIS_`), reports every error at once |
| `internal/platform/errs/` | Application errors with a `Kind`, plus `ValidationError` |
| `internal/platform/httpx/` | Echo setup, middleware stack, central `ErrorHandler`, `OK`/`Created`/`PathID`/`BindValid` helpers |
| `internal/platform/logger/` | slog setup and `WithAttrs` (request-scoped log attributes) |
| `internal/platform/pagination/` | Cursor (keyset) pagination shared by every list endpoint |
| `internal/platform/postgres/` | pgx pool, `InTx`, `IsNoRows`, `IsUniqueViolation`, migrations; `pgtest/` for integration tests |
| `internal/platform/redis/` | Shared Redis client |
| `internal/modules/<name>/` | One folder per business module (examples: `user`, `post`) |
| `internal/modules/<name>/internal/store/` | sqlc-generated code, private to the module. Never edit by hand |
| `db/migrations/` | goose migrations, also the schema for sqlc; embedded into the binary by `db/db.go` |
| `db/queries/<module>/<table>.sql` | sqlc queries, one file per table |

## Commands

- First run: `cp .env.example .env && make up && make migrate-up && make run`. `make` alone lists every target.
- Start Postgres and Redis: `make up`. Run the API: `make run`, or `make dev` for hot reload.
- Unit tests (no DB needed): `make test-unit`. All tests, including integration: `make test` (needs `make up`).
- Run one test: `go test ./internal/modules/post -run TestCreate`.
- After editing `db/queries` or `db/migrations`: `make sqlc` (CI fails on stale generated code).
- Migrations: `make migrate-up`, `make migrate-down`, `make migrate-status`.
- Everything CI runs: `make check` (vet, golangci-lint, sqlc diff, govulncheck, tests with `-race`).
- Format: `make fmt`. Imports are grouped stdlib / third party / `starter-app/...` (goimports `local-prefixes`).

## Conventions

These are the rules of this project. Where generic Go advice disagrees, this file and the skills win.

- **Copy what exists.** Before writing code, read the sibling files and follow the same shape.
  `internal/modules/post/` is the reference module: it shows every pattern, including cross-module calls.
- **Modules own their data.** A module imports `platform/*` and only the *root package* of another
  module, never its `internal/...`. Each module owns its tables: no JOINs or foreign keys across modules.
  The consumer declares the interface it needs (`Users` in `post/module.go`); `internal/app` passes the provider's
  `*Service`. Dependencies go one way (`post → user`).
- **A module has four files:** `<module>.go` (package doc + public types), `module.go` (`Deps`, the
  interfaces it needs from other modules, routes), `service.go` (business logic), `handler.go` (HTTP).
- **Split files by complexity, not by verb.** Plain CRUD stays together in `service.go` as
  `(s *Service) Method(ctx, in XxxInput)` methods. A use case with real complexity of its own
  (a transaction over several writes, retries, idempotency, external calls) gets its own file named
  after it (`transfer.go`, `publish.go`).
- **Thin handlers.** Bind the request, call the service with `c.Request().Context()`, then return
  `httpx.OK`/`httpx.Created`. Return every error unchanged: handlers never write error responses
  and never log them.
- **Validation has two layers, one error shape.** Cheap *shape* rules (required, length, format) are
  `validate` tags on the handler's request struct, checked by `httpx.BindValid`. *Business* rules and
  anything needing I/O stay in the service: normalize, then collect *all* problems in an
  `errs.ValidationError` and `return v.Err()` (never `&v`). Both produce the same 422 `validation_failed`.
- **Errors.** Return `errs.NotFound/Conflict/Invalid/Unauthorized/Forbidden` for errors the client
  should see. Wrap everything else as `fmt.Errorf("module.Method: step: %w", err)`: it becomes a 500,
  and its details are logged but never sent. Turn `postgres.IsNoRows` into `NotFound` and
  `postgres.IsUniqueViolation` into `Conflict` inside the service.
- **Logging.** Use slog with the `Context` variants (`slog.InfoContext(ctx, ...)`) so `request_id` is
  attached. Never log an error you also return: the request logger already logs each failed request
  once. Log IDs, never passwords, hashes, tokens or connection strings.
- **Lists use cursor pagination** via `internal/platform/pagination`. Never `OFFSET`.
- **Database (development phase).** To change an existing table, edit its migration in `db/migrations`
  and reset the local database. Do not add `ALTER` migrations. Name migration files after the owning
  module (`00002_post_posts.sql`).
- **`context.Context` comes first** in every function that does I/O. Never use `context.Background()`
  inside a request path.
- **Echo is v5, not v4.** Handlers are `func(c *echo.Context) error` (a pointer, not an interface), and
  `c.Logger()` is a `*slog.Logger`.
- **Modern Go (1.27).** Use `errors.AsType[*T](err)` instead of `errors.As`, `errors.Is` instead of `==`,
  the stdlib `uuid` package, `t.Context()` in tests, and `for range n`.
- **Config comes only from `internal/config`.** Never call `os.Getenv` in modules. Add new settings
  there and to `.env.example`.
- **Comments explain *why*,** not what. Exported identifiers get a doc comment.
- **No new dependencies without a reason.** The stdlib comes first. Tests use the stdlib `testing`
  package only (no testify).
- **Verify with real tests:** `make test-unit` at least, and `make test` when SQL changed.

## Skills

Before working in one of these areas, read the matching `.agents/skills/<name>/SKILL.md`. Each one
documents how this repo already does it, with real code, plus the best practice to follow.

- `writing-go-starter-code`: where things live, the anatomy of a module, adding a use case, endpoint
  or whole module, cross-module communication, handlers and routes, Echo v5 footguns.
- `errors-and-logging`: which error to return, how errors become HTTP responses, wrapping
  conventions, the single-handling rule, slog usage, levels, `request_id`, what never to log.
- `validation-and-input`: binding request bodies, path and query params, `validate` tags in the
  handler, the normalize/validate pattern in the service, `ValidationError` messages, validation that needs I/O.
- `database-and-sqlc`: migrations and the dev-phase reset, writing sqlc queries, adding a module to
  `sqlc.yaml`, mapping store types, DB error translation, transactions with `InTx`, avoiding N+1.
- `cursor-pagination`: the full recipe for a list endpoint (SQL, index, service, handler), filters,
  and `uuid` ids.
- `testing-go-starter`: unit tests with fakes versus integration tests with `pgtest`, table-driven
  style, asserting errors, and which command runs what.
- `config-and-operations`: adding config/env vars, wiring infrastructure (Redis), middleware,
  health/readiness, graceful shutdown, timeouts, Docker, migrations in production, CI.
