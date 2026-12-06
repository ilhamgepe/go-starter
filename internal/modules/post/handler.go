package post

import (
	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/httpx"
)

type handler struct {
	svc *Service
}

// Until authentication exists, the author is passed in the body.
// Once identity has login, take it from the authenticated user instead.
type createRequest struct {
	AuthorID int64  `json:"author_id"`
	Title    string `json:"title"`
	Body     string `json:"body"`
}

func (h *handler) create(c *echo.Context) error {
	var req createRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	p, err := h.svc.Create(c.Request().Context(), CreateInput(req))
	if err != nil {
		return err
	}
	return httpx.Created(c, p)
}

func (h *handler) get(c *echo.Context) error {
	id, err := httpx.PathID(c, "id")
	if err != nil {
		return err
	}
	p, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, p)
}

// GET /posts?limit=20&cursor=<next_cursor from the previous page>&author_id=1
func (h *handler) list(c *echo.Context) error {
	var req ListInput
	if err := c.Bind(&req); err != nil {
		return err
	}
	posts, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return httpx.OK(c, posts)
}
