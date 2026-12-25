package oomkiller

// Policy 169 cost contract: Armed is now an eligible band for DNS/TUN, so an OPEN Armed gate
// may read those two owners; it still must not enumerate Flow. A closed time gate or crisis
// cooldown still buys no owner read. Only the first-poll DNS generation baseline is read while
// the gate is closed. Normal 26-29 MiB ordinary opportunities need no DNS/TUN full scan either
// (covered in memory_reclaim_policy169_test.go).

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func TestDirectorArmedOpenGateSamplesDNSAndTUNButNotFlows(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
	counts := instrumentDirectorDetailScans(t, timer)

	// Prime the first-poll DNS generation baseline while the release interval gate is closed.
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.lastRelease = *host.clock
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.Positive(t, counts.dns.Load(), "the first poll reads the DNS generation baseline once")
	counts.reset()

	host.pollStable()
	require.Zero(t, counts.dns.Load(), "Armed time-gate closed: DNS stats must not be scanned")
	require.Zero(t, counts.flows.Load(), "Armed: FlowObservations must not be enumerated")
	require.Zero(t, counts.flowSummaries.Load(), "Armed: FlowSummary must not be scanned")
	require.Zero(t, counts.tun.Load(), "Armed time-gate closed: TUN observation must not be scanned")

	host.advance(2 * time.Second)
	counts.reset()
	host.pollStable()
	decision := host.report(t).LastDecision
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind)
	require.Positive(t, counts.dns.Load(), "an open Armed gate samples the DNS ledger for evaluation")
	require.Positive(t, counts.tun.Load(), "an open Armed gate samples the TUN owner for evaluation")
	require.Zero(t, counts.flows.Load(), "Armed owner-candidate evaluation never enumerates Flow")
	require.Zero(t, counts.flowSummaries.Load(), "Armed owner-candidate evaluation never reads FlowSummary")
	host.waitDirectorExecuted(t)
}

func TestDirectorArmedClosedCrisisCooldownSkipsOwnerReads(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
	counts := instrumentDirectorDetailScans(t, timer)

	// Prime the first-poll DNS baseline and Armed state while the time gate is closed.
	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.lastRelease = *host.clock
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	require.True(t, counts.dns.Load() > 0)

	timer.access.Lock()
	timer.lastRelease = time.Time{}
	timer.memoryDirectorCrisisCompleted = true
	timer.memoryDirectorCrisisBaselineValid = true
	timer.memoryDirectorCrisisCooldownUntil = host.clock.Add(time.Minute)
	timer.access.Unlock()
	counts.reset()
	host.pollStable()
	require.Zero(t, counts.dns.Load(), "Armed crisis cooldown: DNS stats must not be scanned")
	require.Zero(t, counts.flows.Load(), "Armed crisis cooldown: FlowObservations must not be scanned")
	require.Zero(t, counts.flowSummaries.Load(), "Armed crisis cooldown: FlowSummary must not be scanned")
	require.Zero(t, counts.tun.Load(), "Armed crisis cooldown: TUN observation must not be scanned")
}
