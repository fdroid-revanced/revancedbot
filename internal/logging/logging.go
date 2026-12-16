// Package logging keeps revancedbot's context logger helpers on top of the
// shared lewkit logging handler used by modot.
package logging

import (
	"context"
	"io"
	"log/slog"

	lewlog "github.com/lewtec/lewkit/x/logging"
)

type loggerKey struct{}

// GetLogger retrieves the logger carried by ctx.
func GetLogger(ctx context.Context) *slog.Logger {
	if ctx == nil {
		panic("GetLogger called with nil context")
	}
	if logger, ok := ctx.Value(loggerKey{}).(*slog.Logger); ok && logger != nil {
		return logger
	}
	panic("no logger present in context; call ContextWithLogger on a root ctx before GetLogger")
}

// ContextWithLogger returns a context carrying l.
func ContextWithLogger(ctx context.Context, l *slog.Logger) context.Context {
	if l == nil {
		return ctx
	}
	return context.WithValue(ctx, loggerKey{}, l)
}

// NewRootContext returns a fresh background context with l attached.
func NewRootContext(l *slog.Logger) context.Context {
	if l == nil {
		l = slog.Default()
	}
	return ContextWithLogger(context.Background(), l)
}

// NewWriterContext returns a root context logging plain records to w.
func NewWriterContext(w io.Writer) context.Context {
	if w == nil {
		w = io.Discard
	}
	h := lewlog.NewHandler(w, &slog.HandlerOptions{Level: slog.LevelDebug})
	return NewRootContext(slog.New(h))
}

// ContextHasLogger reports whether ctx carries a non-nil logger.
func ContextHasLogger(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	l, ok := ctx.Value(loggerKey{}).(*slog.Logger)
	return ok && l != nil
}
