package oomkiller

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The control-plane operation that asked for the explicit pass must reach the action record, so a
// close-all event and the pass it triggered can be read together.
func TestPostCloseReclaimCarriesTheRequestingOperationID(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaimForOperation("op-close-1"))
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, "op-close-1", snapshot.Recent[0].OperationID)
}

// A request without an operation identity keeps the field empty: an inferred identity would link
// records that no operation asked for.
func TestPostCloseReclaimWithoutOperationIDLeavesItEmpty(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Empty(t, snapshot.Recent[0].OperationID)
}

// Clicking twice before the pass runs merges into one pass; the record names the LAST click, which
// is the documented "one of the operations that asked" relation, not a fabricated one-to-one map.
func TestPostCloseReclaimMergedRequestKeepsTheLastOperationID(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaimForOperation("op-close-1"))
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaimForOperation("op-close-2"))
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.EqualValues(t, 1, snapshot.Actions, "the two clicks must merge into one pass")
	require.Equal(t, "op-close-2", snapshot.Recent[0].OperationID)
}

// A plain request merging into an already-named one must not erase the identity: the record then
// names the operation that actually asked, and the documentation says "last non-empty".
func TestPostCloseReclaimMergedEmptyRequestKeepsTheNamedOperation(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaimForOperation("op-close-1"))
	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)

	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, "op-close-1", snapshot.Recent[0].OperationID)
}

// A crisis that supersedes a post-close request already queued on the executor must not consume
// the explicit intent or its operation identity. The rearmed post-close pass must still run and
// its record must name the close-all that originally asked for it.
func TestPostCloseReclaimCrisisSupersessionKeepsOperationID(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) {}

	fixture.adaptiveTimer.access.Lock()
	fixture.adaptiveTimer.postCloseRequested = true
	fixture.adaptiveTimer.postCloseRequestedOperationID = "op-close-1"
	fixture.adaptiveTimer.postCloseEligibleAt = time.Time{}
	require.True(t, fixture.adaptiveTimer.submitPostCloseLocked(idleSample(46), 10))
	require.Equal(t, reclaimPostClose, fixture.adaptiveTimer.pendingReclaim.kind)
	require.True(t, fixture.adaptiveTimer.submitCrisisLocked(idleSample(46), 10, false))
	require.Equal(t, reclaimCrisis, fixture.adaptiveTimer.pendingReclaim.kind)
	require.True(t, fixture.adaptiveTimer.postCloseRequested)
	fixture.adaptiveTimer.access.Unlock()

	first := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)
	require.Equal(t, reclaimActionKindCrisis, first.Recent[0].Kind)

	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(33) }
	fixture.setUsage(33)
	fixture.adaptiveTimer.poll()
	second := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 2)
	require.Equal(t, reclaimActionKindPostClose, second.Recent[1].Kind)
	require.Equal(t, "op-close-1", second.Recent[1].OperationID,
		"the rearmed pass must retain the operation identity it was armed with")
}
