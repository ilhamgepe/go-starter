# go-starter

Modular monolith JSON API: Go 1.27 · Echo v5 · Postgres 16 (pgx v5) · Redis 8 · sqlc · goose · slog.
The Go module path is `starter-app`. **Status: in development**, the schema may still change freely.

`internal/modules/post/` is the reference module. Copy its shape; where generic Go advice disagrees
with this file or the skills, this file and the skills win.

## Commands

- `make` lists every target. First run: `cp .env.example .env && make up && make migrate-up && make run`.
- `make test-unit` (no DB), `make test` (needs `make up`), `make check` (everything CI runs), `make fmt`.
- After editing `db/queries` or `db/migrations`: `make sqlc`.

## Conventions

Always apply these. Details, code and edge cases live in the skills below.

- Modules own their data: import only `platform/*` and the *root package* of another module, no
  cross-module JOINs or foreign keys. The consumer declares the interface it needs.
- A module has four files: `<module>.go`, `module.go`, `service.go`, `handler.go`.
- Handlers are thin: bind, call the service, return `httpx.OK`/`httpx.Created`. Return errors unchanged;
  never write error responses or log them in a handler.
- Validation: shape rules as `validate` tags + `httpx.BindValid`; business rules in the service via
  `errs.ValidationError` (`return v.Err()`).
- Client-visible errors use `errs.*`; everything else is wrapped `fmt.Errorf("module.Method: step: %w", err)`.
  Never log an error you also return.
- slog `Context` variants only. Never log passwords, hashes, tokens or connection strings.
- Lists use cursor pagination. Never `OFFSET`.
- Dev-phase DB: edit the existing migration, do not add `ALTER` migrations. Name files after the module.
- `context.Context` first in anything doing I/O; never `context.Background()` in a request path.
- Echo is **v5**: handlers are `func(c *echo.Context) error`.
- Modern Go 1.27: `errors.AsType`, `errors.Is`, stdlib `uuid`, `t.Context()`, `for range n`.
- Config only via `internal/config` (+ `.env.example`); never `os.Getenv` in modules.
- Comments explain *why*; exported identifiers get a doc comment.
- No new dependencies without a reason; tests use stdlib `testing` only (no testify).
- Imports grouped stdlib / third party / `starter-app/...`.
- Verify with real tests: `make test-unit` at least, `make test` when SQL changed.

## Skills (load on demand)

Before working in one of these areas, read `.agents/skills/<name>/SKILL.md`. Do not load them otherwise.

| Skill | Read it when you... |
| --- | --- |
| `writing-go-starter-code` | add a feature, endpoint, use case or module; wire modules; register routes; wonder where code belongs |
| `errors-and-logging` | return or check an error, pick an HTTP status, add a log line, debug a 500 |
| `validation-and-input` | define request/input structs, bind JSON/path/query, write validation rules or messages |
| `database-and-sqlc` | change the schema, write sqlc queries, add a module to `sqlc.yaml`, use transactions |
| `cursor-pagination` | add or change any list endpoint or query |
| `testing-go-starter` | add or fix tests (fakes vs `pgtest`, table-driven style) |
| `config-and-operations` | add an env var, middleware or infra client; touch Docker, Makefile, CI, deployment |
