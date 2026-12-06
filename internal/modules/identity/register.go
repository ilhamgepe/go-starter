package identity

import (
	"context"
	"fmt"
	"log/slog"
	"net/mail"
	"strings"
	"unicode/utf8"

	"golang.org/x/crypto/bcrypt"

	"starter-app/internal/modules/identity/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/postgres"
)

type RegisterInput struct {
	Name     string
	Email    string
	Password string
}

func (in *RegisterInput) normalize() {
	in.Name = strings.TrimSpace(in.Name)
	in.Email = strings.ToLower(strings.TrimSpace(in.Email))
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

	switch n := len(in.Password); {
	case n == 0:
		v.Add("password", "is required")
	case n < 8:
		v.Add("password", "must be at least 8 characters")
	case n > 72: // bcrypt limit
		v.Add("password", "must be at most 72 bytes")
	}

	return v.Err()
}

// Register creates a new user account.
func (s *Service) Register(ctx context.Context, in RegisterInput) (User, error) {
	in.normalize()
	if err := in.validate(); err != nil {
		return User{}, err
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(in.Password), bcrypt.DefaultCost)
	if err != nil {
		return User{}, fmt.Errorf("identity.Register: hash password: %w", err)
	}

	u, err := s.q.CreateUser(ctx, store.CreateUserParams{
		Name:         in.Name,
		Email:        in.Email,
		PasswordHash: string(hash),
	})
	if err != nil {
		if postgres.IsUniqueViolation(err) {
			return User{}, errs.Conflict("email is already registered")
		}
		return User{}, fmt.Errorf("identity.Register: create user: %w", err)
	}

	slog.InfoContext(ctx, "user registered", "user_id", u.ID)
	return toUser(u), nil
}
