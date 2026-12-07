package app

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/httpx"
	"starter-app/internal/platform/postgres/pgtest"
)

// Boots the real middleware stack and every module against Postgres, then
// drives the API over HTTP. Unit tests cover each service; this one catches
// what only shows up once they are wired: routes, binding, cross-module calls
// and the JSON shape of responses and errors.
func TestAPI_EndToEnd(t *testing.T) {
	e := newTestServer(t)

	status, body := do(t, e, http.MethodPost, "/api/v1/users", `{"name":"Ada","email":"ada@example.com"}`)
	if status != http.StatusCreated {
		t.Fatalf("create user: status = %d, body = %v", status, body)
	}
	userID := int64(field[float64](t, field[map[string]any](t, body, "data"), "id"))

	status, body = do(t, e, http.MethodGet, "/api/v1/users", "")
	if status != http.StatusOK {
		t.Fatalf("list users: status = %d, body = %v", status, body)
	}
	if items := field[[]any](t, field[map[string]any](t, body, "data"), "items"); len(items) != 1 {
		t.Fatalf("list users: %d items, want 1", len(items))
	}

	status, body = do(t, e, http.MethodPost, "/api/v1/posts",
		fmt.Sprintf(`{"author_id":%d,"title":"Hello","body":"World"}`, userID))
	if status != http.StatusCreated {
		t.Fatalf("create post: status = %d, body = %v", status, body)
	}
	post := field[map[string]any](t, body, "data")
	postID := int64(field[float64](t, post, "id"))
	if name := field[string](t, field[map[string]any](t, post, "author"), "name"); name != "Ada" {
		t.Fatalf("create post: author name = %q, want Ada", name)
	}

	status, body = do(t, e, http.MethodGet, "/api/v1/posts", "")
	if status != http.StatusOK {
		t.Fatalf("list posts: status = %d, body = %v", status, body)
	}
	page := field[map[string]any](t, body, "data")
	if items := field[[]any](t, page, "items"); len(items) != 1 {
		t.Fatalf("list posts: %d items, want 1", len(items))
	}
	if field[bool](t, page, "has_more") {
		t.Fatal("list posts: has_more = true, want false")
	}

	status, body = do(t, e, http.MethodGet, fmt.Sprintf("/api/v1/posts/%d", postID), "")
	if status != http.StatusOK {
		t.Fatalf("get post: status = %d, body = %v", status, body)
	}
	if got := int64(field[float64](t, field[map[string]any](t, body, "data"), "id")); got != postID {
		t.Fatalf("get post: id = %d, want %d", got, postID)
	}

	postPath := fmt.Sprintf("/api/v1/posts/%d", postID)
	status, body = do(t, e, http.MethodPatch, postPath, `{"title":"Hello again"}`)
	if status != http.StatusOK {
		t.Fatalf("update post: status = %d, body = %v", status, body)
	}
	updated := field[map[string]any](t, body, "data")
	if field[string](t, updated, "title") != "Hello again" || field[string](t, updated, "body") != "World" {
		t.Fatalf("update post: got %v, want new title and unchanged body", updated)
	}

	req := httptest.NewRequestWithContext(t.Context(), http.MethodDelete, postPath, nil)
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent || rec.Body.Len() != 0 {
		t.Fatalf("delete post: status = %d, body = %q, want 204 and no body", rec.Code, rec.Body.String())
	}

	errorCases := []struct {
		name       string
		method     string
		path       string
		body       string
		wantStatus int
		wantCode   string
		wantField  string // set for validation errors
	}{
		{"duplicate email", http.MethodPost, "/api/v1/users",
			`{"name":"Ada","email":"ADA@example.com"}`, 409, "conflict", ""},
		{"invalid user", http.MethodPost, "/api/v1/users",
			`{"name":"","email":"nope"}`, 422, "validation_failed", "email"},
		{"missing user", http.MethodGet, "/api/v1/users/999999", "", 404, "not_found", ""},
		{"unknown author", http.MethodPost, "/api/v1/posts",
			`{"author_id":999999,"title":"t","body":"b"}`, 422, "validation_failed", "author_id"},
		{"malformed json", http.MethodPost, "/api/v1/posts", `{"title":`, 400, "bad_request", ""},
		{"deleted post", http.MethodGet, "/api/v1/posts/" + fmt.Sprint(postID), "", 404, "not_found", ""},
		{"empty patch", http.MethodPatch, "/api/v1/posts/999999", `{}`, 400, "invalid", ""},
		{"blank title patch", http.MethodPatch, "/api/v1/posts/999999", `{"title":" "}`, 422, "validation_failed", "title"},
		{"patch missing post", http.MethodPatch, "/api/v1/posts/999999", `{"body":"x"}`, 404, "not_found", ""},
		{"delete missing post", http.MethodDelete, "/api/v1/posts/999999", "", 404, "not_found", ""},
		{"non-numeric id", http.MethodGet, "/api/v1/posts/abc", "", 404, "not_found", ""},
		{"bad cursor", http.MethodGet, "/api/v1/posts?cursor=%25%25", "", 400, "invalid", ""},
		{"unknown route", http.MethodGet, "/api/v1/nope", "", 404, "not_found", ""},
	}
	for _, tt := range errorCases {
		t.Run(tt.name, func(t *testing.T) {
			status, body := do(t, e, tt.method, tt.path, tt.body)
			if status != tt.wantStatus {
				t.Fatalf("status = %d, want %d, body = %v", status, tt.wantStatus, body)
			}
			apiErr := field[map[string]any](t, body, "error")
			if code := field[string](t, apiErr, "code"); code != tt.wantCode {
				t.Fatalf("code = %q, want %q", code, tt.wantCode)
			}
			if field[string](t, apiErr, "request_id") == "" {
				t.Fatal("request_id is empty")
			}
			if tt.wantField != "" {
				if _, ok := field[map[string]any](t, apiErr, "fields")[tt.wantField]; !ok {
					t.Fatalf("fields has no %q: %v", tt.wantField, apiErr)
				}
			}
		})
	}
}

func newTestServer(t *testing.T) *echo.Echo {
	t.Helper()
	pool := pgtest.New(t)
	quiet := slog.New(slog.NewTextHandler(io.Discard, nil))
	e := httpx.New(httpx.Config{RequestTimeout: 5 * time.Second, CORSOrigins: []string{"*"}}, quiet)
	// Redis is left nil: only /readyz uses it, and this test never calls it.
	Register(e, Deps{DB: pool, ShuttingDown: make(chan struct{})})
	return e
}

// do sends one request through the full echo stack and decodes the JSON body.
func do(t *testing.T, e *echo.Echo, method, path, body string) (int, map[string]any) {
	t.Helper()
	req := httptest.NewRequestWithContext(t.Context(), method, path, bytes.NewBufferString(body))
	if body != "" {
		req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
	}
	rec := httptest.NewRecorder()
	e.ServeHTTP(rec, req)

	var out map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &out); err != nil {
		t.Fatalf("%s %s: decode body %q: %v", method, path, rec.Body.String(), err)
	}
	return rec.Code, out
}

// field returns m[key] as a T, failing the test if it is missing or of another type.
func field[T any](t *testing.T, m map[string]any, key string) T {
	t.Helper()
	v, ok := m[key].(T)
	if !ok {
		t.Fatalf("field %q = %#v, want %T", key, m[key], *new(T))
	}
	return v
}
