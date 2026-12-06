// Package post is an example module that depends on the identity module.
//
// It shows the rules for cross-module communication:
//   - post imports only identity's public package (never identity/internal/...).
//   - post declares the small interface it needs (deps.go); the composition
//     root (internal/app) passes identity's *Service, which satisfies it.
//   - post never queries the users table; it asks identity instead.
package post

import "time"

type Post struct {
	ID        int64     `json:"id"`
	Title     string    `json:"title"`
	Body      string    `json:"body"`
	Author    Author    `json:"author"`
	CreatedAt time.Time `json:"created_at"`
}

// Author is post's own view of a user: only what posts need to show.
type Author struct {
	ID   int64  `json:"id"`
	Name string `json:"name"`
}
