package post

import "starter-app/internal/modules/post/internal/store"

type Service struct {
	q        *store.Queries
	identity Identity
}

func newService(q *store.Queries, id Identity) *Service {
	return &Service{q: q, identity: id}
}

func toPost(p store.Post, a Author) Post {
	return Post{ID: p.ID, Title: p.Title, Body: p.Body, Author: a, CreatedAt: p.CreatedAt}
}
