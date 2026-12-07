---
name: errors-and-logging
description: Explains how go-starter creates, wraps, translates and reports errors (internal/platform/errs, httpx.ErrorHandler) and how it logs with slog (request_id, levels, what never to log). Use when returning or checking errors, choosing an HTTP status, adding log lines, debugging a 500, or touching errs, httpx or logger.
---

# Errors and Logging

## 1. How an Error Travels

```
service returns err
  → handler returns it unchanged
    → request logger middleware (HandleError: true) calls httpx.ErrorHandler
        → ErrorHandler writes the JSON error response
    → request logger writes ONE log line: method, uri, route, status, latency, ip, request_id, error
```

So every failed request is **already logged once**, with its `request_id`, at a level derived from the
status (5xx = ERROR, 4xx = WARN). Business code only decides *which* error to return.

## 2. Which Error to Return

| Situation | Return | HTTP | `code` |
| --- | --- | --- | --- |
| Per-field input problems | `errs.ValidationError` (`return v.Err()`) | 422 | `validation_failed` (+ `fields`) |
| Bad input that is not a field (e.g. malformed cursor) | `errs.Invalid(msg)` or `errs.Wrap(errs.KindInvalid, msg, cause)` | 400 | `invalid` |
| Resource missing | `errs.NotFound("post not found")` | 404 | `not_found` |
| Unique conflict, wrong state | `errs.Conflict("email is already registered")` | 409 | `conflict` |
| Not authenticated | `errs.Unauthorized(msg)` | 401 | `unauthorized` |
| Authenticated but not allowed | `errs.Forbidden(msg)` | 403 | `forbidden` |
| Anything unexpected (DB down, bug, upstream API) | `fmt.Errorf("module.Method: step: %w", err)` | 500 | `internal` |
| Request deadline ran out (`HTTP_REQUEST_TIMEOUT`) | nothing to do, `context.DeadlineExceeded` | 503 | `timeout` |
| Echo errors (bad JSON, unknown route, 405, body too large) | return what echo gives you | 400/404/405/413/415 | `bad_request`, ... |

Every error response has the shape:

```json
{"error": {"code": "not_found", "message": "post not found", "request_id": "..."}}
{"error": {"code": "validation_failed", "message": "request validation failed",
           "fields": {"email": ["is required"]}, "request_id": "..."}}
```

The mapping lives in `internal/platform/httpx/errorhandler.go` (`toResponse`, `statusOf`, `codeOf`).
Adding a new `errs.Kind` means updating `Kind.String`, `statusOf` and `errorhandler_test.go`.

## 3. Rules

**The message of an `errs.*` error is shown to the client.** Keep it short, lowercase and safe:
`"post not found"`, not `"no row in posts with id 5"`. The cause in `errs.Wrap(kind, msg, cause)` is
logged, never sent.

**Anything that is not an `errs.*` error becomes a 500,** and its text is hidden from the client. A
status code buried inside a wrapped error (e.g. a 404 from an upstream API client) also stays a 500,
by design. Translate it explicitly if it should mean something else.

**Translate database errors at the service boundary.** Never let `pgx.ErrNoRows` bubble up, because it
would become a 500:

```go
u, err := s.q.GetUserByID(ctx, id)
if err != nil {
	if postgres.IsNoRows(err) {
		return User{}, errs.NotFound("user not found")
	}
	return User{}, fmt.Errorf("identity.GetUser: %w", err)
}
```

```go
if postgres.IsUniqueViolation(err) {
	return User{}, errs.Conflict("email is already registered")
}
```

**Wrapping format:** `fmt.Errorf("<module>.<Method>: <step>: %w", err)`, as in
`"identity.Register: hash password: %w"` and `"post.Create: insert: %w"`. Unexported helpers skip the
module prefix (`"get authors: %w"`) because their exported caller adds it. Always use `%w` (never
`%v`) so `errors.Is` and `errs.IsKind` still work. Write no "failed to" and no "error:".
The log then reads like a stack: `post.List: get authors: identity.GetUsers: ...`.

**Checking errors:**

```go
errs.IsKind(err, errs.KindNotFound)            // kind of an *errs.Error anywhere in the chain
errs.KindOf(err)                                // the kind, KindInternal if none
v, ok := errors.AsType[*errs.ValidationError](err)
errors.Is(err, context.DeadlineExceeded)
```

Never compare with `==` or use a type assertion; the `errorlint` linter rejects both.

**Give a dependency's error your own meaning** when it differs: `post.Create` turns identity's
`KindNotFound` into a validation error on `author_id`. Pass a kind through unchanged only when it
means the same thing to your caller.

**`InTx` returns your error unchanged,** so an `errs.NotFound` from inside a transaction is still a 404.

**`ValidationError`:** collect every problem, then `return v.Err()`. Never `return &v`: a nil
`*ValidationError` stored in an `error` interface is non-nil, and the request would fail with an empty
422. See `validation-and-input`.

### Don't

- Don't log an error **and** return it. It gets logged twice, and the second log line has no status.
- Don't write error responses in handlers (`c.JSON(400, ...)`). Return the error.
- Don't put internal details (SQL, hosts, tokens) into an `errs.*` message.
- Don't `panic` for expected failures. `middleware.Recover` turns a panic into a 500, but that is a
  safety net for bugs only.
- Don't swallow errors (`_ = doThing()`) unless the reason is obvious or commented.

## 4. Logging

The logger is built once in `main` (`logger.New(cfg.Log.Format, cfg.Log.Level)`) and set as the
process-wide slog default. Echo uses the same logger.

**Always use the `Context` variants**, so request-scoped attributes such as `request_id` are added
automatically:

```go
slog.InfoContext(ctx, "user registered", "user_id", u.ID)       // in services
c.Logger().WarnContext(ctx, "readiness check failed", "check", name, "error", err) // in handlers/app
```

`slog.Info(...)` without ctx loses the `request_id`. Use it only where no context exists (startup).

**Style:**

- Message: a short lowercase event, usually past tense: `"user registered"`, `"post deleted"`,
  `"migration applied"`.
- Attributes: key/value pairs with snake_case keys, reused across the codebase: `user_id`, `post_id`,
  `error`, `duration`. Log IDs rather than whole structs.

**Levels:**

| Level | Use for |
| --- | --- |
| `Debug` | Development detail. Off in production (`LOG_LEVEL=info`) |
| `Info` | Business events (user registered) and lifecycle (server listening, shutdown) |
| `Warn` | Something degraded but handled (a readiness check failing) |
| `Error` | A failure nobody else will report: background goroutines, cleanup, `main`. Request errors are already logged by the request logger |

**Request-scoped attributes:** `logger.WithAttrs` adds attributes to every log call made with the
returned context. The HTTP middleware uses it for `request_id`. Auth middleware should do the same for
`user_id` once login exists:

```go
ctx = logger.WithAttrs(ctx, slog.Int64("user_id", userID))
c.SetRequest(c.Request().WithContext(ctx))
```

Child contexts never leak attributes into their parent or siblings (see `logger/context_test.go`).

**Never log** passwords, password hashes, tokens, session ids, full request or response bodies, or
connection strings (`DB_URL`, which contains the password). Prefer IDs over personal data such as
emails. When an infrastructure error might contain hosts or credentials, log it and return something
generic (see `readyz` in `internal/app/app.go`).

**Format:** `LOG_FORMAT=text` for development, `json` in containers and production (log aggregation).
`LOG_LEVEL=debug|info|warn|error`.

**In tests,** silence logs with `slog.New(slog.NewTextHandler(io.Discard, nil))` (see `pgtest`), or
write JSON into a buffer and decode the lines to assert attributes (see `logger/context_test.go`).

**Before the logger exists** (config errors in `main`), print to stderr. `main` already does this.
