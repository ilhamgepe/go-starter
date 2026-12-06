package post

import (
	"context"

	"starter-app/internal/modules/identity"
)

// Identity is what this module needs from the identity module.
// Declared here, on the consumer side, so post depends on behaviour rather
// than a concrete type, and tests can pass a fake.
type Identity interface {
	GetUser(ctx context.Context, id int64) (identity.User, error)
	GetUsers(ctx context.Context, ids []int64) (map[int64]identity.User, error)
}
