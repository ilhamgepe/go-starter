---
name: cursor-pagination
description: Gives the complete recipe for list endpoints in go-starter using cursor (keyset) pagination from internal/platform/pagination, covering the SQL, index, service code, handler, filters, int64 and uuid ids, and the response shape. Use when adding or changing any endpoint or query that returns a list. OFFSET pagination is never allowed.
---

# Cursor Pagination

Every list endpoint uses keyset pagination over `(created_at DESC, id DESC)`. **Never use `OFFSET`:** it
slows down with depth, and it skips or duplicates rows when data changes between pages.
`post.List` is the reference implementation.

## 1. Contract

Request: `GET /api/v1/posts?limit=20&cursor=<next_cursor>&author_id=1`

- `limit`: 1 to 100. Missing or below 1 means 20, and anything above 100 is capped at 100.
- `cursor`: an opaque value taken from the previous page's `next_cursor`. Omit it for the first page.
  A malformed cursor is a 400 (`invalid`).
- Filters must be sent again, unchanged, on every page.

Response:

```json
{"data": {"items": [...], "next_cursor": "eyJ0Ijoi...", "has_more": true}}
```

On the last page, `has_more` is `false` and `next_cursor` is absent. `items` is never `null`.

## 2. SQL and Index

```sql
-- name: ListPosts :many
-- Cursor pagination (see internal/platform/pagination): both after_* NULL = first page.
SELECT * FROM posts
WHERE (sqlc.narg(author_id)::bigint IS NULL OR author_id = sqlc.narg(author_id))
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint))
ORDER BY created_at DESC, id DESC
LIMIT @lim;
```

- Compare the row value `(created_at, id) < (...)` as written. The `id` tie-breaker makes the order
  total when several rows share a `created_at`.
- `ORDER BY` must match the comparison exactly: `created_at DESC, id DESC`.
- Back it with an index in the migration: `(created_at DESC, id DESC)`. For a filtered list, put the
  filter column first: `(author_id, created_at DESC, id DESC)`.
- Optional filters use `sqlc.narg(x)::type IS NULL OR col = sqlc.narg(x)`.

## 3. Service

```go
// ListInput is bound straight from the query string. Zero-valued filters are not applied.
type ListInput struct {
	pagination.Request
	AuthorID int64 `query:"author_id"`
}

func (s *Service) List(ctx context.Context, in ListInput) (pagination.Page[Post], error) {
	var v errs.ValidationError
	if in.AuthorID < 0 {
		v.Add("author_id", "must be positive")
	}
	if err := v.Err(); err != nil {
		return pagination.Page[Post]{}, err
	}

	p, err := pagination.Parse[int64](in.Request) // clamps limit, decodes cursor (400 if bad)
	if err != nil {
		return pagination.Page[Post]{}, err
	}

	arg := store.ListPostsParams{
		AuthorID: pgtype.Int8{Int64: in.AuthorID, Valid: in.AuthorID > 0},
		Lim:      p.FetchLimit(), // limit + 1: the extra row tells whether there is a next page
	}
	if p.After != nil {
		arg.AfterCreatedAt = pgtype.Timestamptz{Time: p.After.CreatedAt, Valid: true}
		arg.AfterID = pgtype.Int8{Int64: p.After.ID, Valid: true}
	}

	rows, err := s.q.ListPosts(ctx, arg)
	if err != nil {
		return pagination.Page[Post]{}, fmt.Errorf("post.List: %w", err)
	}

	posts, err := s.withAuthors(ctx, rows) // map + batch-load related data, no N+1
	if err != nil {
		return pagination.Page[Post]{}, fmt.Errorf("post.List: %w", err)
	}
	return pagination.Build(posts, p.Limit, func(p Post) pagination.Cursor[int64] {
		return pagination.Cursor[int64]{CreatedAt: p.CreatedAt, ID: p.ID}
	}), nil
}
```

- Always fetch with `p.FetchLimit()` and build with `p.Limit`. `Build` trims the extra row and sets
  `has_more` and `next_cursor` from the last returned item.
- The key function must return the **same columns the query orders by**.

## 4. Handler

```go
// GET /posts?limit=20&cursor=...&author_id=1
func (h *handler) list(c *echo.Context) error {
	var req ListInput
	if err := c.Bind(&req); err != nil { // query params are bound on GET
		return err
	}
	posts, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return httpx.OK(c, posts)
}
```

## 5. UUID Ids

`pagination.ID` accepts `int64` or the stdlib `uuid.UUID`. For a table with a `uuid` primary key:

```sql
OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::uuid)
```

```go
p, err := pagination.Parse[uuid.UUID](in.Request)
// ...
arg.AfterID = pgtype.UUID{Bytes: [16]byte(p.After.ID), Valid: true}
// key: pagination.Cursor[uuid.UUID]{CreatedAt: r.CreatedAt, ID: r.ID}
```

Use UUIDv7 (`uuid.NewV7()`) for new ids. It is time-ordered, so the index stays compact.

## 6. Other Sort Orders

The shared cursor encodes `(created_at, id)`. If a list truly needs another order (by `title`, by
score), do not reuse `Cursor` with the wrong columns. Add a separate cursor type with those columns, a
matching query and a matching index, and still use no OFFSET.

## 7. Test It Against Postgres

Fakes cannot check the keyset `WHERE` clause. Write an integration test that creates rows with
**duplicate `created_at` values**, walks every page with a small `limit`, and asserts the full id
sequence and that the walk ends. Copy `TestList_WalksAllPagesInOrder` in `post/service_integration_test.go`.
