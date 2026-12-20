package adapter

import (
	"context"
	"sync"
)

// DialerReferenceCollector owns release functions for long-lived detour references created while
// one outbound is being constructed. The manager binds the collector to that outbound identity and
// releases it when the object is closed, so a resolved DetourDialer cache does not rely on a Go
// finalizer or on its protocol owner remembering to close an opaque dialer chain.
type DialerReferenceCollector struct {
	access     sync.Mutex
	references []func()
	released   bool
}

type dialerReferenceCollectorKey struct{}

// WithDialerReferenceCollector installs a collector in ctx for the synchronous construction of one
// object. Callers own the returned collector and must release it on a failed construction.
func WithDialerReferenceCollector(ctx context.Context) (context.Context, *DialerReferenceCollector) {
	collector := &DialerReferenceCollector{}
	if ctx == nil {
		// Several embedders construct protocol objects with a nil context (and never call dialer.New
		// through an owner scope). Keep that legacy call shape working; there is no context channel
		// on which to attach the collector, so such a dialer falls back to its finalizer.
		return nil, collector
	}
	return context.WithValue(ctx, dialerReferenceCollectorKey{}, collector), collector
}

// TrackDialerReference registers a release for the collector in ctx, when one is installed.
func TrackDialerReference(ctx context.Context, release func()) bool {
	if ctx == nil || release == nil {
		return false
	}
	collector, ok := ctx.Value(dialerReferenceCollectorKey{}).(*DialerReferenceCollector)
	if !ok || collector == nil {
		return false
	}
	collector.access.Lock()
	if collector.released {
		collector.access.Unlock()
		release()
		return true
	}
	collector.references = append(collector.references, release)
	collector.access.Unlock()
	return true
}

// HasReferences reports whether construction actually created a detour cache owner.
func (c *DialerReferenceCollector) HasReferences() bool {
	if c == nil {
		return false
	}
	c.access.Lock()
	has := len(c.references) > 0
	c.access.Unlock()
	return has
}

// Release invokes every collected release exactly once. Releases run without the collector lock:
// closing a retired outbound may enter the outbound manager again.
func (c *DialerReferenceCollector) Release() {
	if c == nil {
		return
	}
	c.access.Lock()
	if c.released {
		c.access.Unlock()
		return
	}
	c.released = true
	references := c.references
	c.references = nil
	c.access.Unlock()
	for _, release := range references {
		release()
	}
}
