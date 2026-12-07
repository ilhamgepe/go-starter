---
name: validation-and-input
description: Shows how go-starter reads request input (c.Bind, httpx.PathID, query structs) and validates it in the service with normalize/validate and errs.ValidationError. Use when defining request or input structs, binding JSON, path or query params, writing validation rules or messages, or validating something that needs a database lookup.
---

# Validation and Input

## 1. The Flow

```
handler: c.Bind(&req)  →  XxxInput(req)  →  service: normalize → validate → work
```

- The **handler** only binds. It holds no rules.
- The **service** validates, so every caller (HTTP, a future job, another module) gets the same rules.
- Validation errors are collected in an `errs.ValidationError`, which `httpx.ErrorHandler` turns into a
  422 response with `fields`.

## 2. Request and Input Structs

```go
// user/handler.go: unexported DTO, json tags = the API contract
type createRequest struct {
	Name  string `json:"name"`
	Email string `json:"email"`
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
| JSON body | `c.Bind(&req)` with `json` tags |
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

## 4. Normalize, Then Validate

The pattern from `Create` in `user/service.go`:

```go
func (in *CreateInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
}

func (in CreateInput) validate() error {
	var v errs.ValidationError

	switch n := utf8.RuneCountInString(in.Name); {
	case n == 0:
		v.Add("name", "is required")
	case n > 100:
		v.Add("name", "must be at most 100 characters")
	}

	if in.Email == "" {
		v.Add("email", "is required")
	} else if addr, err := mail.ParseAddress(in.Email); err != nil || addr.Address != in.Email {
		v.Add("email", "must be a valid email address")
	}

	return v.Err()
}

func (s *Service) Create(ctx context.Context, in CreateInput) (User, error) {
	in.normalize()
	if err := in.validate(); err != nil {
		return User{}, err
	}
	// ...
}
```

For a small use case, inline the same steps in the method (see `Create` in `post/service.go`). Field rules that
two use cases share go in small helpers (`checkTitle`, `checkBody` in `post/service.go`).

Rules:

- **Report every problem at once.** Do not return after the first one.
- **At most one message per field:** use `switch` cases or `else if`, so `name` does not get both
  "is required" and "must be at least ...".
- **Messages** are lowercase phrases without the field name: `"is required"`,
  `"must be at most 200 characters"`, `"must be a valid email address"`, `"must be positive"`.
  Use `v.Addf` for formatted messages.
- **Count characters with `utf8.RuneCountInString`** for user-visible limits. Use `len` only for byte
  limits (for example, a password hash function that accepts at most 72 bytes).
- Normalize what has a canonical form (trim, lowercase emails) **before** validating and storing. The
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
**set of failing fields**. Do not compare message strings. See `user/service_test.go` and
`testing-go-starter`.
