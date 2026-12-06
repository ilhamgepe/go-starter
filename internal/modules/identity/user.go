package identity

import (
	"context"
	"fmt"

	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/postgres"
)

// GetUser returns a user by id, or an errs.KindNotFound error.
func (s *Service) GetUser(ctx context.Context, id int64) (User, error) {
	u, err := s.q.GetUserByID(ctx, id)
	if err != nil {
		if postgres.IsNoRows(err) {
			return User{}, errs.NotFound("user not found")
		}
		return User{}, fmt.Errorf("identity.GetUser: %w", err)
	}
	return toUser(u), nil
}

// GetUsers returns the users with the given ids, keyed by id. Unknown ids are
// simply absent from the map. Use it to avoid N+1 lookups.
func (s *Service) GetUsers(ctx context.Context, ids []int64) (map[int64]User, error) {
	out := make(map[int64]User, len(ids))
	if len(ids) == 0 {
		return out, nil
	}
	rows, err := s.q.ListUsersByIDs(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("identity.GetUsers: %w", err)
	}
	for _, u := range rows {
		out[u.ID] = toUser(u)
	}
	return out, nil
}
