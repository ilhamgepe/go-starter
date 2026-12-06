package logger

import (
	"context"
	"log/slog"
	"slices"
)

type ctxKey struct{}

// WithAttrs returns a copy of ctx carrying attrs. Every log call made with
// slog.XxxContext(ctx, ...) afterwards — in handlers, services, stores —
// includes them, e.g. the request_id set by the HTTP middleware.
func WithAttrs(ctx context.Context, attrs ...slog.Attr) context.Context {
	if len(attrs) == 0 {
		return ctx
	}
	prev, _ := ctx.Value(ctxKey{}).([]slog.Attr)
	// Clip so two child contexts never share (and overwrite) the same backing array.
	return context.WithValue(ctx, ctxKey{}, append(slices.Clip(prev), attrs...))
}

// contextHandler adds the attrs stored by WithAttrs to every record.
type contextHandler struct{ slog.Handler }

func (h contextHandler) Handle(ctx context.Context, r slog.Record) error {
	if attrs, ok := ctx.Value(ctxKey{}).([]slog.Attr); ok {
		r.AddAttrs(attrs...)
	}
	return h.Handler.Handle(ctx, r)
}

func (h contextHandler) WithAttrs(attrs []slog.Attr) slog.Handler {
	return contextHandler{h.Handler.WithAttrs(attrs)}
}

func (h contextHandler) WithGroup(name string) slog.Handler {
	return contextHandler{h.Handler.WithGroup(name)}
}
