// Package pagination implements cursor (keyset) pagination shared by every module.
//
// Lists are ordered by (created_at DESC, id DESC). A cursor holds the
// (created_at, id) of the last row of a page; the next page asks for rows
// strictly "after" it:
//
//	-- name: ListThings :many
//	SELECT * FROM things
//	WHERE sqlc.narg(after_created_at)::timestamptz IS NULL
//	   OR (created_at, id) < (sqlc.narg(after_created_at)::timestamptz, sqlc.narg(after_id)::bigint)
//	ORDER BY created_at DESC, id DESC
//	LIMIT @lim;
//
// Service flow:
//
//	p, err := pagination.Parse[int64](req)       // validates cursor + limit
//	rows := query(..., p.After, p.FetchLimit())
//	return pagination.Build(rows, p.Limit, keyFn), nil
//
// Never use OFFSET: it gets slower with depth and skips/duplicates rows when
// data changes between requests.
package pagination

import (
	"encoding/base64"
	"encoding/json"
	"time"
	"uuid"

	"starter-app/internal/platform/errs"
)

const (
	DefaultLimit = 20
	MaxLimit     = 100
)

// ID is the set of primary key types a cursor can carry.
type ID interface{ int64 | uuid.UUID }

// Cursor is the position of the last row of a page.
type Cursor[K ID] struct {
	CreatedAt time.Time `json:"t"`
	ID        K         `json:"i"`
}

// Encode returns the opaque, URL-safe form sent to clients.
func (c Cursor[K]) Encode() string {
	b, _ := json.Marshal(c) // cannot fail: time.Time, int64 and uuid.UUID always marshal
	return base64.RawURLEncoding.EncodeToString(b)
}

// Decode parses a cursor produced by Encode. Any malformed input is a
// client error (400), never a 500.
func Decode[K ID](s string) (Cursor[K], error) {
	var c Cursor[K]
	b, err := base64.RawURLEncoding.DecodeString(s)
	if err != nil {
		return c, errs.Wrap(errs.KindInvalid, "invalid cursor", err)
	}
	if err := json.Unmarshal(b, &c); err != nil {
		return c, errs.Wrap(errs.KindInvalid, "invalid cursor", err)
	}
	if c.CreatedAt.IsZero() {
		return c, errs.Invalid("invalid cursor")
	}
	return c, nil
}

// Request is the raw query string input; bind it in handlers.
type Request struct {
	Cursor string `query:"cursor"`
	Limit  int    `query:"limit"`
}

// Params is a validated Request.
type Params[K ID] struct {
	After *Cursor[K] // nil on the first page
	Limit int        // 1..MaxLimit
}

// Parse validates r. An out-of-range limit falls back to DefaultLimit
// (or is capped at MaxLimit); a bad cursor is an error.
func Parse[K ID](r Request) (Params[K], error) {
	p := Params[K]{Limit: r.Limit}
	switch {
	case p.Limit < 1:
		p.Limit = DefaultLimit
	case p.Limit > MaxLimit:
		p.Limit = MaxLimit
	}
	if r.Cursor != "" {
		c, err := Decode[K](r.Cursor)
		if err != nil {
			return Params[K]{}, err
		}
		p.After = &c
	}
	return p, nil
}

// FetchLimit is the LIMIT to send to the database: one extra row tells
// whether another page exists.
func (p Params[K]) FetchLimit() int32 { return int32(p.Limit) + 1 }

// Page is the response shape of every list endpoint.
type Page[T any] struct {
	Items      []T    `json:"items"`
	NextCursor string `json:"next_cursor,omitempty"`
	HasMore    bool   `json:"has_more"`
}

// Build turns up to limit+1 fetched rows into a Page. key returns the cursor
// position of a row (its created_at and id).
func Build[T any, K ID](rows []T, limit int, key func(T) Cursor[K]) Page[T] {
	p := Page[T]{Items: rows}
	if limit > 0 && len(rows) > limit {
		p.Items = rows[:limit:limit]
		p.HasMore = true
		p.NextCursor = key(p.Items[limit-1]).Encode()
	}
	if p.Items == nil {
		p.Items = []T{}
	}
	return p
}
