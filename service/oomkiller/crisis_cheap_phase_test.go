package oomkiller

// The crisis' cheap-first decision.
//
// # The contract these tests pin
//
// A measured footprint above the trigger no longer goes straight to the destructive reset.
// The crisis first runs the layer that owns no socket (L1) and one forced collection, then
// RE-MEASURES, and only a measured reading still at or above the armed line keeps the
// reset. The rule is the one runCrisisReclaim already applied at its entry point: only a
// measurement may revoke a reset. Nothing here is a prediction, a time budget or a layer
// return value.
//
// The tests drive runCrisisReclaim directly on the executor's own terms (the caller holds
// releaseAccess in production; these fixtures call it synchronously and assert afterwards),
// so the decision is a fact of the injected footprint rather than a race the test hopes to
// hit.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

type crisisCheapFixture struct {
	*adaptiveTimer
	observer    *reclaimObserver
	usage       atomic.Uint64
	cacheTrims  atomic.Int32
	poolTrims   atomic.Int32
	collections atomic.Int32
	resets      atomic.Int32
}

// newCrisisCheapFixture builds a NetworkExtension timer whose footprint is whatever the
// test stored, and whose four expensive steps are counters instead of real work.
func newCrisisCheapFixture(t *testing.T, usageMiB uint64) *crisisCheapFixture {
	t.Helper()
	fixture := &crisisCheapFixture{}
	fixture.adaptiveTimer = newPollStopRaceTimer(&atomic.Uint32{}, usageMiB)
	fixture.adaptiveTimer.policyMode = policyModeNetworkExtension
	fixture.adaptiveTimer.logger = log.NewNOPFactory().Logger()
	fixture.usage.Store(usageMiB * 1024 * 1024)
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(fixture.usage.Load() >> 20) }
	fixture.adaptiveTimer.readUsage = fixture.usage.Load
	fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { return 0 }
	fixture.observer = newReclaimObserver()
	fixture.adaptiveTimer.reclaim = fixture.observer
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.cacheTrims.Add(1)
		return 0
	}
	fixture.adaptiveTimer.trimMemory = func(context.Context) { fixture.poolTrims.Add(1) }
	fixture.adaptiveTimer.freeOSMemory = func() { fixture.collections.Add(1) }
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) { fixture.resets.Add(1) }
	t.Cleanup(func() {
		if fixture.timer != nil {
			fixture.timer.Stop()
		}
	})
	return fixture
}

func (f *crisisCheapFixture) runCrisis(t *testing.T) {
	t.Helper()
	f.adaptiveTimer.runCrisisReclaim(&reclaimRequest{
		kind:        reclaimCrisis,
		sample:      idleSample(f.usage.Load() >> 20),
		connections: 3,
	})
}

// The reset is not owed when the cheap layers alone return the process under the armed
// line: the measurement that says so is the same evidence the entry check already trusts.
func TestCrisisSkipsTheResetWhenTheCheapLayersRecover(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	// L1 drops the footprint by 8 MiB; the collection makes that visible.
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.cacheTrims.Add(1)
		fixture.usage.Store(38 * 1024 * 1024)
		return 12
	}

	fixture.runCrisis(t)

	require.Zero(t, fixture.resets.Load(),
		"38 MiB is below the 40 MiB armed line: the reset must be revoked by the measurement")
	require.Equal(t, int32(1), fixture.cacheTrims.Load(), "the cheap layer runs exactly once")
	require.Equal(t, int32(1), fixture.collections.Load(), "one collection makes the trim measurable")
	require.Zero(t, fixture.poolTrims.Load(),
		"the cheap phase must not walk the pools; that layer belongs to the reset")

	snapshot := fixture.observer.snapshot(time.Unix(1700000000, 0))
	require.Equal(t, uint64(1), snapshot.Actions)
	record := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindCrisis, record.Kind,
		"the decision is the crisis', not an idle inference")
	require.Equal(t, "runtime (reset skipped)", record.Stage)
	require.Equal(t, uint64(46)*1024*1024, record.BeforeBytes)
	require.Equal(t, uint64(38)*1024*1024, record.AfterBytes)
	require.Equal(t, uint64(8)*1024*1024, record.GainBytes,
		"the recorded gain must be the measured one")
}

// The escalation path is unchanged: a cheap phase that does not recover keeps the reset,
// and the reset's own collection still follows.
func TestCrisisKeepsTheResetWhenTheCheapLayersAreNotEnough(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load())
	require.Equal(t, int32(1), fixture.cacheTrims.Load(), "the cheap layer still ran and was measured")
	require.Equal(t, int32(2), fixture.collections.Load(),
		"one collection to re-measure, one to collect what the reset released")

	snapshot := fixture.observer.snapshot(time.Unix(1700000000, 0))
	require.Equal(t, uint64(1), snapshot.Actions)
	require.Equal(t, "network-reset", snapshot.Recent[0].Stage,
		"the report must not mistake the escalated pass for a cheap one")
}

// Past the budget there is no headroom to buy information with: the destructive pass goes
// first, exactly as before.
func TestCrisisPastTheBudgetDoesNotRunTheCheapPhase(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 51)

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load())
	require.Zero(t, fixture.cacheTrims.Load(),
		"51 MiB is past the 50 MiB budget: the reset must not wait behind a cache walk")
	require.Equal(t, int32(1), fixture.collections.Load(),
		"only the reset's own collection runs")
}

// A failed read is not evidence of recovery. The entry check already refuses to revoke on
// an unmeasured sample; the cheap phase must apply the same rule to its own re-measurement.
func TestCrisisDoesNotRevokeOnAnUnmeasuredCheapPhase(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	fixture.adaptiveTimer.sampleFunc = func() memorySample {
		return memorySample{usage: 46 * 1024 * 1024, footprintUnavailable: true}
	}

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load(),
		"a broken platform read must not be read as 'below every threshold'")
}

// A build with no cache capability has nothing cheap to offer: one collection alone would
// not tell us anything the reset's own collection does not, so the old order is kept.
func TestCrisisWithoutACacheLayerKeepsTheResetFirst(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	fixture.adaptiveTimer.trimCaches = nil

	fixture.runCrisis(t)

	require.Equal(t, int32(1), fixture.resets.Load())
	require.Equal(t, int32(1), fixture.collections.Load(),
		"the skipped cheap phase must not charge an extra collection")
}

// Report-only has no destructive step to skip, so the cheap phase would be work charged for
// no decision. It must not run, and the diagnostic pass must still deliver its one
// collection.
func TestReportOnlyCrisisDoesNotRunTheCheapPhase(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	fixture.adaptiveTimer.trimCaches = func(context.Context) int {
		fixture.cacheTrims.Add(1)
		fixture.usage.Store(30 * 1024 * 1024)
		return 0
	}

	fixture.adaptiveTimer.runCrisisReclaim(&reclaimRequest{
		kind:       reclaimCrisis,
		sample:     idleSample(46),
		reportOnly: true,
	})

	require.Zero(t, fixture.resets.Load(), "report-only never resets the network")
	require.Zero(t, fixture.cacheTrims.Load(),
		"there is no destructive step to skip, so the cheap phase is not owed")
	require.Equal(t, int32(1), fixture.collections.Load(),
		"the diagnostic pass still performs exactly one collection")
}
