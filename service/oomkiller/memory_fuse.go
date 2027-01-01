package oomkiller

import (
	"errors"
	"time"
)

const (
	iosMemoryFuseThreshold uint64 = 47 * 1024 * 1024

	// Final iOS NetworkExtension reclaim ladder, activated only when the bound
	// reporter enables the memory-fuse feature. The canonical NE constants in
	// policy.go remain the fallback for older embedders without that capability
	// and for every non-fuse policy; this keeps non-iOS behavior unchanged.
	iosMemoryFuseResumeThreshold   uint64 = 33 * 1024 * 1024
	iosMemoryFuseOrdinaryThreshold uint64 = 38 * 1024 * 1024
	iosMemoryFuseArmedThreshold    uint64 = 38 * 1024 * 1024
	iosMemoryFuseTriggerThreshold  uint64 = 42 * 1024 * 1024
	iosMemoryFuseCrisisExit        uint64 = 38 * 1024 * 1024

	iosMemoryFuseZeroIdleSustain  = 30 * time.Second
	iosMemoryFuseReleaseInterval  = 10 * time.Second
	iosMemoryFuseLowYieldCooldown = 60 * time.Second
	iosMemoryFuseGCBenefitFloor   = 2 * 1024 * 1024
)

// iosMemoryFusePolicySnapshot is immutable once published. Every decision reads
// one atomic snapshot for the ladder, cadence and GC floor, so a poll transition
// cannot race a reclaim executor or expose half of one policy and half another.
type iosMemoryFusePolicySnapshot struct {
	active                 bool
	thresholds             pressureThresholds
	lowYieldCooldown       time.Duration
	legacyThresholds       pressureThresholds
	legacyLowYieldCooldown time.Duration
}

func (p iosMemoryFusePolicySnapshot) zeroIdleSustain() time.Duration {
	if p.active {
		return iosMemoryFuseZeroIdleSustain
	}
	return defaultZeroIdleSustain
}

func (p iosMemoryFusePolicySnapshot) ordinaryReleaseInterval() time.Duration {
	if p.active {
		return iosMemoryFuseReleaseInterval
	}
	return defaultReleaseInterval
}

func (p iosMemoryFusePolicySnapshot) idleReclaimCooldown() time.Duration {
	if p.active {
		return iosMemoryFuseLowYieldCooldown
	}
	return defaultIdleCooldown
}

func (p iosMemoryFusePolicySnapshot) ordinaryGCBenefitFloor() uint64 {
	if p.active {
		return iosMemoryFuseGCBenefitFloor
	}
	return defaultIdleBenefitFloor
}

func (t *adaptiveTimer) currentIOSMemoryFusePolicy() iosMemoryFusePolicySnapshot {
	if stored := t.iosMemoryFusePolicy.Load(); stored != nil {
		return *stored
	}
	cooldown := t.memoryDirector.Config.LowYieldCooldown
	if cooldown <= 0 {
		cooldown = memoryDirectorDefaultLowYieldCooldown
	}
	return iosMemoryFusePolicySnapshot{
		thresholds: t.limitThresholds, lowYieldCooldown: cooldown,
		legacyThresholds: t.limitThresholds, legacyLowYieldCooldown: cooldown,
	}
}

func (t *adaptiveTimer) effectiveThresholds() pressureThresholds {
	return t.currentIOSMemoryFusePolicy().thresholds
}

func (t *adaptiveTimer) policyActive() bool {
	return t.currentIOSMemoryFusePolicy().active
}

func (t *adaptiveTimer) installIOSMemoryFusePolicy(current iosMemoryFusePolicySnapshot, active bool) {
	next := iosMemoryFusePolicySnapshot{
		active: active, legacyThresholds: current.legacyThresholds,
		legacyLowYieldCooldown: current.legacyLowYieldCooldown,
	}
	if active {
		next.thresholds = pressureThresholds{
			trigger: iosMemoryFuseTriggerThreshold,
			armed:   iosMemoryFuseArmedThreshold,
			resume:  iosMemoryFuseResumeThreshold,
		}
		next.lowYieldCooldown = iosMemoryFuseLowYieldCooldown
	} else {
		next.thresholds = current.legacyThresholds
		next.lowYieldCooldown = current.legacyLowYieldCooldown
	}
	t.iosMemoryFusePolicy.Store(&next)
}

// syncIOSMemoryFusePolicyLocked is the single fixed-policy transition. Reporter
// capability may become available or retire after start; one atomic snapshot
// switches the complete ladder, cadence, GC floor and Director backoff together.
// The timer's access lock must be held for writer serialization; readers never
// acquire it and only load the atomic snapshot.
func (t *adaptiveTimer) syncIOSMemoryFusePolicyLocked() {
	if t.policyMode != policyModeNetworkExtension {
		return
	}
	attached := t.iosMemoryFuseAttached()
	stored := t.iosMemoryFusePolicy.Load()
	if stored == nil && !attached {
		// Direct fixtures may install a custom NE threshold set without ever
		// starting the real feature. Do not overwrite a policy we never owned.
		return
	}
	if t.inFlightReclaim != reclaimNone || t.inFlightDirectorOrdinary || t.pendingReclaim != nil {
		// A queued reclaim and one already deciding/executing keep the immutable
		// snapshot they were admitted under. The next poll publishes the
		// capability transition after the old-policy work has left the queue.
		return
	}
	current := t.currentIOSMemoryFusePolicy()
	t.installIOSMemoryFusePolicy(current, attached)
	if t.memoryDirector.lowYieldCooldown == nil {
		t.memoryDirector.lowYieldCooldown = func() time.Duration {
			return t.currentIOSMemoryFusePolicy().lowYieldCooldown
		}
	}
}

// applyIOSMemoryFusePolicy installs the final reclaim ladder on a timer whose
// reporter/generation have just been bound. It is called before the timer starts;
// syncIOSMemoryFusePolicyLocked keeps it coherent on later capability changes.
func (t *adaptiveTimer) applyIOSMemoryFusePolicy() bool {
	t.access.Lock()
	defer t.access.Unlock()
	// Bind can succeed for a published generation even when no host reporter is
	// installed (older embedders), and the wrapper type exists on other policies.
	// Only the fully attached iOS NetworkExtension feature may change the
	// reclaim ladder or its cadence.
	t.syncIOSMemoryFusePolicyLocked()
	return t.policyActive()
}

func (t *adaptiveTimer) zeroIdleSustain() time.Duration {
	return t.currentIOSMemoryFusePolicy().zeroIdleSustain()
}

func (t *adaptiveTimer) ordinaryReleaseInterval() time.Duration {
	return t.currentIOSMemoryFusePolicy().ordinaryReleaseInterval()
}

func (t *adaptiveTimer) idleReclaimCooldown() time.Duration {
	return t.currentIOSMemoryFusePolicy().idleReclaimCooldown()
}

func (t *adaptiveTimer) ordinaryGCBenefitFloor() uint64 {
	return t.currentIOSMemoryFusePolicy().ordinaryGCBenefitFloor()
}

// iosMemoryFuseStopRequested reports a terminal fuse regardless of whether its
// reporter binding is still current, plus the legacy crisis/stop cancellation
// used between reclaim layers. A generation teardown must not make an already
// irreversible claim invisible to the executor.
func (t *adaptiveTimer) iosMemoryFuseStopRequested() bool {
	if t.iosMemoryFuseTerminalClaimed() {
		return true
	}
	return t.iosMemoryFuseAttached() && t.crisisQueued()
}

// claimIOSMemoryFuseReading applies the terminal decision to every process
// footprint read on a reclaim path before another layer can start. Failed or
// zero readings are invalid and never trigger.
func (t *adaptiveTimer) claimIOSMemoryFuseReading(reading footprintReading) bool {
	if t.iosMemoryFuseTerminalClaimed() {
		return true
	}
	if !t.iosMemoryFuseAttached() {
		return false
	}
	return t.claimIOSMemoryFuse(memorySample{
		usage:                reading.bytes,
		footprintUnavailable: !reading.measured,
	})
}

// iosMemoryFuseTickInterval is the lightweight occupancy cadence while an iOS
// NetworkExtension timer has a bound reporter. It is deliberately independent
// of the pressure state and the full-poll 2/4/8 s cadence.
const iosMemoryFuseTickInterval = 100 * time.Millisecond

// ErrIOSMemoryFuseTriggered is the fixed identity for the irreversible iOS
// NetworkExtension physical-footprint fuse. It is not a configurable policy.
var ErrIOSMemoryFuseTriggered = errors.New("iOS NetworkExtension physical footprint hard fuse")

func iosMemoryFuseSampleValid(sample memorySample) bool {
	return !sample.footprintUnavailable && sample.usage >= iosMemoryFuseThreshold
}

// iosMemoryFuseAttached is the cheap feature gate for all extra fuse checks.
// Only an enabled iOS NetworkExtension service installs a reporter over a
// nonzero generation snapshot. A bare published TUN snapshot with no reporter
// (or a non-iOS policy) therefore keeps original sampling/reclaim behavior and
// takes no fuse-only locks. Capability depends on the installed reporter and
// current published generation, not on ordinary reclaim state.
func (t *adaptiveTimer) iosMemoryFuseAttached() bool {
	return t.policyMode == policyModeNetworkExtension && t.memoryFuseReporter != nil && t.memoryFuseGeneration != 0 &&
		t.memoryFuseReporter.HasIOSMemoryFuseReporter()
}

// iosMemoryFuseTerminalClaimed is the pressure-cleanup resume fence. It is
// checked between already-started cleanup actions so a terminal claim made
// during a hook or cache flush cannot allow the next action or GC to start.
func (t *adaptiveTimer) iosMemoryFuseTerminalClaimed() bool {
	t.access.Lock()
	defer t.access.Unlock()
	return t.memoryFuseClaimed && t.reclaimStopped
}

// completeCrisisShedCoverage finishes or terminal-cancels an authority-mode
// Critical-edge cover. Shared-claim release and executor unwind stay owned by
// the normal caller; this only chooses whether not-yet-started Guard idle-owner
// hooks are still owed.
func (t *adaptiveTimer) completeCrisisShedCoverage(covered bool) {
	if t.iosMemoryFuseTerminalClaimed() && t.cancelCrisisShedCover != nil {
		t.cancelCrisisShedCover()
		return
	}
	if finish := t.finishCrisisShedCover; finish != nil {
		finish(covered)
	}
}

// enqueueResetDiagnosticsUnlessTerminal submits the automatic reset diagnostic
// job only if it linearizes before an irreversible fuse claim. The claim and
// this check share timer access; enqueue itself is nonblocking. Once terminal,
// only executor unwind and actual reclaim accounting remain.
func (t *adaptiveTimer) enqueueResetDiagnosticsUnlessTerminal(reason string, before memorySample, after memorySample, connections int, reportOnly bool, heapDumpSkip bool) bool {
	if t.recorder == nil {
		return false
	}
	t.access.Lock()
	defer t.access.Unlock()
	if t.memoryFuseClaimed && t.reclaimStopped {
		return false
	}
	return t.recorder.enqueueResetDiagnostics(reason, before, after, connections, reportOnly, heapDumpSkip)
}

// claimIOSMemoryFuse returns true when the caller must stop immediately: the
// fuse was already claimed, or this valid sample claimed it. Only the iOS
// NetworkExtension policy is eligible. The terminal state is never cleared by
// a later lower sample or by normal stop().
func (t *adaptiveTimer) claimIOSMemoryFuse(sample memorySample) bool {
	return t.claimIOSMemoryFuseWithToken(sample, 0)
}

// iosMemoryFuseTickEligibleLocked is the complete gate for the separate cheap
// sampler. It never authorizes a full poll, Director details, hooks or reclaim.
// Pressure state, reclaim cooldowns, GC, connection counts and ordinary-reclaim
// flags are intentionally absent: a valid 47 MiB sample is terminal in every
// state. Only lifecycle and the bound reporter capability can arm this timer.
func (t *adaptiveTimer) iosMemoryFuseTickEligibleLocked() bool {
	return t.iosMemoryFuseAttached() && t.timer != nil && !t.reclaimStopped && !t.memoryFuseClaimed
}

func (t *adaptiveTimer) stopIOSMemoryFuseTickLocked() {
	if t.memoryFuseTickTimer != nil {
		t.memoryFuseTickTimer.Stop()
		t.memoryFuseTickTimer = nil
		t.memoryFuseTickToken++
	}
}

// syncIOSMemoryFuseTickLocked is called when the timer starts and after every
// full poll. The regular poll cadence remains whatever that poll computed; this
// only adds the independent cheap fuse sampler.
func (t *adaptiveTimer) syncIOSMemoryFuseTickLocked() {
	if !t.iosMemoryFuseTickEligibleLocked() {
		t.stopIOSMemoryFuseTickLocked()
		return
	}
	if t.memoryFuseTickTimer != nil {
		return
	}
	t.memoryFuseTickToken++
	token := t.memoryFuseTickToken
	t.memoryFuseTickTimer = time.AfterFunc(iosMemoryFuseTickInterval, func() {
		t.lightweightMemoryFuseTick(token)
	})
}

// lightweightMemoryFuseTick performs exactly one occupancy read and terminal
// decision. It has no call on the full poll path: no afterSampleHook, counters,
// Director detail reads, diagnostics, publish, or reclaim. A non-terminal
// sample only re-arms this same lightweight timer.
func (t *adaptiveTimer) lightweightMemoryFuseTick(token uint64) {
	t.access.Lock()
	if token == 0 || token != t.memoryFuseTickToken || t.memoryFuseTickTimer == nil {
		t.access.Unlock()
		return
	}
	if !t.iosMemoryFuseTickEligibleLocked() {
		t.stopIOSMemoryFuseTickLocked()
		t.access.Unlock()
		return
	}
	t.access.Unlock()
	sample := t.readSample()
	if t.claimIOSMemoryFuseWithToken(sample, token) {
		return
	}
	t.access.Lock()
	if token == t.memoryFuseTickToken && t.memoryFuseTickTimer != nil {
		if t.iosMemoryFuseTickEligibleLocked() {
			t.memoryFuseTickTimer.Reset(iosMemoryFuseTickInterval)
		} else {
			t.stopIOSMemoryFuseTickLocked()
		}
	}
	t.access.Unlock()
}

func (t *adaptiveTimer) claimIOSMemoryFuseWithToken(sample memorySample, tickToken uint64) bool {
	if !t.iosMemoryFuseAttached() {
		return false
	}
	var closeStop chan struct{}
	var doClose bool
	t.access.Lock()
	if tickToken != 0 && (tickToken != t.memoryFuseTickToken || t.memoryFuseTickTimer == nil ||
		!t.iosMemoryFuseTickEligibleLocked()) {
		t.access.Unlock()
		return false
	}
	if t.memoryFuseClaimed {
		t.access.Unlock()
		return true
	}
	if t.memoryFuseReporter == nil || t.memoryFuseGeneration == 0 ||
		t.timer == nil || t.reclaimStopped || !iosMemoryFuseSampleValid(sample) ||
		!t.memoryFuseReporter.HasIOSMemoryFuseReporter() {
		t.access.Unlock()
		return false
	}
	t.memoryFuseClaimed = true
	// Reuse the existing terminal authorization gates. We do not call stop():
	// waiting for callbacks/executor can deadlock and is the normal close path's job.
	t.reclaimStopped = true
	t.timer.Stop()
	t.stopIOSMemoryFuseTickLocked()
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
	// Terminal fuse wins over any not-yet-started Guard cleanup deferred by the
	// Critical publication that preceded this reclaim pass. Record the
	// cancellation before the executor releases its shared claim/unwinds.
	if t.cancelCrisisShedCover != nil {
		t.cancelCrisisShedCover()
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
	// Report only the fixed bound generation and raw footprint. The wrapper
	// acknowledges true only after the host terminal gate accepts it; false
	// retains this one event if the host rejects the synchronous callback. Apply
	// itself never proactively suspends delivery; a real replacement or stop
	// rejects it without clearing the kernel terminal.
	_ = reporter.ReportIOSMemoryFuse(generation, sample.usage)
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
	// Once claimed, the terminal decision is lifecycle state, not a property of
	// the reporter binding that may be detached while a generation retires.
	if t.iosMemoryFuseTerminalClaimed() {
		return true
	}
	if !t.iosMemoryFuseAttached() {
		return false
	}
	if t.claimIOSMemoryFuse(sample) {
		return true
	}
	t.access.Lock()
	stopped := t.memoryFuseClaimed || t.reclaimStopped
	t.access.Unlock()
	return stopped
}
