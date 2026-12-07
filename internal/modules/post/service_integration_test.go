package post

import (
	"slices"
	"testing"
	"time"

	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/platform/errs"
	"starter-app/internal/platform/pagination"
	"starter-app/internal/platform/postgres/pgtest"
)

// Runs ListPosts against real Postgres: the keyset WHERE clause is the part
// fakes cannot check.
func TestList_WalksAllPagesInOrder(t *testing.T) {
	pool := pgtest.New(t)
	ctx := t.Context()
	svc := newService(store.New(pool), fakeUsers{
		1: {ID: 1, Name: "Ada"},
		2: {ID: 2, Name: "Linus"},
	})

	// 7 posts by alternating authors. Several share a created_at, so the id
	// tie-breaker in (created_at, id) decides their order.
	base := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	stamps := []time.Time{base, base, base.Add(time.Hour), base.Add(time.Hour), base.Add(time.Hour), base.Add(2 * time.Hour), base}
	type row struct {
		id        int64
		author    int64
		createdAt time.Time
	}
	var all []row
	for i, ts := range stamps {
		author := int64(i%2 + 1)
		p, err := svc.Create(ctx, CreateInput{AuthorID: author, Title: "t", Body: "b"})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := pool.Exec(ctx, "UPDATE posts SET created_at = $1 WHERE id = $2", ts, p.ID); err != nil {
			t.Fatal(err)
		}
		all = append(all, row{p.ID, author, ts})
	}
	// Expected order: created_at DESC, id DESC.
	slices.SortFunc(all, func(a, b row) int {
		if c := b.createdAt.Compare(a.createdAt); c != 0 {
			return c
		}
		return int(b.id - a.id)
	})

	walk := func(t *testing.T, authorID int64) []int64 {
		t.Helper()
		var ids []int64
		in := ListInput{Request: pagination.Request{Limit: 2}, AuthorID: authorID}
		for range 10 { // guard against an endless loop if the cursor is broken
			page, err := svc.List(ctx, in)
			if err != nil {
				t.Fatal(err)
			}
			for _, p := range page.Items {
				ids = append(ids, p.ID)
			}
			if !page.HasMore {
				if page.NextCursor != "" {
					t.Fatal("last page has a next_cursor")
				}
				return ids
			}
			in.Cursor = page.NextCursor
		}
		t.Fatal("pagination did not terminate")
		return nil
	}

	t.Run("all posts", func(t *testing.T) {
		var want []int64
		for _, r := range all {
			want = append(want, r.id)
		}
		if got := walk(t, 0); !slices.Equal(got, want) {
			t.Fatalf("ids = %v, want %v", got, want)
		}
	})

	t.Run("filtered by author", func(t *testing.T) {
		var want []int64
		for _, r := range all {
			if r.author == 2 {
				want = append(want, r.id)
			}
		}
		if got := walk(t, 2); !slices.Equal(got, want) {
			t.Fatalf("ids = %v, want %v", got, want)
		}
	})
}

// Create, update and delete against real Postgres: the COALESCE that keeps
// unset fields and the rows-affected check of DELETE are what fakes cannot check.
func TestCreateUpdateDelete_DB(t *testing.T) {
	pool := pgtest.New(t)
	ctx := t.Context()
	svc := newService(store.New(pool), fakeUsers{1: {ID: 1, Name: "Ada"}})

	p, err := svc.Create(ctx, CreateInput{AuthorID: 1, Title: " Old title ", Body: "Old body"})
	if err != nil {
		t.Fatal(err)
	}
	if p.ID == 0 || p.Title != "Old title" || p.Author.Name != "Ada" {
		t.Fatalf("created post = %+v", p)
	}

	t.Run("update changes only the fields that are set", func(t *testing.T) {
		got, err := svc.Update(ctx, p.ID, UpdateInput{Title: new("  New title ")})
		if err != nil {
			t.Fatal(err)
		}
		if got.Title != "New title" || got.Body != "Old body" || got.Author.Name != "Ada" {
			t.Fatalf("post = %+v", got)
		}
		if !got.UpdatedAt.After(p.UpdatedAt) {
			t.Fatalf("updated_at = %v, want after %v", got.UpdatedAt, p.UpdatedAt)
		}
	})

	t.Run("update of a missing post is not found", func(t *testing.T) {
		_, err := svc.Update(ctx, p.ID+1000, UpdateInput{Body: new("x")})
		if !errs.IsKind(err, errs.KindNotFound) {
			t.Fatalf("err = %v, want KindNotFound", err)
		}
	})

	t.Run("delete removes it, a second delete is not found", func(t *testing.T) {
		if err := svc.Delete(ctx, p.ID); err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Get(ctx, p.ID); !errs.IsKind(err, errs.KindNotFound) {
			t.Fatalf("Get after delete err = %v, want KindNotFound", err)
		}
		if err := svc.Delete(ctx, p.ID); !errs.IsKind(err, errs.KindNotFound) {
			t.Fatalf("second Delete err = %v, want KindNotFound", err)
		}
	})
}
