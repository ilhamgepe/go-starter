package httpx

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/errs"
)

func TestErrorHandler(t *testing.T) {
	validation := func() error {
		var v errs.ValidationError
		v.Add("name", "is required")
		return v.Err()
	}()

	tests := []struct {
		name       string
		err        error
		wantStatus int
		wantCode   string
		wantMsg    string
	}{
		{"validation", validation, 422, "validation_failed", "request validation failed"},
		{"not found", fmt.Errorf("svc: %w", errs.NotFound("user not found")), 404, "not_found", "user not found"},
		{"conflict", errs.Conflict("taken"), 409, "conflict", "taken"},
		{"echo 404", echo.ErrNotFound, 404, "not_found", "Not Found"},
		{"echo bind", echo.NewHTTPError(400, "bad json"), 400, "bad_request", "bad json"},
		{"echo method not allowed", echo.ErrMethodNotAllowed, 405, "method_not_allowed", "Method Not Allowed"},
		{"wrapped status coder is internal", fmt.Errorf("svc: %w", upstreamError{status: 404}), 500, "internal", "internal server error"},
		{"request timeout", echo.ErrServiceUnavailable.Wrap(fmt.Errorf("post.List: %w", context.DeadlineExceeded)), 503, "timeout", "request timed out"},
		{"internal hides details", errors.New("pq: password=secret"), 500, "internal", "internal server error"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := echo.New()
			rec := httptest.NewRecorder()
			c := e.NewContext(httptest.NewRequest(http.MethodGet, "/", nil), rec)

			ErrorHandler(c, tt.err)

			if rec.Code != tt.wantStatus {
				t.Fatalf("status = %d, want %d", rec.Code, tt.wantStatus)
			}
			var body ErrorBody
			if err := json.Unmarshal(rec.Body.Bytes(), &body); err != nil {
				t.Fatal(err)
			}
			if body.Error.Code != tt.wantCode || body.Error.Message != tt.wantMsg {
				t.Fatalf("body = %+v", body.Error)
			}
			if tt.name == "validation" && len(body.Error.Fields["name"]) != 1 {
				t.Fatalf("fields missing: %+v", body.Error)
			}
		})
	}
}

// upstreamError mimics a third-party client error that carries an HTTP status.
type upstreamError struct{ status int }

func (e upstreamError) Error() string {
	return fmt.Sprintf("upstream api: status %d, token=secret", e.status)
}
func (e upstreamError) StatusCode() int { return e.status }
