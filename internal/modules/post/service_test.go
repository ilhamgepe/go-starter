package post

import (
	"context"
	"errors"
	"maps"
	"slices"
	"strings"
	"testing"

	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/modules/user"
	"starter-app/internal/platform/errs"
)

// Unit tests: no database. They cover what the service decides on its own
// (validation, translating the user module's errors). What depends on SQL is
// in service_integration_test.go.

// fakeUsers stands in for the user module.
type fakeUsers map[int64]user.User

func (f fakeUsers) Get(_ context.Context, id int64) (user.User, error) {
	u, ok := f[id]
	if !ok {
		return user.User{}, errs.NotFound("user not found") // same kind as the real module
	}
	return u, nil
}

func (f fakeUsers) GetMany(_ context.Context, ids []int64) (map[int64]user.User, error) {
	out := map[int64]user.User{}
	for _, id := range ids {
		if u, ok := f[id]; ok {
			out[id] = u
		}
	}
	return out, nil
}

// brokenUsers is a user module that is down.
type brokenUsers struct{}

func (brokenUsers) Get(context.Context, int64) (user.User, error) {
	return user.User{}, errors.New("connection refused")
}

func (brokenUsers) GetMany(context.Context, []int64) (map[int64]user.User, error) {
	return nil, errors.New("connection refused")
}

// newTestService has no database: store.New(nil) panics on any query, so a
// test that passes also proves invalid input never reached the database.
func newTestService(users Users) *Service {
	return newService(store.New(nil), users)
}

func TestCreate_RejectsBadInput(t *testing.T) {
	ada := fakeUsers{7: {ID: 7, Name: "Ada"}}

	tests := []struct {
		name       string
		in         CreateInput
		wantFields []string
	}{
		{"unknown author", CreateInput{AuthorID: 99, Title: "t", Body: "b"}, []string{"author_id"}},
		{"missing author", CreateInput{Title: "t", Body: "b"}, []string{"author_id"}},
		{"blank title and body", CreateInput{AuthorID: 7, Title: "  ", Body: ""}, []string{"body", "title"}},
		{"title too long", CreateInput{AuthorID: 7, Title: strings.Repeat("é", 201), Body: "b"}, []string{"title"}},
		{"everything wrong at once", CreateInput{AuthorID: 99}, []string{"author_id", "body", "title"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newTestService(ada).Create(t.Context(), tt.in)

			v, ok := errors.AsType[*errs.ValidationError](err)
			if !ok {
				t.Fatalf("want *errs.ValidationError, got %v", err)
			}
			if got := slices.Sorted(maps.Keys(v.Fields)); !slices.Equal(got, tt.wantFields) {
				t.Fatalf("fields = %v, want %v", got, tt.wantFields)
			}
		})
	}
}

// A failing user module is our problem, not the client's: it must become a
// 500 (KindInternal), not a validation error.
func TestCreate_UserModuleDownIsInternal(t *testing.T) {
	_, err := newTestService(brokenUsers{}).Create(t.Context(), CreateInput{AuthorID: 7, Title: "t", Body: "b"})

	if err == nil || errs.KindOf(err) != errs.KindInternal {
		t.Fatalf("err = %v, want an internal error", err)
	}
	if _, ok := errors.AsType[*errs.ValidationError](err); ok {
		t.Fatalf("err = %v, must not be a validation error", err)
	}
}

func TestUpdate_RejectsBadInput(t *testing.T) {
	tests := []struct {
		name       string
		in         UpdateInput
		wantFields []string // nil: expect errs.KindInvalid instead
	}{
		{"nothing to update", UpdateInput{}, nil},
		{"blank title", UpdateInput{Title: new("   ")}, []string{"title"}},
		{"title too long", UpdateInput{Title: new(strings.Repeat("a", 201))}, []string{"title"}},
		{"blank body", UpdateInput{Body: new("")}, []string{"body"}},
		{"both blank", UpdateInput{Title: new(""), Body: new(" ")}, []string{"body", "title"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			_, err := newTestService(fakeUsers{}).Update(t.Context(), 1, tt.in)

			if tt.wantFields == nil {
				if !errs.IsKind(err, errs.KindInvalid) {
					t.Fatalf("err = %v, want KindInvalid", err)
				}
				return
			}
			v, ok := errors.AsType[*errs.ValidationError](err)
			if !ok {
				t.Fatalf("want *errs.ValidationError, got %v", err)
			}
			if got := slices.Sorted(maps.Keys(v.Fields)); !slices.Equal(got, tt.wantFields) {
				t.Fatalf("fields = %v, want %v", got, tt.wantFields)
			}
		})
	}
}
