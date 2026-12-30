package oomkiller

import (
	"errors"
)

const iosMemoryFuseThreshold uint64 = 46 * 1024 * 1024

// ErrIOSMemoryFuseTriggered is the fixed identity for the irreversible iOS
// NetworkExtension physical-footprint fuse. It is not a configurable policy.
var ErrIOSMemoryFuseTriggered = errors.New("iOS NetworkExtension physical footprint hard fuse")

func iosMemoryFuseSampleValid(sample memorySample) bool {
	return !sample.footprintUnavailable && sample.usage >= iosMemoryFuseThreshold
}

// claimIOSMemoryFuse returns true when the caller must stop immediately: the
// fuse was already claimed, or this valid sample claimed it. Only the iOS
// NetworkExtension policy is eligible. The terminal state is never cleared by
// a later lower sample or by normal stop().
func (t *adaptiveTimer) claimIOSMemoryFuse(sample memorySample) bool {
	if t.policyMode != policyModeNetworkExtension {
		return false
	}
	var closeStop chan struct{}
	var doClose bool
	t.access.Lock()
	if t.memoryFuseClaimed {
		t.access.Unlock()
		return true
	}
	if t.memoryFuseReporter == nil || t.memoryFuseGeneration == 0 ||
		t.timer == nil || t.reclaimStopped || !iosMemoryFuseSampleValid(sample) ||
		!t.memoryFuseReporter.CanReportIOSMemoryFuse() {
		t.access.Unlock()
		return false
	}
	t.memoryFuseClaimed = true
	// Reuse the existing terminal authorization gates. We do not call stop():
	// waiting for callbacks/executor can deadlock and is the normal close path's job.
	t.reclaimStopped = true
	t.timer.Stop()
	t.forceMinInterval = false
	t.pendingPressureBaseline = false
	t.pendingPressureBaselineSeq = 0
	t.regularCadenceReset.Store(false)
	t.clearOrdinaryEvidenceLocked()
	t.dropPendingReclaimWithoutDiagnosticsLocked()
	t.postCloseRequested = false
	t.postCloseRequestedFollowUp = false
	t.postCloseRequestedParties = nil
	t.postCloseLateObservations = nil
	t.postCloseObservedParties = nil
	t.postCloseResume = nil
	t.postCloseFollowUpUsed = nil
	if t.stopAuthorization != nil {
		t.stopAuthorization()
	}
	if t.memoryDirectorDNSGate != nil {
		t.memoryDirectorDNSGate.Revoke()
	}
	if t.memoryDirectorFlowPermitGate != nil {
		t.memoryDirectorFlowPermitGate.Revoke()
	}
	if t.memoryDirectorTUNRevokePermit != nil {
		t.memoryDirectorTUNRevokePermit()
	}
	t.memoryDirectorPermitValid = false
	t.memoryDirectorPermitDirty = false
	t.memoryDirectorFlowPermitValid = false
	t.memoryDirectorFlowPermitDirty = false
	t.memoryDirectorTUNPermitValid = false
	t.memoryDirectorTUNPermitDirty = false
	t.memoryDirectorTUNCancelPendingValid = false
	closeStop = t.reclaimStop
	doClose = t.reclaimStarted
	reporter := t.memoryFuseReporter
	generation := t.memoryFuseGeneration
	t.access.Unlock()
	if doClose {
		t.reclaimStopOnce.Do(func() { close(closeStop) })
	}
	// Report only the fixed bound generation and raw footprint. A stale bind
	// rejects the emit without clearing the already-claimed kernel terminal.
	reporter.ReportIOSMemoryFuse(generation, sample.usage)
	return true
}

// dropPendingReclaimWithoutDiagnosticsLocked mirrors stop's token-preserving
// queue discard, but the fuse is a hard memory boundary: do not allocate or
// write diagnostic records from this branch.
func (t *adaptiveTimer) dropPendingReclaimWithoutDiagnosticsLocked() {
	request := t.pendingReclaim
	if request == nil {
		return
	}
	t.pendingReclaim = nil
	switch request.kind {
	case reclaimIdle:
		t.idleInFlight = false
	case reclaimPostClose:
		t.postCloseRequested = false
		t.postCloseRequestedFollowUp = false
	case reclaimPressure:
		t.pressureInFlight = false
	case reclaimCrisis:
		t.crisisInFlight = false
	}
	t.pressureCallbacks.Done()
}

// fuseStopsCrisisDecision is used at crisis executor rechecks. The executor
// may already own its pressureCallbacks token; it only has to abandon the
// remaining destructive layers and return for normal finish bookkeeping.
func (t *adaptiveTimer) fuseStopsCrisisDecision(sample memorySample) bool {
	if t.claimIOSMemoryFuse(sample) {
		return true
	}
	t.access.Lock()
	stopped := t.memoryFuseClaimed || t.reclaimStopped
	t.access.Unlock()
	return stopped
}
