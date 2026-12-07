package resourceguard

// RES-01: the reader costs nothing and changes nothing, measured on the resources an audit cares
// about - Go heap, Go stacks, goroutines - instead of only on the level value.
//
// The historical defect (Q4/R-8, split in M09) was that `Level()` and `Stats()` observed the
// pressure source and COMPLETED a transition, running the shed hooks. The behavioural half is
// pinned by guard_readonly_level_test.go. This file adds the resource half: if a read allocated, or
// started a goroutine, or grew the stack, then "a status poll cannot perturb the process" would
// still be false even with the state machine left alone.

import (
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRES01ReadingTheLevelAllocatesNothingAndStartsNothing(t *testing.T) {
	var pressure atomic.Uint32
	guard := NewGuard(DefaultNetworkExtensionConfig(), func() Level { return Level(pressure.Load()) })
	var sheds atomic.Int32
	guard.RegisterShed(func() { sheds.Add(1) })

	// The source is critical the whole time. A reader must neither publish it nor react to it.
	pressure.Store(uint32(LevelCritical))

	// Warm up: the first Stats call may grow the counter maps' bucket once.
	_ = guard.Stats()
	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	goroutinesBefore := runtime.NumGoroutine()

	const reads = 200_000
	observed := LevelNormal
	for index := 0; index < reads; index++ {
		observed = guard.Level()
	}
	allocs := testing.AllocsPerRun(1000, func() {
		for index := 0; index < 100; index++ {
			_ = guard.Level()
		}
	})

	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	goroutinesAfter := runtime.NumGoroutine()

	require.Equal(t, LevelNormal, observed,
		"a read published the source's level: the reader is advancing the state machine again")
	require.Zero(t, guard.Stats().Transitions)
	require.Zero(t, sheds.Load(), "a read ran the reclaim hooks")
	require.Zero(t, allocs, "Level allocates %v objects per call; a status poll must not allocate", allocs)
	require.Equal(t, goroutinesBefore, goroutinesAfter, "a read started a goroutine")
	require.LessOrEqual(t, int64(after.HeapAlloc), int64(before.HeapAlloc)+64*1024,
		"reading the level grew the Go heap by %d bytes", int64(after.HeapAlloc)-int64(before.HeapAlloc))
	require.LessOrEqual(t, int64(after.StackInuse), int64(before.StackInuse)+64*1024,
		"reading the level grew Go stacks by %d bytes", int64(after.StackInuse)-int64(before.StackInuse))

	// Stats is the heavier reader (it takes the policy lock and snapshots the gate). It may
	// allocate, but it must still be side-effect free: same level, same transitions, same hooks.
	for index := 0; index < 10_000; index++ {
		stats := guard.Stats()
		require.Equal(t, LevelNormal, stats.Level)
	}
	require.Zero(t, sheds.Load(), "reading Stats ran the reclaim hooks")
	require.Zero(t, guard.Stats().Transitions)

	// The explicit owner path is the ONLY thing that moves it.
	require.Equal(t, LevelCritical, guard.Advance())
	require.Equal(t, int32(1), sheds.Load(), "the owner's advance must run the transition's shed hooks once")
	require.Equal(t, LevelCritical, guard.Level())
}

// The other half of the split: the DECISION paths still advance the policy. A process that is quiet
// because no admission happens - the case the M09 fix could have introduced - must still publish
// critical pressure when a background owner asks whether it may start. BackgroundAllowed is a
// decision about whether work may run, so it advances; a status reader does not.
func TestRES01TheDecisionPathsStillAdvanceThePolicy(t *testing.T) {
	config := DefaultNetworkExtensionConfig()
	// The dwell is shortened only so the fall can be observed without a two-second sleep; the rise
	// half is the invariant this case is about.
	config.DemoteAfter = time.Millisecond
	var pressure atomic.Uint32
	guard := NewGuard(config, func() Level { return Level(pressure.Load()) })
	var sheds atomic.Int32
	guard.RegisterShed(func() { sheds.Add(1) })
	pressure.Store(uint32(LevelCritical))

	// No admission has happened, so the published level is still normal and Level() reports it.
	require.Equal(t, LevelNormal, guard.Level())
	require.Zero(t, guard.Stats().Transitions)

	// The background decision is the tick: it must advance and then refuse.
	require.False(t, BackgroundAllowed(NewContext(t.Context(), guard)),
		"critical pressure must stop speculative background work")
	require.Equal(t, LevelCritical, guard.Level(), "the decision path did not publish the pressure it decided on")
	require.Equal(t, uint64(1), guard.Stats().Transitions)
	require.Equal(t, int32(1), sheds.Load())

	// And the decision path tracks a fall: the dwell has to expire, then background work resumes.
	pressure.Store(uint32(LevelNormal))
	require.Eventually(t, func() bool {
		return BackgroundAllowed(NewContext(t.Context(), guard))
	}, 2*time.Second, time.Millisecond, "the policy never demoted after the pressure fell")
	require.Equal(t, LevelNormal, guard.Level())
}
