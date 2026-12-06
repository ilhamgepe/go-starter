package post

import (
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"starter-app/internal/modules/post/internal/store"
)

type Deps struct {
	DB       *pgxpool.Pool
	Identity Identity
}

type Module struct {
	svc *Service
	h   *handler
}

func New(d Deps) *Module {
	svc := newService(store.New(d.DB), d.Identity)
	return &Module{svc: svc, h: &handler{svc: svc}}
}

func (m *Module) Service() *Service { return m.svc }

// RegisterRoutesV1 mounts the v1 routes under g (/api/v1).
func (m *Module) RegisterRoutesV1(g *echo.Group) {
	r := g.Group("/posts")
	r.POST("", m.h.create)
	r.GET("", m.h.list)
	r.GET("/:id", m.h.get)
}
