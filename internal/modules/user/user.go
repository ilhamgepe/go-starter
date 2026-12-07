// Package user is a small example module: it owns the users table and offers
// create, get and list over HTTP, plus GetMany for other modules (see post).
//
// It has no passwords, sessions or login. Add authentication the way your
// project needs it: as its own module, or by extending this one.
//
// Files: user.go (this doc + public types), module.go (dependencies and
// routes), service.go (business logic), handler.go (HTTP). The post package
// doc explains each role in more detail.
package user

import "time"

// User is the public representation of a user, in Go calls and in JSON.
type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}
