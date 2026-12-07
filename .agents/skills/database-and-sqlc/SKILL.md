---
name: database-and-sqlc
description: Covers go-starter's Postgres layer, including goose migrations (and the development-phase rule of editing them instead of adding new ones), sqlc queries per module, store-to-public type mapping, DB error translation, transactions with postgres.InTx, and avoiding N+1. Use when changing the schema, writing or regenerating SQL queries, adding a table or module to sqlc.yaml, or doing multi-step writes.
---

# Database and sqlc

## 1. Ownership

- Every table belongs to exactly one module. Only that module's queries touch it.
- Migration files are named after the owning module: `00001_user_users.sql`, `00002_post_posts.sql`.
- **No foreign keys and no JOINs across modules.** `posts.author_id` has no FK to `users`, by design
  (see the comment in the migration). Ask the other module through its service instead (see
  `writing-go-starter-code`).
- Within one module, FKs and JOINs between its own tables are fine.

## 2. Migrations

### Development phase (now): edit, don't append

The project is not released, so the migration history is kept clean:

- **To change an existing table, edit its migration file** in `db/migrations`. Do not add an `ALTER`
  migration.
- **A new table for a new module** gets its own file: `make migrate-create name=<module>_<table>`
  (creates the next sequential `NNNNN_<module>_<table>.sql`).
- Then reset the local database. Dropping it is allowed, since local data is disposable:

```sh
docker compose exec postgres psql -U app -d app -c 'DROP SCHEMA public CASCADE; CREATE SCHEMA public;'
make migrate-up
make sqlc
```

Integration tests always build a fresh database from the migrations, so they need no reset.

Once the app is in production, this switches to forward-only: never edit an applied migration, and
add a new file per change.

### Writing a migration

```sql
-- +goose Up
CREATE TABLE posts (
    id         BIGSERIAL PRIMARY KEY,
    author_id  BIGINT      NOT NULL,   -- no FK: users belong to the user module
    title      TEXT        NOT NULL,
    body       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Every list ordering needs its keyset index (see cursor-pagination).
CREATE INDEX posts_created_at_idx ON posts (created_at DESC, id DESC);
-- A filtered list puts the filter column first; it also serves plain author_id lookups.
CREATE INDEX posts_author_id_created_at_idx ON posts (author_id, created_at DESC, id DESC);

-- +goose Down
DROP TABLE posts;
```

Conventions: `BIGSERIAL` ids (or `uuid` for ids exposed in public URLs), `TEXT` instead of `VARCHAR(n)`
(length limits are enforced in validation), `TIMESTAMPTZ` for every time, `NOT NULL` unless null has a
meaning, `created_at` and `updated_at` on every table, case-insensitive uniqueness via an expression
index (`CREATE UNIQUE INDEX users_email_key ON users (lower(email))`), and always a `Down`.

No trigger maintains `updated_at`. Set it in every UPDATE query: `SET ..., updated_at = now()`.

Migrations are embedded in the binary (`db/db.go`). `api migrate up` runs them under a Postgres
advisory lock (see `config-and-operations`).

## 3. sqlc Queries

Queries live in `db/queries/<module>/<table>.sql`, and the generated code goes to
`internal/modules/<module>/internal/store/`. **Never edit generated files.** Change the SQL and run
`make sqlc`. CI runs `sqlc diff` and fails on stale code.

```sql
-- name: CreatePost :one
INSERT INTO posts (author_id, title, body)
VALUES (@author_id, @title, @body)
RETURNING *;

-- name: GetPost :one
SELECT * FROM posts WHERE id = @id;

-- name: ListUsersByIDs :many
SELECT * FROM users WHERE id = ANY(@ids::bigint[]);

-- name: UpdatePost :one
-- PATCH semantics: a NULL argument keeps the current value.
UPDATE posts
SET title      = COALESCE(sqlc.narg(title), title),
    body       = COALESCE(sqlc.narg(body), body),
    updated_at = now()
WHERE id = @id
RETURNING *;

-- name: DeletePost :execrows
DELETE FROM posts WHERE id = @id;
```

- Use named params (`@name`). Optional params use `sqlc.narg(name)::type` and become `pgtype.Int8`,
  `pgtype.Timestamptz` and so on. Set `Valid: true` only when the value is present (see `List` in `post/service.go`,
and `optText` in the same file).
- `SELECT *` / `RETURNING *` returns the generated table struct (`store.Post`). That is fine, because it
  never leaves the module.
- Choose the result annotation: `:one` (single row, `pgx.ErrNoRows` if none), `:many` (slice, empty
  when none), `:exec`, or `:execrows` (rows affected, useful to detect "not found" on UPDATE or DELETE).
- `timestamptz` maps to `time.Time` (override in `sqlc.yaml`).
- Never build SQL with string concatenation. When a client chooses a sort column, allow-list it and
  write one query per ordering.

**Adding a module to sqlc:** copy the `post` entry in `sqlc.yaml`:

```yaml
  - <<: *module
    queries: db/queries/comment
    gen:
      go:
        <<: *go
        out: internal/modules/comment/internal/store
```

Every module sees the full schema, but writes queries only against its own tables.

## 4. Using the Store in a Service

```go
type Service struct {
	q *store.Queries
}

func toUser(u store.User) User { // in service.go
	return User{ID: u.ID, Name: u.Name, Email: u.Email, CreatedAt: u.CreatedAt}
}
```

- **Map `store.*` to the module's public types before returning.** Store types never leave the module,
  and they may hold columns clients must never see (internal flags, credentials if you add them).
- **Translate errors right after the query** (see `errors-and-logging`):
  `postgres.IsNoRows(err)` becomes `errs.NotFound(...)`, `postgres.IsUniqueViolation(err)` becomes
  `errs.Conflict(...)`, and anything else is `fmt.Errorf("module.Method: %w", err)`.
- **Avoid N+1:** collect ids, run one `= ANY(@ids::bigint[])` query or one batch call to another
  module, then map the results (see `post.withAuthors`).
- Always pass the request `ctx`, so a request timeout cancels the query.

## 5. Transactions

Use `postgres.InTx` when several writes must succeed or fail together. The service needs the pool, so
add a `db` field next to `q`:

```go
type Service struct {
	db *pgxpool.Pool // or postgres.Beginner
	q  *store.Queries
}

func (s *Service) Publish(ctx context.Context, id int64) (Post, error) {
	return postgres.InTx(ctx, s.db, func(tx pgx.Tx) (Post, error) {
		q := s.q.WithTx(tx)
		row, err := q.GetPostForUpdate(ctx, id) // SELECT ... FOR UPDATE
		if err != nil {
			if postgres.IsNoRows(err) {
				return Post{}, errs.NotFound("post not found")
			}
			return Post{}, fmt.Errorf("post.Publish: lock post: %w", err)
		}
		// ... more q.Xxx calls on row: all or nothing
	})
}
```

- `InTx` commits on a nil error, and rolls back on an error or a panic. **The error comes back
  unchanged**, so `errs` kinds still map to their HTTP status.
- Nested `InTx` on a `pgx.Tx` creates a savepoint.
- Keep the transaction short. Do slow, non-DB work (password hashing, HTTP calls, calls into other modules)
  **before** it starts.
- A transaction never spans modules.
- For another isolation level, use `pgx.BeginTxFunc` directly.
- To lock rows you read and then update, use `SELECT ... FOR UPDATE` inside the transaction.

## 6. Connection Pool

The pool is built once in `main` (`postgres.New`) with `DB_MAX_CONNS` and `DB_MIN_CONNS`, and passed to
modules through `app.Deps` and each module's `Deps`. Modules never open their own connections.
