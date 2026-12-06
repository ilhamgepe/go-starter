package identity

import "starter-app/internal/modules/identity/internal/store"

// Service holds the module's business logic. Its methods are split per use
// case across files (register.go, user.go, later login.go, ...).
type Service struct {
	q *store.Queries
}

func newService(q *store.Queries) *Service {
	return &Service{q: q}
}

func toUser(u store.User) User {
	return User{ID: u.ID, Name: u.Name, Email: u.Email, CreatedAt: u.CreatedAt}
}
