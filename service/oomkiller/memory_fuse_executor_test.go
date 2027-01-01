package oomkiller

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestIOSMemoryFuseTerminalAfterNonCrisisClaimGrantAbortsBeforeAction(t *testing.T) {
	for _, testCase := range []struct {
		name  string
		kind  reclaimKind
		setup func(*adaptiveTimer, *atomic.Int32)
	}{
		{
			name: "idle",
			kind: reclaimIdle,
			setup: func(timer *adaptiveTimer, action *atomic.Int32) {
				timer.trimCaches = func(context.Context) int { action.Add(1); return 0 }
				timer.trimMemory = func(context.Context) { action.Add(1) }
				timer.freeOSMemory = func() { action.Add(1) }
			},
		},
		{
			name: "postClose",
			kind: reclaimPostClose,
			setup: func(timer *adaptiveTimer, action *atomic.Int32) {
				timer.trimCaches = func(context.Context) int { action.Add(1); return 0 }
				timer.trimMemory = func(context.Context) { action.Add(1) }
				timer.freeOSMemory = func() { action.Add(1) }
			},
		},
		{
			name: "pressure",
			kind: reclaimPressure,
			setup: func(timer *adaptiveTimer, action *atomic.Int32) {
				timer.cleanupHook = func() { action.Add(1) }
				timer.freeOSMemory = func() { action.Add(1) }
			},
		},
		{
			name: "director",
			kind: reclaimDirector,
			setup: func(timer *adaptiveTimer, action *atomic.Int32) {
				timer.memoryDirectorBeforeEffectHook = func() { action.Add(1) }
				timer.trimCaches = func(context.Context) int { action.Add(1); return 0 }
			},
		},
		{
			name: "directorRestore",
			kind: reclaimDirectorRestore,
			setup: func(timer *adaptiveTimer, action *atomic.Int32) {
				timer.memoryDirectorBeforeEffectHook = func() { action.Add(1) }
			},
		},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			timer := newMemoryFuseTestTimer(policyModeNetworkExtension)
			var action atomic.Int32
			testCase.setup(timer, &action)
			entered := make(chan struct{})
			release := make(chan struct{})
			timer.beforeReclaimActionHook = func(kind reclaimKind) {
				if kind != testCase.kind {
					t.Errorf("paused kind=%d want=%d", kind, testCase.kind)
				}
				close(entered)
				<-release
			}
			done := make(chan struct{})
			go func() {
				defer close(done)
				timer.runReclaim(&reclaimRequest{kind: testCase.kind, sample: memorySample{usage: iosMemoryFuseThreshold}})
			}()
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("executor did not reach post-grant pre-action hook")
			}
			require.Zero(t, action.Load(), "action started before terminal claim")
			require.True(t, timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}))
			require.Zero(t, action.Load(), "action started while executor was parked after terminal claim")
			close(release)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("executor did not unwind after terminal claim")
			}
			require.Zero(t, action.Load(), "aborted non-crisis executor called an owner or destructive action")
			reporter := timer.memoryFuseReporter.(*memoryFuseTestReporter)
			require.Equal(t, 1, reporter.calls)
			require.True(t, timer.memoryFuseClaimed)
			if !timer.releaseAccess.TryLock() {
				t.Fatal("executor returned while still holding releaseAccess")
			}
			timer.releaseAccess.Unlock()
			// A second terminal observation observes the existing claim and never emits again.
			require.True(t, timer.claimIOSMemoryFuse(memorySample{usage: 47 << 20}))
			require.Equal(t, 1, reporter.calls)
		})
	}
}

func TestIOSMemoryFuseTerminalDuringInFlightIdleOrPostCloseStopsNextLayer(t *testing.T) {
	for _, kind := range []reclaimKind{reclaimIdle, reclaimPostClose} {
		name := "idle"
		if kind == reclaimPostClose {
			name = "postClose"
		}
		t.Run(name, func(t *testing.T) {
			fixture, _, _ := newObservedTimer(t)
			timer := fixture.adaptiveTimer
			timer.policyMode = policyModeNetworkExtension
			timer.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
			timer.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
			timer.memoryFuseGeneration = 7
			entered := make(chan struct{})
			release := make(chan struct{})
			timer.trimCaches = func(context.Context) int {
				fixture.note("cache")
				close(entered)
				<-release
				return 0
			}
			timer.trimMemory = func(context.Context) { fixture.note("pools") }
			timer.freeOSMemory = func() { fixture.note("runtime") }
			done := make(chan struct{})
			go func() {
				defer close(done)
				timer.runReclaim(&reclaimRequest{kind: kind, sample: memorySample{usage: iosMemoryFuseThreshold}})
			}()
			select {
			case <-entered:
			case <-time.After(2 * time.Second):
				t.Fatal("in-flight executor did not start L1")
			}
			// The already-authorized L1 owner is in flight. Terminal claim must not deadlock
			// waiting for it; after it returns, no L2/L3 may begin.
			require.True(t, timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}))
			close(release)
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				t.Fatal("in-flight executor did not unwind after terminal claim")
			}
			require.Equal(t, []string{"cache"}, fixture.recordedOrder(), "a layer after L1 started after terminal fuse")
			reporter := timer.memoryFuseReporter.(*memoryFuseTestReporter)
			require.Equal(t, 1, reporter.calls)
			if !timer.releaseAccess.TryLock() {
				t.Fatal("in-flight executor did not release releaseAccess")
			}
			timer.releaseAccess.Unlock()
		})
	}
}

func TestIOSMemoryFuseTerminalDuringDirectorBeforeEffectBlocksOwner(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	entered := make(chan struct{})
	release := make(chan struct{})
	var once atomic.Bool
	timer.access.Lock()
	timer.memoryDirectorBeforeEffectHook = func() {
		if once.CompareAndSwap(false, true) {
			close(entered)
		}
		<-release
	}
	timer.access.Unlock()

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("director executor did not park after permit/selection checks before owner effect")
	}

	// Another goroutine (the poll/fuse timer) makes the terminal claim while the
	// Director executor is parked after its permit checks and before its owner call.
	// The reporter is installed now because the 46 MiB Director probe footprint is
	// also at the fuse line, and a poll after installation would claim the fuse itself.
	timer.access.Lock()
	timer.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
	timer.memoryFuseGeneration = 7
	timer.access.Unlock()
	require.True(t, timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}))
	close(release)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond,
		"Director executor did not finish and clear its in-flight state")
	after := host.router.MemoryCacheStats()
	require.Equal(t, initial.UsedBytes, after.UsedBytes, "fuse must revoke the ungranted Director owner call")
	require.Equal(t, initial.ExactEntries, after.ExactEntries)
	require.Equal(t, initial.LimitBytes, after.LimitBytes)
	require.Equal(t, 1, timer.memoryFuseReporter.(*memoryFuseTestReporter).calls)
	if !timer.releaseAccess.TryLock() {
		t.Fatal("Director executor did not release releaseAccess after fuse revocation")
	}
	timer.releaseAccess.Unlock()
}

func TestIOSMemoryFuseTerminalDuringInFlightPressureFinishesAndReleases(t *testing.T) {
	timer := newMemoryFuseTestTimer(policyModeNetworkExtension)
	timer.limitThresholds = canonicalNetworkExtensionPolicy.thresholds()
	// Park the pressure action below the terminal line; this test injects the
	// terminal report only after the action is already in flight.
	timer.readUsage = func() uint64 { return 40 << 20 }
	timer.pressure = &atomic.Uint32{}
	fixture := &layeredTimer{adaptiveTimer: timer}
	timer.reclaim = newReclaimObserver()
	timer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }
	entered := make(chan struct{})
	release := make(chan struct{})
	var pressureActions atomic.Int32
	timer.cleanupHook = func() {
		pressureActions.Add(1)
		close(entered)
		<-release
	}
	timer.freeOSMemory = func() { fixture.note("runtime") }
	done := make(chan struct{})
	go func() {
		defer close(done)
		timer.runReclaim(&reclaimRequest{kind: reclaimPressure})
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("pressure executor did not enter its already-authorized in-flight action")
	}
	require.True(t, timer.claimIOSMemoryFuse(memorySample{usage: iosMemoryFuseThreshold}))
	// The combined pressure action is already in flight and owns releaseAccess. The
	// terminal claim returns without deadlocking; releasing its hook lets it finish.
	close(release)
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatal("in-flight pressure action deadlocked after terminal claim")
	}
	require.Equal(t, int32(1), pressureActions.Load(), "pressure action did not finish exactly once")
	require.Equal(t, 1, timer.memoryFuseReporter.(*memoryFuseTestReporter).calls)
	require.Zero(t, fixture.frees, "freeOSMemoryNowFor started after the terminal fuse won during cleanupHook")
	if !timer.releaseAccess.TryLock() {
		t.Fatal("pressure action did not release releaseAccess")
	}
	timer.releaseAccess.Unlock()
	// A later executor attempt observes the terminal state and performs no action.
	timer.runReclaim(&reclaimRequest{kind: reclaimPressure})
	require.Equal(t, int32(1), pressureActions.Load(), "terminal pressure executor restarted later")
	require.Zero(t, fixture.frees, "GC ran after terminal pressure executor attempt")
}

func TestIOSMemoryFuseExtraCrisisSamplingGatedToEnabledIOSPath(t *testing.T) {
	// Flag-false/non-iOS parity: with no attached reporter the crisis path
	// keeps its original five readSample calls (entry/cheap/re-measure/reset
	// accounting). The fuse-only post-cache recheck must not add a sixth call.
	fixture := newCrisisCheapFixture(t, 46)
	var samples atomic.Int32
	originalSample := fixture.sampleFunc
	fixture.sampleFunc = func() memorySample {
		samples.Add(1)
		return originalSample()
	}
	fixture.runCrisis(t)
	require.Equal(t, int32(5), samples.Load(),
		"disabled iOS NE path performed fuse-only extra crisis sampling")
	require.Equal(t, int32(1), fixture.resets.Load(), "original crisis reset behavior changed")

	// A published generation snapshot with no installed reporter is exactly
	// what startTimer receives from a bare TUN. It must not look attached.
	snapshotOnly := newCrisisCheapFixture(t, 46)
	snapshotOnly.memoryFuseReporter = &memoryFuseTestReporter{available: false, bound: 7}
	snapshotOnly.memoryFuseGeneration = 7
	samples.Store(0)
	originalEnabledSample := snapshotOnly.sampleFunc
	snapshotOnly.sampleFunc = func() memorySample {
		samples.Add(1)
		return originalEnabledSample()
	}
	require.False(t, snapshotOnly.iosMemoryFuseAttached())
	snapshotOnly.runCrisis(t)
	require.Equal(t, int32(5), samples.Load(),
		"published TUN with no installed reporter performed fuse-only crisis sampling")
	require.Equal(t, int32(1), snapshotOnly.resets.Load())
	// Late registration flips actual capability while retaining the snapshot.
	snapshotOnly.memoryFuseReporter.(*memoryFuseTestReporter).available = true
	require.True(t, snapshotOnly.iosMemoryFuseAttached())

	disabled := newMemoryFuseTestTimer(policyModeNetworkExtension)
	disabled.memoryFuseReporter = nil
	disabled.memoryFuseGeneration = 7
	require.False(t, disabled.iosMemoryFuseAttached())
	require.False(t, disabled.fuseStopsCrisisDecision(memorySample{usage: 47 << 20}))
	require.False(t, disabled.memoryFuseClaimed)

	nonIOS := newMemoryFuseTestTimer(policyModeMemoryLimit)
	nonIOS.memoryFuseReporter = &memoryFuseTestReporter{available: true, bound: 7}
	nonIOS.memoryFuseGeneration = 7
	require.False(t, nonIOS.iosMemoryFuseAttached())
	require.False(t, nonIOS.fuseStopsCrisisDecision(memorySample{usage: 47 << 20}),
		"non-iOS path consulted fuse terminal state")
	require.False(t, nonIOS.memoryFuseClaimed)
	require.Zero(t, nonIOS.memoryFuseReporter.(*memoryFuseTestReporter).calls)
}
