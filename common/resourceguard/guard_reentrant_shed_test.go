package resourceguard

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The reclaim/diagnostics pair, under the split contract.
//
// # What changed and why
//
// Stats and Level used to observe the state machine, apply the plan and run the shed hooks; the
// package documented that as "reading has a side effect" and defended it with the freshness of the
// reported plan. That contract made every diagnostic path a potential REENTRANT caller of the
// reclaimer, and - the reason this was split (g3-dm/M09) - it meant a process that merely ASKED how
// much pressure it was under, from a build admission or a reclaim policy, could run CloseIdle /
// CloseAll against outbound pools.
//
// Now the policy ADVANCES explicitly (Advance, or the admission path) and everyone else READS. The
// invariants that survive, and that these tests pin, are:
//
//   - a shed hook that calls back into the guard does not deadlock, and does not re-run the hook;
//   - a READER does not run the hook, does not move the published level, and cannot be the thing
//     that completes a transition;
//   - the owner's Advance still reclaims exactly once per transition, including a recovery.

// TestShedHookCanCallStatsWithoutDeadlockOrReclaimingTwice executes the reentrant call. apply()
// publishes under `access` and then releases it before runShed(), and runShed() copies the hook list
// under `shedAccess` and releases that too, so a hook may call back into the guard. What must not
// happen is the SAME transition reclaiming again because a diagnostic read observed it.
func TestShedHookCanCallStatsWithoutDeadlockOrReclaimingTwice(t *testing.T) {
	var pressure atomic.Uint32
	config := DefaultNetworkExtensionConfig()
	config.DemoteAfter = 5 * time.Millisecond
	guard := NewGuard(config, func() Level { return Level(pressure.Load()) })

	var hookCalls atomic.Int32
	var statsFromHook atomic.Uint32
	var levelFromHook atomic.Uint32
	guard.RegisterShed(func() {
		hookCalls.Add(1)
		// The reentrant diagnostic call: this is what an OOM report writer does from inside a
		// reclaimer, and it must neither deadlock nor trigger the hook again.
		stats := guard.Stats()
		statsFromHook.Store(uint32(stats.Level))
		levelFromHook.Store(uint32(guard.Level()))
	})

	pressure.Store(uint32(LevelCritical))
	done := make(chan Level, 1)
	go func() { done <- guard.Advance() }()
	select {
	case level := <-done:
		require.Equal(t, LevelCritical, level)
	case <-time.After(5 * time.Second):
		t.Fatal("Advance deadlocked while a shed hook called Stats/Level from inside the reclaim")
	}
	require.Equal(t, int32(1), hookCalls.Load(), "the transition reclaimed more than once")
	require.Equal(t, uint32(LevelCritical), statsFromHook.Load(),
		"the reentrant Stats did not see the level the reclaim belongs to")
	require.Equal(t, uint32(LevelCritical), levelFromHook.Load())

	// Repeated reads at the same level must stay free of reclaim work: a report polled every second
	// is not a reason to run the hooks again, and it is not a reason to move the level either.
	for index := 0; index < 8; index++ {
		require.Equal(t, LevelCritical, guard.Stats().Level)
		require.Equal(t, LevelCritical, guard.Level())
	}
	require.Equal(t, int32(1), hookCalls.Load(), "repeated reads re-ran the shed hooks")

	// The policy owner can still drive the recovery and the next transition; each reclaims once.
	pressure.Store(uint32(LevelNormal))
	require.Eventually(t, func() bool { return guard.Advance() == LevelNormal }, time.Second, time.Millisecond)
	pressure.Store(uint32(LevelCritical))
	require.Eventually(t, func() bool { return guard.Advance() == LevelCritical }, time.Second, time.Millisecond)
	require.Equal(t, int32(2), hookCalls.Load(), "the second transition did not reclaim exactly once")
}

// TestRepeatedReadsDuringRecoveryDoNotStallTheQueue keeps the second half of the old pair: a
// diagnostic reader must not be able to hold the transition that hands capacity back, and the
// recovery must still happen - driven by the owner, not by the reader.
func TestRepeatedReadsDuringRecoveryDoNotStallTheQueue(t *testing.T) {
	var pressure atomic.Uint32
	pressure.Store(uint32(LevelCritical))
	config := DefaultNetworkExtensionConfig()
	config.DemoteAfter = 5 * time.Millisecond
	guard := NewGuard(config, func() Level { return Level(pressure.Load()) })

	require.Equal(t, LevelCritical, guard.Advance())
	pressure.Store(uint32(LevelNormal))

	stop := make(chan struct{})
	readersDone := make(chan struct{})
	go func() {
		defer close(readersDone)
		for {
			select {
			case <-stop:
				return
			default:
			}
			_ = guard.Stats()
			_ = guard.Level()
		}
	}()

	require.Eventually(t, func() bool { return guard.Advance() == LevelNormal }, 5*time.Second, time.Millisecond,
		"the owner's advance never completed the recovery transition")
	stats := guard.Stats()
	require.Equal(t, 32, stats.Gate.Limit, "the recovered plan is not the normal one")
	close(stop)
	<-readersDone
}
