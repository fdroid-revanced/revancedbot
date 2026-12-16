// Package afterwait runs hooks after the taskgroup session has finished,
// once progress output has been torn down and real stdio is restored.
//
// lewkit's x/taskgroup (v0.0.0-20261205213455-4524938a03de) has no AfterWait
// or post-wait hook: Session.SetOnSchedule only fires when work is scheduled,
// and progress.Run waits/tears down its view before returning. x/entry.After
// is process-global and drained only by entry.Run, which this Cobra CLI does
// not use. This package preserves the per-session hook contract that the old
// workspaced taskgroup exposed: hooks run after Wait in registration order,
// and the first hook error wins when the session itself succeeded.
package afterwait

import (
	"context"
	"sync"
)

type ctxKey struct{}

type registry struct {
	mu sync.Mutex
	fn []func() error
}

// With attaches an empty hook list to ctx.
func With(ctx context.Context) context.Context {
	return context.WithValue(ctx, ctxKey{}, &registry{})
}

// Has reports whether ctx has a hook registry.
func Has(ctx context.Context) bool {
	r, ok := ctx.Value(ctxKey{}).(*registry)
	return ok && r != nil
}

// Register appends fn to run after the session wait. No-op without With.
func Register(ctx context.Context, fn func() error) {
	if fn == nil {
		return
	}
	r, ok := ctx.Value(ctxKey{}).(*registry)
	if !ok || r == nil {
		return
	}
	r.mu.Lock()
	r.fn = append(r.fn, fn)
	r.mu.Unlock()
}

// Run executes registered hooks in order. The first error is returned.
func Run(ctx context.Context) error {
	r, ok := ctx.Value(ctxKey{}).(*registry)
	if !ok || r == nil {
		return nil
	}
	r.mu.Lock()
	hooks := r.fn
	r.fn = nil
	r.mu.Unlock()
	var first error
	for _, fn := range hooks {
		if err := fn(); err != nil && first == nil {
			first = err
		}
	}
	return first
}
