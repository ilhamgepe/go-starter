package post

import (
	"net/http"

	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/httpx"
)

type handler struct {
	svc *Service
}

// The starter ships without authentication, so the author comes from the
// body. Once your project has auth, take it from the authenticated user.
type createRequest struct {
	AuthorID int64  `json:"author_id" validate:"required,gt=0"`
	Title    string `json:"title" validate:"notblank,max=200"`
	Body     string `json:"body" validate:"notblank"`
}

func (h *handler) create(c *echo.Context) error {
	var req createRequest
	if err := httpx.BindValid(c, &req); err != nil {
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

// Pointers tell "field absent" (keep) apart from "field set to empty" (invalid).
type updateRequest struct {
	Title *string `json:"title" validate:"omitempty,notblank,max=200"`
	Body  *string `json:"body" validate:"omitempty,notblank"`
}

func (h *handler) update(c *echo.Context) error {
	id, err := httpx.PathID(c, "id")
	if err != nil {
		return err
	}
	var req updateRequest
	if err := httpx.BindValid(c, &req); err != nil {
		return err
	}
	p, err := h.svc.Update(c.Request().Context(), id, UpdateInput(req))
	if err != nil {
		return err
	}
	return httpx.OK(c, p)
}

func (h *handler) delete(c *echo.Context) error {
	id, err := httpx.PathID(c, "id")
	if err != nil {
		return err
	}
	if err := h.svc.Delete(c.Request().Context(), id); err != nil {
		return err
	}
	return c.NoContent(http.StatusNoContent)
}
