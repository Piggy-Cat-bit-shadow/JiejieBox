package device

import (
	"context"
	"sync"
)

// SetBuildAdmission installs the heavy-build admission hook owned by the adapter. It is called
// once at construction/Initialize, before any demand, by a protocol owner (MASQUE client) that
// knows its endpoint is a deferred heavy residency unit. nil (the standalone/CLI default) leaves
// builds unconstrained, exactly as they were before the residency budget existed.
func (d *deferredDevice) SetBuildAdmission(acquire func(context.Context) (func(), error)) {
	if d == nil {
		return
	}
	d.access.Lock()
	d.buildAdmission = acquire
	d.access.Unlock()
}

// SetBuildAdmissionLifetime installs the protocol owner's lifecycle context. Cancellation of
// this context is checked synchronously at the admission grant handoff (and also wakes the
// admission wait), because the owner-scoped ctx reaches the device through an asynchronous
// AfterFunc: a permit can be granted after the lifecycle context was cancelled but before that
// callback ran. Set before demand; guarded by access.
func (d *deferredDevice) SetBuildAdmissionLifetime(ctx context.Context) {
	if d == nil {
		return
	}
	d.access.Lock()
	d.buildLifetime = ctx
	d.access.Unlock()
}

// acquireBuildAdmission waits for one heavy-build permit if an owner installed the hook. The
// returned release is idempotent and must run on every exit of the build path. The admission
// context is cancelled by the caller's ctx or Close; the release itself does not depend on that
// cancellation. The grant handoff re-checks the cancellation sources synchronously because
// context.AfterFunc propagation is asynchronous: a permit granted while Close/cancel won the race
// is returned before this caller can touch the build.
func (d *deferredDevice) acquireBuildAdmission(ctx context.Context) (func(), error) {
	d.access.Lock()
	admission := d.buildAdmission
	buildStopCtx := d.buildStopCtx
	buildLifetime := d.buildLifetime
	d.access.Unlock()
	if admission == nil {
		return func() {}, nil
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if buildLifetime != nil {
		if err := buildLifetime.Err(); err != nil {
			return nil, err
		}
	}
	if buildStopCtx == nil {
		buildStopCtx = context.Background()
	}
	if err := buildStopCtx.Err(); err != nil {
		return nil, errDeviceClosed
	}
	admissionCtx, cancel := context.WithCancel(ctx)
	stopClose := context.AfterFunc(buildStopCtx, cancel)
	stopLifetime := func() bool { return false }
	if buildLifetime != nil {
		stopLifetime = context.AfterFunc(buildLifetime, cancel)
	}
	release, err := admission(admissionCtx)
	handoffErr := func() error {
		if buildStopCtx.Err() != nil {
			return errDeviceClosed
		}
		if buildLifetime != nil {
			if err := buildLifetime.Err(); err != nil {
				return err
			}
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ctxErr
		}
		return admissionCtx.Err()
	}()
	if err == nil && handoffErr != nil {
		if release != nil {
			release()
		}
		release = nil
		err = handoffErr
	}
	stopClose()
	stopLifetime()
	cancel()
	if err != nil {
		if buildStopCtx.Err() != nil {
			return nil, errDeviceClosed
		}
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, err
	}
	if release == nil {
		release = func() {}
	}
	return release, nil
}

// deferredBuildGate is the buildAccess mutex with a context-aware acquire for demand callers.
// It keeps the mutual exclusion and lock order of sync.Mutex (zero value ready), so Start and
// configuration updates still serialize against a build the same way. The only difference is
// that a caller waiting behind another caller's admission wait can stop waiting when its own
// context is cancelled. This mirrors transport/wireguard's buildGate.
type deferredBuildGate struct {
	once  sync.Once
	token chan struct{}
}

func (g *deferredBuildGate) initialize() {
	g.once.Do(func() {
		g.token = make(chan struct{}, 1)
	})
}

func (g *deferredBuildGate) Lock() {
	g.initialize()
	g.token <- struct{}{}
}

func (g *deferredBuildGate) Unlock() {
	<-g.token
}

func (g *deferredBuildGate) LockContext(ctx context.Context) error {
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
