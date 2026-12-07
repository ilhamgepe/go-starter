package post

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"unicode/utf8"

	"github.com/jackc/pgx/v5/pgtype"

	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/pagination"
	"starter-app/internal/platform/postgres"
)

// Service holds the business logic of posts: plain CRUD lives in this file.
// A use case with real complexity of its own (a transaction over several
// tables, retries, idempotency, calls to external APIs) gets its own file
// named after it, e.g. publish.go.
type Service struct {
	q     *store.Queries
	users Users
}

func newService(q *store.Queries, users Users) *Service {
	return &Service{q: q, users: users}
}

// CreateInput is the input of Create.
type CreateInput struct {
	AuthorID int64
	Title    string
	Body     string
}

// Create publishes a new post. The author must exist in the user module.
func (s *Service) Create(ctx context.Context, in CreateInput) (Post, error) {
	in.Title = strings.TrimSpace(in.Title)
	in.Body = strings.TrimSpace(in.Body)

	var v errs.ValidationError
	checkTitle(&v, in.Title)
	checkBody(&v, in.Body)

	// Cross-module call: ask the user module whether the author exists.
	var author Author
	if in.AuthorID <= 0 {
		v.Add("author_id", "is required")
	} else {
		u, err := s.users.Get(ctx, in.AuthorID)
		switch {
		case errs.IsKind(err, errs.KindNotFound):
			// To the client this is bad input, not a missing post.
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

	slog.InfoContext(ctx, "post created", "post_id", p.ID)
	return toPost(p, author), nil
}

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

// UpdateInput changes only the fields that are set: a nil field keeps its
// current value (PATCH semantics).
type UpdateInput struct {
	Title *string
	Body  *string
}

// Update changes the title and/or body of a post.
func (s *Service) Update(ctx context.Context, id int64, in UpdateInput) (Post, error) {
	if in.Title == nil && in.Body == nil {
		return Post{}, errs.Invalid("nothing to update: set title and/or body")
	}

	var v errs.ValidationError
	if in.Title != nil {
		in.Title = new(strings.TrimSpace(*in.Title))
		checkTitle(&v, *in.Title)
	}
	if in.Body != nil {
		in.Body = new(strings.TrimSpace(*in.Body))
		checkBody(&v, *in.Body)
	}
	if err := v.Err(); err != nil {
		return Post{}, err
	}

	p, err := s.q.UpdatePost(ctx, store.UpdatePostParams{
		ID:    id,
		Title: optText(in.Title),
		Body:  optText(in.Body),
	})
	if err != nil {
		if postgres.IsNoRows(err) {
			return Post{}, errs.NotFound("post not found")
		}
		return Post{}, fmt.Errorf("post.Update: %w", err)
	}

	posts, err := s.withAuthors(ctx, []store.Post{p})
	if err != nil {
		return Post{}, fmt.Errorf("post.Update: %w", err)
	}
	slog.InfoContext(ctx, "post updated", "post_id", id)
	return posts[0], nil
}

// Delete removes a post. Deleting a post that does not exist is a 404.
func (s *Service) Delete(ctx context.Context, id int64) error {
	n, err := s.q.DeletePost(ctx, id)
	if err != nil {
		return fmt.Errorf("post.Delete: %w", err)
	}
	if n == 0 {
		return errs.NotFound("post not found")
	}
	slog.InfoContext(ctx, "post deleted", "post_id", id)
	return nil
}

// checkTitle and checkBody hold the field rules shared by Create and Update.
func checkTitle(v *errs.ValidationError, title string) {
	switch {
	case title == "":
		v.Add("title", "is required")
	case utf8.RuneCountInString(title) > 200:
		v.Add("title", "must be at most 200 characters")
	}
}

func checkBody(v *errs.ValidationError, body string) {
	if body == "" {
		v.Add("body", "is required")
	}
}

// withAuthors loads all authors in one call to the user module (no N+1).
func (s *Service) withAuthors(ctx context.Context, rows []store.Post) ([]Post, error) {
	ids := make([]int64, 0, len(rows))
	seen := make(map[int64]bool, len(rows))
	for _, p := range rows {
		if !seen[p.AuthorID] {
			seen[p.AuthorID] = true
			ids = append(ids, p.AuthorID)
		}
	}

	users, err := s.users.GetMany(ctx, ids)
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

// toPost maps the database row to the public type. store.Post never leaves
// this module.
func toPost(p store.Post, a Author) Post {
	return Post{
		ID:        p.ID,
		Title:     p.Title,
		Body:      p.Body,
		Author:    a,
		CreatedAt: p.CreatedAt,
		UpdatedAt: p.UpdatedAt,
	}
}

// optText maps an optional field to a nullable SQL argument (NULL = keep).
func optText(s *string) pgtype.Text {
	if s == nil {
		return pgtype.Text{}
	}
	return pgtype.Text{String: *s, Valid: true}
}
