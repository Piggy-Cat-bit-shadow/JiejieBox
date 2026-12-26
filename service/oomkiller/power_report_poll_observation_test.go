package oomkiller

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestPowerReportPollObservedFeedsOnlyAppliedPollAfterUnlock verifies the optional scalar ring
// feed carries the sample-time clock and already-collected poll facts, runs outside t.access before
// the pressure-band callback, and is skipped by a poll that loses the observation-order guard.
func TestPowerReportPollObservedFeedsOnlyAppliedPollAfterUnlock(t *testing.T) {
	var reads atomic.Int32
	timer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		reads.Add(1)
		return memorySample{usage: 31 << 20, availableKnown: true}
	})
	timer.start(nil)
	defer timer.stop()

	sampleAt := time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)
	timer.now = func() time.Time { return sampleAt }
	connections := &zeroIdleConnections{}
	connections.count.Store(7)
	timer.connections = connections

	var observations []PowerReportPollObservation
	var order []string
	unlocked := true
	hooks := &powerReportHooks{}
	hooks.active.Store(true)
	hooks.pollObserved = func(observation PowerReportPollObservation) {
		order = append(order, "poll-observed")
		observations = append(observations, observation)
		if !timer.access.TryLock() {
			unlocked = false
		} else {
			timer.access.Unlock()
		}
	}
	hooks.pressureChanged = func() { order = append(order, "pressure-changed") }
	var powerReport atomic.Pointer[powerReportHooks]
	powerReport.Store(hooks)
	timer.powerReport = &powerReport

	// The clock moves after readSample and before t.access; the scalar observation must retain
	// the value captured immediately after readSample, not this hook-time value.
	timer.afterSampleHook = func() { sampleAt = sampleAt.Add(time.Second) }
	timer.poll()

	require.True(t, unlocked, "the poll-observed callback ran while t.access was still held")
	require.Len(t, observations, 1)
	observation := observations[0]
	require.True(t, observation.ObservedAt.Equal(time.Date(2026, 12, 26, 10, 0, 0, 0, time.UTC)),
		"ObservedAt = %v, want the time immediately after readSample", observation.ObservedAt)
	require.EqualValues(t, 1, observation.ObservationSeq)
	require.EqualValues(t, 31<<20, observation.FootprintBytes)
	require.True(t, observation.FootprintValid)
	require.Equal(t, 7, observation.Connections)
	require.True(t, observation.ConnectionsValid)
	require.Positive(t, observation.Goroutines)
	require.Equal(t, []string{"poll-observed", "pressure-changed"}, order,
		"the scalar feed must run before the pressure-band notification")

	// This observation has already lost the ordering guard. Its read still happens, but it is not
	// applied and therefore must not feed the ring.
	timer.afterSampleHook = nil
	timer.access.Lock()
	timer.lastAppliedObservation = timer.observationSeq.Load() + 1
	timer.access.Unlock()
	readsBefore := reads.Load()
	timer.poll()
	require.Greater(t, reads.Load(), readsBefore, "the stale poll did not reach readSample")
	require.Len(t, observations, 1, "a stale-return poll must not emit a scalar observation")

	// Nil connections are reported as invalid/unknown rather than as a measured zero; unavailable
	// footprint copies the same validity distinction.
	unavailableTimer, _ := newCanonicalUrgentTestTimer(t, func() memorySample {
		return memorySample{footprintUnavailable: true}
	})
	unavailableTimer.start(nil)
	defer unavailableTimer.stop()
	var unavailableObservations []PowerReportPollObservation
	unavailableHooks := &powerReportHooks{}
	unavailableHooks.active.Store(true)
	unavailableHooks.pollObserved = func(observation PowerReportPollObservation) {
		unavailableObservations = append(unavailableObservations, observation)
	}
	var unavailablePowerReport atomic.Pointer[powerReportHooks]
	unavailablePowerReport.Store(unavailableHooks)
	unavailableTimer.powerReport = &unavailablePowerReport
	unavailableTimer.poll()
	require.Len(t, unavailableObservations, 1)
	unavailable := unavailableObservations[0]
	require.False(t, unavailable.FootprintValid)
	require.Zero(t, unavailable.FootprintBytes)
	require.False(t, unavailable.ConnectionsValid)
	require.Zero(t, unavailable.Connections)
	require.Positive(t, unavailable.Goroutines)
}
