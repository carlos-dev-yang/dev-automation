// Package lifecycle preserves the daemon management boundary when detaching a
// cleanup operation from an individual work/request cancellation.
package lifecycle

import (
	"context"
	"time"
)

type lifetimeKey struct{}

func Bind(work, lifetime context.Context) context.Context {
	return context.WithValue(work, lifetimeKey{}, lifetime)
}

// Detach must still be wrapped in a finite timeout/deadline by its caller. It
// drops work cancellation, but a bound daemon lifetime remains authoritative.
func Detach(work context.Context) context.Context {
	detached := context.WithoutCancel(work)
	lifetime, ok := work.Value(lifetimeKey{}).(context.Context)
	if !ok {
		return detached
	}
	return managed{Context: detached, lifetime: lifetime}
}

type managed struct {
	context.Context
	lifetime context.Context
}

func (c managed) Deadline() (time.Time, bool) { return c.lifetime.Deadline() }
func (c managed) Done() <-chan struct{}       { return c.lifetime.Done() }
func (c managed) Err() error                  { return c.lifetime.Err() }
