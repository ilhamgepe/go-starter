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
| File | `xxx_test.go` | `xxx_integration_test.go` |
| Needs | nothing | Postgres (`TEST_DB_URL`) |
| Dependencies | fakes for other modules (and the DB, if needed) | `pgtest.New(t)`: a fresh, migrated DB per test |
| Test here | validation, normalization, branching, error translation, cross-module logic | SQL: keyset pagination, unique indexes, constraints, transactions |
| Example | `post/create_test.go`, `identity/register_test.go` | `post/query_integration_test.go`, `identity/register_integration_test.go` |

Rule of thumb: when the SQL itself is what could be wrong, write an integration test. Do not build an
ever-growing fake database to avoid one.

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

Fake another module by implementing the interface the module declares in `deps.go`:

```go
type fakeIdentity struct{ users map[int64]identity.User }

func (f fakeIdentity) GetUser(_ context.Context, id int64) (identity.User, error) {
	u, ok := f.users[id]
	if !ok {
		return identity.User{}, errs.NotFound("user not found") // same error kind as the real one
	}
	return u, nil
}
```

When a unit test needs the store but not real SQL, embed `store.DBTX` and implement only the method
used (`create_test.go`'s `fakeDB` answers `QueryRow`). Any other call panics, which is what you want.

```go
svc := newService(store.New(&fakeDB{}), fakeIdentity{users: map[int64]identity.User{7: {ID: 7, Name: "Ada"}}})
```

## 4. Integration Tests

```go
func TestRegister_DB(t *testing.T) {
	pool := pgtest.New(t)   // own database, all migrations applied, dropped after the test
	ctx := t.Context()
	svc := newService(store.New(pool))

	u, err := svc.Register(ctx, RegisterInput{Name: "Ada", Email: "Ada@Example.com", Password: "s3cretpass"})
	if err != nil {
		t.Fatal(err)
	}

	t.Run("duplicate email in another case is a conflict", func(t *testing.T) {
		_, err := svc.Register(ctx, RegisterInput{Name: "Other", Email: "ADA@example.com", Password: "s3cretpass"})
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
(`identity/register_test.go`):

```go
valid := RegisterInput{Name: "Ada", Email: "ada@example.com", Password: "s3cretpass"}
tests := []struct {
	name       string
	mutate     func(*RegisterInput)
	wantFields []string // nil = valid
}{
	{"valid", func(*RegisterInput) {}, nil},
	{"blank name", func(in *RegisterInput) { in.Name = "   " }, []string{"name"}},
	{"name limit counts runes", func(in *RegisterInput) { in.Name = strings.Repeat("é", 100) }, nil},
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

**Test boundaries:** a value at the limit and one past it (72 and 73 password bytes, 100 and 101
runes), empty and whitespace-only input, and a side effect that must *not* happen
(`len(db.inserts) == 0` on a validation error).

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
