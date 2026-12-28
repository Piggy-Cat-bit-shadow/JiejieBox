package device

import "context"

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
	if buildStopCtx == nil {
		buildStopCtx = context.Background()
	}
	if err := buildStopCtx.Err(); err != nil {
		return nil, errDeviceClosed
	}
	admissionCtx, cancel := context.WithCancel(ctx)
	stopClose := context.AfterFunc(buildStopCtx, cancel)
	release, err := admission(admissionCtx)
	handoffErr := func() error {
		if buildStopCtx.Err() != nil {
			return errDeviceClosed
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
