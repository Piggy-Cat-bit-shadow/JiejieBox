package resourceguard

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A snapshot must not pair one transition's level with another transition's plan.
//
// # The defect this test was written against
//
// Stats() observed the state machine, applied the plan, and then read the gate's counters. The two
// steps are separate on purpose (the plan write is under the policy lock, the shed hooks are not),
// so a second observer could complete a transition while the first was inside its own apply. The
// first caller then reported ITS observation's level next to the NEWER plan: a report saying
// "critical, limit 32" - the exact contradiction the package's own comment says the shared snapshot
// exists to prevent.
//
// # What changed
//
// Reports are READ-ONLY now (g3-dm/M09): `applied` and the gate's plan are published under one lock
// and a snapshot reads both under that same lock, so the pair describes one transition by
// construction. The interleaving is therefore driven by the OWNER's Advance below, which is the
// path that can still be descheduled inside a shed hook. The invariant under test is unchanged: at
// no point may the snapshot mix two transitions.
func TestAttackStatsSnapshotCannotPairAStaleLevelWithANewerPlan(t *testing.T) {
	clock := newFakeClock()
	pressure := LevelCritical
	guard := NewGuard(DefaultNetworkExtensionConfig(), func() Level { return pressure })
	guard.useClock(clock.Now)

	shedEntered := make(chan struct{})
	releaseShed := make(chan struct{})
	guard.RegisterShed(func() {
		close(shedEntered)
		<-releaseShed
	})

	// The owner starts the Critical transition and is held inside its shed hook: `applied` and the
	// plan are published, the hook has not returned, and the transition is still "in flight".
	advanceDone := make(chan Level, 1)
	go func() { advanceDone <- guard.Advance() }()

	select {
	case <-shedEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("the owner's advance never reached the shed hook, so the interleaving was not set up")
	}

	// While the first transition is held, the pressure falls and a second advance publishes the
	// demote.
	pressure = LevelNormal
	// The first observation only starts the dwell; the delayed fall lands on the next one, after the
	// fake clock has moved past DemoteAfter.
	require.Equal(t, LevelCritical, guard.Advance())
	clock.Advance(DefaultNetworkExtensionConfig().DemoteAfter)
	require.Equal(t, LevelNormal, guard.Advance())

	stats := guard.Stats()
	expectedLimit := DefaultNetworkExtensionConfig().planFor(stats.Level).limit
	require.Equal(t, expectedLimit, stats.Gate.Limit,
		"the snapshot reported level %s with the limit of a different transition (limit=%d, want %d)",
		stats.Level, stats.Gate.Limit, expectedLimit)
	require.Equal(t, LevelNormal, stats.Level,
		"the snapshot reported the in-flight transition's level instead of the newest published one")

	close(releaseShed)
	select {
	case <-advanceDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the held transition never returned after its shed hook was released")
	}

	// The released transition must not write its older level over the newer one.
	stats = guard.Stats()
	expectedLimit = DefaultNetworkExtensionConfig().planFor(stats.Level).limit
	require.Equal(t, expectedLimit, stats.Gate.Limit)
	require.Equal(t, LevelNormal, stats.Level,
		"the resumed transition wrote its stale level back over the newer plan")
}
