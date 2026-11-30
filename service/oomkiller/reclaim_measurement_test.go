package oomkiller

// The footprint-measurement contract of the reclaim accounting.
//
// # The failure these tests were written against
//
// memory.Total() returns 0 when the platform read fails. The layered pass subtracted that zero from a
// real 27 MiB baseline, decided it had released 27 MiB and stopped: the report credited a failed read
// as a gain, the L2/L3 layers that were still owed never ran, and the low-yield cooldown was driven by
// a number that was never measured.
//
// A zero read is not a measurement - no live process occupies zero bytes - which is the same
// classification the poll path already applies (sampleFromTotal). The accounting must use it too:
// an unmeasured side of the pair is never credited, never classified as low yield and never starts a
// cooldown, and a failed layer reading cannot end the ladder early. A real reading must still be
// credited exactly as before; that half is asserted here as well, so "no gain" cannot be implemented
// by simply never recording one.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// scriptedFootprint answers the layer accounting with a fixed sequence of reads. A zero element is
// the platform's failure value, not a footprint.
func scriptedFootprint(fixture *layeredTimer, reads ...uint64) *atomic.Int32 {
	var index atomic.Int32
	fixture.adaptiveTimer.readUsage = func() uint64 {
		position := int(index.Add(1)) - 1
		if position >= len(reads) {
			return reads[len(reads)-1]
		}
		return reads[position]
	}
	return &index
}

// The first read is real and every reading afterwards fails. The old code treated the zero as a
// 27 MiB release, credited it and returned after L1.
//
// RED on the P2 implementation: recordedOrder was ["cache"], GainBytes was 28,311,552 and the pools
// and runtime layers never ran.
func TestFailedFootprintReadingIsNotCreditedAsReclaimGain(t *testing.T) {
	fixture, observer, clock := newObservedTimer(t)
	scriptedFootprint(fixture, 27*1024*1024, 0)

	fixture.release()

	snapshot := observer.snapshot(*clock)
	require.Equal(t, []string{"cache", "pools", "runtime"}, fixture.recordedOrder(),
		"a failed reading must not be mistaken for a gain that ends the ladder early")
	action := snapshot.Recent[0]
	require.Zero(t, action.GainBytes, "a failed read must never be subtracted from a real baseline")
	require.Zero(t, snapshot.TotalGainBytes, "the report must not credit a failed read")
	require.Contains(t, action.Stage, "unmeasured", "the record must say the outcome was not measured")
	require.False(t, action.LowYield, "an unmeasured outcome is not a low-yield measurement")
	require.True(t, action.CooldownUntil.IsZero(), "an unmeasured outcome must not start a cooldown")
	require.Zero(t, fixture.adaptiveTimer.idleCooldownUntil,
		"the timer state must not advance on a reading that was never taken")
}

// The baseline itself fails. The old code classified "0 -> 0" as a low-yield pass and started the
// 30 s cooldown, which suppressed a later real opportunity on evidence it did not have.
//
// RED on the P2 implementation: LowYield was true and CooldownUntil was clock+30s.
func TestFailedBaselineReadingDoesNotAdvanceTheIdleState(t *testing.T) {
	fixture, observer, clock := newObservedTimer(t)
	scriptedFootprint(fixture, 0)

	fixture.release()

	snapshot := observer.snapshot(*clock)
	action := snapshot.Recent[0]
	require.Zero(t, action.GainBytes)
	require.False(t, action.LowYield, "a failed baseline is not evidence that the pass was low yield")
	require.True(t, action.CooldownUntil.IsZero(), "a failed baseline must not start the cooldown")
	require.Zero(t, fixture.adaptiveTimer.idleCooldownUntil)
	require.Contains(t, action.Stage, "unmeasured")
	require.False(t, snapshot.CoolingDown)
}

// The explicit post-close pass has the same pair: a real 27 MiB baseline and a failed final reading.
// The old code credited the whole footprint as released because the explicit branch has no early exit
// to hide the mistake behind.
func TestPostCloseFailedFootprintReadingIsNotCreditedAsReclaimGain(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 27)
	scriptedFootprint(fixture, 27*1024*1024, 0)

	require.True(t, fixture.adaptiveTimer.requestPostCloseReclaim())
	acknowledgeGrace(t, fixture.adaptiveTimer, clock)
	snapshot := waitForReclaimActions(t, fixture.adaptiveTimer, observer, clock, 1)

	action := snapshot.Recent[0]
	require.Equal(t, reclaimActionKindPostClose, action.Kind)
	require.Zero(t, action.GainBytes, "a failed final read must not become a 27 MiB gain")
	require.Zero(t, snapshot.TotalGainBytes)
	require.Contains(t, action.Stage, "unmeasured")
	require.False(t, action.LowYield)
}

// The green half: a real pair is still credited exactly. If "no gain" were implemented by not
// measuring at all, this is what would fail.
func TestValidFootprintReadingIsStillCreditedAsReclaimGain(t *testing.T) {
	fixture, observer, clock := newObservedTimer(t)
	scriptedFootprint(fixture, 27*1024*1024, 24*1024*1024)

	fixture.release()

	snapshot := observer.snapshot(*clock)
	action := snapshot.Recent[0]
	require.Equal(t, []string{"cache"}, fixture.recordedOrder(),
		"a real gain over the floor still ends the ladder at L1")
	require.Equal(t, uint64(27*1024*1024), action.BeforeBytes)
	require.Equal(t, uint64(24*1024*1024), action.AfterBytes)
	require.Equal(t, uint64(3*1024*1024), action.GainBytes)
	require.Equal(t, uint64(3*1024*1024), snapshot.TotalGainBytes)
	require.Equal(t, "cache", action.Stage, "a measured pass names its layer without an unmeasured marker")
	require.False(t, action.LowYield)
	require.True(t, action.CooldownUntil.IsZero())
}

// The re-check before a destructive reset may not read a failed sample as recovery. A trigger that
// WAS measured stands until a measurement says otherwise; the poll state machine already holds
// Triggered on an unmeasurable sample for the same reason.
//
// RED on the P2 implementation: current.footprintUnavailable with usage 0 was below the armed line,
// so the reset was skipped and the deferred post-close layers were all that remained.
func TestUnmeasuredCrisisRecheckKeepsTheMeasuredReset(t *testing.T) {
	fixture, observer, clock := newPostCloseTimer(t, 46)
	var resets atomic.Int32
	fixture.adaptiveTimer.releaseNetwork = func(context.Context) { resets.Add(1) }

	// Hold the executor so the crisis is queued but cannot run, then make its re-sample fail. The
	// trigger sample (46 MiB) stays the evidence for the reset.
	fixture.adaptiveTimer.releaseAccess.Lock()
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(46) }
	fixture.adaptiveTimer.poll()
	fixture.adaptiveTimer.sampleFunc = func() memorySample {
		return memorySample{footprintUnavailable: true}
	}
	fixture.adaptiveTimer.releaseAccess.Unlock()

	require.Eventually(t, fixture.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond)
	require.Equal(t, int32(1), resets.Load(),
		"a failed re-sample is not evidence that the measured crisis recovered")
	require.Equal(t, reclaimActionKindCrisis, observer.snapshot(*clock).Recent[0].Kind)
	require.Zero(t, observer.snapshot(*clock).Recent[0].GainBytes,
		"the crisis record must not credit the failed re-sample as released memory")
}
