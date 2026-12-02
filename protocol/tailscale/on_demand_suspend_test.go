//go:build with_tailscale

package tailscale

// An on-demand endpoint must not stay resumed while idle.
//
// # The defect
//
// `idleRequested` recorded that the caller wanted the endpoint idle, and `suspendIfRequested` acted on
// it. Two paths broke the guarantee:
//
//   - asking for idle while a resume was in flight called `suspendLocked` anyway, which returned
//     immediately because `resumeDone != nil`, and the request was then simply forgotten;
//   - `resume` cleared `idleRequested`, so the next evaluation saw "keep" and never suspended again.
//
// `suspendPending` records "a suspension is owed but not yet done", which is a different fact from
// "the caller wants to be idle". These tests pin the parts that do not need a live LocalBackend: that
// the debt is recorded, that it is not recorded twice, and that a backend which is not ready defers
// rather than drops it.

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestSuspensionRequestedDuringAResumeIsRecorded(t *testing.T) {
	endpoint := &Endpoint{}
	endpoint.resumeDone = make(chan struct{})

	endpoint.SetKeepIdleConnections(false)

	require.True(t, endpoint.suspendPending.Load(),
		"a resume is in flight, so the suspension is owed and must be remembered")
	require.False(t, endpoint.suspended.Load(), "nothing may be suspended while a resume runs")
}

func TestSuspensionIsNotRecordedTwice(t *testing.T) {
	endpoint := &Endpoint{}
	endpoint.resumeDone = make(chan struct{})
	endpoint.idleRequested.Store(true) // the caller already asked once

	endpoint.SetKeepIdleConnections(false)

	require.False(t, endpoint.suspendPending.Load(),
		"a repeat of an already-recorded request must not create a new debt")
}

func TestAnUnreadyBackendDefersTheSuspensionRatherThanDroppingIt(t *testing.T) {
	// No LocalBackend at all: the readiness check fails, and the request must survive so that a later
	// suspendIfRequested can act on it. Clearing it here is the "endpoint stays resumed forever" bug.
	endpoint := &Endpoint{}
	endpoint.idleRequested.Store(true)

	endpoint.suspendLocked()

	require.True(t, endpoint.suspendPending.Load(), "the debt must outlive a backend that is not ready")
	require.False(t, endpoint.suspended.Load())
}

func TestNothingHappensWhenNoSuspensionIsOwed(t *testing.T) {
	endpoint := &Endpoint{}

	endpoint.suspendIfRequested()

	require.False(t, endpoint.suspendPending.Load())
	require.False(t, endpoint.suspended.Load())
}
