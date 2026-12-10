package user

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
func TestCreate_RejectsBadShape(t *testing.T) {
	tests := []struct {
		name       string
		body       string
		wantFields []string
	}{
		{"everything missing", `{}`, []string{"email", "name"}},
		{"blank name", `{"name":"   ","email":"ada@example.com"}`, []string{"name"}},
		{"name too long", `{"name":"` + strings.Repeat("a", 101) + `","email":"ada@example.com"}`, []string{"name"}},
		{"invalid email", `{"name":"Ada","email":"not-an-email"}`, []string{"email"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			req := httptest.NewRequest(http.MethodPost, "/users", strings.NewReader(tt.body))
			req.Header.Set(echo.HeaderContentType, echo.MIMEApplicationJSON)
			c := echo.New().NewContext(req, httptest.NewRecorder())

			err := (&handler{}).create(c)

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
