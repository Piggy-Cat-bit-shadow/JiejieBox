package oomkiller

// JJB-TF-MEM-03 / IOS-REBOUND: deterministic negative control for an owner-called
// stale-generation DNS receipt (X01: A/integrated-debug-verifier/RB-X01-latch-stale-receipt.log).
//
// The rebound latch authorizes a DNS trim; the owner is reached, then the real DNS generation
// advances (Router.ClearCache) before the owner returns. The planner correctly ignores the
// stale-generation receipt (ReceiptApplied=false), but the owner WAS called: the one-evidence
// latch must still be consumed. Otherwise the same old 46 MiB sample, after new DNS entries
// appear, authorizes a second owner call with no new footprint evidence.

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func TestMemoryDirectorOwnerCalledStaleGenerationReceiptConsumesLatch(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()

	originalGenerationTrim := timer.memoryDirectorDNSTrimGeneration
	require.NotNil(t, originalGenerationTrim)
	entered := make(chan struct{})
	release := make(chan struct{})
	var enterOnce sync.Once
	var releaseOnce sync.Once
	releaseOwner := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseOwner()
	var ownerCalls atomic.Int32
	timer.memoryDirectorDNSTrimGeneration = func(targetBytes int64, policyGeneration, networkGeneration uint64) adapter.MemoryCacheTrimReceipt {
		ownerCalls.Add(1)
		enterOnce.Do(func() { close(entered) })
		<-release
		return originalGenerationTrim(targetBytes, policyGeneration, networkGeneration)
	}

	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)
	host.pollStable() // latch true, DNS action selected/started, blocked at the owner entrance
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the DNS owner was not reached")
	}
	require.Equal(t, int32(1), ownerCalls.Load())

	// Advance the real DNS generation through the actual Router.ClearCache (also clears the
	// cache) and let the timer observe it; the planner cancels the pending action.
	host.router.ClearCache()
	host.pollStable()
	timer.access.Lock()
	afterGenerationChange := timer.memoryDirectorLastDecision
	require.True(t, timer.memoryDirectorCrisisRebound, "the latch is still pending the owner result")
	timer.access.Unlock()
	t.Logf("[stale-receipt] after generation change: decision=%s outcome=%s latch=true", afterGenerationChange.Kind, afterGenerationChange.Outcome)

	releaseOwner()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return len(timer.memoryDirectorReceipts) == 1
	}, 5*time.Second, time.Millisecond)
	timer.access.Lock()
	receipts := append([]MemoryDirectorReceipt(nil), timer.memoryDirectorReceipts...)
	latch := timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	require.Len(t, receipts, 1)
	require.True(t, receipts[0].OwnerCalled, "the owner really returned a stale-generation refusal; OwnerCalled must be true")
	require.False(t, receipts[0].Executed)
	require.True(t, latch, "precondition: the stale receipt has not yet been processed by a poll")

	// The receipt is ignored as unmatchable (not ReceiptApplied). The owner-called fact must
	// still consume the latch; it must not be credited and must not alter planner pending state.
	host.pollStable()
	timer.access.Lock()
	latch = timer.memoryDirectorCrisisRebound
	baselineAfter := timer.memoryDirectorCrisisBaselineUsage
	lastAfter := timer.memoryDirectorCrisisLastUsage
	timer.access.Unlock()
	decisionAfterStale := host.report(t).LastDecision
	t.Logf("[stale-receipt] after stale owner return: decision=%s receiptApplied=%t outcome=%s ignored=%d latch=%t baseline=%d last=%d",
		decisionAfterStale.Kind, decisionAfterStale.ReceiptApplied, decisionAfterStale.Outcome,
		decisionAfterStale.IgnoredReceipts, latch, baselineAfter, lastAfter)
	require.False(t, decisionAfterStale.ReceiptApplied, "stale-generation receipt stays unmatchable (no planner credit)")
	require.GreaterOrEqual(t, decisionAfterStale.IgnoredReceipts, 1)
	require.Zero(t, decisionAfterStale.CreditedBytes)
	require.False(t, latch, "an owner-called stale-generation receipt must consume the latch even though ReceiptApplied=false")
	require.Equal(t, uint64(46<<20), baselineAfter, "consume anchors the baseline at the current measured sample")
	require.Equal(t, uint64(46<<20), lastAfter)

	// Refill DNS entries in the new generation without changing the 46 MiB sample. A consumed
	// latch must keep the gate closed (the old 30s crisis cooldown is still active); a surviving
	// latch would authorize a second owner call with no new footprint evidence.
	require.NoError(t, host.fillCache(t, 120))
	host.pollStable()
	afterRefill := host.report(t).LastDecision
	timer.access.Lock()
	latchAfterRefill := timer.memoryDirectorCrisisRebound
	timer.access.Unlock()
	t.Logf("[stale-receipt] after same-46MiB refill: decision=%s candidate=%s latch=%t ownerCalls=%d",
		afterRefill.Kind, afterRefill.Action.CandidateID, latchAfterRefill, ownerCalls.Load())
	require.NotEqual(t, MemoryDirectorDecisionAction, afterRefill.Kind,
		"the old 46 MiB sample must not authorize another owner action after the owner-called stale refusal")
	require.False(t, latchAfterRefill)
	require.Equal(t, int32(1), ownerCalls.Load(), "only the first (stale-generation) owner call may occur on the old evidence")
}

// TestMemoryDirectorOwnerCalledCoversDNSFlowAndTUNResults keeps the receipt semantics aligned
// across holders: *every* result returned by a real owner call (including stale generation,
// refusal, low-yield and wait) carries OwnerCalled=true. Freshness/executed still decides
// whether the planner may credit it; OwnerCalled only tells the latch that an owner call
// really happened.
func TestMemoryDirectorOwnerCalledCoversDNSFlowAndTUNResults(t *testing.T) {
	action := MemoryDirectorAction{
		ActionID:      "owner-called-probe",
		Generation:    3,
		EstimateBytes: 4096,
		TargetBytes:   1024,
	}

	// DNS: a stale generation receipt is forced unmatched but still records the owner call.
	staleDNS, fresh := memoryDirectorDNSReceipt(action, 10, 20, adapter.MemoryCacheTrimReceipt{
		Executed: false, PolicyGeneration: 9, NetworkGeneration: 20,
	})
	require.False(t, fresh)
	require.True(t, staleDNS.OwnerCalled)
	require.False(t, staleDNS.Executed)
	freshDNS, fresh := memoryDirectorDNSReceipt(action, 10, 20, adapter.MemoryCacheTrimReceipt{
		Executed: true, EvictedBytes: 1024, PolicyGeneration: 10, NetworkGeneration: 20,
	})
	require.True(t, fresh)
	require.True(t, freshDNS.OwnerCalled)

	// Flow: accepted and refused owner returns both mark OwnerCalled.
	acceptedFlow := memoryDirectorFlowRetireReceipt(action, adapter.FlowRetireReceipt{Status: adapter.FlowRetireAccepted})
	require.True(t, acceptedFlow.OwnerCalled)
	require.True(t, acceptedFlow.Executed)
	refusedFlow := memoryDirectorFlowRetireReceipt(action, adapter.FlowRetireReceipt{Status: adapter.FlowRetireStale})
	require.True(t, refusedFlow.OwnerCalled)
	require.False(t, refusedFlow.Executed)

	// TUN: an owner result for another generation/permit action is stale for planner credit,
	// but the owner really returned it, so OwnerCalled is still true.
	permit := adapter.TUNMemoryExecutionPermit{Instance: 1, PermissionVersion: 9, Generation: 5}
	staleTUN, fresh := memoryDirectorTUNReceipt(action, permit, adapter.TUNMemoryTrimResult{Generation: 4, PermissionVersion: 8})
	require.False(t, fresh)
	require.True(t, staleTUN.OwnerCalled)
	require.False(t, staleTUN.Executed)
	freshTUNResult := adapter.TUNMemoryTrimResult{Generation: 5, PermissionVersion: 9}
	freshTUNResult.Receipt.ActionID = 9
	freshTUN, fresh := memoryDirectorTUNReceipt(action, permit, freshTUNResult)
	require.True(t, fresh)
	require.True(t, freshTUN.OwnerCalled)
}

// TestMemoryDirectorStaleOwnerReceiptRefillBeforeReceiptPollDoesNotAuthorizeSecondCall is the
// recheck-5 ordering case: the NEW-generation DNS cache is refilled BEFORE the old owner receipt
// is first processed by a poll. Candidate construction must see the consumed latch (the raw
// owner-called receipt is in this poll's batch), not the old latch: a new DNS candidate must not
// reach Next/Action, otherwise even consuming after Next would be too late.
func TestMemoryDirectorStaleOwnerReceiptRefillBeforeReceiptPollDoesNotAuthorizeSecondCall(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(time.Second)
	reboundSetUsageMiB(host, 41.0)
	host.pollStable()

	originalGenerationTrim := timer.memoryDirectorDNSTrimGeneration
	require.NotNil(t, originalGenerationTrim)
	entered := make(chan struct{})
	release := make(chan struct{})
	var enterOnce sync.Once
	var releaseOnce sync.Once
	releaseOwner := func() { releaseOnce.Do(func() { close(release) }) }
	defer releaseOwner()
	var ownerCalls atomic.Int32
	timer.memoryDirectorDNSTrimGeneration = func(targetBytes int64, policyGeneration, networkGeneration uint64) adapter.MemoryCacheTrimReceipt {
		ownerCalls.Add(1)
		enterOnce.Do(func() { close(entered) })
		<-release
		return originalGenerationTrim(targetBytes, policyGeneration, networkGeneration)
	}

	host.advance(time.Second)
	reboundSetUsageMiB(host, 46.0)
	host.pollStable() // latch true, action selected, owner parked
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the DNS owner was not reached")
	}

	// Real generation advance + cancel poll, with the old owner still parked.
	host.router.ClearCache()
	host.pollStable()
	timer.access.Lock()
	require.True(t, timer.memoryDirectorCrisisRebound)
	timer.access.Unlock()

	// Refill the NEW-generation cache BEFORE the old owner receipt is processed by any poll.
	require.NoError(t, host.fillCache(t, 120))
	refilled := host.router.MemoryCacheStats()
	require.Greater(t, refilled.UsedBytes, int64(0), "the new generation must really have cache candidates before the stale receipt poll")
	require.Greater(t, refilled.ExactEntries, 0)

	releaseOwner()
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return len(timer.memoryDirectorReceipts) == 1
	}, 5*time.Second, time.Millisecond)

	// First poll that sees the old stale-generation owner receipt, with the new candidates
	// already present. The receipt must consume the latch BEFORE candidate construction.
	host.pollStable()
	timer.access.Lock()
	latch := timer.memoryDirectorCrisisRebound
	baselineAfter := timer.memoryDirectorCrisisBaselineUsage
	lastAfter := timer.memoryDirectorCrisisLastUsage
	timer.access.Unlock()
	decision := host.report(t).LastDecision
	t.Logf("[stale-receipt-refill-before-poll] decision=%s candidate=%s receiptApplied=%t ignored=%d latch=%t baseline=%d last=%d ownerCalls=%d refilledUsed=%d refilledEntries=%d",
		decision.Kind, decision.Action.CandidateID, decision.ReceiptApplied, decision.IgnoredReceipts,
		latch, baselineAfter, lastAfter, ownerCalls.Load(), refilled.UsedBytes, refilled.ExactEntries)
	require.False(t, decision.ReceiptApplied, "stale-generation receipt stays unmatchable")
	require.GreaterOrEqual(t, decision.IgnoredReceipts, 1)
	require.NotEqual(t, MemoryDirectorDecisionAction, decision.Kind,
		"the old latch must not authorize a new-generation candidate in the same poll that processes the stale owner receipt")
	require.False(t, latch)
	require.Equal(t, uint64(46<<20), baselineAfter)
	require.Equal(t, uint64(46<<20), lastAfter)
	require.Equal(t, int32(1), ownerCalls.Load(), "no second owner call may be authorized")

	host.pollStable()
	require.NotEqual(t, MemoryDirectorDecisionAction, host.report(t).LastDecision.Kind)
	require.Equal(t, int32(1), ownerCalls.Load())
}
