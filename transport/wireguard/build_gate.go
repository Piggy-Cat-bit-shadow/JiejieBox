package wireguard

import (
	"context"
	"sync"
)

// buildGate is the buildAccess mutex with a context-aware acquire for demand callers. It keeps
// the exact mutual exclusion and lock order of the previous sync.Mutex (zero value ready), so
// suspend/Evict/Start still serialise against a build in the same way. The only difference is
// that a caller waiting for another caller's singleflight build can stop waiting when its own
// context is cancelled, instead of blocking behind the lock owner's admission wait.
type buildGate struct {
	once  sync.Once
	token chan struct{}
}

func (g *buildGate) initialize() {
	g.once.Do(func() {
		g.token = make(chan struct{}, 1)
	})
}

func (g *buildGate) Lock() {
	g.initialize()
	g.token <- struct{}{}
}

func (g *buildGate) Unlock() {
	<-g.token
}

func (g *buildGate) TryLock() bool {
	g.initialize()
	select {
	case g.token <- struct{}{}:
		return true
	default:
		return false
	}
}

func (g *buildGate) LockContext(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	g.initialize()
	select {
	case g.token <- struct{}{}:
		// A cancellation can become ready in the same instant as the token. The caller already
		// gave up, so return the token instead of starting work it no longer wants.
		if err := ctx.Err(); err != nil {
			<-g.token
			return err
		}
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}
