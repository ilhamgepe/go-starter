package user

import (
	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/httpx"
	"starter-app/internal/platform/pagination"
)

type handler struct {
	svc *Service
}

type createRequest struct {
	Name  string `json:"name" validate:"notblank,max=100"`
	Email string `json:"email" validate:"notblank,email"`
}

func (h *handler) create(c *echo.Context) error {
	var req createRequest
	if err := httpx.BindValid(c, &req); err != nil {
		return err
	}
	u, err := h.svc.Create(c.Request().Context(), CreateInput(req))
	if err != nil {
		return err
	}
	return httpx.Created(c, u)
}

func (h *handler) get(c *echo.Context) error {
	id, err := httpx.PathID(c, "id")
	if err != nil {
		return err
	}
	u, err := h.svc.Get(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, u)
}

// GET /users?limit=20&cursor=<next_cursor from the previous page>
func (h *handler) list(c *echo.Context) error {
	var req pagination.Request
	if err := c.Bind(&req); err != nil {
		return err
	}
	page, err := h.svc.List(c.Request().Context(), req)
	if err != nil {
		return err
	}
	return httpx.OK(c, page)
}
