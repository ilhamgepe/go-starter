package identity

import (
	"testing"

	"starter-app/internal/modules/identity/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/postgres/pgtest"
)

func TestRegister_DB(t *testing.T) {
	pool := pgtest.New(t)
	ctx := t.Context()
	svc := newService(store.New(pool))

	u, err := svc.Register(ctx, RegisterInput{Name: "Ada", Email: "Ada@Example.com", Password: "s3cretpass"})
	if err != nil {
		t.Fatal(err)
	}
	if u.Email != "ada@example.com" {
		t.Fatalf("email = %q, want it lowercased", u.Email)
	}

	t.Run("duplicate email in another case is a conflict", func(t *testing.T) {
		_, err := svc.Register(ctx, RegisterInput{Name: "Other", Email: "ADA@example.com", Password: "s3cretpass"})
		if !errs.IsKind(err, errs.KindConflict) {
			t.Fatalf("err = %v, want KindConflict", err)
		}
	})

	t.Run("GetUser and GetUsers read it back", func(t *testing.T) {
		got, err := svc.GetUser(ctx, u.ID)
		if err != nil || got.ID != u.ID {
			t.Fatalf("GetUser = %+v, %v", got, err)
		}
		if _, err := svc.GetUser(ctx, u.ID+1000); !errs.IsKind(err, errs.KindNotFound) {
			t.Fatalf("GetUser(missing) err = %v, want KindNotFound", err)
		}
		m, err := svc.GetUsers(ctx, []int64{u.ID, u.ID + 1000})
		if err != nil || len(m) != 1 || m[u.ID].Name != "Ada" {
			t.Fatalf("GetUsers = %v, %v", m, err)
		}
	})
}
