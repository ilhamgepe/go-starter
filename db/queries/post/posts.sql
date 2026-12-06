-- name: CreatePost :one
INSERT INTO posts (author_id, title, body)
VALUES (@author_id, @title, @body)
RETURNING *;

-- name: GetPost :one
SELECT * FROM posts WHERE id = @id;

-- name: ListPosts :many
-- Cursor pagination (see internal/platform/pagination): both after_* NULL = first page.
SELECT * FROM posts
WHERE (sqlc.narg(author_id)::bigint IS NULL OR author_id = sqlc.narg(author_id))
  AND (sqlc.narg(after_created_at)::timestamptz IS NULL
       OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint))
ORDER BY created_at DESC, id DESC
LIMIT @lim;
