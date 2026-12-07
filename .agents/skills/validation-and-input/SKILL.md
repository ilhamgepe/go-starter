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
// handler.go: unexported DTO, json tags = the API contract
type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

// register.go: service input, no tags
type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

u, err := h.svc.Register(c.Request().Context(), RegisterInput(req)) // conversion: same fields
```

- JSON names are snake_case (`author_id`), and `ValidationError` uses the same names, so the client
  can map errors back to its form fields.
- **Never bind into a `store.*` type or a public response type.** Accept only fields the client may set.
  Server-owned fields (`id`, `created_at`, `password_hash`) never come from a request.
  (`author_id` in `createRequest` is a stopgap until authentication exists. Then it comes from the
  logged-in user.)
- For `PATCH` partial updates, use pointer fields (`*string`) so that "missing" (nil) differs from
  "set to empty". The repo has none yet.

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

The pattern from `identity/register.go`:

```go
func (in *RegisterInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
	// Password is NOT trimmed: spaces are part of it.
}

func (in RegisterInput) validate() error {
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

func (s *Service) Register(ctx context.Context, in RegisterInput) (User, error) {
	in.normalize()
	if err := in.validate(); err != nil {
		return User{}, err
	}
	// ...
}
```

For a small use case, inline the same steps in the method (see `post/create.go`).

Rules:

- **Report every problem at once.** Do not return after the first one.
- **At most one message per field:** use `switch` cases or `else if`, so `name` does not get both
  "is required" and "must be at least ...".
- **Messages** are lowercase phrases without the field name: `"is required"`,
  `"must be at most 200 characters"`, `"must be a valid email address"`, `"must be positive"`.
  Use `v.Addf` for formatted messages.
- **Count characters with `utf8.RuneCountInString`** for user-visible limits. Use `len` only for byte
  limits (bcrypt accepts at most 72 bytes).
- Normalize what has a canonical form (trim, lowercase emails) **before** validating and storing. The
  DB backs this with `UNIQUE (lower(email))`.
- **Always `return v.Err()`,** never `&v`. `Err()` returns a nil `error` when there are no problems.
- Use `v.Has("field")` to skip further checks on a field that already failed.

## 5. Validation That Needs I/O

Do the cheap checks first. Do the lookup only when the field itself is valid, and add its outcome
to the **same** `ValidationError` (from `post/create.go`):

```go
var author Author
if in.AuthorID <= 0 {
	v.Add("author_id", "is required")
} else {
	u, err := s.identity.GetUser(ctx, in.AuthorID)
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
`postgres.IsUniqueViolation(err)` into `errs.Conflict(...)` (409). See `identity/register.go`.

## 6. Testing Validation

Write a table-driven unit test with a valid base input, a `mutate` function per case, and the expected
**set of failing fields**. Do not compare message strings. See `identity/register_test.go` and
`testing-go-starter`.
