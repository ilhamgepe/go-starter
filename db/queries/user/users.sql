-- name: CreateUser :one
INSERT INTO users (name, email)
VALUES (@name, @email)
RETURNING *;

-- name: GetUser :one
SELECT * FROM users WHERE id = @id;

-- name: ListUsers :many
-- Cursor pagination (see internal/platform/pagination): both after_* NULL = first page.
SELECT * FROM users
WHERE sqlc.narg(after_created_at)::timestamptz IS NULL
   OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint)
ORDER BY created_at DESC, id DESC
LIMIT @lim;

-- name: ListUsersByIDs :many
SELECT * FROM users WHERE id = ANY(@ids::bigint[]);
