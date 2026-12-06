package post

import (
	"context"
	"fmt"
	"strings"
	"unicode/utf8"

	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/platform/errs"
)

type CreateInput struct {
	AuthorID int64
	Title    string
	Body     string
}

// Create publishes a new post. The author must exist in the identity module.
func (s *Service) Create(ctx context.Context, in CreateInput) (Post, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)

	var v errs.ValidationError
	if in.Title == "" {
		v.Add("title", "is required")
	} else if utf8.RuneCountInString(in.Title) > 200 {
		v.Add("title", "must be at most 200 characters")
	}
	if in.Body == "" {
		v.Add("body", "is required")
	}

	// Cross-module call: ask identity whether the author exists.
	var author Author
	if in.AuthorID <= 0 {
		v.Add("author_id", "is required")
	} else {
		u, err := s.identity.GetUser(ctx, in.AuthorID)
		switch {
		case errs.IsKind(err, errs.KindNotFound):
			v.Add("author_id", "user does not exist")
		case err != nil:
			return Post{}, fmt.Errorf("post.Create: get author: %w", err)
		default:
			author = Author{ID: u.ID, Name: u.Name}
		}
	}

	if err := v.Err(); err != nil {
		return Post{}, err
	}

	p, err := s.q.CreatePost(ctx, store.CreatePostParams{
		AuthorID: in.AuthorID,
		Title:    in.Title,
		Body:     in.Body,
	})
	if err != nil {
		return Post{}, fmt.Errorf("post.Create: insert: %w", err)
	}
	return toPost(p, author), nil
}
