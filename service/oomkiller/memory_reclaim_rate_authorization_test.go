package oomkiller

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/route"
	"github.com/stretchr/testify/require"
)

func rateAuthStopTimer(timer *adaptiveTimer) {
	timer.access.Lock()
	if timer.timer != nil {
		timer.timer.Stop()
	}
	timer.access.Unlock()
}

func rateAuthStateSnapshot(timer *adaptiveTimer) (state pressureState, confirmed pressureState, owed bool) {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.state, timer.pressureGCConfirmedLevel, timer.crisisOwed
}

// enableFastRateForecast mirrors the real iOS NE configuration used by the r7 reproducer:
// 50 MiB budget / 100 ms minimum interval, with 30 -> 38 MiB over 60 ms. The short baseline
// uses wall time because pressureGrowthRateTriggered is the production pure predicate.
func enableFastRateForecast(timer *adaptiveTimer) {
	timer.access.Lock()
	timer.minInterval = defaultMinInterval
	timer.maxInterval = 10 * time.Second
	timer.memoryLimit = 50 << 20
	timer.killerDisabled = false
	timer.lastRelease = time.Time{}
	timer.pendingPressureBaseline = false
	timer.forceMinInterval = false
	timer.pressureBaseline = memorySample{usage: 30 << 20}
	timer.pressureBaselineTime = time.Now().Add(-60 * time.Millisecond)
	timer.access.Unlock()
}

// TestRateAuthorizationNE38Then40OnlyOneResetPerEpisode is the r7 blocker on the real iOS NE
// host fixture. 30->38 MiB /60 ms escalates the effective warning band, but the first measured
// 40 MiB sample is still required before the destructive network reset. Stable 38, an
// unmeasured poll before authorization, and 35/34 after one authorized pass never add a second
// reset. A new measured crossing after leaving the old episode gets its own single reset.
func TestRateAuthorizationNE38Then40OnlyOneResetPerEpisode(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }

	// Prime an Armed state and the lazy-owner generation with the release gate closed.
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.lastRelease = *host.clock
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))

	enableFastRateForecast(timer)
	host.pollStable()
	rateAuthStopTimer(timer)
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer),
		"the effective band is still escalated for early warning")
	_, measuredBand, owed := rateAuthStateSnapshot(timer)
	require.True(t, owed, "measured trigger authorization is still owed")
	require.Equal(t, pressureStateArmed, measuredBand,
		"38 MiB is Armed by measured thresholds, not Triggered")
	forecast := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, forecast.Kind, forecast.Reason)
	require.NotEqual(t, MemoryDirectorKindRetireFlow, forecast.Action.Kind)
	require.Equal(t, resourceguard.LevelArmed, forecast.Action.Level,
		"early protective Director work stays at the measured Armed level")
	require.NotEqual(t, MemoryDirectorKindRuntimeGC, forecast.Action.Kind)
	require.NotEqual(t, MemoryDirectorKindNetworkReset, forecast.Action.Kind)
	host.waitDirectorExecuted(t)
	rateAuthStopTimer(timer)
	require.Zero(t, resets.Load(), "38 MiB forecast must never call releaseNetworkMemory")

	// Sustained 38 MiB with no new measurement at the 40 MiB trigger never authorizes a reset.
	for index := 0; index < 3; index++ {
		host.advance(2 * time.Second)
		host.setUsage(38)
		host.pollStable()
		rateAuthStopTimer(timer)
		require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
		require.Zero(t, resets.Load(), "sustained below-trigger forecast must not reset")
	}
	_, measuredBand, owed = rateAuthStateSnapshot(timer)
	require.True(t, owed)
	require.Equal(t, pressureStateArmed, measuredBand)

	// A missing measurement before authorization cannot become the needed trigger evidence.
	measuredSample := timer.sampleFunc
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 40 << 20, footprintUnavailable: true}
	}
	host.advance(2 * time.Second)
	host.pollStable()
	rateAuthStopTimer(timer)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Zero(t, resets.Load(), "an unmeasured poll must not authorize the first reset")
	effective, confirmed, owed := rateAuthStateSnapshot(timer)
	require.Equal(t, pressureStateTriggered, effective, "a missing sample keeps the effective last-safe band")
	require.True(t, owed)
	require.Equal(t, pressureStateArmed, confirmed)
	timer.sampleFunc = measuredSample

	// First measured sample at the real 40 MiB trigger authorizes exactly one crisis. Park the
	// executor before its recheck and make that recheck unmeasured: an already-authorized crisis
	// must keep its 35 MiB exit semantics and still run once.
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	var releaseOnce sync.Once
	releaseNow := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseNow()
	timer.access.Lock()
	timer.beforeCrisisClaimHook = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	timer.access.Unlock()
	host.advance(2 * time.Second)
	host.setUsage(40)
	host.pollStable()
	rateAuthStopTimer(timer)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the measured 40 MiB trigger did not submit its crisis")
	}
	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 40 << 20, footprintUnavailable: true}
	}
	releaseNow()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && resets.Load() == 1
	}, 5*time.Second, time.Millisecond,
		"unmeasured executor recheck must not revoke the already-authorized reset")
	timer.sampleFunc = measuredSample
	timer.access.Lock()
	timer.beforeCrisisClaimHook = nil
	timer.access.Unlock()
	require.Equal(t, int32(1), resets.Load())

	// Same episode at the authorized 35 MiB exit line remains Triggered and never resets again.
	host.advance(2 * time.Second)
	host.setUsage(35)
	host.pollStable()
	rateAuthStopTimer(timer)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	require.Equal(t, int32(1), resets.Load(), "35 MiB is still inside the already-authorized episode")

	// 34 MiB leaves the 35 MiB exit band. At 38 MiB (no new measured crossing) neither a new
	// forecast nor a restored Armed warning authorizes a reset. A fresh measured 40 is a new
	// episode with exactly one new reset.
	host.advance(2 * time.Second)
	host.setUsage(34)
	host.pollStable()
	rateAuthStopTimer(timer)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.Equal(t, int32(1), resets.Load())
	timer.access.Lock()
	timer.pressureBaselineTime = time.Time{} // isolate the new-episode threshold rule from rate timing
	timer.access.Unlock()
	host.advance(2 * time.Second)
	host.setUsage(38)
	host.pollStable()
	rateAuthStopTimer(timer)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.Equal(t, int32(1), resets.Load(), "below-trigger 38 is not destructive authorization")
	host.advance(2 * time.Second)
	host.setUsage(40)
	host.pollStable()
	rateAuthStopTimer(timer)
	require.Eventually(t, func() bool {
		return timer.executorIdle() && resets.Load() == 2
	}, 5*time.Second, time.Millisecond, "a new measured 40 after a real exit is a fresh episode")
}

// TestRateForecast38TUNProtectionUsesArmedNotCriticalPermit keeps useful non-destructive TUN
// protection at the measured Armed band. The predicted 38 MiB Triggered must never publish a
// Critical permit carrying FreezeReadGrowth.
func TestRateForecast38TUNProtectionUsesArmedNotCriticalPermit(t *testing.T) {
	host := newZeroIdleFixture(t, 38)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	host.conns.count.Store(5)
	timer.access.Lock()
	timer.lastConnections = 5
	timer.lastGoroutines = runtime.NumGoroutine()
	timer.access.Unlock()
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }
	enableFastRateForecast(timer)

	host.poll()
	rateAuthStopTimer(timer)
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	decision := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, decision.Action.Kind)
	require.Equal(t, resourceguard.LevelArmed, decision.Action.Level)
	waitMemoryDirectorTUNReceipt(t, timer)
	rateAuthStopTimer(timer)
	require.Zero(t, resets.Load(), "armed TUN protection must not submit a network reset")
	directives := control.trimDirectives()
	require.Len(t, directives, 1)
	require.False(t, directives[0].FreezeReadGrowth,
		"a predicted Triggered below the measured threshold must not freeze reads")
}

// TestRateForecast38DoesNotRetireActiveFlowAndAuthorizedDirectorResumes uses two real active
// route flows and the real FlowRetire permit gate. The 38 MiB forecast stays Armed for Director
// authorization: it must not even enumerate/offer Flow. After the measured 40 MiB crisis, the
// already-authorized episode retains Critical Director permission (its 35 MiB exit semantics);
// a post-crisis 38 MiB sample can once again retire a flow, proving control returns to Director.
func TestRateForecast38DoesNotRetireActiveFlowAndAuthorizedDirectorResumes(t *testing.T) {
	host := newZeroIdleFixture(t, 38)
	timer := host.adaptiveTimer
	manager := route.NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })
	timer.connections = manager
	timer.connectionActivity = manager.ConnectionActivitySequence
	timer.connectionActivityBusy = manager.ConnectionActivityBusy
	var flowScans atomic.Int32
	timer.memoryDirectorFlowObservations = func() []adapter.FlowObservation {
		flowScans.Add(1)
		return manager.FlowObservations()
	}
	timer.memoryDirectorFlowSummary = manager.FlowReclaimSummary
	timer.memoryDirectorFlowPublishPermit = manager.PublishFlowRetirePermit
	timer.memoryDirectorFlowRevokePermit = manager.RevokeFlowRetirePermit
	timer.memoryDirectorFlowRetirePermit = manager.RetireFlowWithPermit
	timer.memoryDirectorFlowPermitGate = manager.FlowRetirePermitGate()
	timer.memoryDirectorBudgetVersion = 7
	t.Cleanup(func() { timer.stop() })

	flowA := newM5ActiveFlow(t, manager)
	var aID uint64
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 1 || observations[0].CopyOwners != 2 {
			return false
		}
		aID = observations[0].ID
		return aID != 0
	}, 3*time.Second, time.Millisecond)
	flowB := newM5ActiveFlow(t, manager)
	var bID uint64
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if observation.ID != aID {
				bID = observation.ID
			}
			if observation.CopyOwners != 2 {
				return false
			}
		}
		return bID != 0
	}, 3*time.Second, time.Millisecond)
	m5ActiveRoundTrip(t, flowA.app, flowA.peer, "rate-auth-a")
	m5ActiveRoundTrip(t, flowB.app, flowB.peer, "rate-auth-b")
	require.Eventually(t, func() bool {
		observations := manager.FlowObservations()
		if len(observations) != 2 {
			return false
		}
		for _, observation := range observations {
			if !observation.Busy || observation.Reclaimable {
				return false
			}
		}
		return true
	}, 2*time.Second, time.Millisecond, "both flows must be active before pressure selection")
	flowScans.Store(0)

	var resets atomic.Int32
	timer.releaseNetwork = func(context.Context) { resets.Add(1) }
	enableFastRateForecast(timer)
	timer.access.Lock()
	timer.lastGoroutines = runtime.NumGoroutine()
	timer.access.Unlock()
	host.poll()
	rateAuthStopTimer(timer)
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	_, measuredBand, owed := rateAuthStateSnapshot(timer)
	require.True(t, owed)
	require.Equal(t, pressureStateArmed, measuredBand)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Zero(t, flowScans.Load(), "the below-trigger forecast must not enumerate Flow")
	require.Equal(t, 2, manager.Count(), "no active flow may be retired at 38 MiB forecast")
	require.Zero(t, resets.Load())

	// Stable 38 remains forecast-only: neither reset nor Flow permission appears.
	host.advance(2 * time.Second)
	host.setUsage(38)
	timer.access.Lock()
	timer.lastGoroutines = runtime.NumGoroutine()
	timer.access.Unlock()
	host.poll()
	rateAuthStopTimer(timer)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Zero(t, flowScans.Load(), "stable forecast-only Triggered must still not enumerate Flow")
	require.Equal(t, 2, manager.Count())
	require.Zero(t, resets.Load())

	// Measured 40 authorizes the single crisis. It does not retire a flow by itself here:
	// this fixture stubs the network reset with a counter and there is no Director action in
	// the same crisis-owned poll.
	host.advance(2 * time.Second)
	host.setUsage(40)
	host.poll()
	rateAuthStopTimer(timer)
	require.Eventually(t, func() bool {
		return timer.executorIdle() && resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "measured 40 must authorize exactly one crisis")
	require.Equal(t, 2, manager.Count())
	require.Equal(t, int32(1), resets.Load())

	// The authorized episode retains its measured-band Critical permission through the 35 MiB
	// exit line. Expire the post-crisis cooldown and observe the same 38 MiB sample without a
	// new drop (baseline equals sample) so ordinary evidence cannot win the candidate ordering.
	host.advance(31 * time.Second)
	host.setUsage(38)
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.lastConnections = manager.Count()
	timer.lastGoroutines = runtime.NumGoroutine()
	timer.access.Unlock()
	effective, _, owed := rateAuthStateSnapshot(timer)
	require.False(t, owed)
	require.Equal(t, pressureStateTriggered, effective,
		"an already-authorized episode keeps its Triggered/exit hysteresis")
	host.poll()
	rateAuthStopTimer(timer)
	timer.access.Lock()
	resumed := timer.memoryDirectorLastDecision
	timer.access.Unlock()
	require.Equal(t, MemoryDirectorDecisionAction, resumed.Kind, resumed.Reason)
	require.Equal(t, MemoryDirectorKindRetireFlow, resumed.Action.Kind,
		"after the authorized crisis the Director takes back active-flow work")
	require.Equal(t, resourceguard.LevelCritical, resumed.Action.Level)
	require.Eventually(t, func() bool {
		return manager.Count() == 1 && timer.executorIdle()
	}, 5*time.Second, time.Millisecond, "the resumed Director flow action did not retire one real flow")
	require.Equal(t, int32(1), resets.Load(), "Director continuation must not repeat the reset")
}

// TestRateAuthorizationSystemPressureNeedsMeasuredTrigger covers the other non-measured entry:
// a Critical system-pressure notification raises effective Triggered and owes a measured
// crisis, but 38, 39 or an unavailable sample cannot authorize the reset. The first measured
// 40 submits exactly once and sustained 40 does not repeat.
func TestRateAuthorizationSystemPressureNeedsMeasuredTrigger(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	timer := fixture.timer
	timer.notifyPressure()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.service.guard.Level() == resourceguard.LevelCritical
	}, 5*time.Second, time.Millisecond)
	require.Zero(t, fixture.resets.Load())
	require.True(t, m15CrisisOwed(timer))

	timer.sampleFunc = func() memorySample { return idleSample(38) }
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.Equal(t, int32(0), fixture.resets.Load(), "pressure notification + 38 must not reset")
	effective, confirmed, owed := rateAuthStateSnapshot(timer)
	require.Equal(t, pressureStateTriggered, effective)
	require.Equal(t, pressureStateArmed, confirmed)
	require.True(t, owed)

	timer.sampleFunc = func() memorySample {
		return memorySample{usage: 39 << 20, footprintUnavailable: true}
	}
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.Equal(t, int32(0), fixture.resets.Load(), "an unavailable sample must not authorize reset")
	require.True(t, m15CrisisOwed(timer))

	timer.sampleFunc = func() memorySample { return idleSample(40) }
	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "measured 40 must consume the pressure-notified crisis debt once")
	require.False(t, m15CrisisOwed(timer))
	timer.poll()
	m15CrisisWaitIdle(t, timer)
	require.EqualValues(t, 1, fixture.resets.Load(), "sustained measured 40 must not repeat the authorized crisis")
}

// TestRateForecastGuardCoverDefersHooksUntilMeasuredCrisis checks authority-mode protection:
// forecast Triggered may tighten guard admission, but it must not run the guard's destructive
// idle-owner shed hooks at 38 MiB. The forecast edge arms the same one-edge cover, the measured
// 40 MiB crisis that later owns the edge reports covered=true, and the hooks stay skipped exactly
// once. No second reset occurs at sustained 40.
func TestRateForecastGuardCoverDefersHooksUntilMeasuredCrisis(t *testing.T) {
	fixture := newAuthorityShedArbitrationFixture(t)
	timer := fixture.timer
	var usage atomic.Uint64
	usage.Store(38 << 20)
	timer.sampleFunc = func() memorySample { return memorySample{usage: usage.Load()} }
	timer.access.Lock()
	timer.minInterval = defaultMinInterval
	timer.maxInterval = 10 * time.Second
	timer.memoryLimit = 50 << 20
	timer.pressureBaseline = memorySample{usage: 30 << 20}
	timer.pressureBaselineTime = time.Now().Add(-60 * time.Millisecond)
	timer.pendingPressureBaseline = false
	timer.forceMinInterval = false
	timer.lastRelease = time.Time{}
	timer.access.Unlock()

	timer.poll()
	rateAuthStopTimer(timer)
	require.Equal(t, pressureStateTriggered, timer.currentState())
	require.Equal(t, resourceguard.LevelCritical, fixture.service.guard.Level(),
		"forecast escalation keeps the useful admission-protection level")
	require.EqualValues(t, 1, fixture.service.guard.Stats().Transitions)
	require.Zero(t, fixture.sheds.Load(), "forecast below trigger must not run destructive shed hooks")
	require.Zero(t, fixture.resets.Load())

	// Stable predicate band does not consume the deferred cover or run hooks/reset.
	timer.poll()
	rateAuthStopTimer(timer)
	require.Zero(t, fixture.sheds.Load())
	require.Zero(t, fixture.resets.Load())

	usage.Store(40 << 20)
	timer.poll()
	require.Eventually(t, func() bool {
		return timer.executorIdle() && fixture.resets.Load() == 1
	}, 5*time.Second, time.Millisecond, "the measured 40 crisis did not execute under the forecast's deferred cover")
	require.Zero(t, fixture.sheds.Load(), "the measured crisis reset covers the deferred idle-owner hooks")
	require.EqualValues(t, 1, fixture.service.guard.Stats().Transitions)

	timer.poll()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.EqualValues(t, 1, fixture.resets.Load(), "sustained measured 40 must not reset again")
	require.Zero(t, fixture.sheds.Load())
}
