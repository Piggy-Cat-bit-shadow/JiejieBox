package oomkiller

import (
	"testing"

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
