// Package identity owns users and (later) authentication.
//
// Public API for other modules = exported types in this file plus the exported
// methods of *Service (see user.go). Everything else, including the database
// layer in internal/store, is private to this module.
package identity

import "time"

// User is the public representation of a user. It never contains secrets.
type User struct {
	ID        int64     `json:"id"`
	Name      string    `json:"name"`
	Email     string    `json:"email"`
	CreatedAt time.Time `json:"created_at"`
}
