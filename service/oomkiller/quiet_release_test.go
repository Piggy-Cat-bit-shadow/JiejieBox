package oomkiller

// The quiet phase: the band below the resume line.
//
// # What this pins
//
// The ordinary ladder is gated on the footprint being at or above the resume line (30 MiB of a
// 50 MiB budget). A process that settles below it - the 27-28 MiB steady state this fork measured -
// therefore never collects, even when the Go runtime reports free spans it could return. The quiet
// phase is exactly one runtime-only release per quiet period, and nothing else: it must not trim
// caches or close pools, because at that footprint those are not the retention being chased.
//
// # Why the negative cases matter as much as the positive one
//
// The trigger is the runtime's own reclaimable figure, which is not a measurement of what a
// collection would buy. Two bounds keep it from becoming a collector loop: a cooldown, and a latch
// that only re-arms when traffic genuinely comes back. Both are tested here, because either one
// missing turns "release what is unreturned" into "collect every 30 seconds all night".

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// awaitReclaimAction waits until the executor has finished a pass and returns the observed order.
func awaitReclaimAction(t *testing.T, fixture *layeredTimer) {
	t.Helper()
	require.Eventually(t, fixture.adaptiveTimer.executorIdle, 5*time.Second, time.Millisecond,
		"the reclaim executor never finished")
}

// belowResumeTimer is the canonical 50 MiB policy sitting at a footprint under the resume line, with
// the runtime reporting free spans.
func belowResumeTimer(t *testing.T) (*layeredTimer, *reclaimObserver, *time.Time) {
	t.Helper()
	fixture, observer, clock := newObservedTimer(t)
	fixture.setUsage(27)
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(27) }
	return fixture, observer, clock
}

func TestQuietPhaseReleasesTheRuntimeBelowResume(t *testing.T) {
	fixture, observer, clock := belowResumeTimer(t)

	fixture.adaptiveTimer.poll()
	awaitReclaimAction(t, fixture)

	require.Equal(t, []string{"runtime"}, fixture.recordedOrder(),
		"the quiet phase runs the runtime layer alone: the caches and pools are not the retention here")
	snapshot := observer.snapshot(*clock)
	require.Equal(t, uint64(1), snapshot.Actions)
	require.Contains(t, snapshot.Recent[0].Stage, "(quiet)",
		"a quiet release must be distinguishable from an ordinary idle pass in the report")
}

// No evidence that a collection would return anything means no collection.
func TestQuietPhaseNeedsRuntimeEvidence(t *testing.T) {
	fixture, observer, _ := belowResumeTimer(t)
	fixture.adaptiveTimer.runtimeReclaimable = func() uint64 { return defaultIdleBenefitFloor - 1 }

	fixture.adaptiveTimer.poll()
	awaitReclaimAction(t, fixture)

	require.Empty(t, fixture.recordedOrder(), "a quiet pass must not run without the runtime's own figure")
	require.Equal(t, uint64(0), observer.snapshot(time.Now()).Actions)
}

// One release per quiet period: after the cooldown has elapsed, a process that never came back
// under load still does not get a second collection.
func TestQuietPhaseDoesNotRepeatWhileTheProcessStaysQuiet(t *testing.T) {
	fixture, observer, clock := belowResumeTimer(t)

	fixture.adaptiveTimer.poll()
	awaitReclaimAction(t, fixture)
	require.Equal(t, []string{"runtime"}, fixture.recordedOrder())

	// Well past the cooldown, same footprint, no new traffic.
	*clock = clock.Add(10 * time.Minute)
	fixture.adaptiveTimer.poll()
	awaitReclaimAction(t, fixture)

	require.Equal(t, []string{"runtime"}, fixture.recordedOrder(),
		"a quiet process must not collect again until traffic comes back")
	require.Equal(t, uint64(1), observer.snapshot(*clock).Actions)
}

// ... and when traffic does come back, the next quiet window is owed one more release.
func TestQuietPhaseRearmsWhenTrafficReturns(t *testing.T) {
	fixture, _, clock := belowResumeTimer(t)
	timer := fixture.adaptiveTimer

	timer.poll()
	awaitReclaimAction(t, fixture)
	require.Equal(t, []string{"runtime"}, fixture.recordedOrder())

	// Past the cooldown, but the connection count has not moved: still the same quiet period.
	*clock = clock.Add(2 * defaultIdleCooldown)
	require.False(t, timer.quietOpportunityLocked(idleSample(27), timer.quietBaselineConnections),
		"the same quiet period must not re-arm")

	// A session that opens and closes again is not "traffic came back": the rise must be meaningful.
	require.False(t, timer.quietOpportunityLocked(idleSample(27), timer.quietBaselineConnections+defaultReleaseShrinkFloor-1),
		"a rise below the shared floor is noise, not traffic")

	// A real rise re-arms it.
	require.True(t, timer.quietOpportunityLocked(idleSample(27), timer.quietBaselineConnections+defaultReleaseShrinkFloor),
		"traffic coming back above the baseline must re-arm the next quiet window")
}

// Above the resume line the ordinary ladder owns the decision, so the quiet phase must stay out of
// it - otherwise the same sample could be claimed by two opportunities.
func TestQuietPhaseStaysOutOfTheOrdinaryBand(t *testing.T) {
	fixture, _, _ := belowResumeTimer(t)
	fixture.setUsage(33)
	fixture.adaptiveTimer.sampleFunc = func() memorySample { return idleSample(33) }

	require.False(t, fixture.adaptiveTimer.quietOpportunityLocked(idleSample(33), 0),
		"33 MiB is above the 30 MiB resume line: that band belongs to the ordinary ladder")
}

// An unmeasurable footprint reads as zero and would satisfy "below resume" for the wrong reason.
func TestQuietPhaseRefusesAnUnmeasuredFootprint(t *testing.T) {
	fixture, _, _ := belowResumeTimer(t)
	unmeasured := memorySample{usage: 27 * 1024 * 1024, footprintUnavailable: true}

	require.False(t, fixture.adaptiveTimer.quietOpportunityLocked(unmeasured, 0))
}
