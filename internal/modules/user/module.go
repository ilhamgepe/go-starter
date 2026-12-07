package user

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"starter-app/internal/modules/user/internal/store"
)

// Deps are the infrastructure dependencies this module needs.
type Deps struct {
	DB *pgxpool.Pool
}

// Module is the entry point used by the composition root (internal/app).
type Module struct {
	svc *Service
	h   *handler
}

// New builds the module from its dependencies.
func New(d Deps) *Module {
	svc := newService(store.New(d.DB))
	return &Module{svc: svc, h: &handler{svc: svc}}
}

// Service exposes the module's API to other modules.
func (m *Module) Service() *Service { return m.svc }

// RegisterRoutesV1 mounts the v1 routes under g (/api/v1).
func (m *Module) RegisterRoutesV1(g *echo.Group) {
	r := g.Group("/users")
	r.POST("", m.h.create)
	r.GET("", m.h.list)
	r.GET("/:id", m.h.get)
}
