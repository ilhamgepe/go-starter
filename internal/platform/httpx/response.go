package httpx

import (
	"net/http"

	"github.com/labstack/echo/v5"
)

// Data wraps successful payloads: {"data": ...}.
type Data[T any] struct {
	Data T `json:"data"`
}

func OK[T any](c *echo.Context, v T) error      { return c.JSON(http.StatusOK, Data[T]{v}) }
func Created[T any](c *echo.Context, v T) error { return c.JSON(http.StatusCreated, Data[T]{v}) }

// PathID parses a positive int64 path parameter. Invalid values become a 404,
// since "/users/abc" names a resource that cannot exist.
func PathID(c *echo.Context, name string) (int64, error) {
	id, err := echo.PathParam[int64](c, name)
	if err != nil || id <= 0 {
		return 0, echo.ErrNotFound
	}
	return id, nil
}
