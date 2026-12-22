package oomkiller

import (
	"context"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

// memoryDirectorApplePolicyTestLink models the registered Apple receiver on the optional scheduler
// capability. It follows the S4 provider's generation/version floor and records the exact requests.
// A successful Apply here proves the Go scheduler-to-optional-link-to-receiver path; it is not an
// Apple runtime/NetworkExtension test.
type memoryDirectorApplePolicyTestLink struct {
	access sync.Mutex

	available   bool
	storedOnly  bool
	applyCalls  []adapter.PacketFlowMemoryPolicyRequest
	retireCalls []uint64

	appliedGeneration uint64
	appliedVersion    uint64
	retiredGeneration uint64
	bridgeGeneration  uint64
	freezeReads       bool
	maxPendingPackets int
	maxPendingBytes   int
}

func newMemoryDirectorApplePolicyTestLink() *memoryDirectorApplePolicyTestLink {
	return &memoryDirectorApplePolicyTestLink{available: true, bridgeGeneration: 9}
}

func (l *memoryDirectorApplePolicyTestLink) setAvailable(available bool) {
	l.access.Lock()
	l.available = available
	l.access.Unlock()
}

func (l *memoryDirectorApplePolicyTestLink) setStoredOnly(storedOnly bool) {
	l.access.Lock()
	l.storedOnly = storedOnly
	l.access.Unlock()
}

func (l *memoryDirectorApplePolicyTestLink) ApplyPacketFlowMemoryPolicy(request adapter.PacketFlowMemoryPolicyRequest) adapter.PacketFlowMemoryApplyOutcome {
	l.access.Lock()
	defer l.access.Unlock()
	l.applyCalls = append(l.applyCalls, request)
	result := adapter.PacketFlowMemoryApplyOutcome{
		PolicyGeneration:        request.Generation,
		PolicyVersion:           request.Version,
		AppliedPolicyGeneration: l.appliedGeneration,
		AppliedPolicyVersion:    l.appliedVersion,
	}
	if !l.available {
		result.Reason = "receiverUnavailable"
		return result
	}
	if request.Generation == 0 || request.Version == 0 || request.MaxPendingPackets < 0 || request.MaxPendingBytes < 0 {
		result.Reason = "invalidPolicy"
		return result
	}
	if request.Generation <= l.retiredGeneration || request.Generation < l.appliedGeneration {
		result.Reason = "staleGeneration"
		return result
	}
	if request.Generation == l.appliedGeneration {
		if request.Version < l.appliedVersion {
			result.Reason = "staleVersion"
			return result
		}
		if request.Version == l.appliedVersion {
			result.Accepted = true
			result.Applied = true
			result.Reason = "unchanged"
			return result
		}
	}
	l.appliedGeneration = request.Generation
	l.appliedVersion = request.Version
	l.freezeReads = request.FreezeReads
	l.maxPendingPackets = request.MaxPendingPackets
	l.maxPendingBytes = request.MaxPendingBytes
	result.Accepted = true
	result.Applied = !l.storedOnly
	if l.storedOnly {
		result.Reason = "storedForNextBridge"
		return result
	}
	result.Reason = "applied"
	result.BridgeGeneration = l.bridgeGeneration
	result.AppliedPolicyGeneration = l.appliedGeneration
	result.AppliedPolicyVersion = l.appliedVersion
	return result
}

func (l *memoryDirectorApplePolicyTestLink) RetirePacketFlowMemoryGeneration(generation uint64) adapter.PacketFlowMemoryApplyOutcome {
	l.access.Lock()
	defer l.access.Unlock()
	l.retireCalls = append(l.retireCalls, generation)
	result := adapter.PacketFlowMemoryApplyOutcome{
		PolicyGeneration:        generation,
		AppliedPolicyGeneration: l.appliedGeneration,
		AppliedPolicyVersion:    l.appliedVersion,
	}
	if generation == 0 || generation != l.appliedGeneration {
		result.Reason = "staleGeneration"
		return result
	}
	retiredVersion := l.appliedVersion
	if generation > l.retiredGeneration {
		l.retiredGeneration = generation
	}
	l.appliedGeneration = 0
	l.appliedVersion = 0
	l.freezeReads = false
	l.maxPendingPackets = 0
	l.maxPendingBytes = 0
	result.Accepted = true
	result.Applied = true
	result.Reason = "retired"
	result.PolicyVersion = retiredVersion
	return result
}

func (l *memoryDirectorApplePolicyTestLink) calls() ([]adapter.PacketFlowMemoryPolicyRequest, []uint64) {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]adapter.PacketFlowMemoryPolicyRequest(nil), l.applyCalls...), append([]uint64(nil), l.retireCalls...)
}

func (l *memoryDirectorApplePolicyTestLink) state() (generation, version uint64, frozen bool, packets, bytes int) {
	l.access.Lock()
	defer l.access.Unlock()
	return l.appliedGeneration, l.appliedVersion, l.freezeReads, l.maxPendingPackets, l.maxPendingBytes
}

// readOpportunity mirrors the property of Swift's scheduleFlowRead guard that this policy relies
// on: it does not stop reads when freeze is false, while positive caps bound admission/backlog.
func (l *memoryDirectorApplePolicyTestLink) readOpportunity() bool {
	l.access.Lock()
	defer l.access.Unlock()
	return !l.freezeReads && l.maxPendingPackets > 0 && l.maxPendingBytes > 0
}

func memoryDirectorApplePolicyTestReport(t *testing.T, timer *adaptiveTimer) memoryDirectorReport {
	t.Helper()
	produced := timer.memoryDirectorMetadata()
	require.NotNil(t, produced)
	report, ok := produced.(memoryDirectorReport)
	require.True(t, ok)
	require.NotNil(t, report.ApplePolicy)
	return report
}

// The real poll observes 46 MiB (Triggered), publishes its state, and the production optional
// capability receives a versioned small-queue request (never freeze) before the callback barrier
// ends. A same-state poll is a no-op; a low sample is a newer-version clear; stop then retires
// the entire generation. The receiver substitute returns actual receipts and tracks state.
func TestMemoryDirectorApplePolicyPollApplyRecoverAndRetire(t *testing.T) {
	fixture := newZeroIdleFixture(t, 46)
	timer := fixture.adaptiveTimer
	link := newMemoryDirectorApplePolicyTestLink()
	timer.configureMemoryDirectorApplePolicy(link)
	t.Cleanup(func() { timer.stop() })

	fixture.poll()
	apply, retire := link.calls()
	require.Len(t, apply, 1)
	require.Empty(t, retire)
	first := apply[0]
	require.NotZero(t, first.Generation)
	require.Equal(t, uint64(1), first.Version)
	require.False(t, first.FreezeReads)
	require.Equal(t, memoryDirectorAppleCriticalPendingPackets, first.MaxPendingPackets)
	require.Equal(t, memoryDirectorAppleCriticalPendingBytes, first.MaxPendingBytes)
	generation, version, frozen, packets, bytes := link.state()
	require.Equal(t, first.Generation, generation)
	require.Equal(t, uint64(1), version)
	require.False(t, frozen)
	require.Equal(t, first.MaxPendingPackets, packets)
	require.Equal(t, first.MaxPendingBytes, bytes)

	report := memoryDirectorApplePolicyTestReport(t, timer)
	require.NotNil(t, report.ApplePolicy)
	require.True(t, report.ApplePolicy.Enabled)
	require.Equal(t, first.Generation, report.ApplePolicy.Generation)
	require.Equal(t, uint64(1), report.ApplePolicy.Version)
	require.Equal(t, uint64(1), report.ApplePolicy.DeliveredVersion)
	require.False(t, report.ApplePolicy.FreezeReads)
	require.NotNil(t, report.ApplePolicy.LastOutcome)
	require.True(t, report.ApplePolicy.LastOutcome.Accepted)
	require.True(t, report.ApplePolicy.LastOutcome.Applied)
	require.Equal(t, "applied", report.ApplePolicy.LastOutcome.Reason)

	// The same desired policy with an accepted receipt must not spam Apply.
	fixture.poll()
	apply, _ = link.calls()
	require.Len(t, apply, 1)

	// Recovery is a newer Apply on the same generation, never a fake new-generation reset.
	fixture.setUsage(20)
	fixture.poll()
	apply, retire = link.calls()
	require.Len(t, apply, 2)
	require.Empty(t, retire)
	second := apply[1]
	require.Equal(t, first.Generation, second.Generation)
	require.Equal(t, uint64(2), second.Version)
	require.False(t, second.FreezeReads)
	require.Zero(t, second.MaxPendingPackets)
	require.Zero(t, second.MaxPendingBytes)
	generation, version, frozen, packets, bytes = link.state()
	require.Equal(t, first.Generation, generation)
	require.Equal(t, uint64(2), version)
	require.False(t, frozen)
	require.Zero(t, packets)
	require.Zero(t, bytes)
	report = memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(2), report.ApplePolicy.DeliveredVersion)
	require.False(t, report.ApplePolicy.FreezeReads)
	require.True(t, report.ApplePolicy.LastOutcome.Applied)
	require.Equal(t, "applied", report.ApplePolicy.LastOutcome.Reason)

	timer.stop()
	timer.retireMemoryDirectorApplePolicy()
	_, retire = link.calls()
	require.Equal(t, []uint64{first.Generation}, retire)
	require.Zero(t, reportGeneration(link))
	report = memoryDirectorApplePolicyTestReport(t, timer)
	require.True(t, report.ApplePolicy.Retired)
	require.Equal(t, "retire", report.ApplePolicy.LastOperation)
	require.NotNil(t, report.ApplePolicy.LastOutcome)
	require.True(t, report.ApplePolicy.LastOutcome.Accepted)
	require.True(t, report.ApplePolicy.LastOutcome.Applied)
	require.Equal(t, "retired", report.ApplePolicy.LastOutcome.Reason)
	// Stop is one-shot: a second retire must not issue a duplicate host callback.
	timer.retireMemoryDirectorApplePolicy()
	_, retire = link.calls()
	require.Len(t, retire, 1)
}

func reportGeneration(link *memoryDirectorApplePolicyTestLink) uint64 {
	generation, _, _, _, _ := link.state()
	return generation
}

// Regression for M15 reply4: the old policy sent freezeReads=true for all of Triggered, so after
// the real timer traversed 45 -> 41 -> 46 MiB with five connections and another 20 minutes of
// sustained pressure, Swift could never schedule another readPackets. Critical now keeps
// freezeReads=false and uses a strictly sub-reference positive queue budget.
func TestMemoryDirectorApplePolicySustainedCriticalKeepsBoundedReadProgress(t *testing.T) {
	fixture := newZeroIdleFixture(t, 45)
	fixture.conns.count.Store(5)
	timer := fixture.adaptiveTimer
	link := newMemoryDirectorApplePolicyTestLink()
	timer.configureMemoryDirectorApplePolicy(link)
	t.Cleanup(func() { timer.stop() })
	var missingMeasurement atomic.Bool
	timer.sampleFunc = func() memorySample {
		if missingMeasurement.Load() {
			return memorySample{footprintUnavailable: true}
		}
		return memorySample{usage: fixture.usage.Load()}
	}

	state := func() pressureState {
		timer.access.Lock()
		defer timer.access.Unlock()
		return timer.state
	}
	applied := func() memoryDirectorReport {
		report := memoryDirectorApplePolicyTestReport(t, timer)
		require.NotNil(t, report.ApplePolicy.LastOutcome)
		require.True(t, report.ApplePolicy.LastOutcome.Accepted)
		require.True(t, report.ApplePolicy.LastOutcome.Applied)
		require.Equal(t, report.ApplePolicy.Version, report.ApplePolicy.DeliveredVersion)
		return report
	}

	// 45 MiB: Triggered with the normal NS connections count. Never a full freeze.
	fixture.poll()
	require.Equal(t, pressureStateTriggered, state())
	apply, _ := link.calls()
	require.Len(t, apply, 1)
	critical := apply[0]
	require.NotZero(t, critical.Generation)
	require.Equal(t, uint64(1), critical.Version)
	require.False(t, critical.FreezeReads)
	require.Equal(t, 64, critical.MaxPendingPackets)
	require.Equal(t, 256<<10, critical.MaxPendingBytes)
	require.Less(t, critical.MaxPendingPackets, memoryDirectorApplePendingPackets,
		"Critical queue cap must be actually lower than the reference/normal budget")
	require.Less(t, critical.MaxPendingBytes, memoryDirectorApplePendingBytes,
		"Critical byte cap must be actually lower than the reference/normal budget")
	require.True(t, link.readOpportunity(), "positive caps must leave small batch reads runnable")
	report := applied()
	require.False(t, report.ApplePolicy.FreezeReads)
	require.Equal(t, critical.MaxPendingPackets, report.ApplePolicy.MaxPendingPackets)
	require.Equal(t, critical.MaxPendingBytes, report.ApplePolicy.MaxPendingBytes)
	require.Equal(t, "applied", report.ApplePolicy.LastOutcome.Reason)

	// 41 MiB is still Triggered on the NE crisis-exit ladder; 46 MiB is again high. Neither
	// transition issues a freeze or an unbounded re-send.
	fixture.setUsage(41)
	fixture.poll()
	require.Equal(t, pressureStateTriggered, state())
	fixture.setUsage(46)
	fixture.poll()
	require.Equal(t, pressureStateTriggered, state())
	apply, _ = link.calls()
	require.Len(t, apply, 1)
	require.True(t, link.readOpportunity())

	// The reviewer's +20 minute, still-Critical case. No timed freeze has to expire, and the same
	// high segment never re-sends another freeze version.
	fixture.advance(20 * time.Minute)
	fixture.poll()
	require.Equal(t, pressureStateTriggered, state())
	apply, _ = link.calls()
	require.Len(t, apply, 1)
	require.False(t, apply[0].FreezeReads)
	require.True(t, link.readOpportunity())
	report = applied()
	require.False(t, report.ApplePolicy.FreezeReads)
	require.Equal(t, uint64(1), report.ApplePolicy.Version)
	require.Equal(t, uint64(1), report.ApplePolicy.DeliveredVersion)
	require.Equal(t, "applied", report.ApplePolicy.LastOutcome.Reason)

	// Downgrade to Armed: a newer version relaxes only to the reference cap, still unfrozen.
	fixture.setUsage(33)
	fixture.poll()
	require.Equal(t, pressureStateArmed, state())
	apply, _ = link.calls()
	require.Len(t, apply, 2)
	armed := apply[1]
	require.Equal(t, critical.Generation, armed.Generation)
	require.Equal(t, uint64(2), armed.Version)
	require.False(t, armed.FreezeReads)
	require.Equal(t, memoryDirectorApplePendingPackets, armed.MaxPendingPackets)
	require.Equal(t, memoryDirectorApplePendingBytes, armed.MaxPendingBytes)
	require.True(t, link.readOpportunity())
	require.Equal(t, "applied", applied().ApplePolicy.LastOutcome.Reason)

	// A missing footprint keeps the current safety band. At Armed it stays Armed (no bogus Normal
	// unfreeze). Going back to Critical then losing the measurement stays Critical with the small
	// unfrozen caps; missing data cannot turn policy into an indefinite full stop either.
	missingMeasurement.Store(true)
	fixture.poll()
	require.Equal(t, pressureStateArmed, state())
	apply, _ = link.calls()
	require.Len(t, apply, 2)
	missingMeasurement.Store(false)
	fixture.setUsage(46)
	fixture.poll()
	require.Equal(t, pressureStateTriggered, state())
	apply, _ = link.calls()
	require.Len(t, apply, 3)
	require.Equal(t, uint64(3), apply[2].Version)
	require.False(t, apply[2].FreezeReads)
	require.Equal(t, critical.MaxPendingPackets, apply[2].MaxPendingPackets)
	require.Equal(t, critical.MaxPendingBytes, apply[2].MaxPendingBytes)
	missingMeasurement.Store(true)
	fixture.poll()
	require.Equal(t, pressureStateTriggered, state())
	apply, _ = link.calls()
	require.Len(t, apply, 3)
	require.True(t, link.readOpportunity())
	require.Equal(t, "applied", applied().ApplePolicy.LastOutcome.Reason)
	for _, request := range apply {
		require.False(t, request.FreezeReads, "scheduler must never emit an indefinite full freeze")
	}
}

func TestMemoryDirectorApplePolicyUnavailableIsNotAppliedAndRetries(t *testing.T) {
	fixture := newZeroIdleFixture(t, 46)
	timer := fixture.adaptiveTimer
	link := newMemoryDirectorApplePolicyTestLink()
	link.setAvailable(false)
	timer.configureMemoryDirectorApplePolicy(link)
	t.Cleanup(func() { timer.stop() })

	fixture.poll()
	apply, _ := link.calls()
	require.Len(t, apply, 1)
	report := memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(1), report.ApplePolicy.Version)
	require.Zero(t, report.ApplePolicy.DeliveredVersion)
	require.NotNil(t, report.ApplePolicy.LastOutcome)
	require.False(t, report.ApplePolicy.LastOutcome.Accepted)
	require.False(t, report.ApplePolicy.LastOutcome.Applied)
	require.Equal(t, "receiverUnavailable", report.ApplePolicy.LastOutcome.Reason)
	generation, version, frozen, _, _ := link.state()
	require.Zero(t, generation)
	require.Zero(t, version)
	require.False(t, frozen)

	link.setAvailable(true)
	fixture.poll()
	apply, _ = link.calls()
	require.Len(t, apply, 2)
	require.Equal(t, apply[0].Generation, apply[1].Generation)
	require.Equal(t, uint64(1), apply[0].Version)
	require.Equal(t, uint64(2), apply[1].Version)
	report = memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(2), report.ApplePolicy.Version)
	require.Equal(t, uint64(2), report.ApplePolicy.DeliveredVersion)
	require.NotNil(t, report.ApplePolicy.LastOutcome)
	require.True(t, report.ApplePolicy.LastOutcome.Accepted)
	require.True(t, report.ApplePolicy.LastOutcome.Applied)
	require.Equal(t, "applied", report.ApplePolicy.LastOutcome.Reason)
	generation, version, frozen, _, _ = link.state()
	require.Equal(t, apply[1].Generation, generation)
	require.Equal(t, uint64(2), version)
	require.False(t, frozen)
}

func TestMemoryDirectorApplePolicyStoredForNextBridgeIsAcceptedButNotApplied(t *testing.T) {
	fixture := newZeroIdleFixture(t, 46)
	timer := fixture.adaptiveTimer
	link := newMemoryDirectorApplePolicyTestLink()
	link.setStoredOnly(true)
	timer.configureMemoryDirectorApplePolicy(link)
	t.Cleanup(func() { timer.stop() })

	fixture.poll()
	report := memoryDirectorApplePolicyTestReport(t, timer)
	require.Equal(t, uint64(1), report.ApplePolicy.DeliveredVersion)
	require.NotNil(t, report.ApplePolicy.LastOutcome)
	require.True(t, report.ApplePolicy.LastOutcome.Accepted)
	require.False(t, report.ApplePolicy.LastOutcome.Applied)
	require.Equal(t, "storedForNextBridge", report.ApplePolicy.LastOutcome.Reason)
	// Accepted means the receiver stored the desired policy; do not re-send the same state.
	fixture.poll()
	apply, _ := link.calls()
	require.Len(t, apply, 1)
}

func TestMemoryDirectorApplePolicyNewInstanceGenerationRetiresAndRejectsOld(t *testing.T) {
	firstFixture := newZeroIdleFixture(t, 46)
	firstLink := newMemoryDirectorApplePolicyTestLink()
	firstTimer := firstFixture.adaptiveTimer
	firstTimer.configureMemoryDirectorApplePolicy(firstLink)
	t.Cleanup(func() { firstTimer.stop() })
	firstFixture.poll()
	firstApply, _ := firstLink.calls()
	require.Len(t, firstApply, 1)
	firstGeneration := firstApply[0].Generation
	firstTimer.stop()
	firstTimer.retireMemoryDirectorApplePolicy()
	_, firstRetire := firstLink.calls()
	require.Equal(t, []uint64{firstGeneration}, firstRetire)

	secondFixture := newZeroIdleFixture(t, 46)
	secondLink := newMemoryDirectorApplePolicyTestLink()
	secondTimer := secondFixture.adaptiveTimer
	secondTimer.configureMemoryDirectorApplePolicy(secondLink)
	t.Cleanup(func() { secondTimer.stop() })
	secondFixture.poll()
	secondApply, _ := secondLink.calls()
	require.Len(t, secondApply, 1)
	require.Greater(t, secondApply[0].Generation, firstGeneration)

	// A delayed old-generation request is refused by the registered receiver, and the newest
	// generation's applied state is untouched.
	oldResult := secondLink.ApplyPacketFlowMemoryPolicy(adapter.PacketFlowMemoryPolicyRequest{
		Generation: firstGeneration, Version: 999, FreezeReads: true,
	})
	require.False(t, oldResult.Accepted)
	require.False(t, oldResult.Applied)
	require.Equal(t, "staleGeneration", oldResult.Reason)
	generation, _, frozen, _, _ := secondLink.state()
	require.Equal(t, secondApply[0].Generation, generation)
	require.False(t, frozen)
}

type memoryDirectorApplePolicyTestPlatform struct {
	adapter.PlatformInterface
	link adapter.PacketFlowMemoryControl
}

func (p *memoryDirectorApplePolicyTestPlatform) PacketFlowMemoryControl() adapter.PacketFlowMemoryControl {
	return p.link
}

// Service.startTimer uses the real optional capability lookup/configuration and Service.stopTimer
// retires the applied generation after the timer barrier. The rest of this service is the normal
// NetworkExtension fixture; only the platform interface is a test substitute for the Apple host.
func TestServiceMemoryDirectorApplePolicyWiringAndStopRetire(t *testing.T) {
	link := newMemoryDirectorApplePolicyTestLink()
	ctx := singservice.ContextWithRegistry(context.Background(), singservice.NewRegistry())
	platform := &memoryDirectorApplePolicyTestPlatform{link: link}
	singservice.MustRegister[adapter.PlatformInterface](ctx, platform)
	created, err := newServiceWithMode(ctx, log.NewNOPFactory().Logger(), "m15-s5-apple-policy", option.OOMKillerServiceOptions{}, 0, policyModeNetworkExtension)
	require.NoError(t, err)
	svc, ok := created.(*Service)
	require.True(t, ok)
	svc.timerConfig.minInterval = time.Hour
	svc.timerConfig.maxInterval = 2 * time.Hour
	stopped := false
	t.Cleanup(func() {
		if !stopped {
			svc.stopTimer()
		}
	})
	require.NoError(t, svc.startTimer())
	timer := svc.adaptiveTimer.Load()
	require.NotNil(t, timer)

	timer.access.Lock()
	require.NotNil(t, timer.memoryDirectorApplePolicyLink)
	generation := timer.memoryDirectorApplePolicyGeneration
	require.NotZero(t, generation)
	timer.sampleFunc = func() memorySample { return memorySample{usage: 46 << 20} }
	timer.lastUsage = 46 << 20
	timer.lastGoroutines = runtime.NumGoroutine()
	timer.access.Unlock()

	// The timer was armed at a one-hour interval; drive the actual poll entry directly.
	timer.poll()
	apply, retire := link.calls()
	require.Len(t, apply, 1)
	require.Empty(t, retire)
	require.Equal(t, generation, apply[0].Generation)
	require.Equal(t, uint64(1), apply[0].Version)
	require.False(t, apply[0].FreezeReads)
	stateGeneration, _, frozen, _, _ := link.state()
	require.Equal(t, generation, stateGeneration)
	require.False(t, frozen)

	stopped = true
	svc.stopTimer()
	_, retire = link.calls()
	require.Equal(t, []uint64{generation}, retire)
	stateGeneration, _, frozen, _, _ = link.state()
	require.Zero(t, stateGeneration)
	require.False(t, frozen)
	report := memoryDirectorApplePolicyTestReport(t, timer)
	require.True(t, report.ApplePolicy.Retired)
	require.Equal(t, "retire", report.ApplePolicy.LastOperation)
	require.NotNil(t, report.ApplePolicy.LastOutcome)
	require.True(t, report.ApplePolicy.LastOutcome.Accepted)
	require.True(t, report.ApplePolicy.LastOutcome.Applied)
}

func TestMemoryDirectorApplePolicyWithoutLinkDoesNotClaimApplied(t *testing.T) {
	fixture := newZeroIdleFixture(t, 46)
	timer := fixture.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	fixture.poll()
	require.Nil(t, timer.memoryDirectorMetadata())
	require.Zero(t, timer.memoryDirectorApplePolicyGeneration)
	require.Nil(t, timer.memoryDirectorApplePolicyLink)
}
