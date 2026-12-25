package oomkiller

// D-A permanent regressions for timers that never enter the NetworkExtension memory-director
// path (the Windows memory_limit policy is the production example). Such a timer has no
// memoryDirectorInstanceID assignment and never calls memoryDirectorStepWithFlowsAndTUNLocked,
// so two separate D02/D06 guarantees were previously absent from its reports.

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// Two timer instances (for example before and after a reload) each start their own reclaim
// sequence at one. Without a timer identity allocated independently of the director wiring both
// emitted reclaim-idle-i000000-000001: two real actions shared one actionId.
func TestNonDirectorReclaimActionIDsAreUniqueAcrossTimerInstances(t *testing.T) {
	actionIDs := make(map[string]bool)
	for index := 0; index < 2; index++ {
		fixture, _, _ := newObservedTimer(t)
		observer := newMemoryDiagnosticObserver(nil)
		fixture.adaptiveTimer.diagnostics.Store(observer)
		fixture.setUsage(33)
		fixture.adaptiveTimer.trimCaches = func(context.Context) int { return 0 }
		fixture.release()

		require.Zero(t, fixture.adaptiveTimer.memoryDirectorInstanceID,
			"fixture precondition: the memory_limit policy never enters the memory-director path")
		event := lastDiagEventOfKind(t, observer.Snapshot(), MemoryDiagnosticEventReclaim)
		require.NotEmpty(t, event.ActionID)
		require.False(t, strings.Contains(event.ActionID, "i000000-"),
			"a real action identity must not use the unassigned director instance id: %s", event.ActionID)
		require.False(t, actionIDs[event.ActionID], "two timer instances emitted the same actionId %s", event.ActionID)
		actionIDs[event.ActionID] = true
	}
	require.Len(t, actionIDs, 2)
}

// A completed idle reclaim freezes its executor afterBytes baseline. The next already-ordered
// poll (here 33 -> 46 MiB) must become the action-end first-rise even though this memory_limit
// timer has no NetworkExtension memory-director step, which used to be the only caller of the
// generic watch.
func TestMemoryLimitTimerObservesActionEndReboundOnNextPoll(t *testing.T) {
	fixture, _, clock := newObservedTimer(t)
	observer := newMemoryDiagnosticObserver(nil)
	fixture.adaptiveTimer.diagnostics.Store(observer)
	fixture.setUsage(33)
	fixture.adaptiveTimer.trimCaches = func(context.Context) int { return 0 }
	fixture.release()

	require.Zero(t, fixture.adaptiveTimer.memoryDirectorInstanceID)
	require.Nil(t, fixture.adaptiveTimer.memoryDirectorDNSTrim)
	require.Nil(t, fixture.adaptiveTimer.memoryDirectorFlowObservations)
	require.Nil(t, fixture.adaptiveTimer.memoryDirectorTUNObservation)
	pending := fixture.adaptiveTimer.pendingActionRebound.Load()
	require.NotNil(t, pending, "a valid completed action must freeze its rebound baseline")

	sequenceBefore := fixture.adaptiveTimer.observationSeq.Load()
	fixture.usage.Store(46 << 20)
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(46) }
	fixture.adaptiveTimer.now = func() time.Time { return clock.Add(time.Second) }
	fixture.adaptiveTimer.poll()
	require.Greater(t, fixture.adaptiveTimer.observationSeq.Load(), sequenceBefore,
		"the poll really ran and allocated a newer sequence")
	require.Nil(t, fixture.adaptiveTimer.pendingActionRebound.Load(), "the consuming poll must take the baseline")

	rebounds := diagEventsOfKind(observer.Snapshot(), MemoryDiagnosticEventRebound)
	require.Len(t, rebounds, 1)
	rebound := rebounds[0].Rebound
	require.NotNil(t, rebound)
	require.Equal(t, "action-end", rebound.Source)
	require.Equal(t, "first-rise", rebound.Event)
	require.Equal(t, "executor-afterBytes", rebound.BaseSource)
	require.Equal(t, pending.ActionID, rebounds[0].ActionID)
	require.Equal(t, pending.FootprintBytes, rebound.BaseFootprintBytes)
	require.EqualValues(t, 46<<20, rebound.FootprintBytes)
	require.EqualValues(t, int64((46<<20)-pending.FootprintBytes), rebound.DeltaBytes)
}
