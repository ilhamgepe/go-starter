---
name: validation-and-input
description: Shows how go-starter reads request input (c.Bind, httpx.PathID, query structs) and validates it in the service with normalize/validate and errs.ValidationError. Use when defining request or input structs, binding JSON, path or query params, writing validation rules or messages, or validating something that needs a database lookup.
---

# Validation and Input

## 1. The Flow

```
handler: httpx.BindValid(c, &req)  →  XxxInput(req)  →  service: normalize → business rules → work
```

Validation has two layers that produce the **same** `errs.ValidationError`, which `httpx.ErrorHandler`
turns into a 422 response with `fields`. The client cannot tell which layer rejected the input.

| Layer | Holds | How |
| --- | --- | --- |
| **Handler** | Cheap shape rules: required, length, format | `validate` tags on the request struct, checked by `httpx.BindValid` |
| **Service** | Business rules and anything that needs I/O (lookups, state, cross-field logic) | `errs.ValidationError` collected by hand (sections 4 and 5) |

Trade-offs to know: a request that fails the tags is rejected *before* the service runs, so business
errors only show up once the shape errors are fixed. Non-HTTP callers of the service skip the tag rules,
so the DB constraints stay as the last line of defence.

### Tags (handler)

```go
type createRequest struct {
	Name  string `json:"name" validate:"notblank,max=100"`
	Email string `json:"email" validate:"notblank,email"`
}
```

- Field names in errors come from the `json` tag (`author_id`), so they match the request body.
- Use **`notblank`**, not `required`, for strings: the service trims *after* validation, so `"   "` must
  already be rejected here. `max`/`min` on strings count runes (characters), not bytes.
- PATCH pointer fields: `validate:"omitempty,notblank,max=200"` (nil = keep, so skip the rules).
- Tag messages are mapped in `httpx/validate.go` (`message`): required/size/range (worded per kind: characters,
  items or value), `oneof`, field comparisons (`eqfield`...), and common formats (email, url, uuid, ip, e164,
  datetime...). A tag without a case falls back to `is invalid`, so add one when you use a new tag.
- Nested and `dive`-d fields are keyed by their full path (`lines[1].qty`, `contact.phone`).
- Tags are for shape only. Do not encode business rules, uniqueness or lookups in tags.

## 2. Request and Input Structs

```go
// user/handler.go: unexported DTO, json tags = the API contract, validate tags = shape rules
type createRequest struct {
	Name  string `json:"name" validate:"notblank,max=100"`
	Email string `json:"email" validate:"notblank,email"`
}

// user/service.go: service input, no tags
type CreateInput struct {
	Name  string
	Email string
}

u, err := h.svc.Create(c.Request().Context(), CreateInput(req)) // conversion: same fields
```

- JSON names are snake_case (`author_id`), and `ValidationError` uses the same names, so the client
  can map errors back to its form fields.
- **Never bind into a `store.*` type or a public response type.** Accept only fields the client may set.
  Server-owned fields (`id`, `created_at`, `updated_at`) never come from a request.
  (`author_id` in `post.createRequest` is there because the starter ships without authentication.
  A project that adds auth takes it from the authenticated user instead.)
- For `PATCH` partial updates, use pointer fields (`*string`) so that "missing" (nil, keep the current
  value) differs from "set to empty" (validated). See `Update` in `post/service.go` and `post.updateRequest`:

```go
type UpdateInput struct {
	Title *string
	Body  *string
}

if in.Title == nil && in.Body == nil {
	return Post{}, errs.Invalid("nothing to update: set title and/or body") // 400
}
var v errs.ValidationError
if in.Title != nil {
	in.Title = new(strings.TrimSpace(*in.Title)) // normalize through the pointer
	checkTitle(&v, *in.Title)                    // same rule as Create
}
```

  The SQL keeps unset fields with `COALESCE(sqlc.narg(title), title)` (see `database-and-sqlc`).

## 3. Binding

| Input | How |
| --- | --- |
| JSON body | `httpx.BindValid(c, &req)` with `json` + `validate` tags (plain `c.Bind` when there is nothing to validate) |
| Path id | `id, err := httpx.PathID(c, "id")`: a positive `int64`, otherwise a 404 |
| Query string | A struct with `query:"..."` tags, then `c.Bind(&in)` on a GET |

- `c.Bind` binds path params, then query params **only on GET, DELETE and HEAD**, then the body. On a
  POST, query params are not bound.
- Return a bind error as is. It is an echo 400 (`bad_request`).
- Bodies are limited to 1 MiB (`middleware.BodyLimit` in `httpx.New`). Larger requests get a 413.
- List endpoints embed `pagination.Request` in their query struct (see `cursor-pagination`):

```go
type ListInput struct {
	pagination.Request
	AuthorID int64 `query:"author_id"` // 0 = filter not applied
}
```

## 4. Normalize, Then Validate (service)

Shape rules are already checked by the handler tags. The service normalizes what has a canonical form and
then applies the rules the tags cannot express. `Create` in `user/service.go` only normalizes:

```go
func (in *CreateInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}
```

A business rule is collected by hand into the same error type the tags produce (see section 5 and
`Create` in `post/service.go`). When a rule is shared by several use cases, put it in a small helper
that takes `*errs.ValidationError`.

Rules:

- **Report every problem at once.** Do not return after the first one.
- **At most one message per field:** use `switch` cases or `else if`, so `name` does not get both
  "is required" and "must be at least ...".
- **Messages** are lowercase phrases without the field name: `"is required"`,
  `"must be at most 200 characters"`, `"must be a valid email address"`, `"must be positive"`.
  Use `v.Addf` for formatted messages.
- **Count characters with `utf8.RuneCountInString`** for user-visible limits. Use `len` only for byte
  limits (for example, a password hash function that accepts at most 72 bytes).
- Normalize what has a canonical form (trim, lowercase emails) **before** storing. The
  DB backs this with `UNIQUE (lower(email))`.
- **Always `return v.Err()`,** never `&v`. `Err()` returns a nil `error` when there are no problems.
- Use `v.Has("field")` to skip further checks on a field that already failed.

## 5. Validation That Needs I/O

Do the cheap checks first. Do the lookup only when the field itself is valid, and add its outcome
to the **same** `ValidationError` (from `Create` in `post/service.go`):

```go
var author Author
if in.AuthorID <= 0 {
	v.Add("author_id", "is required")
} else {
	u, err := s.users.Get(ctx, in.AuthorID)
	switch {
	case errs.IsKind(err, errs.KindNotFound):
		v.Add("author_id", "user does not exist")
	case err != nil:
		return Post{}, fmt.Errorf("post.Create: get author: %w", err) // real failure: 500
	default:
		author = Author{ID: u.ID, Name: u.Name}
	}
}
if err := v.Err(); err != nil {
	return Post{}, err
}
```

**Uniqueness is not pre-checked** with a SELECT, because that would race. Insert, and turn
`postgres.IsUniqueViolation(err)` into `errs.Conflict(...)` (409). See `Create` in `user/service.go`.

## 6. Testing Validation

Write a table-driven unit test with a valid base input, a `mutate` function per case, and the expected
**set of failing fields**. Do not compare message strings.

- **Tags:** test through the handler with a nil service (`user/handler_test.go`, `post/handler_test.go`):
  a pass also proves bad input never reaches the service. The tag-to-message mapping is tested in
  `httpx/validate_test.go`.
- **Business rules:** test the service with fakes (`post/service_test.go`) and see `testing-go-starter`.
