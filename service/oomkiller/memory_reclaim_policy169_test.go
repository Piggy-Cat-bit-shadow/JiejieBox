package oomkiller

// Policy 169 user-directed threshold/admission changes. These are host tests through the real
// timer/planner/executor and, for DNS, the real Router permit contract. They pin:
//   - ordinary evaluation is 26 MiB while zeroIdle/quiet keep the 23 MiB lifecycle exception;
//   - DNS/TUN are permitted in Armed (30/31 MiB) but not 29 MiB Normal; Flow stays Critical-only;
//   - an Armed DNS budget is not restored until Normal (<30 MiB);
//   - an Armed TUN trim uses only explicitly idle capacity and never sets FreezeReadGrowth.

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	singlogger "github.com/sagernet/sing/common/logger"
	"github.com/stretchr/testify/require"
)

func TestPolicy169ThresholdAndPermissionMatrix(t *testing.T) {
	const mib = uint64(1024 * 1024)
	thresholds := canonicalNetworkExtensionPolicy.thresholds()
	require.Equal(t, uint64(23*mib), thresholds.resume, "lifecycle resume line remains 23 MiB")
	require.Equal(t, uint64(26*mib), uint64(networkExtensionOrdinaryThreshold),
		"ordinary opportunistic evaluation line is 26 MiB")
	require.Equal(t, uint64(30*mib), thresholds.armed)
	require.Equal(t, uint64(35*mib), uint64(networkExtensionCrisisExitThreshold))
	require.Equal(t, uint64(40*mib), thresholds.trigger)
	require.Equal(t, uint64(40*mib), canonicalNetworkExtensionPolicy.runtimeMemoryLimit())

	timer := &adaptiveTimer{}
	timer.policyMode = policyModeNetworkExtension
	timer.limitThresholds = thresholds
	require.True(t, timer.belowResume(memorySample{usage: 23*mib - 1}), "zeroIdle/quiet keep the 23 MiB boundary")
	require.False(t, timer.belowResume(memorySample{usage: 23 * mib}))
	require.True(t, timer.belowOrdinaryOpportunity(memorySample{usage: 25 * mib}),
		"ordinary drop/shrink must not evaluate at 25 MiB")
	require.False(t, timer.belowOrdinaryOpportunity(memorySample{usage: 26 * mib}),
		"ordinary becomes eligible at 26 MiB")
	require.True(t, timer.belowOrdinaryOpportunity(memorySample{usage: 24 * mib}))

	for _, kind := range []MemoryDirectorCandidateKind{
		MemoryDirectorKindRetireFlow,
		MemoryDirectorKindRetireCarrier,
		MemoryDirectorKindNetworkReset,
		MemoryDirectorKindRuntimeGC,
	} {
		require.False(t, MemoryDirectorKindPermitted(resourceguard.LevelArmed, kind),
			"%s must remain Critical-only", kind)
		require.False(t, memoryDirectorStatePermits(pressureStateArmed, kind),
			"%s must not be executable in Armed", kind)
		require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelCritical, kind))
	}
	for _, kind := range []MemoryDirectorCandidateKind{
		MemoryDirectorKindDNSCacheTrim,
		MemoryDirectorKindTUNPoolTrim,
	} {
		require.False(t, MemoryDirectorKindPermitted(resourceguard.LevelNormal, kind),
			"%s must not be permitted at Normal", kind)
		require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelArmed, kind),
			"%s must be permitted at Armed", kind)
		require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelCritical, kind),
			"%s must remain permitted at Critical", kind)
		require.True(t, memoryDirectorStatePermits(pressureStateArmed, kind))
		require.True(t, memoryDirectorStatePermits(pressureStateTriggered, kind))
		require.False(t, memoryDirectorStatePermits(pressureStateNormal, kind))
	}
	require.True(t, MemoryDirectorKindPermitted(resourceguard.LevelNormal, MemoryDirectorKindOrdinaryLayeredReclaim))
	require.True(t, memoryDirectorStatePermits(pressureStateNormal, MemoryDirectorKindOrdinaryLayeredReclaim))
}

func TestPolicy169OrdinaryOpportunityBoundary25Vs26(t *testing.T) {
	for _, testCase := range []struct {
		name       string
		usageMiB   uint64
		wantAction bool
	}{
		{name: "25MiB-below-ordinary-line", usageMiB: 25},
		{name: "26MiB-at-ordinary-line", usageMiB: 26, wantAction: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			host := newMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			t.Cleanup(func() { timer.stop() })
			wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
			counts := instrumentDirectorDetailScans(t, timer)

			host.setUsage(testCase.usageMiB)
			timer.access.Lock()
			timer.lastUsage = testCase.usageMiB << 20
			timer.lastConnections = int(host.conns.count.Load())
			timer.access.Unlock()
			host.pollStable()
			require.Equal(t, pressureStateNormal, memoryDirectorTimerState(t, timer))
			counts.reset()

			// A real drop into the 25/26 boundary from above (>=512 KiB drop floor).
			timer.access.Lock()
			timer.lastUsage = 30 << 20
			timer.access.Unlock()
			host.pollStable()
			decision := host.report(t).LastDecision
			require.Equal(t, resourceguard.LevelNormal, decision.Obs.Level)
			require.Zero(t, counts.dns.Load(), "Normal ordinary evaluation must not scan DNS")
			require.Zero(t, counts.flows.Load(), "Normal ordinary evaluation must not enumerate Flow")
			require.Zero(t, counts.flowSummaries.Load(), "Normal ordinary evaluation must not scan FlowSummary")
			require.Zero(t, counts.tun.Load(), "Normal ordinary evaluation must not scan TUN")
			if testCase.wantAction {
				require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
				require.Equal(t, MemoryDirectorKindOrdinaryLayeredReclaim, decision.Action.Kind)
				waitForReclaimActions(t, timer, host.observer, host.clock, 1)
				require.Equal(t, uint64(1), host.observer.snapshot(*host.clock).IdleActions)
			} else {
				require.Equal(t, MemoryDirectorDecisionStop, decision.Kind, decision.Reason)
				require.Zero(t, host.observer.snapshot(*host.clock).IdleActions)
				require.False(t, ordinaryPendingNow(timer),
					"a drop below the 26 MiB ordinary line must be invalidated, not retained")
			}
		})
	}
}

func TestPolicy169ZeroIdleKeeps23MiBExceptionAndQuietDoesNotPreemptAt24(t *testing.T) {
	f := newZeroIdleFixture(t, 24)
	f.adaptiveTimer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor }

	// 24 MiB is above the lifecycle resume line (23) and below the ordinary line (26):
	// quiet must not run there, and the zero-idle episode must wait for its full 10 s.
	f.poll()
	require.Zero(t, f.actions())
	require.True(t, f.zeroIdleActiveNow())
	require.False(t, f.zeroIdleConsumedNow())
	f.advance(5 * time.Second)
	f.poll()
	require.Zero(t, f.actions(), "quiet must not consume the zero-idle one-shot before 10 s")
	require.False(t, f.zeroIdleConsumedNow())
	f.advance(5 * time.Second)
	f.poll()
	waitForReclaimActions(t, f.adaptiveTimer, f.observer, f.clock, 1)
	require.Equal(t, []string{"cache", "pools", "runtime"}, f.recordedOrder(),
		"the 23 MiB lifecycle exception still gives the zero-idle pass every layer at 24 MiB")
	require.True(t, f.zeroIdleConsumedNow())

	// The episode remains one-shot after its thorough pass.
	f.advance(time.Minute)
	f.poll()
	require.Equal(t, uint64(1), f.actions())
}

func TestPolicy169DNSArmedTrimAt30And31Not29(t *testing.T) {
	for _, usageMiB := range []uint64{30, 31} {
		t.Run(fmt.Sprintf("Armed-%dMiB", usageMiB), func(t *testing.T) {
			host := newPermitAwareMemoryDirectorHostFixture(t, 120)
			timer := host.adaptiveTimer
			t.Cleanup(func() { timer.stop() })
			initial := host.router.MemoryCacheStats()
			require.Greater(t, initial.UsedBytes, int64(0))

			host.setUsage(usageMiB)
			timer.access.Lock()
			timer.lastUsage = usageMiB << 20
			timer.lastConnections = int(host.conns.count.Load())
			timer.access.Unlock()
			host.pollStable()
			require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
			decision := host.report(t).LastDecision
			require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
			require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
			require.Equal(t, resourceguard.LevelArmed, decision.Obs.Level)
			host.waitDirectorExecuted(t)

			after := host.router.MemoryCacheStats()
			require.Less(t, after.UsedBytes, initial.UsedBytes,
				"the real Armed DNS permit must evict entries")
			require.Less(t, after.LimitBytes, after.ConfiguredLimitBytes)
			require.Greater(t, host.memoryDirectorPermitLevel(t), uint8(resourceguard.LevelNormal))

			// The same receipt path still credits the real eviction and links its retest.
			host.pollStable()
			applied := host.report(t).LastDecision
			require.True(t, applied.ReceiptApplied, applied.Reason)
			require.Greater(t, applied.CreditedBytes, uint64(0))
			require.NotNil(t, applied.Retest)
			if applied.Kind == MemoryDirectorDecisionAction {
				host.waitDirectorExecuted(t)
			}
		})
	}

	t.Run("29MiB-normal-no-offer-no-owner-call", func(t *testing.T) {
		host := newPermitAwareMemoryDirectorHostFixture(t, 120)
		timer := host.adaptiveTimer
		t.Cleanup(func() { timer.stop() })
		initial := host.router.MemoryCacheStats()
		trimCalls := 0
		realTrim := timer.memoryDirectorDNSTrimPermit
		timer.memoryDirectorDNSTrimPermit = func(targetBytes int64, permit adapter.MemoryCacheExecutionPermit) adapter.MemoryCacheTrimReceipt {
			trimCalls++
			return realTrim(targetBytes, permit)
		}
		host.setUsage(29)
		timer.access.Lock()
		timer.lastUsage = 29 << 20
		timer.lastConnections = int(host.conns.count.Load())
		timer.access.Unlock()
		host.pollStable()
		require.Equal(t, pressureStateNormal, memoryDirectorTimerState(t, timer))
		require.Equal(t, MemoryDirectorDecisionStop, host.report(t).LastDecision.Kind)
		require.Zero(t, trimCalls, "29 MiB is Normal: DNS must not be offered or called")
		require.Equal(t, initial, host.router.MemoryCacheStats())
	})
}

func TestPolicy169DNSStillTrimsAt40Triggered(t *testing.T) {
	host := newPermitAwareMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(0))

	host.pollStable() // 45 MiB crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(40)
	timer.access.Lock()
	timer.lastUsage = 40 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	host.pollStable()
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer))
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	require.Equal(t, resourceguard.LevelCritical, decision.Obs.Level)
	host.waitDirectorExecuted(t)
	after := host.router.MemoryCacheStats()
	require.Less(t, after.UsedBytes, initial.UsedBytes)
	require.Less(t, after.LimitBytes, after.ConfiguredLimitBytes)
}

func (h *memoryDirectorHostFixture) memoryDirectorPermitLevel(t *testing.T) uint8 {
	t.Helper()
	h.adaptiveTimer.access.Lock()
	defer h.adaptiveTimer.access.Unlock()
	require.True(t, h.adaptiveTimer.memoryDirectorPermitValid)
	return h.adaptiveTimer.memoryDirectorPermit.Level
}

func TestPolicy169ArmedDNSTrimNotRestoredUntilNormal(t *testing.T) {
	host := newPermitAwareMemoryDirectorHostFixture(t, 24)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(0))
	require.Less(t, initial.UsedBytes, int64(6<<20),
		"fixture ledger must be below the 6 MiB over-trigger excess so the Critical trim empties it")

	host.pollStable() // 45 crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	timer.access.Lock()
	timer.lastUsage = 46 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.access.Unlock()
	host.pollStable()
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, host.report(t).LastDecision.Action.Kind)
	host.waitDirectorExecuted(t)
	afterTrim := host.router.MemoryCacheStats()
	require.Zero(t, afterTrim.UsedBytes)
	require.Less(t, afterTrim.LimitBytes, afterTrim.ConfiguredLimitBytes)

	// Triggered -> Armed: apply the receipt, but the lowered limit must persist (no restore).
	host.setUsage(33)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.True(t, host.report(t).LastDecision.ReceiptApplied)
	require.Zero(t, memoryDirectorCountRestoreCompleted(host.report(t)),
		"Armed still permits DNS trim: leaving Triggered must not restore")
	armedStats := host.router.MemoryCacheStats()
	require.Equal(t, afterTrim.LimitBytes, armedStats.LimitBytes)
	require.Zero(t, armedStats.UsedBytes, "the emptied ledger gives the Armed band no new trim candidate")

	// Normal (<30) is the first band that no longer permits DNS trim: restore now.
	host.setUsage(29)
	host.pollStable()
	require.Equal(t, pressureStateNormal, memoryDirectorTimerState(t, timer))
	restored := memoryDirectorWaitRestore(t, host)
	require.Equal(t, 1, memoryDirectorCountRestoreCompleted(restored))
	normalStats := host.router.MemoryCacheStats()
	require.Equal(t, normalStats.ConfiguredLimitBytes, normalStats.LimitBytes)
	require.Zero(t, normalStats.UsedBytes)
}

func TestPolicy169TUNArmedTrimUsesIdleOnlyAndDoesNotFreeze(t *testing.T) {
	host := newZeroIdleFixture(t, 31)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	timer.access.Lock()
	timer.lastConnections = 5
	timer.access.Unlock()
	host.conns.count.Store(5) // active business: no zero-idle/quiet/ordinary opportunity
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	observation := owner.TUNMemoryObservation()
	armedEstimate := memoryDirectorTUNArmedReclaimableBytes(observation)
	fullEstimate := memoryDirectorTUNReclaimableBytes(observation)
	require.Greater(t, armedEstimate, uint64(0))
	require.Less(t, armedEstimate, fullEstimate,
		"Armed must not include handed read-buffer bytes in its estimate")
	require.Equal(t, uint64(observation.Snapshot.ReadSlotBytes+observation.Snapshot.SlabsCached*memoryDirectorTUNSlabBytes), armedEstimate)

	host.poll()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	decision := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, decision.Action.Kind)
	require.Equal(t, armedEstimate, decision.Action.EstimateBytes)
	timer.access.Lock()
	permit := timer.memoryDirectorTUNPermit
	timer.access.Unlock()
	require.Equal(t, uint8(resourceguard.LevelArmed), permit.Level,
		"the Armed TUN action carries an Armed permit, never a Critical one")
	require.False(t, permit.Level >= uint8(resourceguard.LevelCritical))

	waitMemoryDirectorTUNReceipt(t, timer)
	directives := control.trimDirectives()
	require.Len(t, directives, 1)
	require.False(t, directives[0].FreezeReadGrowth, "Armed TUN trim must not set FreezeReadGrowth")
	require.False(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)
	require.NotZero(t, directives[0].TrimActionID)
	require.Greater(t, owner.TUNMemoryObservation().Snapshot.ReadBatchLimit, 0)
	host.poll()
	applied := tunMemoryDirectorReport(t, timer).LastDecision
	require.True(t, applied.ReceiptApplied, applied.Reason)
	require.Equal(t, MemoryDirectorOutcomeSuccess, applied.Outcome)
	require.NotNil(t, applied.Retest)
	require.NotNil(t, applied.Receipt.TUNReceipt)
	require.True(t, applied.Receipt.TUNReceipt.Executed)
}

func TestPolicy169TUNNormal29NotOffered(t *testing.T) {
	host := newZeroIdleFixture(t, 29)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	timer.access.Lock()
	timer.lastConnections = 5
	timer.access.Unlock()
	host.conns.count.Store(5)
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	initial := owner.TUNMemoryObservation()

	host.poll()
	require.Equal(t, pressureStateNormal, memoryDirectorTimerState(t, timer))
	decision := tunMemoryDirectorReport(t, timer).LastDecision
	require.NotEqual(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Empty(t, control.recordedDirectives())
	require.Equal(t, initial, owner.TUNMemoryObservation())
}

func TestPolicy169TUNArmedRejectsHandedOnlyIdleEstimate(t *testing.T) {
	obs := adapter.TUNMemoryObservation{
		Available:  true,
		Generation: 1,
		Snapshot: tun.TUNMemorySnapshot{
			Running:           true,
			HandedReadBuffers: 2,
			HandedReadBytes:   64 << 10,
		},
	}
	require.Zero(t, memoryDirectorTUNArmedReclaimableBytes(obs),
		"handed read buffers are not explicitly idle capacity")
	_, offered := memoryDirectorTUNCandidateAtLevel(obs, 1, resourceguard.LevelArmed)
	require.False(t, offered)
	require.Positive(t, memoryDirectorTUNReclaimableBytes(obs),
		"the existing Critical fallback estimate remains unchanged")
	_, offered = memoryDirectorTUNCandidateAtLevel(obs, 1, resourceguard.LevelCritical)
	require.True(t, offered)

	// With idle slots/slabs present the Armed candidate counts only those, never handed bytes.
	obs.Snapshot.ReadSlotsLive = 3
	obs.Snapshot.ReadSlotBytes = 3 << 15
	obs.Snapshot.SlabsCached = 2
	candidate, offered := memoryDirectorTUNCandidateAtLevel(obs, 1, resourceguard.LevelArmed)
	require.True(t, offered)
	require.Equal(t, uint64(3<<15+2*memoryDirectorTUNSlabBytes), candidate.EstimateBytes)
	require.Greater(t, memoryDirectorTUNReclaimableBytes(obs), candidate.EstimateBytes)
}

func TestPolicy169TUNArmedDoesNotOfferRealHandedOnlyFallback(t *testing.T) {
	device := tun.NewMemoryTun(tun.MemoryTunOptions{MTU: 1500})
	stack, err := tun.NewGo(tun.StackOptions{
		Context: context.Background(), Tun: device, TunOptions: tun.Options{MTU: 1500}, Logger: singlogger.NOP(),
	})
	require.NoError(t, err)
	require.NoError(t, stack.Start())
	t.Cleanup(func() {
		_ = stack.Close()
		_ = device.Close()
	})
	_, err = device.WritePackets([][]byte{memoryDirectorRealFallbackFrame()})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return stack.TUNMemorySnapshot().HandedReadBuffers >= 1 },
		3*time.Second, time.Millisecond, "real goMemoryIO did not hand a buffer to the engine")

	host := newZeroIdleFixture(t, 31)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	timer.access.Lock()
	timer.lastConnections = 5
	timer.access.Unlock()
	host.conns.count.Store(5)
	owner := adapter.NewTUNMemoryOwnerHandle(stack)
	wireMemoryDirectorTUN(timer, owner)
	require.Greater(t, stack.TUNMemorySnapshot().HandedReadBytes, int64(0))
	require.Zero(t, memoryDirectorTUNArmedReclaimableBytes(owner.TUNMemoryObservation()))
	host.poll()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	decision := tunMemoryDirectorReport(t, timer).LastDecision
	require.NotEqual(t, MemoryDirectorDecisionAction, decision.Kind,
		"Armed must not turn handed-only fallback buffers into a trim candidate")
	require.GreaterOrEqual(t, stack.TUNMemorySnapshot().HandedReadBuffers, int64(1),
		"the real handed buffer is untouched while pressure is only Armed")
}

func TestPolicy169RateTriggerOffersArmedProtectionWithoutFlowScans(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
	counts := instrumentDirectorDetailScans(t, timer)

	// Prime the Armed state and DNS generation baseline with the gate time-blocked, so the
	// measured poll has no first-poll baseline read that could hide a DNS/TUN detail scan.
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.lastConnections = int(host.conns.count.Load())
	timer.lastRelease = *host.clock
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	counts.reset()

	// This sample stays below the 40 MiB trigger, but 30 -> 38 MiB over 600 ms is fast enough
	// that poll() escalates the effective warning band via its growth-rate edge. That predicted
	// Critical is not destructive authorization: Director observation stays at the measured
	// Armed level and may take safe DNS/TUN protection, but must not scan or retire Flow.
	timer.access.Lock()
	timer.minInterval = time.Second
	timer.maxInterval = 10 * time.Second
	timer.lastRelease = time.Time{}
	timer.pendingPressureBaseline = false
	timer.forceMinInterval = false
	timer.pressureBaseline = memorySample{usage: 30 << 20}
	timer.pressureBaselineTime = time.Now().Add(-600 * time.Millisecond)
	timer.access.Unlock()

	host.pollStable()
	require.Equal(t, pressureStateTriggered, memoryDirectorTimerState(t, timer),
		"the rate prediction must keep early-warning Triggered escalation")
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	require.Equal(t, uint8(resourceguard.LevelArmed), uint8(decision.Action.Level),
		"38 MiB forecast must offer only measured-Armed protection, not Critical authority")
	require.Positive(t, counts.dns.Load(), "the safe Armed DNS protection was evaluated")
	require.Positive(t, counts.tun.Load(), "the safe Armed TUN protection was evaluated")
	require.Zero(t, counts.flows.Load(), "38 MiB forecast must not enumerate Flow")
	require.Zero(t, counts.flowSummaries.Load(), "38 MiB forecast must not scan FlowSummary")
	timer.access.Lock()
	owed := timer.crisisOwed
	measuredBand := timer.pressureGCConfirmedLevel
	timer.access.Unlock()
	require.True(t, owed)
	require.Equal(t, pressureStateArmed, measuredBand)
	host.waitDirectorExecuted(t)
	require.Zero(t, host.observer.snapshot(*host.clock).Actions,
		"the forecast must not submit the legacy crisis reset action")
	require.Zero(t, host.observer.snapshot(*host.clock).CrisisActions)
}
