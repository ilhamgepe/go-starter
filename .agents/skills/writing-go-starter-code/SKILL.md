---
name: writing-go-starter-code
description: Builds and changes application code in go-starter, a modular monolith on Echo v5, following its module layout, use-case-per-file services, thin handlers and cross-module rules. Use when adding a feature, endpoint, use case or whole module, wiring modules together, registering routes, or deciding where code belongs.
---

# Writing go-starter Code

`internal/modules/post/` is the reference module. Read it before adding code: it uses every pattern
below, including a call into another module (`identity`).

## 1. Where Things Live

| Thing | Location |
| --- | --- |
| Business logic of a module | `internal/modules/<module>/`, one file per use case |
| Public types other modules may use | `internal/modules/<module>/<module>.go` (e.g. `identity.User`) |
| Interfaces this module needs from others | `internal/modules/<module>/deps.go` (consumer side) |
| HTTP handlers of a module | `internal/modules/<module>/handler.go` |
| Routes of a module | `RegisterRoutesV1` in `internal/modules/<module>/module.go` |
| SQL queries | `db/queries/<module>/<table>.sql`, generated into `<module>/internal/store/` |
| Schema | `db/migrations/NNNNN_<module>_<table>.sql` |
| Wiring modules together | `internal/app/app.go` (`Register`) |
| Shared infrastructure, no business logic | `internal/platform/<name>/` |
| Settings | `internal/config/config.go` and `.env.example` |

Do not create `utils`, `helpers`, `common` or `models` packages. Code belongs to the module that owns
the data. Infrastructure that several modules need goes in `internal/platform/` and must not import
any module.

## 2. Anatomy of a Module

```
post/
  post.go       package doc + public types (Post, Author) with json tags
  module.go     Deps, Module, New(), Service(), RegisterRoutesV1()
  service.go    type Service struct + newService() + toPost() mapping. Nothing else
  deps.go       interfaces this module consumes (Identity)
  create.go     CreateInput + (s *Service) Create
  query.go      (s *Service) Get, List + ListInput + helpers they share
  handler.go    type handler + one method per route
  internal/store/   sqlc output (never edit)
  *_test.go, *_integration_test.go
```

- `Deps` holds infrastructure (`DB *pgxpool.Pool`) and other modules' services, typed as the
  consumer's own interfaces (`Identity Identity`).
- `New(d Deps)` builds the store, the service and the handler. `Service()` exposes the service to the
  composition root, so other modules can depend on it.
- The constructor `newService` is unexported. Tests in the same package call it with fakes.
- The public types (`Post`, `User`) are what leaves the module, in Go calls and in JSON. `store.*` types
  never leave the module. Map them with `toPost` / `toUser` in `service.go`.
- Public types never contain secrets: `identity.User` has no password hash.

## 3. Adding a Use Case

1. Write the SQL in `db/queries/<module>/<table>.sql` and run `make sqlc` (see `database-and-sqlc`).
2. Create `<module>/<usecase>.go` with an `XxxInput` struct and a `(s *Service) Xxx(ctx, in)` method:
   normalize, validate (see `validation-and-input`), do the work, translate DB errors, then map to the
   public type.
3. Add a handler method and register the route in `RegisterRoutesV1`.
4. Test it: a unit test for the branching and validation, an integration test if the SQL matters
   (see `testing-go-starter`).

Example (deleting a post; this use case is not in the repo yet):

```sql
-- db/queries/post/posts.sql
-- name: DeletePost :execrows
DELETE FROM posts WHERE id = @id;
```

```go
// internal/modules/post/delete.go
package post

// Delete removes a post. Deleting a post that does not exist is a 404.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.q.DeletePost(ctx, id)
	if err != nil {
		return fmt.Errorf("post.Delete: %w", err)
	}
	if n == 0 {
		return errs.NotFound("post not found")
	}
	slog.InfoContext(ctx, "post deleted", "post_id", id)
	return nil
}
```

```go
// handler.go
func (h *handler) deletePost(c *echo.Context) error {
	id, err := httpx.PathID(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}

// module.go, in RegisterRoutesV1
r.DELETE("/:id", m.h.deletePost)
```

## 4. Adding a Module

Follow this checklist in order, copying `post/`:

1. Migration `db/migrations/NNNNN_<module>_<table>.sql` (see `database-and-sqlc`).
2. Queries in `db/queries/<module>/<table>.sql`.
3. A new entry in `sqlc.yaml` (copy the `post` block, change `queries` and `out`), then `make sqlc`.
4. `<module>.go` (package doc + public types), `module.go`, `service.go`, `handler.go`, plus `deps.go`
   if the module calls another module.
5. Wire it in `internal/app/app.go`: build it after the modules it depends on, and mount it with
   `xxxMod.RegisterRoutesV1(v1)`.
6. Tests.

## 5. Cross-Module Communication

The `post → identity` example shows each rule:

- **The consumer declares the interface** (`post/deps.go`) with only the methods it calls.
  `internal/app` passes `identityMod.Service()`, which satisfies it. Tests pass a fake.
- **Import only the root package** of another module (`starter-app/internal/modules/identity`).
  The compiler rejects imports of `identity/internal/...`.
- **Never query another module's tables,** and never add foreign keys or JOINs across modules. Ask
  the owning module through its service. Its rows may disappear, so handle missing ones (`post`
  shows `"[deleted user]"`).
- **Use batch methods to avoid N+1:** `identity.GetUsers(ctx, ids)` returns a `map[int64]User`. Collect
  unique ids first, make one call, then map (see `post.withAuthors`).
- **Keep your own view of foreign data:** `post.Author` holds only `ID` and `Name`, not the
  whole `identity.User`.
- **Translate the other module's errors into your own semantics:** `post.Create` turns identity's
  `KindNotFound` into a validation error on `author_id`, because to the client it is bad input, not a
  missing post.
- **Dependencies go one way.** If two modules need each other, merge them or move the shared part
  into a new module.
- **A transaction never spans modules.** Each module writes only its own tables.

## 6. Handlers and Routes

A handler is three steps: bind, call the service, respond.

```go
func (h *handler) create(c *echo.Context) error {
	var req createRequest
	if err := c.Bind(&req); err != nil {
		return err // echo's 400, mapped by httpx.ErrorHandler
	}
	p, err := h.svc.Create(c.Request().Context(), CreateInput(req))
	if err != nil {
		return err // never c.JSON an error yourself, never log it here
	}
	return httpx.Created(c, p)
}
```

- The request DTO (`createRequest`) is unexported and has `json` tags. When the fields match, convert it
  to the service input directly (`CreateInput(req)`); otherwise copy fields explicitly.
- Respond with `httpx.OK(c, v)` (200) or `httpx.Created(c, v)` (201). Both wrap the payload as
  `{"data": ...}`. Use `c.NoContent(http.StatusNoContent)` when there is no body.
- Read ids with `httpx.PathID(c, "id")`. An invalid id is a 404.
- Routes are grouped per module (`g.Group("/posts")`) under `/api/v1`. Keep them resource-oriented:
  `POST ""`, `GET ""`, `GET "/:id"`, `PATCH "/:id"`, `DELETE "/:id"`. For an action that is not CRUD,
  prefer a sub-resource (`POST /posts/:id/publication`) over a verb (`POST /posts/:id/publish`).
- **API versions:** a breaking contract change gets a `RegisterRoutesV2` on the affected modules,
  mounted on a new `/api/v2` group in `app.Register`. v1 keeps serving unchanged.
- Module-specific middleware goes on the module's group in `RegisterRoutesV1`. Global middleware
  belongs in `httpx.New` (see `config-and-operations`).

## 7. Echo v5 Footguns

Most examples online are for Echo v4. In this repo:

- Handler signature: `func(c *echo.Context) error`. `*echo.Context` is a pointer to a struct, not an
  interface.
- `c.Logger()` returns the app's `*slog.Logger`.
- Generic param helpers: `echo.PathParam[int64](c, "id")`, `echo.QueryParam[T](c, "k")`. Prefer
  `httpx.PathID` for ids.
- `c.Bind(&v)` binds path params, then query params **only for GET, DELETE and HEAD**, then the body.
  Query params of a POST are ignored.
- Use `c.Request().Context()` for the request context. It carries the request deadline and `request_id`.

## 8. Go Style in This Repo

- Short, flat functions with early returns. One `switch` with `case` guards beats nested `if`s
  (see `RegisterInput.validate`).
- Name use cases with verbs (`Register`, `Create`, `List`) and types with domain nouns (`Post`, `Author`).
  Avoid stutter: write `post.Service`, not `post.PostService`.
- Comments explain *why* (`// no FK: author may be gone`), not what the next line does. Exported
  identifiers have a doc comment that starts with their name.
- Use the stdlib first: `slices`, `maps`, `errors.AsType`, `uuid`, `utf8`.
- Run `make fmt` and `make lint` before you finish.
