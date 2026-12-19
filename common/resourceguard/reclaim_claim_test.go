package resourceguard

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The reclaim claim is the shared gate between the two executors that can reclaim the same pools
// for one pressure event: the guard's shed hooks and the OOM killer's idle/crisis ladder
// (g3-dm/M11).
//
// The first case drives the production half: a pass owned by the other executor must collapse the
// shed hooks for that transition, and the NEXT transition must still reclaim exactly once. The
// second case drives the claim itself under -race: only one of many concurrent passes may run.

func TestACrisisExecutorInFlightCollapsesTheShedPass(t *testing.T) {
	var level atomic.Uint32
	config := DefaultNetworkExtensionConfig()
	config.DemoteAfter = time.Millisecond
	guard := NewGuard(config, func() Level { return Level(level.Load()) })
	var hooks atomic.Int32
	guard.RegisterShed(func() { hooks.Add(1) })

	// The other executor claims first, as the OOM killer's ladder does when its own timer observes
	// the crisis at the same moment an admission does.
	release, claimed := guard.ReclaimClaim().TryClaim()
	require.True(t, claimed)
	require.True(t, guard.ReclaimClaim().Running())

	level.Store(uint32(LevelCritical))
	require.Equal(t, LevelCritical, guard.Advance())
	require.Zero(t, hooks.Load(),
		"the shed hooks ran while the crisis executor already owned the reclaim: one pressure event "+
			"would reclaim the same pools twice")

	release()
	require.False(t, guard.ReclaimClaim().Running(), "release did not hand the claim back")

	// Leave critical, wait out the dwell, and return. That is a NEW pressure event, so its reclaim
	// must run the hooks exactly once.
	level.Store(uint32(LevelNormal))
	require.Equal(t, LevelCritical, guard.Advance(),
		"the first lower observation only starts the dwell; it must not demote yet")
	time.Sleep(2 * time.Millisecond)
	require.Equal(t, LevelNormal, guard.Advance(), "the guard did not demote after the dwell")
	level.Store(uint32(LevelCritical))
	require.Equal(t, LevelCritical, guard.Advance())
	require.EqualValues(t, 1, hooks.Load(),
		"the next critical transition reclaimed %d times, want exactly one", hooks.Load())

	stats := guard.ReclaimClaim().Stats()
	require.EqualValues(t, 3, stats.Attempts, "the manual pass and the two transitions")
	require.EqualValues(t, 2, stats.Wins, "the manual pass and the second transition")
	require.EqualValues(t, 1, stats.Skipped, "the transition the executor was already handling")
}

// TestOnlyOneConcurrentReclaimRuns is the -race half: while one pass owns the claim, every other
// caller is collapsed and none of them runs the pass body.
func TestOnlyOneConcurrentReclaimRuns(t *testing.T) {
	var claim ReclaimClaim
	firstRelease, firstClaimed := claim.TryClaim()
	require.True(t, firstClaimed)

	var (
		waitGroup sync.WaitGroup
		executed  atomic.Int32
	)
	for index := 0; index < 8; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			release, claimed := claim.TryClaim()
			if !claimed {
				return
			}
			executed.Add(1)
			release()
		}()
	}
	waitGroup.Wait()
	require.Zero(t, executed.Load(), "a second reclaim body ran while the first pass was in flight")

	firstRelease()
	release, claimed := claim.TryClaim()
	require.True(t, claimed, "the claim did not become available again after the pass ended")
	release()

	stats := claim.Stats()
	require.EqualValues(t, 10, stats.Attempts)
	require.EqualValues(t, 2, stats.Wins)
	require.EqualValues(t, 8, stats.Skipped)
}

func TestClaimWaitDoesNotTakeOwnershipAfterCancellation(t *testing.T) {
	var claim ReclaimClaim
	holderRelease, ok := claim.TryClaim()
	require.True(t, ok)
	stop := make(chan struct{})
	result := make(chan bool, 1)
	// Park the waiter after its first failed CAS and before it can fetch the wait signal.
	claim.waitMu.Lock()
	unlocked := false
	defer func() {
		if !unlocked {
			claim.waitMu.Unlock()
		}
	}()
	go func() {
		release, claimed := claim.TryClaimWait(stop)
		if claimed {
			release()
		}
		result <- claimed
	}()
	require.Eventually(t, func() bool { return claim.Stats().Skipped == 1 }, time.Second, time.Millisecond)
	close(stop)
	holderDone := make(chan struct{})
	go func() { holderRelease(); close(holderDone) }()
	require.Eventually(t, func() bool { return !claim.Running() }, time.Second, time.Millisecond)
	// The stop channel is closed before the claim can be acquired by the waiter.
	claim.waitMu.Unlock()
	unlocked = true
	select {
	case claimed := <-result:
		require.False(t, claimed, "a canceled obligation cannot claim after the current owner returns")
	case <-time.After(time.Second):
		t.Fatal("the wait never resolved")
	}
	<-holderDone
	require.False(t, claim.Running())
}
