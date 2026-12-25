package oomkiller

// r4 blocker-3 observation cost: the cheap gate/time/cooldown/flow-wait predicates must run
// BEFORE the DNS/Flow/TUN detail snapshots (which take owner locks and allocate). Only a poll
// that can actually serve candidates, settle a receipt/generation, or recover an owed owner
// may pay for details. In particular a pending Flow return withholds only Flow candidates:
// independent DNS and TUN continuation must still be offered.

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

type directorDetailScanCounts struct {
	dns           atomic.Int64
	flows         atomic.Int64
	flowSummaries atomic.Int64
	tun           atomic.Int64
}

func (c *directorDetailScanCounts) reset() {
	c.dns.Store(0)
	c.flows.Store(0)
	c.flowSummaries.Store(0)
	c.tun.Store(0)
}

// instrumentDirectorDetailScans wraps the real/wired owner snapshots with counters. The Flow
// snapshot is a no-op source: these tests only measure whether it is read at all, and Flow
// candidates are withheld by flowReturnPending in the positive continuation case.
func instrumentDirectorDetailScans(t *testing.T, timer *adaptiveTimer) *directorDetailScanCounts {
	t.Helper()
	counts := &directorDetailScanCounts{}
	dns := timer.memoryDirectorDNSStats
	if dns != nil {
		timer.memoryDirectorDNSStats = func() adapter.MemoryCacheStats {
			counts.dns.Add(1)
			return dns()
		}
	}
	tun := timer.memoryDirectorTUNObservation
	if tun != nil {
		timer.memoryDirectorTUNObservation = func() adapter.TUNMemoryObservation {
			counts.tun.Add(1)
			return tun()
		}
	}
	flows := timer.memoryDirectorFlowObservations
	if flows == nil {
		flows = func() []adapter.FlowObservation { return nil }
	}
	timer.memoryDirectorFlowObservations = func() []adapter.FlowObservation {
		counts.flows.Add(1)
		return flows()
	}
	summaries := timer.memoryDirectorFlowSummary
	timer.memoryDirectorFlowSummary = func() adapter.FlowReclaimSummary {
		counts.flowSummaries.Add(1)
		if summaries != nil {
			return summaries()
		}
		return adapter.FlowReclaimSummary{}
	}
	return counts
}

func addPendingFlowReturnForDetailTest(timer *adaptiveTimer) {
	batch := newM16CopyOwnerBatch(2)
	disposal := make(chan struct{})
	now := timer.clockNow()
	timer.access.Lock()
	timer.memoryDirectorFlowReturns = append(timer.memoryDirectorFlowReturns, &memoryDirectorFlowReturn{
		ActionID:             "detail-gate-pending-flow-return",
		CandidateID:          "route-flow:detail-gate:1:1",
		AcceptedAt:           now,
		Deadline:             now.Add(memoryDirectorFlowReturnTimeout),
		State:                memoryDirectorFlowReturnStateReleasePending,
		CopyOwnersTotal:      batch.Total(),
		BeforeFootprintBytes: 45 * 1024 * 1024,
		copyOwners:           batch,
		disposalDone:         disposal,
	})
	timer.access.Unlock()
}

func TestDirectorDetailScansSkipReleaseIntervalGate(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
	counts := instrumentDirectorDetailScans(t, timer)
	enterTriggeredAndWaitCrisis(t, host)

	timer.access.Lock()
	timer.lastRelease = *host.clock // just released: the 1s gate interval is not elapsed
	timer.access.Unlock()
	counts.reset()
	host.pollStable()
	require.Zero(t, counts.dns.Load(), "time gate blocked: DNS stats must not be scanned")
	require.Zero(t, counts.flows.Load(), "time gate blocked: FlowObservations must not be enumerated")
	require.Zero(t, counts.flowSummaries.Load(), "time gate blocked: FlowSummary must not be scanned")
	require.Zero(t, counts.tun.Load(), "time gate blocked: TUN observation must not be scanned")
}

func TestDirectorDetailScansSkipCrisisCooldown(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
	counts := instrumentDirectorDetailScans(t, timer)
	host.pollStable() // Triggered edge -> crisis
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(time.Second) // release interval elapsed; crisis cooldown is still active
	counts.reset()
	host.pollStable()
	require.Zero(t, counts.dns.Load(), "crisis cooldown blocked: DNS stats must not be scanned")
	require.Zero(t, counts.flows.Load(), "crisis cooldown blocked: FlowObservations must not be enumerated")
	require.Zero(t, counts.flowSummaries.Load(), "crisis cooldown blocked: FlowSummary must not be scanned")
	require.Zero(t, counts.tun.Load(), "crisis cooldown blocked: TUN observation must not be scanned")
}

func TestDirectorDetailScansResumeWhenGateCanOpen(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	wireMemoryDirectorTUN(timer, adapter.NewTUNMemoryOwnerHandle(newUnfrozenTUNGateTestControl()))
	counts := instrumentDirectorDetailScans(t, timer)
	enterTriggeredAndWaitCrisis(t, host) // cooldown elapsed, no pending/other blocker
	host.setUsage(46)
	counts.reset()
	host.pollStable()
	require.Equal(t, int64(1), counts.dns.Load(), "an open gate samples the DNS ledger")
	require.Equal(t, int64(1), counts.flows.Load(), "an open gate enumerates FlowObservations")
	require.Equal(t, int64(1), counts.flowSummaries.Load(), "an open gate reads FlowSummary")
	require.Equal(t, int64(1), counts.tun.Load(), "an open gate reads the TUN observation")
}

// flowReturnPending withholds ONLY Flow candidates. The Flow observation must not be enumerated,
// while the independent DNS candidate is still offered and sampled (and the same rule is
// exercised for TUN below).
func TestDirectorFlowReturnWaitSkipsFlowScanButKeepsDNSCandidate(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	counts := instrumentDirectorDetailScans(t, timer)
	enterTriggeredAndWaitCrisis(t, host)
	addPendingFlowReturnForDetailTest(timer)
	host.setUsage(46)
	counts.reset()
	host.pollStable()
	decision := host.report(t).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, decision.Action.Kind,
		"the independent DNS candidate continues while a Flow return is pending")
	require.Zero(t, counts.flows.Load(), "flow wait: FlowObservations must not be enumerated")
	require.Zero(t, counts.flowSummaries.Load(), "flow wait: FlowSummary must not be scanned")
	require.Positive(t, counts.dns.Load(), "flow wait: independent DNS details are still sampled")
}

func TestDirectorFlowReturnWaitSkipsFlowScanButKeepsTUNCandidate(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	t.Cleanup(func() { timer.stop() })
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	// No DNS owner in this fixture: TUN is the only independent candidate.
	counts := instrumentDirectorDetailScans(t, timer)
	host.poll() // crisis edge
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	addPendingFlowReturnForDetailTest(timer)
	host.setUsage(46)
	counts.reset()
	host.poll()
	decision := tunMemoryDirectorReport(t, timer).LastDecision
	require.Equal(t, MemoryDirectorDecisionAction, decision.Kind, decision.Reason)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, decision.Action.Kind,
		"the independent TUN candidate continues while a Flow return is pending")
	require.Zero(t, counts.flows.Load(), "flow wait: FlowObservations must not be enumerated")
	require.Zero(t, counts.flowSummaries.Load(), "flow wait: FlowSummary must not be scanned")
	require.Positive(t, counts.tun.Load(), "flow wait: the independent TUN observation is still sampled")
}
