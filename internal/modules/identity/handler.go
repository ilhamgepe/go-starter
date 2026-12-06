package identity

import (
	"github.com/labstack/echo/v5"

	"starter-app/internal/platform/httpx"
)

type handler struct {
	svc *Service
}

type registerRequest struct {
	Name     string `json:"name"`
	Email    string `json:"email"`
	Password string `json:"password"`
}

func (h *handler) register(c *echo.Context) error {
	var req registerRequest
	if err := c.Bind(&req); err != nil {
		return err
	}
	u, err := h.svc.Register(c.Request().Context(), RegisterInput(req))
	if err != nil {
		return err
	}
	return httpx.Created(c, u)
}

func (h *handler) getUser(c *echo.Context) error {
	id, err := httpx.PathID(c, "id")
	if err != nil {
		return err
	}
	u, err := h.svc.GetUser(c.Request().Context(), id)
	if err != nil {
		return err
	}
	return httpx.OK(c, u)
}
