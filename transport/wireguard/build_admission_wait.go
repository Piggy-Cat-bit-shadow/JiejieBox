package wireguard

import (
	"context"
	"time"
)

// buildAdmissionWait is the cancellable admission wait owned by whoever currently holds
// buildAccess. Idle delivery can cancel only this wait: once a build has been admitted the
// admission context is no longer used and suspension waits for that real build to finish before
// taking the gate (the original bounded ownership order). A wait cancelled before/at grant
// returns through the same path and releases any reservation exactly once, so it can never
// publish stale after a suspend.
type buildAdmissionWait struct {
	ctx    context.Context
	cancel context.CancelFunc
}

func (e *Endpoint) beginBuildAdmissionWait() *buildAdmissionWait {
	ctx, cancel := context.WithCancel(context.Background())
	wait := &buildAdmissionWait{ctx: ctx, cancel: cancel}
	e.stateAccess.Lock()
	e.admissionWait = wait
	e.stateAccess.Unlock()
	return wait
}

func (e *Endpoint) endBuildAdmissionWait(wait *buildAdmissionWait) {
	if wait == nil {
		return
	}
	wait.cancel()
	e.stateAccess.Lock()
	if e.admissionWait == wait {
		e.admissionWait = nil
	}
	e.stateAccess.Unlock()
}

func (e *Endpoint) cancelBuildAdmissionWait() {
	e.stateAccess.Lock()
	wait := e.admissionWait
	e.stateAccess.Unlock()
	if wait != nil {
		wait.cancel()
	}
}

// lockBuildGateForLifecycle acquires buildAccess for idle delivery/Start without waiting on an
// outstanding admission decision. It cancels the current wait, then retries with a short gate
// timeout so a waiter that registered in the same instant is also observed. A builder that was
// already admitted ignores the cancellation and keeps the gate for its real bounded build.
func (e *Endpoint) lockBuildGateForLifecycle() {
	for {
		e.cancelBuildAdmissionWait()
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
		err := e.buildAccess.LockContext(ctx)
		cancel()
		if err == nil {
			return
		}
	}
}
