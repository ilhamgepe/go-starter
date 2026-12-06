-- +goose Up
-- author_id intentionally has no FOREIGN KEY to users: users belong to the
-- identity module, and modules only talk through their public Go API.
CREATE TABLE posts (
    id         BIGSERIAL PRIMARY KEY,
    author_id  BIGINT      NOT NULL,
    title      TEXT        NOT NULL,
    body       TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

-- Also serves plain author_id lookups (leftmost column).
CREATE INDEX posts_author_id_created_at_idx ON posts (author_id, created_at DESC, id DESC);
CREATE INDEX posts_created_at_idx ON posts (created_at DESC, id DESC);

-- +goose Down
DROP TABLE posts;
