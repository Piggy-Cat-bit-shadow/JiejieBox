package powerreport

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// eventsOfType returns the appended events of one type. The recorder also appends burst markers for
// these actions, so a test that pins a specific event must filter rather than count everything.
func eventsOfType(recorder *Recorder, eventType string) []eventRecord {
	recorder.access.Lock()
	defer recorder.access.Unlock()
	var matched []eventRecord
	for _, event := range recorder.events {
		if event.Type == eventType {
			matched = append(matched, event)
		}
	}
	return matched
}

// The three close-all events are correlated by one operation ID and keep the two synchronous
// halves apart from the asynchronous reclaim it requests.
func TestCloseAllEventsAreRecordedAndCorrelated(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	before := 5
	after := 0
	accepted := true
	recorder.RecordCloseAllRequested("op-1", &before)
	recorder.RecordCloseAllTraversal("op-1", &after, 250*time.Millisecond, &accepted)

	requestedEvents := eventsOfType(recorder, eventTypeCloseAllRequested)
	traversalEvents := eventsOfType(recorder, eventTypeCloseAllTraversal)
	require.Len(t, requestedEvents, 1)
	require.Len(t, traversalEvents, 1)

	requested := requestedEvents[0]
	require.Equal(t, "op-1", requested.OperationID)
	require.NotNil(t, requested.ConnectionsBefore)
	require.Equal(t, 5, *requested.ConnectionsBefore)
	require.Nil(t, requested.ConnectionsAfter)

	traversal := traversalEvents[0]
	require.Equal(t, "op-1", traversal.OperationID)
	require.NotNil(t, traversal.ConnectionsAfter)
	require.Equal(t, 0, *traversal.ConnectionsAfter)
	require.EqualValues(t, 250, traversal.DurationMS)
	require.NotNil(t, traversal.ReclaimAccepted)
	require.True(t, *traversal.ReclaimAccepted)
	require.Greater(t, traversal.EventID, requested.EventID)
}

// A nil count means the caller could not read one; it must not be written as a measured zero.
func TestCloseAllEventKeepsMissingCountsMissing(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	recorder.RecordCloseAllRequested("op-2", nil)
	recorder.RecordCloseAllTraversal("op-2", nil, 0, nil)

	requestedEvents := eventsOfType(recorder, eventTypeCloseAllRequested)
	traversalEvents := eventsOfType(recorder, eventTypeCloseAllTraversal)
	require.Len(t, requestedEvents, 1)
	require.Len(t, traversalEvents, 1)
	require.Nil(t, requestedEvents[0].ConnectionsBefore)
	require.Nil(t, traversalEvents[0].ConnectionsAfter)
	require.Nil(t, traversalEvents[0].ReclaimAccepted)
}

// The reclaim event is the executor's own record, copied verbatim: the power report never runs a
// pass or measures the bytes itself.
func TestReclaimEventCarriesExecutorFacts(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.started = true
	at := time.Now().Add(-time.Second)
	cooledUntil := time.Now().Add(time.Minute)
	recorder.RecordReclaim("post-close", "cache+gc", at, 1000, 900, 100, true, cooledUntil, "op-close")

	reclaimEvents := eventsOfType(recorder, eventTypeReclaim)
	require.Len(t, reclaimEvents, 1)
	event := reclaimEvents[0]
	require.Equal(t, "post-close", event.Kind)
	require.Equal(t, "cache+gc", event.Stage)
	require.EqualValues(t, 1000, event.BeforeBytes)
	require.EqualValues(t, 900, event.AfterBytes)
	require.EqualValues(t, 100, event.GainBytes)
	require.Equal(t, "op-close", event.OperationID)
	require.True(t, event.LowYield)
	require.NotEmpty(t, event.CooldownUntil)
}

// A stopped or unstarted recorder must not accumulate events for a session it is not recording.
func TestEventsAreIgnoredWhenNotRecording(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.RecordCloseAllRequested("op", nil)
	recorder.RecordReclaim("idle", "cache", time.Now(), 1, 1, 0, false, time.Time{}, "")
	require.Empty(t, recorder.events)

	recorder.started = true
	recorder.closed = true
	recorder.RecordCloseAllRequested("op", nil)
	require.Empty(t, recorder.events)
}

// The connection view is a delta within one generation. A reload changes the generation, and the
// first sample of the new one must not difference two unrelated totals.
func TestConnectionStatsRecordGenerationDeltas(t *testing.T) {
	stats := ConnectionStats{Generation: "a", Active: 3, Closed: 10, Available: true}
	recorder := NewRecorder(Options{ConnectionStats: func() ConnectionStats { return stats }})

	var row timelineRow
	recorder.attachConnectionStatsLocked(&row)
	require.Equal(t, "a", row.ConnectionGeneration)
	require.NotNil(t, row.TrackedActiveConnections)
	require.Equal(t, 3, *row.TrackedActiveConnections)
	require.Nil(t, row.TrackedConnectionsClosed, "the first sample is the baseline, not a delta")

	stats.Closed = 15
	row = timelineRow{}
	recorder.attachConnectionStatsLocked(&row)
	require.NotNil(t, row.TrackedConnectionsClosed)
	require.EqualValues(t, 5, *row.TrackedConnectionsClosed)

	stats.Generation = "b"
	stats.Closed = 20
	row = timelineRow{}
	recorder.attachConnectionStatsLocked(&row)
	require.Equal(t, "b", row.ConnectionGeneration)
	require.Nil(t, row.TrackedConnectionsClosed, "a reload must not invent a delta across instances")

	stats.Closed = 22
	row = timelineRow{}
	recorder.attachConnectionStatsLocked(&row)
	require.NotNil(t, row.TrackedConnectionsClosed)
	require.EqualValues(t, 2, *row.TrackedConnectionsClosed)
}

// "No tracker" is absent, not zero connections.
func TestConnectionStatsUnavailableIsAbsent(t *testing.T) {
	recorder := NewRecorder(Options{ConnectionStats: func() ConnectionStats { return ConnectionStats{} }})
	var row timelineRow
	recorder.attachConnectionStatsLocked(&row)
	require.Nil(t, row.TrackedActiveConnections)
	require.Nil(t, row.TrackedConnectionsClosed)
	require.Empty(t, row.ConnectionGeneration)

	noCallback := NewRecorder(Options{})
	row = timelineRow{}
	noCallback.attachConnectionStatsLocked(&row)
	require.Nil(t, row.TrackedActiveConnections)
}
