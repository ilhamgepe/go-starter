-- +goose Up
-- Example table of the user module. It stores no credentials on purpose:
-- authentication is left to the project that adopts this starter.
CREATE TABLE users (
    id         BIGSERIAL PRIMARY KEY,
    name       TEXT        NOT NULL,
    email      TEXT        NOT NULL,
    created_at TIMESTAMPTZ NOT NULL DEFAULT now(),
    updated_at TIMESTAMPTZ NOT NULL DEFAULT now()
);

CREATE UNIQUE INDEX users_email_key ON users (lower(email));
-- Keyset index for ListUsers (see internal/platform/pagination).
CREATE INDEX users_created_at_idx ON users (created_at DESC, id DESC);

-- +goose Down
DROP TABLE users;
