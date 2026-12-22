package oomkiller

// The ledger-settle decision after the crisis' cheap collection.
//
// # The platform fact these tests model
//
// `FreeOSMemory` returns after the runtime has released the pages; the PROCESS FOOTPRINT is
// the platform's own accounting (on Darwin, `task_info(TASK_VM_INFO).phys_footprint`) and it
// is not written by that call. It can lag the release by an interval the core does not
// control. A1 recorded this as R3 and could not measure it without an iOS device.
//
// # What the current decision does with it
//
// The cheap phase takes ONE reading immediately after the collection (timer.go:1769-1773).
// On a platform whose ledger lags, that reading still shows the pre-collection number, so
// `atOrAboveArmed` is true and the destructive reset runs: every stream on the device is
// torn down for a footprint that has already fallen. The cheap phase is then unable to
// revoke on exactly the platform the canonical policy exists for, and the "cheapest layer
// first" contract is one measurement artefact away from being decorative.
//
// # The contract these tests pin
//
//   - a measured reading that has not yet fallen right after a collection is NOT evidence
//     that the layers failed: the pass looks again inside a bounded window, and a settled
//     reading below the crisis-exit line revokes the reset;
//   - a settled reading still at or above the crisis-exit line keeps it (the window is a settle
//     delay, not a retry loop that can revoke on a stale number);
//   - an unmeasured settled reading keeps it too: a lost measurement is still not evidence
//     of recovery, the same rule the entry check and the poll's state machine already apply.
//
// These fixtures drive `runCrisisReclaim` directly, on the executor's own terms, so the
// decision is a fact of the injected footprint rather than a race.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// ledgerSettleWindow is the lag this fixture models: the interval between the collection
// returning and the platform's footprint figure reflecting it. It is deliberately larger
// than the time between the collection and the first re-read (microseconds) so the current
// immediate re-read provably sees the stale value, and small enough to be a bounded wait in
// production.
const ledgerSettleWindow = 25 * time.Millisecond

// laggingLedgerFixture is the cheap-phase fixture with a footprint figure that only starts
// reporting the post-collection value once the modelled settle window has passed.
type laggingLedgerFixture struct {
	*crisisCheapFixture
	collectedAt atomic.Int64
	// settled is the footprint the platform reports once its ledger catches up.
	settled func() memorySample
}

func newLaggingLedgerFixture(t *testing.T, usageMiB uint64, settled func() memorySample) *laggingLedgerFixture {
	t.Helper()
	fixture := &laggingLedgerFixture{crisisCheapFixture: newCrisisCheapFixture(t, usageMiB)}
	fixture.settled = settled
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.cacheTrims.Add(1)
		return 12
	}
	fixture.adaptiveTimer.freeOSMemory = func() {
		fixture.collections.Add(1)
		fixture.collectedAt.Store(time.Now().UnixNano())
	}
	fixture.adaptiveTimer.sampleFunc = func() memorySample {
		collectedAt := fixture.collectedAt.Load()
		if collectedAt != 0 && time.Since(time.Unix(0, collectedAt)) >= ledgerSettleWindow {
			return fixture.settled()
		}
		// Before the collection, and until the ledger catches up, the platform still
		// reports the footprint the crisis was measured at.
		return idleSample(usageMiB)
	}
	return fixture
}

// The measured layers returned the process under the crisis-exit line; only the platform's
// accounting is late. The reset must be revoked by the settled reading instead of being
// decided by the stale one.
func TestCrisisRevokesWhenThePlatformLedgerSettlesAfterTheCollection(t *testing.T) {
	fixture := newLaggingLedgerFixture(t, 46, func() memorySample { return idleSample(34) })

	fixture.runCrisis(t)

	require.Zero(t, fixture.resets.Load(),
		"the cheap layers freed 12 MiB to below the 35 MiB crisis-exit line; a footprint ledger that lags the collection must not "+
			"be read as 'the layers failed' and cost every live flow")
	require.Equal(t, int32(1), fixture.cacheTrims.Load(), "the cheap layer runs exactly once")
	require.Equal(t, int32(1), fixture.collections.Load(), "one collection, not one per reading")

	snapshot := fixture.observer.snapshot(time.Unix(1700000000, 0))
	require.Equal(t, uint64(1), snapshot.Actions)
	record := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindCrisis, record.Kind)
	require.Equal(t, "runtime (reset skipped, settled)", record.Stage,
		"the record must say the revocation depended on the settled look, not on the immediate reading")
	require.Equal(t, uint64(46)*1024*1024, record.BeforeBytes)
	require.Equal(t, uint64(34)*1024*1024, record.AfterBytes,
		"the recorded pair must be the settled measurement, not the stale one")
	require.Equal(t, uint64(12)*1024*1024, record.GainBytes)
}

// The settle delay is a second look, not a retry loop: once the window has passed, a
// footprint still at or above the crisis-exit line keeps the destructive reset, and the reset's
// own collection still follows the cheap phase's one.
func TestCrisisKeepsTheResetWhenTheSettledLedgerIsStillAtTheArmedLine(t *testing.T) {
	fixture := newLaggingLedgerFixture(t, 46, func() memorySample { return idleSample(46) })

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load(),
		"a settler that confirms the footprint did not fall is the measurement the reset waits for")
	require.Equal(t, int32(1), fixture.cacheTrims.Load())
	require.Equal(t, int32(2), fixture.collections.Load(),
		"one collection to re-measure, one to collect what the reset released")
}

// The settle path inherits the "only a MEASUREMENT may revoke" rule: a settled read that
// failed is not a reading below the crisis-exit line.
func TestCrisisDoesNotRevokeOnAnUnmeasuredSettledReading(t *testing.T) {
	fixture := newLaggingLedgerFixture(t, 46, func() memorySample {
		return memorySample{usage: 38 * 1024 * 1024, footprintUnavailable: true}
	})

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load(),
		"a lost settled measurement must not be treated as 'below every threshold'")
}
