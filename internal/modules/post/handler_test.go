package post

import (
	"errors"
	"maps"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/errs"
)

// The handler has a nil service: a test that passes also proves that input
// rejected by the validate tags never reaches the service.
func TestHandler_RejectsBadShape(t *testing.T) {
	tests := []struct {
		name       string
		call       func(*handler, *echo.Context) error
		body       string
		wantFields []string
	}{
		{"create: blank title and body", (*handler).create, `{"author_id":7,"title":"  ","body":""}`, []string{"body", "title"}},
		{"create: title too long", (*handler).create, `{"author_id":7,"title":"` + strings.Repeat("é", 201) + `","body":"b"}`, []string{"title"}},
		{"create: missing author", (*handler).create, `{"title":"t","body":"b"}`, []string{"author_id"}},
		{"create: everything wrong", (*handler).create, `{}`, []string{"author_id", "body", "title"}},
		{"update: blank title", (*handler).update, `{"title":"   "}`, []string{"title"}},
		{"update: title too long", (*handler).update, `{"title":"` + strings.Repeat("a", 201) + `"}`, []string{"title"}},
		{"update: both blank", (*handler).update, `{"title":"","body":" "}`, []string{"body", "title"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/posts/1", strings.NewReader(tt.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			c := echo.New().NewContext(req, httptest.NewRecorder())
			c.SetPathValues(echo.PathValues{{Name: "id", Value: "1"}})

			err := tt.call(&handler{}, c)

			v, ok := errors.AsType[*errs.ValidationError](err)
			if !ok {
				t.Fatalf("want *errs.ValidationError, got %v", err)
			}
			if got := slices.Sorted(maps.Keys(v.Fields)); !slices.Equal(got, tt.wantFields) {
				t.Fatalf("fields = %v, want %v", got, tt.wantFields)
			}
		})
	}
}
