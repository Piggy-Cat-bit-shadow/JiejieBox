package oomkiller

// JJB-TF-MEM-03 / IOS-REBOUND: deterministic negative control for the observation-sequence
// sampling fence (found independently by X01, A/integrated-debug-verifier/RB-X01-stale-sample.log).
//
// poll() allocates observationSeq BEFORE readSample(), then reads DNS stats, and only later
// takes t.access. A poll can therefore hold a footprint sample taken while the first crisis
// action was still in flight. If the crisis worker completes during that gap and enough fake
// time passes for defaultReleaseInterval, the delayed poll must still be rejected as evidence:
// only a sample whose observation sequence was allocated strictly AFTER completion is new
// post-action evidence. This test is the in-tree copy/adaptation of the X01 read-only probe.

import (
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestMemoryDirectorStalePreCompletionSampleMustNotAuthorizeRebound(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.Greater(t, initial.UsedBytes, int64(6<<20))

	entered := make(chan struct{})
	releaseCrisis := make(chan struct{})
	var enterOnce sync.Once
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseCrisis) }) }
	timer.beforeCrisisClaimHook = func() {
		enterOnce.Do(func() { close(entered) })
		<-releaseCrisis
	}
	defer release()

	host.pollStable()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the crisis never reached its in-flight hook")
	}

	// This is the high footprint that will be sampled while the crisis is still in flight.
	// The lazy observation gate correctly skips DNS/TUN owner reads while the crisis pass owns
	// the executor, so park the next poll at the explicit after-sample seam: the sample is
	// still captured before the crisis completes, which is the interleaving this fence covers.
	host.usage.Store(46 << 20)
	statsEntered := make(chan struct{})
	statsRelease := make(chan struct{})
	var statsOnce sync.Once
	var statsReleaseOnce sync.Once
	timer.afterSampleHook = func() {
		statsOnce.Do(func() { close(statsEntered) })
		<-statsRelease
	}

	pollDone := make(chan struct{})
	go func() {
		timer.poll()
		close(pollDone)
	}()
	select {
	case <-statsEntered:
	case <-time.After(5 * time.Second):
		t.Fatal("the poll never reached the post-sample DNS stats callback")
	}

	// The sample (46 MiB) is already captured; finish the in-flight crisis and let the
	// one-second release interval pass while staying inside the old 30s idle cooldown.
	release()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Eventually(t, timer.executorIdle, 5*time.Second, time.Millisecond)
	host.advance(2 * time.Second)
	timer.access.Lock()
	now := *host.clock
	cooldown := timer.idleCooldownUntil
	lastRelease := timer.lastRelease
	completed := timer.memoryDirectorCrisisCompleted
	completedSeq := timer.memoryDirectorCrisisCompletedSeq
	observationsAtCompletion := timer.observationSeq.Load()
	timer.access.Unlock()
	require.True(t, completed)
	require.Equal(t, completedSeq, observationsAtCompletion,
		"no other poll allocated a sequence while the stale poll was parked, so the completion watermark is its sequence")
	require.True(t, now.Before(cooldown))
	require.GreaterOrEqual(t, now.Sub(lastRelease), defaultReleaseInterval)
	t.Logf("[stale] at completion: completedSeq=%d observationSeq=%d lastReleaseAge=%s cooldownRemaining=%s",
		completedSeq, observationsAtCompletion, now.Sub(lastRelease), cooldown.Sub(now))

	statsReleaseOnce.Do(func() { close(statsRelease) })
	select {
	case <-pollDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the delayed poll did not finish")
	}
	timer.afterSampleHook = nil
	timer.access.Lock()
	decision := timer.memoryDirectorLastDecision
	last := timer.memoryDirectorCrisisLastUsage
	rebound := timer.memoryDirectorCrisisRebound
	lastApplied := timer.lastAppliedObservation
	timer.access.Unlock()
	t.Logf("[stale] post-completion decision=%s candidate=%s last=%d rebound=%t lastAppliedObservation=%d completedSeq=%d reason=%q",
		decision.Kind, decision.Action.CandidateID, last, rebound, lastApplied, completedSeq, decision.Reason)
	require.LessOrEqual(t, lastApplied, completedSeq,
		"the delayed poll's own sequence is at/below the completion watermark")
	require.False(t, rebound,
		"a sample read while the crisis was still in flight must not become post-completion rebound evidence")
	require.Equal(t, uint64(45<<20), last,
		"the stale sample must not move the post-completion usage baseline")
	require.NotEqual(t, MemoryDirectorDecisionAction, decision.Kind,
		"a sample read while the crisis was still in flight must not authorize a post-completion rebound action")
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes,
		"no DNS owner call may happen for the rejected stale observation")

	// The fence only rejects the stale sequence: a genuinely new poll after completion (new
	// sequence) may still present the same 46 MiB as fresh post-action evidence.
	host.pollStable()
	timer.access.Lock()
	freshDecision := timer.memoryDirectorLastDecision
	freshLast := timer.memoryDirectorCrisisLastUsage
	freshRebound := timer.memoryDirectorCrisisRebound
	freshApplied := timer.lastAppliedObservation
	timer.access.Unlock()
	t.Logf("[stale] fresh post-completion poll: decision=%s candidate=%s last=%d rebound=%t",
		freshDecision.Kind, freshDecision.Action.CandidateID, freshLast, freshRebound)
	require.Greater(t, freshApplied, completedSeq)
	require.True(t, freshRebound)
	require.Equal(t, MemoryDirectorDecisionAction, freshDecision.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, freshDecision.Action.Kind)
	require.Equal(t, uint64(46<<20), freshLast)
	host.waitDirectorExecuted(t)
	require.Less(t, host.router.MemoryCacheStats().UsedBytes, initial.UsedBytes)
}
