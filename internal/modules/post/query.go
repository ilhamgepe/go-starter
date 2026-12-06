package post

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5/pgtype"

	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/pagination"
	"starter-app/internal/platform/postgres"
)

// Get returns a single post with its author.
func (s *Service) Get(ctx context.Context, id int64) (Post, error) {
	p, err := s.q.GetPost(ctx, id)
	if err != nil {
		if postgres.IsNoRows(err) {
			return Post{}, errs.NotFound("post not found")
		}
		return Post{}, fmt.Errorf("post.Get: %w", err)
	}

	posts, err := s.withAuthors(ctx, []store.Post{p})
	if err != nil {
		return Post{}, fmt.Errorf("post.Get: %w", err)
	}
	return posts[0], nil
}

// ListInput is bound straight from the query string:
// ?limit=&cursor=&author_id=. Zero-valued filters are not applied.
// Clients must send the same filters on every page of one listing.
type ListInput struct {
	pagination.Request
	AuthorID int64 `query:"author_id"`
}

// List returns one page of posts, newest first, each with its author.
func (s *Service) List(ctx context.Context, in ListInput) (pagination.Page[Post], error) {
	var v errs.ValidationError
	if in.AuthorID < 0 {
		v.Add("author_id", "must be positive")
	}
	if err := v.Err(); err != nil {
		return pagination.Page[Post]{}, err
	}

	p, err := pagination.Parse[int64](in.Request)
	if err != nil {
		return pagination.Page[Post]{}, err
	}

	arg := store.ListPostsParams{
		AuthorID: pgtype.Int8{Int64: in.AuthorID, Valid: in.AuthorID > 0},
		Lim:      p.FetchLimit(),
	}
	if p.After != nil {
		arg.AfterCreatedAt = pgtype.Timestamptz{Time: p.After.CreatedAt, Valid: true}
		arg.AfterID = pgtype.Int8{Int64: p.After.ID, Valid: true}
	}

	rows, err := s.q.ListPosts(ctx, arg)
	if err != nil {
		return pagination.Page[Post]{}, fmt.Errorf("post.List: %w", err)
	}

	posts, err := s.withAuthors(ctx, rows)
	if err != nil {
		return pagination.Page[Post]{}, fmt.Errorf("post.List: %w", err)
	}
	return pagination.Build(posts, p.Limit, func(p Post) pagination.Cursor[int64] {
		return pagination.Cursor[int64]{CreatedAt: p.CreatedAt, ID: p.ID}
	}), nil
}

// withAuthors loads all authors in one call to identity (no N+1).
func (s *Service) withAuthors(ctx context.Context, rows []store.Post) ([]Post, error) {
	ids := make([]int64, 0, len(rows))
	seen := make(map[int64]bool, len(rows))
	for _, p := range rows {
		if !seen[p.AuthorID] {
			seen[p.AuthorID] = true
			ids = append(ids, p.AuthorID)
		}
	}

	users, err := s.identity.GetUsers(ctx, ids)
	if err != nil {
		return nil, fmt.Errorf("get authors: %w", err)
	}

	out := make([]Post, 0, len(rows))
	for _, p := range rows {
		a := Author{ID: p.AuthorID, Name: "[deleted user]"} // no FK: author may be gone
		if u, ok := users[p.AuthorID]; ok {
			a.Name = u.Name
		}
		out = append(out, toPost(p, a))
	}
	return out, nil
}
