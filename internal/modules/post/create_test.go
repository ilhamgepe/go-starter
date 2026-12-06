package post

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"starter-app/internal/modules/identity"
	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/platform/errs"
)

// fakeIdentity stands in for the identity module: no database needed.
type fakeIdentity struct{ users map[int64]identity.User }

func (f fakeIdentity) GetUser(_ context.Context, id int64) (identity.User, error) {
	u, ok := f.users[id]
	if !ok {
		return identity.User{}, errs.NotFound("user not found")
	}
	return u, nil
}

func (f fakeIdentity) GetUsers(_ context.Context, ids []int64) (map[int64]identity.User, error) {
	out := map[int64]identity.User{}
	for _, id := range ids {
		if u, ok := f.users[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

// fakeDB stands in for postgres underneath *store.Queries. It only answers
// QueryRow (enough for CreatePost); Exec and Query panic if called.
type fakeDB struct {
	store.DBTX
	inserts [][]any
}

func (f *fakeDB) QueryRow(_ context.Context, _ string, args ...any) pgx.Row {
	f.inserts = append(f.inserts, args)
	// Columns of posts: id, author_id, title, body, created_at, updated_at.
	return fakeRow{int64(1), args[0], args[1], args[2], time.Time{}, time.Time{}}
}

type fakeRow []any

func (r fakeRow) Scan(dest ...any) error {
	for i, d := range dest {
		reflect.ValueOf(d).Elem().Set(reflect.ValueOf(r[i]))
	}
	return nil
}

func newTestService() (*Service, *fakeDB) {
	db := &fakeDB{}
	id := fakeIdentity{users: map[int64]identity.User{7: {ID: 7, Name: "Ada"}}}
	return newService(store.New(db), id), db
}

func TestCreate_UnknownAuthorIsValidationError(t *testing.T) {
	svc, db := newTestService()

	_, err := svc.Create(context.Background(), CreateInput{AuthorID: 99, Title: "", Body: "hi"})

	v, ok := errors.AsType[*errs.ValidationError](err)
	if !ok {
		t.Fatalf("want ValidationError, got %v", err)
	}
	if !v.Has("author_id") || !v.Has("title") {
		t.Fatalf("fields = %v", v.Fields)
	}
	if len(db.inserts) != 0 {
		t.Fatal("must not insert on validation error")
	}
}

func TestCreate_OK(t *testing.T) {
	svc, _ := newTestService()

	p, err := svc.Create(context.Background(), CreateInput{AuthorID: 7, Title: " Hello ", Body: "world"})
	if err != nil {
		t.Fatal(err)
	}
	if p.Author.Name != "Ada" || p.Title != "Hello" {
		t.Fatalf("post = %+v", p)
	}
}
