package oomkiller

import (
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func newPendingPostCloseBatch() *postCloseTestBatch {
	batch := &postCloseTestBatch{total: 1}
	batch.remaining.Store(1)
	return batch
}

// completeLatePostCloseOperation runs the complete bounded lifecycle for one explicit
// CloseAll: first pass with the captured owner still active, actual late return, then
// the one permitted follow-up. It returns the total action count observed.
func completeLatePostCloseOperation(t *testing.T, timer *adaptiveTimer, observer *reclaimObserver, clock *time.Time, operationID string, actions uint64) uint64 {
	t.Helper()
	batch := newPendingPostCloseBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch(operationID, batch))

	// Move past both the bounded owner deadline and the previous pass's release-interval
	// throttle. The copy is still held, so the pass starts late and leaves its observation.
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	actions = waitForReclaimActions(t, timer, observer, clock, actions+1).Actions
	require.NotEmpty(t, timer.postCloseLateObservations)

	// The real owner returns inside the observation window; the next poll arms the single follow-up.
	batch.remaining.Store(0)
	*clock = clock.Add(timer.minInterval)
	timer.poll()
	require.True(t, timer.postCloseRequestedFollowUp)

	// The normal release-interval throttle delays, rather than drops, the follow-up.
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	actions = waitForReclaimActions(t, timer, observer, clock, actions+1).Actions
	require.Empty(t, timer.postCloseLateObservations)
	return actions
}

// A live service can receive unique operation IDs forever. The at-most-once record is
// only owed while an operation still has an outstanding owner-policy obligation; once
// its follow-up and observations have finished, keeping the ID forever is a leak.
func TestPostCloseFollowUpTombstonesAreReleasedAfterCompletedOperations(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	var actions uint64
	const operations = 64
	for index := 0; index < operations; index++ {
		actions = completeLatePostCloseOperation(t, timer, observer, clock, fmt.Sprintf("op-close-retention-%d", index), actions)
	}
	require.Equal(t, uint64(2*operations), actions)

	timer.access.Lock()
	retained := len(timer.postCloseFollowUpUsed)
	timer.access.Unlock()
	require.Zero(t, retained, "completed operations must not leave permanent follow-up tombstones")
}

// Reusing an operation ID after its previous obligation is fully finished must earn a
// new at-most-once allowance. Reusing the ID is not allowed to inherit the old tombstone.
func TestPostCloseOperationIDReuseAfterCompletionIsAFreshObligation(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	const operation = "op-close-reused"
	actions := completeLatePostCloseOperation(t, timer, observer, clock, operation, 0)
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()

	actions = completeLatePostCloseOperation(t, timer, observer, clock, operation, actions)
	require.EqualValues(t, 4, actions, "the second, distinct operation must get its own follow-up")
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()
}

// Reusing an ID before its allowance has fully drained is the opposite boundary:
// the new CloseAll merges into the existing at-most-once debt, and a late owner
// from that reuse cannot produce a second follow-up after the first was spent.
func TestPostCloseReusedOperationIDWhileAllowanceActiveDoesNotArmSecondFollowUp(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	const operation = "op-close-reused-while-active"
	first := newPendingPostCloseBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch(operation, first))
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	require.NotEmpty(t, timer.postCloseLateObservations)

	first.remaining.Store(0)
	*clock = clock.Add(timer.minInterval)
	timer.poll()
	require.True(t, timer.postCloseRequestedFollowUp)

	second := newPendingPostCloseBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch(operation, second))
	require.False(t, timer.postCloseRequestedFollowUp,
		"the new explicit click merged the armed follow-up into its own pass")
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 2)
	require.Empty(t, timer.postCloseLateObservations,
		"the reused ID already spent its one follow-up; no second late obligation may be armed")
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()

	// The second captured owner returns later. With no late observation left, this
	// return cannot schedule anything, and the map stays bounded at zero.
	second.remaining.Store(0)
	*clock = clock.Add(defaultMinInterval)
	timer.poll()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.EqualValues(t, 2, observer.snapshot(*clock).Actions)
	require.False(t, timer.postCloseRequested)
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()
}

// Expiry deletes the obligation even if the owner never returned. A return after the
// window still must not arm a follow-up or keep a tombstone alive.
func TestPostCloseExpiredLateOwnerReturnDoesNotRetainTombstone(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	batch := newPendingPostCloseBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-expired", batch))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	require.NotEmpty(t, timer.postCloseLateObservations)

	*clock = clock.Add(postCloseLateWindow + time.Millisecond)
	timer.poll()
	require.Empty(t, timer.postCloseLateObservations)
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed, "expired operation must release its tombstone")
	timer.access.Unlock()

	// The original owner finally returns after the window. It has no remaining claim.
	batch.remaining.Store(0)
	*clock = clock.Add(defaultMinInterval)
	timer.poll()
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	require.False(t, timer.postCloseRequested)
	require.EqualValues(t, 1, observer.snapshot(*clock).Actions)
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()
}

// Stop is a lifecycle barrier: any still-active obligation is dropped with the
// instance, so the follow-up ledger must be empty too rather than pinning IDs for the
// lifetime of an object that is going away.
func TestPostCloseStopClearsUsedFollowUpLedger(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	batch := newPendingPostCloseBatch()
	require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch("op-close-stopping", batch))
	*clock = clock.Add(postCloseDrainBudget)
	timer.poll()
	waitForReclaimActions(t, timer, observer, clock, 1)
	batch.remaining.Store(0)
	*clock = clock.Add(timer.minInterval)
	timer.poll()
	require.True(t, timer.postCloseRequestedFollowUp)
	timer.access.Lock()
	require.Len(t, timer.postCloseFollowUpUsed, 1, "precondition: the follow-up has consumed its allowance")
	timer.access.Unlock()

	timer.stop()
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()
}

// Repeated empty CloseAll requests coalesce into one pass and carry no owner debt;
// they must neither grow the ledger nor keep an already-finished operation alive.
func TestPostCloseRepeatedEmptyClicksLeaveNoRetainedTombstones(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	timer := fixture.adaptiveTimer
	actions := completeLatePostCloseOperation(t, timer, observer, clock, "op-close-before-empty-clicks", 0)
	for index := 0; index < 64; index++ {
		require.True(t, timer.requestPostCloseReclaimForOperationWithCopyBatch(
			fmt.Sprintf("op-empty-%d", index), nil))
	}
	*clock = clock.Add(defaultReleaseInterval)
	timer.poll()
	actions = waitForReclaimActions(t, timer, observer, clock, actions+1).Actions
	require.EqualValues(t, 3, actions, "64 empty CloseAll requests merge into one explicit pass")
	timer.access.Lock()
	require.Empty(t, timer.postCloseFollowUpUsed)
	timer.access.Unlock()
}
