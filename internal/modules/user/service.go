package user

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"starter-app/internal/modules/user/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/pagination"
	"starter-app/internal/platform/postgres"
)

// Service holds the business logic of users: plain CRUD lives in this file.
// A use case with real complexity of its own gets its own file named after it.
type Service struct {
	q *store.Queries
}

func newService(q *store.Queries) *Service {
	return &Service{q: q}
}

// CreateInput is the input of Create.
type CreateInput struct {
	Name  string
	Email string
}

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

// Create adds a user. The email must not be in use yet (case-insensitive).
func (s *Service) Create(ctx context.Context, in CreateInput) (User, error) {
	in.normalize()
	if err := in.validate(); err != nil {
		return User{}, err
	}

	u, err := s.q.CreateUser(ctx, store.CreateUserParams{Name: in.Name, Email: in.Email})
	if err != nil {
		if postgres.IsUniqueViolation(err) {
			return User{}, errs.Conflict("email is already in use")
		}
		return User{}, fmt.Errorf("user.Create: insert: %w", err)
	}

	slog.InfoContext(ctx, "user created", "user_id", u.ID)
	return toUser(u), nil
}

// Get returns a user by id, or an errs.KindNotFound error.
func (s *Service) Get(ctx context.Context, id int64) (User, error) {
	u, err := s.q.GetUser(ctx, id)
	if err != nil {
		if postgres.IsNoRows(err) {
			return User{}, errs.NotFound("user not found")
		}
		return User{}, fmt.Errorf("user.Get: %w", err)
	}
	return toUser(u), nil
}

// GetMany returns the users with the given ids, keyed by id. Unknown ids are
// simply absent from the map. Other modules use it to avoid N+1 lookups.
func (s *Service) GetMany(ctx context.Context, ids []int64) (map[int64]User, error) {
	out := make(map[int64]User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListUsersByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("user.GetMany: %w", err)
	}
	for _, u := range rows {
		out[u.ID] = toUser(u)
	}
	return out, nil
}

// List returns one page of users, newest first. The request is bound straight
// from the query string: ?limit=&cursor=.
func (s *Service) List(ctx context.Context, in pagination.Request) (pagination.Page[User], error) {
	p, err := pagination.Parse[int64](in)
	if err != nil {
		return pagination.Page[User]{}, err
	}

	arg := store.ListUsersParams{Lim: p.FetchLimit()}
	if p.After != nil {
		arg.AfterCreatedAt = pgtype.Timestamptz{Time: p.After.CreatedAt, Valid: true}
		arg.AfterID = pgtype.Int8{Int64: p.After.ID, Valid: true}
	}

	rows, err := s.q.ListUsers(ctx, arg)
	if err != nil {
		return pagination.Page[User]{}, fmt.Errorf("user.List: %w", err)
	}

	users := make([]User, 0, len(rows))
	for _, u := range rows {
		users = append(users, toUser(u))
	}
	return pagination.Build(users, p.Limit, func(u User) pagination.Cursor[int64] {
		return pagination.Cursor[int64]{CreatedAt: u.CreatedAt, ID: u.ID}
	}), nil
}

// toUser maps the database row to the public type. store.User never leaves
// this module.
func toUser(u store.User) User {
	return User{ID: u.ID, Name: u.Name, Email: u.Email, CreatedAt: u.CreatedAt}
}
