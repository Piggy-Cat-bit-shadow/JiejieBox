package oomkiller

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
)

type memoryFuseTestReporter struct {
	available  bool
	bound      uint64
	calls      int
	generation uint64
	footprint  uint64
	rejectAck  bool
	// undeliverable models temporary apply suspension: installed capability
	// remains true while the host cannot currently acknowledge a callback.
	undeliverable bool
}

func (r *memoryFuseTestReporter) CanReportIOSMemoryFuse() bool {
	return r.available && r.bound != 0 && !r.undeliverable
}
func (r *memoryFuseTestReporter) HasIOSMemoryFuseReporter() bool { return r.available && r.bound != 0 }
func (r *memoryFuseTestReporter) BindIOSMemoryFuseGeneration() (uint64, bool) {
	if r.bound == 0 {
		return 0, false
	}
	return r.bound, true
}
func (r *memoryFuseTestReporter) ReportIOSMemoryFuse(generation uint64, footprint uint64) bool {
	if !r.available || r.bound == 0 || generation != r.bound {
		return false
	}
	r.calls++
	r.generation = generation
	r.footprint = footprint
	return !r.rejectAck && !r.undeliverable
}

func newMemoryFuseTestTimer(mode policyMode) *adaptiveTimer {
	fuse := &adaptiveTimer{
		timerConfig: timerConfig{
			policyMode:         mode,
			memoryLimit:        DefaultAppleNetworkExtensionMemoryLimit,
			minInterval:        100 * time.Millisecond,
			maxInterval:        8 * time.Second,
			regularMinInterval: 2 * time.Second,
			regularMaxInterval: 8 * time.Second,
		},
		timer: time.NewTimer(time.Hour),
	}
	if mode == policyModeNetworkExtension {
		fuse.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
		fuse.memoryDirector.Config.LowYieldCooldown = memoryDirectorDefaultLowYieldCooldown
		fuse.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
		fuse.memoryFuseGeneration = 7
		fuse.applyIOSMemoryFusePolicy()
	}
	return fuse
}

func TestIOSMemoryFuseThresholdAndIrreversibility(t *testing.T) {
	const mib = uint64(1024 * 1024)
	if iosMemoryFuseThreshold != 47*mib {
		t.Fatalf("fuse threshold=%d want %d", iosMemoryFuseThreshold, 47*mib)
	}
	if (newMemoryFuseTestTimer(policyModeMemoryLimit)).claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) {
		t.Fatal("non-iOS memory_limit policy must not trigger iOS fuse")
	}
	if (newMemoryFuseTestTimer(policyModeNetworkExtension)).claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold - 1}) {
		t.Fatal("one byte below threshold triggered fuse")
	}
	if (newMemoryFuseTestTimer(policyModeNetworkExtension)).claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold, footprintUnavailable: true}) {
		t.Fatal("invalid footprint sample triggered fuse")
	}
	missing := newMemoryFuseTestTimer(policyModeNetworkExtension)
	missing.memoryFuseReporter = nil
	if missing.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) || missing.memoryFuseClaimed {
		t.Fatal("missing reporter must not claim the terminal fuse")
	}
	for _, usage := range []uint64{iosMemoryFuseThreshold, 48 * mib} {
		fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
		if !fuse.claimIOSMemoryFuse(memorySample{usage: usage}) {
			t.Fatalf("usage=%d did not trigger fuse", usage)
		}
		if !fuse.memoryFuseClaimed || !fuse.reclaimStopped {
			t.Fatalf("usage=%d terminal state not set", usage)
		}
		reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
		if reporter.calls != 1 || reporter.generation != 7 || reporter.footprint != usage {
			t.Fatalf("usage=%d reporter calls=%d generation=%d footprint=%d", usage, reporter.calls, reporter.generation, reporter.footprint)
		}
		// A later low or invalid sample cannot clear the claim.
		if !fuse.claimIOSMemoryFuse(memorySample{usage: 1}) || !fuse.claimIOSMemoryFuse(memorySample{footprintUnavailable: true}) {
			t.Fatalf("usage=%d fuse did not remain terminal", usage)
		}
		if !fuse.memoryFuseClaimed || !fuse.reclaimStopped {
			t.Fatalf("usage=%d terminal state cleared", usage)
		}
		if reporter.calls != 1 {
			t.Fatalf("usage=%d terminal emitted again: calls=%d", usage, reporter.calls)
		}
	}
}

func TestIOSMemoryFusePressureAndPendingQueue(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.pressureInFlight = true
	fuse.pressureCallbacks.Add(1)
	fuse.pendingReclaim = &reclaimRequest{kind: reclaimPressure}
	s := &Service{logger: log.NewNOPFactory().Logger()}
	s.adaptiveTimer.Store(fuse)
	s.handleMemoryPressure(memorySample{usage: iosMemoryFuseThreshold})
	if !fuse.memoryFuseClaimed || !fuse.reclaimStopped || fuse.pendingReclaim != nil || fuse.pressureInFlight {
		t.Fatalf("pressure fuse state claimed=%v stopped=%v pending=%v pressureInFlight=%v", fuse.memoryFuseClaimed, fuse.reclaimStopped, fuse.pendingReclaim, fuse.pressureInFlight)
	}
	waitDone := make(chan struct{})
	go func() { fuse.pressureCallbacks.Wait(); close(waitDone) }()
	select {
	case <-waitDone:
	case <-time.After(time.Second):
		t.Fatal("pending pressure token was not released")
	}
}

func TestIOSMemoryFuseConcurrentClaimExactlyOnce(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	var wg sync.WaitGroup
	wins := make(chan bool, 16)
	for i := 0; i < 16; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			wins <- fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold})
		}()
	}
	wg.Wait()
	close(wins)
	for won := range wins {
		if !won {
			t.Fatal("a concurrent caller neither claimed nor observed terminal")
		}
	}
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	if reporter.calls != 1 || !fuse.memoryFuseClaimed {
		t.Fatalf("concurrent claims=%d terminal=%v", reporter.calls, fuse.memoryFuseClaimed)
	}
}

func TestIOSMemoryFuseOngoingCrisisReturnsWithoutWaiting(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.inFlightReclaim = reclaimCrisis
	fuse.crisisInFlight = true
	fuse.pressureCallbacks.Add(1)
	fuse.releaseAccess.Lock() // an executor already in its destructive section holds this
	done := make(chan bool, 1)
	go func() { done <- fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) }()
	select {
	case claimed := <-done:
		if !claimed {
			t.Fatal("ongoing crisis claim failed")
		}
	case <-time.After(time.Second):
		t.Fatal("fuse claim deadlocked behind in-flight crisis/releaseAccess")
	}
	fuse.releaseAccess.Unlock()
	fuse.pressureCallbacks.Done()
}

func TestIOSMemoryFuseDropsEveryPendingKindWithoutDiagnostics(t *testing.T) {
	kinds := []reclaimKind{reclaimIdle, reclaimPostClose, reclaimPressure, reclaimCrisis, reclaimDirector, reclaimDirectorRestore}
	for _, kind := range kinds {
		fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
		fuse.pendingReclaim = &reclaimRequest{kind: kind}
		fuse.postCloseRequested = true
		fuse.pendingPressureBaseline = true
		fuse.pressureCallbacks.Add(1)
		if !fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) || fuse.pendingReclaim != nil ||
			fuse.postCloseRequested || fuse.pendingPressureBaseline || !fuse.reclaimStopped {
			t.Fatalf("kind=%v pending not fully dropped after fuse", kind)
		}
		done := make(chan struct{})
		go func() { fuse.pressureCallbacks.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(time.Second):
			t.Fatalf("kind=%v callback token leaked", kind)
		}
		if fuse.memoryFuseReporter.(*memoryFuseTestReporter).calls != 1 {
			t.Fatalf("kind=%v expected exactly one terminal emit", kind)
		}
	}
}

func TestIOSMemoryFuseStopRaceNoDeadlock(t *testing.T) {
	for iteration := 0; iteration < 20; iteration++ {
		fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
		start := make(chan struct{})
		var wg sync.WaitGroup
		var claimed bool
		wg.Add(2)
		go func() { defer wg.Done(); <-start; _ = fuse.stop() }()
		go func() {
			defer wg.Done()
			<-start
			claimed = fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold})
		}()
		close(start)
		done := make(chan struct{})
		go func() { wg.Wait(); close(done) }()
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			t.Fatalf("iteration %d stop/claim deadlocked", iteration)
		}
		calls := fuse.memoryFuseReporter.(*memoryFuseTestReporter).calls
		if (claimed && calls != 1) || (!claimed && calls != 0) {
			t.Fatalf("iteration %d claimed=%v reporter calls=%d", iteration, claimed, calls)
		}
	}
}

func TestIOSMemoryFuseTriggeredCadenceAndRestore(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.state = pressureStateTriggered
	if got := fuse.intervalForStateConsumingUrgent(false); got != 2*time.Second {
		t.Fatalf("regular cadence must stay2s; got%s", got)
	}
	fuse.state = pressureStateArmed
	if got := fuse.intervalForStateConsumingUrgent(false); got != 4*time.Second {
		t.Fatalf("restored regular ramp=%s want4s after floor2s", got)
	}
	other := newMemoryFuseTestTimer(policyModeMemoryLimit)
	other.state = pressureStateTriggered
	if got := other.intervalForStateConsumingUrgent(false); got != 2*time.Second {
		t.Fatalf("non-iOS cadence changed:%s", got)
	}
}

// armLightweightTestTick installs a stopped timer as the lightweight callback
// handle. The production timer is a 100ms AfterFunc; tests invoke the callback
// directly so ordering and absence of full-poll work are deterministic.
func armLightweightTestTick(fuse *adaptiveTimer) uint64 {
	fuse.access.Lock()
	defer fuse.access.Unlock()
	fuse.memoryFuseTickToken++
	token := fuse.memoryFuseTickToken
	stopped := time.NewTimer(time.Hour)
	stopped.Stop()
	fuse.memoryFuseTickTimer = stopped
	return token
}

func TestIOSMemoryFuseLightweightTickGating(t *testing.T) {
	newEligible := func() *adaptiveTimer {
		fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
		return fuse
	}
	checkUnarmed := func(name string, fuse *adaptiveTimer) {
		t.Helper()
		fuse.access.Lock()
		fuse.syncIOSMemoryFuseTickLocked()
		armed := fuse.memoryFuseTickTimer != nil
		fuse.access.Unlock()
		if armed {
			t.Fatalf("%s: lightweight ticker armed", name)
		}
	}
	for _, state := range []pressureState{pressureStateNormal, pressureStateArmed, pressureStateTriggered} {
		eligible := newEligible()
		eligible.state = state
		eligible.access.Lock()
		eligible.syncIOSMemoryFuseTickLocked()
		armed := eligible.memoryFuseTickTimer
		eligible.access.Unlock()
		if armed == nil {
			t.Fatalf("eligible NE reporter-backed timer in state %s did not arm lightweight tick", state)
		}
		eligible.access.Lock()
		eligible.stopIOSMemoryFuseTickLocked()
		eligible.access.Unlock()
	}
	checkUnarmed("non-NE policy", func() *adaptiveTimer {
		fuse := newMemoryFuseTestTimer(policyModeMemoryLimit)
		fuse.state = pressureStateTriggered
		return fuse
	}())
	checkUnarmed("missing reporter", func() *adaptiveTimer {
		fuse := newEligible()
		fuse.memoryFuseReporter = nil
		return fuse
	}())
	checkUnarmed("reporter unavailable", func() *adaptiveTimer {
		fuse := newEligible()
		fuse.memoryFuseReporter.(*memoryFuseTestReporter).available = false
		return fuse
	}())
	checkUnarmed("no bound generation", func() *adaptiveTimer {
		fuse := newEligible()
		fuse.memoryFuseGeneration = 0
		return fuse
	}())
}

func TestIOSMemoryFuseLightweightTickOnlySamplesAndClaims(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	// The cheap fuse sampler must work even when ordinary pressure state is Normal.
	fuse.state = pressureStateNormal
	samples := 0
	fullPollWork := 0
	usage := iosMemoryFuseThreshold - 1
	fuse.sampleFunc = func() memorySample {
		samples++
		return memorySample{usage: usage}
	}
	fuse.afterSampleHook = func() { fullPollWork++ }
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)

	token := armLightweightTestTick(fuse)
	fuse.lightweightMemoryFuseTick(token)
	if samples != 1 || fullPollWork != 0 || reporter.calls != 0 || fuse.memoryFuseClaimed {
		t.Fatalf("low lightweight tick samples=%d fullPollWork=%d reports=%d claimed=%v",
			samples, fullPollWork, reporter.calls, fuse.memoryFuseClaimed)
	}
	fuse.access.Lock()
	if fuse.memoryFuseTickTimer == nil || fuse.memoryFuseTickToken != token {
		fuse.access.Unlock()
		t.Fatal("non-terminal lightweight sample did not rearm same lightweight ticker")
	}
	fuse.stopIOSMemoryFuseTickLocked()
	fuse.access.Unlock()

	// Invalid footprint is still only the cheap sample+claim path.
	usage = iosMemoryFuseThreshold
	fuse.sampleFunc = func() memorySample {
		samples++
		return memorySample{usage: usage, footprintUnavailable: true}
	}
	token = armLightweightTestTick(fuse)
	fuse.lightweightMemoryFuseTick(token)
	if reporter.calls != 0 || fuse.memoryFuseClaimed || fullPollWork != 0 {
		t.Fatal("invalid footprint terminalized or invoked full poll work")
	}
	fuse.access.Lock()
	fuse.stopIOSMemoryFuseTickLocked()
	fuse.access.Unlock()

	// A valid high sample reaches the terminal decision and numeric report
	// without ever invoking poll's afterSampleHook or any Director detail read.
	fuse.sampleFunc = func() memorySample {
		samples++
		return memorySample{usage: iosMemoryFuseThreshold}
	}
	before := samples
	token = armLightweightTestTick(fuse)
	fuse.lightweightMemoryFuseTick(token)
	if samples != before+1 || fullPollWork != 0 || reporter.calls != 1 ||
		!fuse.memoryFuseClaimed || !fuse.reclaimStopped || reporter.generation != 7 ||
		reporter.footprint != iosMemoryFuseThreshold {
		t.Fatalf("high lightweight tick samplesDelta=%d fullPollWork=%d reports=%d claimed=%v generation=%d footprint=%d",
			samples-before, fullPollWork, reporter.calls, fuse.memoryFuseClaimed, reporter.generation, reporter.footprint)
	}
	fuse.access.Lock()
	disarmed := fuse.memoryFuseTickTimer == nil && fuse.memoryFuseTickToken != token
	fuse.access.Unlock()
	if !disarmed {
		t.Fatal("terminal lightweight claim did not disarm ticker")
	}
	fuse.lightweightMemoryFuseTick(token)
	if samples != before+1 || fullPollWork != 0 || reporter.calls != 1 {
		t.Fatal("stale lightweight callback sampled/reported after terminal claim")
	}
}

func TestIOSMemoryFuseLightweightTickDisarmsOnStopAndCapabilityLoss(t *testing.T) {
	lost := newMemoryFuseTestTimer(policyModeNetworkExtension)
	samples := 0
	lost.sampleFunc = func() memorySample { samples++; return memorySample{usage: iosMemoryFuseThreshold} }
	token := armLightweightTestTick(lost)
	lost.memoryFuseReporter.(*memoryFuseTestReporter).available = false
	lost.lightweightMemoryFuseTick(token)
	lost.access.Lock()
	if lost.memoryFuseTickTimer != nil || lost.memoryFuseTickToken == token || lost.memoryFuseClaimed {
		lost.access.Unlock()
		t.Fatal("lost reporter capability did not disarm lightweight tick")
	}
	lost.access.Unlock()
	if samples != 0 || lost.memoryFuseReporter.(*memoryFuseTestReporter).calls != 0 {
		t.Fatal("callback sampled or reported after capability loss")
	}

	stopped := newMemoryFuseTestTimer(policyModeNetworkExtension)
	samples = 0
	stopped.sampleFunc = func() memorySample { samples++; return memorySample{usage: iosMemoryFuseThreshold} }
	token = armLightweightTestTick(stopped)
	stopped.stop()
	stopped.access.Lock()
	disarmed := stopped.memoryFuseTickTimer == nil && stopped.memoryFuseTickToken != token
	stopped.access.Unlock()
	if !disarmed {
		t.Fatal("stop did not disarm lightweight ticker")
	}
	stopped.lightweightMemoryFuseTick(token)
	if samples != 0 || stopped.memoryFuseReporter.(*memoryFuseTestReporter).calls != 0 {
		t.Fatal("old lightweight tick ran after stop")
	}
}

func TestIOSMemoryFuseUnacknowledgedDeliveryRemainsTerminalWithoutDuplicateEmit(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	reporter.rejectAck = true
	if !fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) {
		t.Fatal("unacknowledged callback rolled back terminal claim")
	}
	if !fuse.memoryFuseClaimed || !fuse.reclaimStopped || reporter.calls != 1 {
		t.Fatalf("claimed=%v reclaimStopped=%v reporter attempts=%d", fuse.memoryFuseClaimed, fuse.reclaimStopped, reporter.calls)
	}
	// A later sample returns terminal immediately but never retries/reports from
	// the timer. Retention/retry belongs to the libbox wrapper that owns the
	// suspended host binding and its acknowledgement.
	reporter.rejectAck = false
	if !fuse.claimIOSMemoryFuse(memorySample{usage: 47 << 20}) || reporter.calls != 1 {
		t.Fatalf("terminal timer re-emitted: calls=%d", reporter.calls)
	}
}

func TestIOSMemoryFuseSuspendedInstalledReporterStillClaimsSameInstance(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	reporter.undeliverable = true
	if reporter.CanReportIOSMemoryFuse() {
		t.Fatal("fixture should be temporarily undeliverable")
	}
	if !reporter.HasIOSMemoryFuseReporter() || !fuse.iosMemoryFuseAttached() {
		t.Fatal("temporary undeliverability revoked installed same-instance capability")
	}
	if !fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) {
		t.Fatal("valid threshold crossing while suspended failed to record terminal claim")
	}
	if !fuse.memoryFuseClaimed || !fuse.reclaimStopped || reporter.calls != 1 ||
		reporter.generation != 7 || reporter.footprint != iosMemoryFuseThreshold {
		t.Fatalf("claimed=%v stopped=%v calls=%d gen=%d footprint=%d",
			fuse.memoryFuseClaimed, fuse.reclaimStopped, reporter.calls, reporter.generation, reporter.footprint)
	}
	// The footprint falling afterwards cannot clear the pending terminal, and
	// restoring delivery does not let the timer emit a duplicate.
	reporter.undeliverable = false
	if !fuse.claimIOSMemoryFuse(memorySample{usage: 20 << 20}) || reporter.calls != 1 {
		t.Fatalf("post-drop terminal state/emit changed: calls=%d", reporter.calls)
	}
}

func TestIOSMemoryFuseFinalReclaimPolicyAndLegacyFallback(t *testing.T) {
	const mib = uint64(1024 * 1024)
	if iosMemoryFuseTickInterval != 100*time.Millisecond {
		t.Fatalf("fuse sampler interval=%s want 100ms", iosMemoryFuseTickInterval)
	}
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	if fuse.effectiveThresholds() != (pressureThresholds{trigger: 42 * mib, armed: 38 * mib, resume: 33 * mib}) {
		t.Fatalf("fuse thresholds=%+v want 33/38/42 MiB", fuse.effectiveThresholds())
	}
	if fuse.zeroIdleSustain() != 30*time.Second || fuse.ordinaryReleaseInterval() != 10*time.Second ||
		fuse.idleReclaimCooldown() != 60*time.Second || fuse.ordinaryGCBenefitFloor() != 2*mib {
		t.Fatalf("fuse cadence: zeroIdle=%s release=%s cooldown=%s gcFloor=%d",
			fuse.zeroIdleSustain(), fuse.ordinaryReleaseInterval(), fuse.idleReclaimCooldown(), fuse.ordinaryGCBenefitFloor())
	}
	if !fuse.belowResume(memorySample{usage: 33*mib - 1}) || fuse.belowResume(memorySample{usage: 33 * mib}) {
		t.Fatal("empty-idle line must be inclusive at 33 MiB")
	}
	if !fuse.belowOrdinaryOpportunity(memorySample{usage: 38*mib - 1}) || fuse.belowOrdinaryOpportunity(memorySample{usage: 38 * mib}) {
		t.Fatal("ordinary evaluation line must be inclusive at 38 MiB")
	}
	if got := fuse.nextState(memorySample{usage: 38 * mib}); got != pressureStateArmed {
		t.Fatalf("38 MiB unified pressure state=%s want Armed", got)
	}
	if got := fuse.nextState(memorySample{usage: 42*mib - 1}); got != pressureStateArmed {
		t.Fatalf("42 MiB - 1 pressure state=%s want Armed", got)
	}
	if got := fuse.nextState(memorySample{usage: 42 * mib}); got != pressureStateTriggered {
		t.Fatalf("42 MiB pressure state=%s want Triggered", got)
	}
	fuse.state = pressureStateTriggered
	if got := fuse.nextState(memorySample{usage: 38*mib - 1}); got != pressureStateNormal {
		t.Fatalf("below 38 MiB must release unified pressure, got %s", got)
	}
	fuse.state = pressureStateTriggered
	if got := fuse.nextState(memorySample{usage: 38 * mib}); got != pressureStateTriggered {
		t.Fatalf("38 MiB boundary must keep unified pressure, got %s", got)
	}

	// Without the bound iOS reporter the historical ladder and cadences remain
	// byte-for-byte unchanged, including on NetworkExtension fixtures.
	legacy := newMemoryFuseTestTimer(policyModeNetworkExtension)
	legacy.memoryFuseReporter = nil
	legacy.memoryFuseGeneration = 0
	legacy.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	legacy.access.Lock()
	legacy.syncIOSMemoryFusePolicyLocked()
	legacy.access.Unlock()
	if legacy.effectiveThresholds() != (pressureThresholds{trigger: 40 * mib, armed: 30 * mib, resume: 23 * mib}) ||
		legacy.zeroIdleSustain() != 10*time.Second || legacy.ordinaryReleaseInterval() != time.Second ||
		legacy.idleReclaimCooldown() != 30*time.Second || legacy.ordinaryGCBenefitFloor() != 512*1024 {
		t.Fatalf("unbound legacy policy changed: thresholds=%+v zeroIdle=%s release=%s cooldown=%s gcFloor=%d",
			legacy.effectiveThresholds(), legacy.zeroIdleSustain(), legacy.ordinaryReleaseInterval(), legacy.idleReclaimCooldown(), legacy.ordinaryGCBenefitFloor())
	}
}

func TestIOSMemoryFuseNormalStateIgnoresOrdinaryGates(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	now := time.Unix(1_800_000_000, 0)
	fuse.now = func() time.Time { return now }
	fuse.state = pressureStateNormal
	fuse.lastRelease = now // ordinary minimum interval has not elapsed
	fuse.idleCooldownUntil = now.Add(time.Hour)
	fuse.memoryDirectorIdleCooldown = now.Add(time.Hour)
	fuse.ordinaryEvidencePending = true
	fuse.ordinaryEvidenceThisPoll = true
	fuse.ordinaryEvidenceUsage = 40 << 20
	fuse.zeroIdleActive = true
	fuse.pressureGCNoYield = pressureGCMaxNoYield
	fuse.pressureGCRuntimeConsumed = 1 << 30
	fuse.sampleFunc = func() memorySample { return memorySample{usage: iosMemoryFuseThreshold} }

	// Ordinary reclaim cooldowns, retained evidence, idle state and the GC gate
	// are all active above. None can delay or veto the terminal 47 MiB claim.
	if !fuse.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}) {
		t.Fatal("bound iOS fuse was vetoed by ordinary reclaim gates")
	}
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	if !fuse.memoryFuseClaimed || !fuse.reclaimStopped || reporter.calls != 1 || reporter.footprint != iosMemoryFuseThreshold {
		t.Fatalf("terminal state=%v stopped=%v calls=%d footprint=%d",
			fuse.memoryFuseClaimed, fuse.reclaimStopped, reporter.calls, reporter.footprint)
	}
}

func TestIOSMemoryFuseSamplerStartsWithTimerBeforeFirstFullPoll(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.timer.Stop()
	fuse.timer = nil
	fuse.sampleFunc = func() memorySample { return memorySample{usage: iosMemoryFuseThreshold - 1} }
	fuse.access.Lock()
	fuse.startLocked()
	armed := fuse.memoryFuseTickTimer != nil && fuse.timer != nil
	fuse.access.Unlock()
	if !armed {
		t.Fatal("timer start did not arm the independent 100 ms fuse sampler")
	}
	fuse.stop()
}

func TestIOSMemoryFusePolicyRequiresAttachedNetworkExtension(t *testing.T) {
	const mib = uint64(1024 * 1024)
	legacyThresholds := pressureThresholds{trigger: 40 * mib, armed: 30 * mib, resume: 23 * mib}
	for _, testCase := range []struct {
		name string
		mode policyMode
	}{
		{name: "network-extension-without-reporter", mode: policyModeNetworkExtension},
		{name: "explicit-memory-limit-with-reporter-capability", mode: policyModeMemoryLimit},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			fuse := newMemoryFuseTestTimer(testCase.mode)
			if testCase.mode == policyModeNetworkExtension {
				fuse.memoryFuseReporter = nil
				fuse.memoryFuseGeneration = 0
			} else {
				fuse.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
				fuse.memoryFuseGeneration = 7
			}
			fuse.limitThresholds = legacyThresholds
			fuse.memoryDirector.Config.LowYieldCooldown = 0
			if fuse.applyIOSMemoryFusePolicy() {
				t.Fatal("policy applied without an attached iOS NetworkExtension reporter")
			}
			// Config is immutable after construction; the cooldown lives in the
			// atomic snapshot and still resolves to the historical default.
			if fuse.memoryDirector.Config.LowYieldCooldown != 0 ||
				fuse.effectiveThresholds() != legacyThresholds ||
				fuse.currentIOSMemoryFusePolicy().lowYieldCooldown != memoryDirectorDefaultLowYieldCooldown ||
				fuse.zeroIdleSustain() != 10*time.Second || fuse.ordinaryReleaseInterval() != time.Second ||
				fuse.idleReclaimCooldown() != 30*time.Second || fuse.ordinaryGCBenefitFloor() != 512*1024 {
				t.Fatalf("unattached policy changed: thresholds=%+v cooldown=%s zeroIdle=%s release=%s idleCooldown=%s gcFloor=%d",
					fuse.effectiveThresholds(), fuse.currentIOSMemoryFusePolicy().lowYieldCooldown, fuse.zeroIdleSustain(),
					fuse.ordinaryReleaseInterval(), fuse.idleReclaimCooldown(), fuse.ordinaryGCBenefitFloor())
			}
		})
	}
}

func TestIOSMemoryFuseCapabilityChangesSwitchWholePolicyTogether(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	if fuse.effectiveThresholds() != (pressureThresholds{trigger: 42 * mib, armed: 38 * mib, resume: 33 * mib}) ||
		fuse.currentIOSMemoryFusePolicy().lowYieldCooldown != 60*time.Second {
		t.Fatalf("connected policy not coherent: %+v cooldown=%s", fuse.effectiveThresholds(), fuse.currentIOSMemoryFusePolicy().lowYieldCooldown)
	}
	reporter.available = false
	fuse.access.Lock()
	fuse.syncIOSMemoryFusePolicyLocked()
	fuse.access.Unlock()
	if fuse.effectiveThresholds() != canonicalNetworkExtensionPolicy.thresholds() ||
		fuse.currentIOSMemoryFusePolicy().lowYieldCooldown != memoryDirectorDefaultLowYieldCooldown ||
		fuse.zeroIdleSustain() != 10*time.Second || fuse.ordinaryReleaseInterval() != time.Second ||
		fuse.idleReclaimCooldown() != 30*time.Second || fuse.ordinaryGCBenefitFloor() != 512*1024 {
		t.Fatalf("retired capability mixed policy: thresholds=%+v cooldown=%s zeroIdle=%s release=%s idleCooldown=%s gcFloor=%d",
			fuse.effectiveThresholds(), fuse.currentIOSMemoryFusePolicy().lowYieldCooldown, fuse.zeroIdleSustain(),
			fuse.ordinaryReleaseInterval(), fuse.idleReclaimCooldown(), fuse.ordinaryGCBenefitFloor())
	}
	// Late registration uses the same single transition.
	reporter.available = true
	fuse.access.Lock()
	fuse.syncIOSMemoryFusePolicyLocked()
	fuse.access.Unlock()
	if fuse.effectiveThresholds() != (pressureThresholds{trigger: 42 * mib, armed: 38 * mib, resume: 33 * mib}) ||
		fuse.currentIOSMemoryFusePolicy().lowYieldCooldown != 60*time.Second ||
		fuse.zeroIdleSustain() != 30*time.Second || fuse.ordinaryReleaseInterval() != 10*time.Second ||
		fuse.idleReclaimCooldown() != 60*time.Second || fuse.ordinaryGCBenefitFloor() != 2*mib {
		t.Fatalf("late capability mixed policy: thresholds=%+v cooldown=%s zeroIdle=%s release=%s idleCooldown=%s gcFloor=%d",
			fuse.effectiveThresholds(), fuse.currentIOSMemoryFusePolicy().lowYieldCooldown, fuse.zeroIdleSustain(),
			fuse.ordinaryReleaseInterval(), fuse.idleReclaimCooldown(), fuse.ordinaryGCBenefitFloor())
	}
}

func TestIOSMemoryFusePolicySnapshotConcurrentTransitionAndExecutorGate(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	reclaimable := uint64(3 * mib)
	fuse.runtimeReclaimable = func() uint64 { return reclaimable }
	fuse.logger = log.NewNOPFactory().Logger()
	fuse.pressure = new(atomic.Uint32)
	fuse.reclaim = newReclaimObserver()
	fuse.sampleFunc = func() memorySample { return memorySample{usage: 30 * mib} }
	start := make(chan struct{})
	errs := make(chan string, 2)
	var wait sync.WaitGroup
	wait.Add(2)
	go func() {
		defer wait.Done()
		<-start
		for index := 0; index < 200; index++ {
			fuse.access.Lock()
			reporter.available = index%2 == 1
			fuse.access.Unlock()
			// Drive the real poll transition while an executor-facing gate reads
			// the immutable snapshot without taking access.
			fuse.poll()
			runtime.Gosched()
		}
	}()
	go func() {
		defer wait.Done()
		<-start
		for index := 0; index < 2000; index++ {
			snapshot := fuse.currentIOSMemoryFusePolicy()
			if snapshot.active {
				if snapshot.thresholds != (pressureThresholds{trigger: 42 * mib, armed: 38 * mib, resume: 33 * mib}) ||
					snapshot.lowYieldCooldown != 60*time.Second || snapshot.zeroIdleSustain() != 30*time.Second ||
					snapshot.ordinaryReleaseInterval() != 10*time.Second ||
					snapshot.idleReclaimCooldown() != 60*time.Second || snapshot.ordinaryGCBenefitFloor() != 2*mib {
					errs <- "active snapshot mixed thresholds/cadence/GC floor"
					return
				}
			} else if snapshot.thresholds != (pressureThresholds{trigger: 40 * mib, armed: 30 * mib, resume: 23 * mib}) ||
				snapshot.lowYieldCooldown != 30*time.Second || snapshot.zeroIdleSustain() != 10*time.Second ||
				snapshot.ordinaryReleaseInterval() != time.Second ||
				snapshot.idleReclaimCooldown() != 30*time.Second || snapshot.ordinaryGCBenefitFloor() != 512*1024 {
				errs <- "legacy snapshot mixed thresholds/cadence/GC floor"
				return
			}
			allowed, _ := fuse.evaluateFreeOSMemoryGate(memorySample{usage: 38 * mib}, "idle")
			if !allowed {
				errs <- "3 MiB runtime-reclaimable should allow both legacy and fuse GC floors"
				return
			}
			runtime.Gosched()
		}
	}()
	close(start)
	wait.Wait()
	close(errs)
	for message := range errs {
		t.Fatal(message)
	}
}

func TestIOSMemoryFusePendingLegacyReclaimKeepsPolicyUntilRetired(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	reporter.available = false
	fuse.access.Lock()
	fuse.syncIOSMemoryFusePolicyLocked()
	fuse.pendingReclaim = &reclaimRequest{kind: reclaimIdle}
	reporter.available = true
	fuse.syncIOSMemoryFusePolicyLocked()
	fuse.access.Unlock()
	if fuse.policyActive() || fuse.effectiveThresholds() != canonicalNetworkExtensionPolicy.thresholds() ||
		fuse.zeroIdleSustain() != 10*time.Second {
		t.Fatalf("pending legacy request lost its policy: active=%v thresholds=%+v zeroIdle=%s",
			fuse.policyActive(), fuse.effectiveThresholds(), fuse.zeroIdleSustain())
	}
	// The executor has removed the old-policy request. The next poll may now publish
	// the capability transition for newly admitted work.
	fuse.access.Lock()
	fuse.pendingReclaim = nil
	fuse.syncIOSMemoryFusePolicyLocked()
	fuse.access.Unlock()
	if !fuse.policyActive() || fuse.effectiveThresholds() != (pressureThresholds{trigger: 42 * mib, armed: 38 * mib, resume: 33 * mib}) ||
		fuse.zeroIdleSustain() != 30*time.Second {
		t.Fatalf("retired pending request did not release policy transition: active=%v thresholds=%+v zeroIdle=%s",
			fuse.policyActive(), fuse.effectiveThresholds(), fuse.zeroIdleSustain())
	}
}

func TestIOSMemoryFusePollQueuedLegacyReclaimExecutesAfterLateCapability(t *testing.T) {
	fixture := newZeroIdleFixture(t, 24)
	timer := fixture.adaptiveTimer
	reporter := &memoryFuseTestReporter{available: false, bound: 7}
	timer.memoryFuseReporter = reporter
	timer.memoryFuseGeneration = 7

	entered := make(chan struct{})
	release := make(chan struct{})
	var releaseOnce sync.Once
	releaseWorker := func() {
		releaseOnce.Do(func() {
			timer.access.Lock()
			timer.beforeReclaimClaimHook = nil
			timer.access.Unlock()
			close(release)
		})
	}
	defer releaseWorker()
	timer.access.Lock()
	timer.beforeReclaimClaimHook = func() {
		close(entered)
		<-release
	}
	timer.access.Unlock()
	// Real poll admits a legacy zero-idle pass at 24 MiB after its 10 s delay.
	fixture.poll()
	fixture.advance(defaultZeroIdleSustain)
	fixture.poll()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("legacy executor did not park before claiming the queued zero-idle request")
	}
	timer.access.Lock()
	pending := timer.pendingReclaim
	timer.access.Unlock()
	if pending == nil || pending.kind != reclaimIdle {
		t.Fatalf("expected queued legacy idle request, got %+v", pending)
	}
	// Capability arrives while that old-policy request is pending. Its next poll
	// must not switch the snapshot out from under the queued/executing work.
	reporter.available = true
	fixture.poll()
	if timer.policyActive() || timer.effectiveThresholds() != canonicalNetworkExtensionPolicy.thresholds() ||
		timer.zeroIdleSustain() != 10*time.Second {
		t.Fatalf("capability switched queued request: active=%v thresholds=%+v zeroIdle=%s",
			timer.policyActive(), timer.effectiveThresholds(), timer.zeroIdleSustain())
	}
	releaseWorker()
	waitForReclaimActions(t, timer, fixture.observer, fixture.clock, 1)
	if got := fixture.recordedOrder(); len(got) != 3 || got[0] != "cache" || got[1] != "pools" || got[2] != "runtime" {
		t.Fatalf("legacy admitted request did not execute under its own full ladder: %v", got)
	}
	// Once the old request is no longer pending or in flight, a later real poll
	// publishes the new-policy snapshot. The 24 MiB footprint is now below its
	// 33 MiB zero-idle admission line, so no second pass is admitted.
	fixture.poll()
	if !timer.policyActive() ||
		timer.effectiveThresholds() != (pressureThresholds{trigger: 42 << 20, armed: 38 << 20, resume: 33 << 20}) ||
		timer.zeroIdleSustain() != 30*time.Second {
		t.Fatalf("post-drain poll did not publish fuse policy: active=%v thresholds=%+v zeroIdle=%s",
			timer.policyActive(), timer.effectiveThresholds(), timer.zeroIdleSustain())
	}
	if fixture.actions() != 1 {
		t.Fatalf("new policy admitted another pass below 33 MiB: actions=%d", fixture.actions())
	}
}

func TestIOSMemoryFuseRealtimeCapabilityWinsDuringLegacyCrisisWithoutDiagnostics(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fixture := newCrisisCheapFixture(t, 24)
	timer := fixture.adaptiveTimer
	timer.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	reporter := &memoryFuseTestReporter{available: false, bound: 7}
	timer.memoryFuseReporter = reporter
	timer.memoryFuseGeneration = 7
	if timer.policyActive() || timer.iosMemoryFuseAttached() {
		t.Fatal("legacy crisis test must begin without active fuse capability")
	}
	gcCalls := 0
	timer.freeOSMemory = func() { gcCalls++ }
	timer.trimCaches = func(context.Context) int {
		// Capability becomes available while legacy cache cleanup is in flight.
		// Diagnostics are disabled, so the realtime post-cache check is the only
		// fence before the next layer.
		reporter.available = true
		fixture.usage.Store(iosMemoryFuseThreshold)
		return 0
	}
	if timer.crisisCheapPhaseRevokesWithTrace(&reclaimRequest{kind: reclaimCrisis}, nil) {
		t.Fatal("legacy crisis claimed recovery after its effective footprint reached 47 MiB")
	}
	if gcCalls != 0 || !timer.memoryFuseClaimed || reporter.calls != 1 || reporter.footprint != 47*mib {
		t.Fatalf("realtime capability fence failed: gc=%d claimed=%v calls=%d footprint=%d",
			gcCalls, timer.memoryFuseClaimed, reporter.calls, reporter.footprint)
	}
}

func TestIOSMemoryFuseArmedOrdinaryGCRegEnforcesTwoMiBFloor(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	reclaimable := uint64(2*mib - 1)
	fuse.runtimeReclaimable = func() uint64 { return reclaimable }
	sample := memorySample{usage: 38 * mib} // Armed; old gate short-circuited here.
	if allowed, _ := fuse.evaluateFreeOSMemoryGate(sample, "idle"); allowed {
		t.Fatal("ordinary iOS GC bypassed 2 MiB floor at Armed")
	}
	reclaimable = 2 * mib
	if allowed, _ := fuse.evaluateFreeOSMemoryGate(sample, "idle"); !allowed {
		t.Fatal("ordinary iOS GC denied at exactly 2 MiB reclaimable")
	}
}

func TestIOSMemoryFuseQuietCannotConsumeSustainedIdleOneShot(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.zeroIdleActive = true
	fuse.runtimeReclaimable = func() uint64 { return 8 * mib }
	if fuse.quietOpportunityLocked(memorySample{usage: 32 * mib}, 0) {
		t.Fatal("bound iOS ran legacy quiet pass below the 33 MiB idle line")
	}
	if fuse.zeroIdleConsumed {
		t.Fatal("legacy quiet path consumed the 33 MiB / 30 s one-shot")
	}
}

func TestIOSMemoryFuseOrdinaryReclaimFootprintReaching47StopsBeforeAnyLayer(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	trimCalls, poolCalls := 0, 0
	fuse.lastUsage = 46 * mib
	fuse.trimCaches = func(context.Context) int { trimCalls++; return 1 }
	fuse.trimMemory = func(context.Context) { poolCalls++ }
	fuse.readUsage = func() uint64 { return iosMemoryFuseThreshold }
	fuse.releaseIdleMemory(memorySample{usage: 40 * mib}, 1)
	if trimCalls != 0 || poolCalls != 0 {
		t.Fatalf("ordinary reclaim executed layers after valid 47 MiB read: cache=%d pools=%d", trimCalls, poolCalls)
	}
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	if !fuse.memoryFuseClaimed || reporter.calls != 1 || reporter.footprint != iosMemoryFuseThreshold {
		t.Fatalf("ordinary footprint read did not claim terminal exactly once: claimed=%v calls=%d footprint=%d",
			fuse.memoryFuseClaimed, reporter.calls, reporter.footprint)
	}
}

func TestIOSMemoryFusePressureReclaimFootprintReaching47StopsBeforeCacheOrGC(t *testing.T) {
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.reclaim = newReclaimObserver()
	fuse.readUsage = func() uint64 { return iosMemoryFuseThreshold }
	fuse.releaseNetwork = func(context.Context) { t.Fatal("pressure reclaim reset network after terminal footprint read") }
	fuse.freeOSMemory = func() { t.Fatal("pressure reclaim ran GC after terminal footprint read") }
	if fuse.runPressureReclaim() {
		t.Fatal("pressure reclaim reported covered after terminal footprint read")
	}
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	if !fuse.memoryFuseClaimed || reporter.calls != 1 || reporter.footprint != iosMemoryFuseThreshold {
		t.Fatalf("pressure footprint read did not claim terminal exactly once: claimed=%v calls=%d footprint=%d",
			fuse.memoryFuseClaimed, reporter.calls, reporter.footprint)
	}
}

func TestIOSMemoryFuseCrisisSettledResampleReaching47StopsBeforeNetworkReset(t *testing.T) {
	const mib = uint64(1024 * 1024)
	fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
	fuse.logger = log.NewNOPFactory().Logger()
	usage := []uint64{42 * mib, 42 * mib, 42 * mib, 42 * mib, 47 * mib}
	next := 0
	fuse.sampleFunc = func() memorySample {
		value := usage[min(next, len(usage)-1)]
		next++
		return memorySample{usage: value}
	}
	trimCalls := 0
	fuse.trimCaches = func(context.Context) int { trimCalls++; return 1 }
	fuse.freeOSMemory = func() {}
	fuse.releaseNetwork = func(context.Context) { t.Fatal("network reset ran after the post-GC settled reading reached 47 MiB") }
	request := &reclaimRequest{kind: reclaimCrisis}
	if fuse.fuseStopsCrisisDecision(fuse.readSample()) {
		t.Fatal("entry reading below threshold unexpectedly claimed")
	}
	// Keep the exact five-reading sequence for the actual cheap path after the entry read.
	next = 1
	if fuse.crisisCheapPhaseRevokesWithTrace(request, nil) {
		t.Fatal("cheap phase revoked after its settled reading triggered the fuse")
	}
	reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
	if trimCalls != 1 || !fuse.memoryFuseClaimed || reporter.calls != 1 || reporter.footprint != 47*mib {
		t.Fatalf("settled resample path: trim=%d claimed=%v calls=%d footprint=%d readings=%d",
			trimCalls, fuse.memoryFuseClaimed, reporter.calls, reporter.footprint, next)
	}
	if !fuse.fuseStopsCrisisDecision(memorySample{usage: 1}) {
		t.Fatal("crisis continued after the settled-reading claim")
	}
}

func TestIOSMemoryFuseCrisisDiagnosticFootprintChecksStopBeforeNextAction(t *testing.T) {
	const mib = uint64(1024 * 1024)
	for _, reportOnly := range []bool{false, true} {
		name := "cheap-phase-before-gc"
		if reportOnly {
			name = "report-only-before-collection"
		}
		t.Run(name, func(t *testing.T) {
			fuse := newMemoryFuseTestTimer(policyModeNetworkExtension)
			fuse.logger = log.NewNOPFactory().Logger()
			fuse.diagnostics.Store(newMemoryDiagnosticObserver(nil))
			fuse.reclaim = newReclaimObserver()
			fuse.sampleFunc = func() memorySample { return memorySample{usage: 42 * mib} }
			fuse.readUsage = func() uint64 { return iosMemoryFuseThreshold }
			trimCalls, gcCalls, resetCalls := 0, 0, 0
			fuse.trimCaches = func(context.Context) int { trimCalls++; return 1 }
			fuse.freeOSMemory = func() { gcCalls++ }
			fuse.releaseNetwork = func(context.Context) { resetCalls++ }

			continued := fuse.runCrisisReclaim(&reclaimRequest{kind: reclaimCrisis, reportOnly: reportOnly})
			if continued || trimCalls != 1 || gcCalls != 0 || resetCalls != 0 {
				t.Fatalf("reportOnly=%v continued=%v trim=%d gc=%d reset=%d", reportOnly, continued, trimCalls, gcCalls, resetCalls)
			}
			reporter := fuse.memoryFuseReporter.(*memoryFuseTestReporter)
			if !fuse.memoryFuseClaimed || reporter.calls != 1 || reporter.footprint != 47*mib {
				t.Fatalf("reportOnly=%v diagnostic footprint read did not claim once: claimed=%v calls=%d footprint=%d",
					reportOnly, fuse.memoryFuseClaimed, reporter.calls, reporter.footprint)
			}
		})
	}
}
