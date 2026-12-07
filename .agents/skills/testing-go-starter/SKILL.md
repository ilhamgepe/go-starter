---
name: testing-go-starter
description: Writes tests for go-starter, covering unit tests with fakes (no database), integration tests against real Postgres with pgtest.New, the table-driven style, asserting error kinds and validation fields, and which make target runs what. Use when adding or changing tests, testing a new use case, query or endpoint, or when tests are skipped or failing.
---

# Testing go-starter

Tests use the stdlib `testing` package only (no testify). Test files sit next to the code, in the same
package (`package post`), so they can call unexported constructors such as `newService`.

## 1. Two Kinds of Tests

| | Unit | Integration |
| --- | --- | --- |
| File | `service_test.go` | `service_integration_test.go` |
| Needs | nothing | Postgres (`TEST_DB_URL`) |
| Dependencies | fakes for other modules, `store.New(nil)` for the DB | `pgtest.New(t)`: a fresh, migrated DB per test |
| Test here | validation, normalization, branching, error translation, cross-module logic | SQL: keyset pagination, unique indexes, constraints, transactions |
| Example | `post/service_test.go`, `user/service_test.go` | `post/service_integration_test.go`, `user/service_integration_test.go` |

The test files mirror the code: one pair per module. A use case in its own file (`transfer.go`) gets
its own pair (`transfer_test.go`, `transfer_integration_test.go`).

Rule of thumb: when the SQL itself is what could be wrong, write an integration test. Do not build an
ever-growing fake database to avoid one.

`internal/app/app_integration_test.go` is the one end-to-end test: it boots `httpx.New` plus
`app.Register` on a `pgtest` database and drives the API over HTTP. Extend it when you add a module or
route, with one happy path and the error cases whose status or shape matters to clients.

## 2. Commands

```sh
make test-unit                       # go test -race ./...  (integration tests are skipped)
make up && make test                 # sets TEST_DB_URL from DB_URL, runs everything
go test ./internal/modules/post -run TestCreate -v
TEST_DB_URL="$DB_URL" go test ./internal/modules/post -run TestList
```

When `TEST_DB_URL` is unset, `pgtest.New` calls `t.Skip`, so a "passing" run may have skipped every DB
test. Use `-v` to check. CI runs a Postgres service with `-race`, so integration tests do run there.

## 3. Unit Tests with Fakes

Fake another module by implementing the interface the module declares in `module.go`:

```go
type fakeUsers map[int64]user.User

func (f fakeUsers) Get(_ context.Context, id int64) (user.User, error) {
	u, ok := f[id]
	if !ok {
		return user.User{}, errs.NotFound("user not found") // same error kind as the real one
	}
	return u, nil
}
```

Unit tests have **no database**: build the service with `store.New(nil)`. Any query panics, so a test
that passes also proves invalid input never reached the database. Do not write a fake database: when
a test needs rows, it is an integration test.

```go
func newTestService(users Users) *Service {
	return newService(store.New(nil), users)
}

_, err := newTestService(fakeUsers{7: {ID: 7, Name: "Ada"}}).Create(t.Context(), CreateInput{AuthorID: 99})
```

A dependency that fails gets its own small fake (`brokenUsers` in `post/service_test.go`), so you can
check the failure becomes a 500 (`errs.KindInternal`) and not a validation error.

## 4. Integration Tests

```go
func TestUser_DB(t *testing.T) {
	pool := pgtest.New(t)   // own database, all migrations applied, dropped after the test
	ctx := t.Context()
	svc := newService(store.New(pool))

	u, err := svc.Create(ctx, CreateInput{Name: "Ada", Email: "Ada@Example.com"})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("duplicate email in another case is a conflict", func(t *testing.T) {
		_, err := svc.Create(ctx, CreateInput{Name: "Other", Email: "ADA@example.com"})
		if !errs.IsKind(err, errs.KindConflict) {
			t.Fatalf("err = %v, want KindConflict", err)
		}
	})
}
```

- Each `pgtest.New` gets its own database, so tests can run in parallel and never clean up rows by hand.
- Seed data through the service (or `pool.Exec` for things the API cannot do, such as backdating
  `created_at`).
- Use the ids that inserts return. Never hardcode `1`.
- Pagination tests: give rows duplicate `created_at` values, walk all pages with a small limit, compare
  the full id sequence, and guard the loop (`for range 10`) so a broken cursor cannot hang the test.
- The role in `TEST_DB_URL` needs `CREATE DATABASE` (the docker-compose user has it).

## 5. Style

**Table-driven tests** use a valid base, one mutation per case, and expected outcomes as data
(`user/service_test.go`):

```go
valid := CreateInput{Name: "Ada", Email: "ada@example.com"}
tests := []struct {
	name       string
	mutate     func(*CreateInput)
	wantFields []string // nil = valid
}{
	{"valid", func(*CreateInput) {}, nil},
	{"blank name", func(in *CreateInput) { in.Name = "   " }, []string{"name"}},
	{"name limit counts runes", func(in *CreateInput) { in.Name = strings.Repeat("é", 100) }, nil},
}
for _, tt := range tests {
	t.Run(tt.name, func(t *testing.T) { /* ... */ })
}
```

**Assert behavior, not wording:**

```go
v, ok := errors.AsType[*errs.ValidationError](err)  // which fields failed
if !ok || !v.Has("author_id") { ... }

if !errs.IsKind(err, errs.KindNotFound) { ... }       // which kind
```

Compare messages only where the message is the contract, as in `httpx/errorhandler_test.go`.

**Test boundaries:** a value at the limit and one past it (200 and 201 title runes, 100 and 101
name runes), empty and whitespace-only input, and a side effect that must *not* happen
(a validation error must never reach `store.New(nil)`).

**Helpers:** use `t.Context()` for contexts, `t.Setenv`, `t.Chdir(t.TempDir())` for config tests, and
`t.Helper()` in helpers. Use `t.Fatalf` with got/want: `"status = %d, want %d"`.

## 6. What to Cover per Endpoint

- Invalid input: the expected fields fail, and nothing is written.
- Not found or conflict: the right `errs.Kind`.
- A dependency failing (the other module returns a non-kind error): the error is wrapped as a 500,
  not swallowed.
- Happy path: the returned value, and the persisted state (integration).
- List endpoints: the pagination walk (integration).

How errors become HTTP status codes is covered once in `httpx/errorhandler_test.go`. Module tests assert
`errs` kinds, not status codes. Do not re-test Echo, sqlc or pgx themselves.
