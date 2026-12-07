package post

import (
	"context"

	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/labstack/echo/v5"

	"starter-app/internal/modules/post/internal/store"
	"starter-app/internal/modules/user"
)

// Users is what this module needs from the user module. It is declared here,
// by the module that uses it, so post depends on behaviour rather than on
// user's concrete type, and tests can pass a fake. internal/app passes the
// user module's *Service, which has these methods.
type Users interface {
	Get(ctx context.Context, id int64) (user.User, error)
	GetMany(ctx context.Context, ids []int64) (map[int64]user.User, error)
}

// Deps is everything this module needs, given by internal/app.
type Deps struct {
	DB    *pgxpool.Pool
	Users Users
}

// Module is the entry point used by the composition root (internal/app).
type Module struct {
	svc *Service
	h   *handler
}

// New builds the module from its dependencies.
func New(d Deps) *Module {
	svc := newService(store.New(d.DB), d.Users)
	return &Module{svc: svc, h: &handler{svc: svc}}
}

// Service exposes the module's API to other modules.
func (m *Module) Service() *Service { return m.svc }

// RegisterRoutesV1 mounts the v1 routes under g (/api/v1).
func (m *Module) RegisterRoutesV1(g *echo.Group) {
	r := g.Group("/posts")
	r.POST("", m.h.create)
	r.GET("", m.h.list)
	r.GET("/:id", m.h.get)
	r.PATCH("/:id", m.h.update)
	r.DELETE("/:id", m.h.delete)
}
