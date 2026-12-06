# go-starter

Modular monolith starter: Echo v5 · Postgres 16 · Redis 8 · sqlc · goose · slog.

## Quick start

```sh
make tools          # once: install goose + sqlc
cp .env.example .env
make up             # postgres + redis (docker compose)
make migrate-up
make run            # http://localhost:8080/healthz (liveness), /readyz (postgres + redis)
```

API in a container too: `docker compose --profile app up --build` (a `migrate` service runs first).

## Layout

```
cmd/api/                 entrypoint: `api` serves HTTP, `api migrate up|down|status` runs migrations
internal/config/         env config (godotenv + caarlos0/env), reports ALL errors at once
internal/platform/       shared infrastructure, no business logic
  errs/                  application errors (Kind) + ValidationError
  httpx/                 echo setup, middleware, central error handler, response helpers
  logger/ postgres/ redis/
internal/modules/<name>/ one folder per module
internal/app/            composition root: builds modules and wires them together
db/migrations/           goose migrations (also the schema for sqlc), embedded into the binary by db/db.go
db/queries/<module>/     sqlc queries, one file per table (users.sql, posts.sql)
```

### Inside a module

```
identity/
  identity.go        public types other modules may use (User)
  module.go          Deps, New(), Service(), RegisterRoutesV1()
  service.go         type Service struct + constructor ONLY
  register.go        one file per use case: input, validation, (s *Service) Register
  user.go            (s *Service) GetUser / GetUsers
  handler.go         HTTP: bind request -> call service -> JSON
  internal/store/    sqlc generated code from db/queries/<module>/ (private to the module)
```

New use case = new file with a `(s *Service)` method. New module = copy the shape of `post/`.

## Module rules

1. A module may import `platform/*` and the **root package** of another module, never its `internal/...`
   (the Go compiler enforces this).
2. The consumer declares the interface it needs (`post/deps.go`); `internal/app` passes the provider's `*Service`.
3. Each module owns its tables. No JOINs or foreign keys across modules; ask the owning module instead
   (batch methods like `identity.GetUsers` avoid N+1).
4. Dependencies go one way (`post → identity`). If two modules need each other, the design is off:
   merge them or move the shared part.
5. Migration names start with the owning module: `make migrate-create name=post_add_slug`.

## Migrations

Migrations are embedded in the binary, so the production image migrates itself:
`api migrate up` (e.g. a Kubernetes init container or release step), `api migrate down` rolls back one,
`api migrate status` lists them. A Postgres advisory lock makes concurrent runs safe.
Locally `make migrate-up` runs the same code; only `make migrate-create` needs the goose CLI.

## Transactions

`postgres.InTx` commits when the function returns nil and rolls back on error or panic.
Give the module's `Service` the pool, and build sqlc queries on the transaction with `WithTx`:

```go
post, err := postgres.InTx(ctx, s.db, func(tx pgx.Tx) (Post, error) {
    q := s.q.WithTx(tx)
    // several q.Xxx calls: all or nothing
})
```

Errors from the function come back unchanged, so `errs.NotFound(...)` still becomes a 404.
A transaction never spans modules: each module only writes its own tables.

## Pagination

Every list endpoint uses **cursor (keyset) pagination** via `internal/platform/pagination`. Never use `OFFSET`.
IDs may be `int64` or stdlib `uuid.UUID`.

```sql
-- name: ListThings :many
SELECT * FROM things
WHERE sqlc.narg(after_created_at)::timestamptz IS NULL
   OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint) -- ::uuid for uuid ids
ORDER BY created_at DESC, id DESC
LIMIT @lim;
```

```go
p, err := pagination.Parse[int64](req)  // req pagination.Request, bound from ?limit=&cursor=
// ... query with p.After (nil on first page) and LIMIT p.FetchLimit()
return pagination.Build(rows, p.Limit, func(r Thing) pagination.Cursor[int64] {
    return pagination.Cursor[int64]{CreatedAt: r.CreatedAt, ID: r.ID}
}), nil
```

Response: `{"data": {"items": [...], "next_cursor": "...", "has_more": true}}`; pass `next_cursor` back as `?cursor=`.
A malformed cursor is a 400. Back the query with an index on `(created_at DESC, id DESC)`.

## Errors

```go
// per-field input problems → 422
var v errs.ValidationError
v.Add("email", "is required")
if err := v.Err(); err != nil { // always v.Err(): nil when empty
    return err
}

// client-visible errors → 404 / 409 / 400 / 401 / 403
return errs.NotFound("user not found")
return errs.Conflict("email is already registered")

// anything else → 500, details logged but never sent to the client
return fmt.Errorf("identity.Register: create user: %w", err)
```

Check kinds across modules with `errs.IsKind(err, errs.KindNotFound)`.
A request that runs past `HTTP_REQUEST_TIMEOUT` gets `503 {"code": "timeout"}`; its context is cancelled, so pgx/redis calls stop too.
Every error response has the shape `{"error": {"code", "message", "fields"?, "request_id"}}`.

## Tests

- Unit tests use fakes (see `post/create_test.go`): no database.
- Integration tests call `pgtest.New(t)`, which creates a fresh, migrated database per test and drops it afterwards,
  so tests run in parallel without sharing rows. Test the SQL here (e.g. `post/query_integration_test.go`).
  They are skipped unless `TEST_DB_URL` is set: `make test` sets it from `DB_URL` (needs `make up`),
  `make test-unit` runs without it. CI runs a postgres service.

## Deploying

`/healthz` is liveness, `/readyz` is readiness. On SIGTERM `/readyz` returns 503 at once while the server keeps
serving for `HTTP_SHUTDOWN_DELAY`, so the load balancer drains this instance before the listener closes;
then in-flight requests get up to `HTTP_SHUTDOWN_TIMEOUT`. Set the delay to ~5s behind Kubernetes or a load balancer
(0 in development) and keep delay + timeout under the platform's grace period (Kubernetes: 30s).

## Make targets

`make help` lists them: `up down run build test test-unit vet lint vuln check sqlc sqlc-check migrate-up migrate-down migrate-status migrate-create`.

`make check` runs what CI runs (`.github/workflows/ci.yml`): vet, golangci-lint (`.golangci.yml`),
`sqlc diff` (generated code matches the SQL), govulncheck, and all tests with `-race`.
