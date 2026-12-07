package user

import (
	"testing"

	"starter-app/internal/modules/user/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/pagination"
	"starter-app/internal/platform/postgres/pgtest"
)

// Runs against real Postgres: the unique index on lower(email) and the
// queries are what fakes cannot check.
func TestService_DB(t *testing.T) {
	pool := pgtest.New(t)
	ctx := t.Context()
	svc := newService(store.New(pool))

	u, err := svc.Create(ctx, CreateInput{Name: "Ada", Email: "Ada@Example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "ada@example.com" {
		t.Fatalf("email = %q, want it lowercased", u.Email)
	}

	t.Run("duplicate email in another case is a conflict", func(t *testing.T) {
		_, err := svc.Create(ctx, CreateInput{Name: "Other", Email: "ADA@example.com"})
		if !errs.IsKind(err, errs.KindConflict) {
			t.Fatalf("err = %v, want KindConflict", err)
		}
	})

	t.Run("Get and GetMany read it back", func(t *testing.T) {
		got, err := svc.Get(ctx, u.ID)
		if err != nil || got.ID != u.ID {
			t.Fatalf("Get = %+v, %v", got, err)
		}
		if _, err := svc.Get(ctx, u.ID+1000); !errs.IsKind(err, errs.KindNotFound) {
			t.Fatalf("Get(missing) err = %v, want KindNotFound", err)
		}
		m, err := svc.GetMany(ctx, []int64{u.ID, u.ID + 1000})
		if err != nil || len(m) != 1 || m[u.ID].Name != "Ada" {
			t.Fatalf("GetMany = %v, %v", m, err)
		}
	})

	t.Run("List pages through users", func(t *testing.T) {
		if _, err := svc.Create(ctx, CreateInput{Name: "Linus", Email: "linus@example.com"}); err != nil {
			t.Fatal(err)
		}
		first, err := svc.List(ctx, pagination.Request{Limit: 1})
		if err != nil {
			t.Fatal(err)
		}
		if len(first.Items) != 1 || !first.HasMore {
			t.Fatalf("first page = %+v", first)
		}
		second, err := svc.List(ctx, pagination.Request{Limit: 1, Cursor: first.NextCursor})
		if err != nil {
			t.Fatal(err)
		}
		if len(second.Items) != 1 || second.HasMore || second.Items[0].ID == first.Items[0].ID {
			t.Fatalf("second page = %+v", second)
		}
	})
}
