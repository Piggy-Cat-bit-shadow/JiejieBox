package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D21-R: a batch that fails after earlier records have already reached the file must be rolled
// back to its pre-batch length and replayed as a WHOLE. Replaying only the unwritten tail would
// duplicate the records that did reach the file; leaving the partial tail would publish a broken
// JSONL. This injects the failure at the JSON encode step of a real events file, so the records
// before the bad one are physically written first. No production signature changes.
func TestPartialBatchWriteFailureRollsBackAndReplaysWholeBatchOnce(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(eventsPath)
		return err == nil && len(content) > 0
	}, 5*time.Second, 10*time.Millisecond)
	recorder.access.Lock()
	beforeBatch, err := os.ReadFile(eventsPath)
	recorder.access.Unlock()
	require.NoError(t, err)

	good := eventRecord{Type: eventTypeMemoryCheckpoint, EventID: 900001}
	bad := eventRecord{
		Type:       eventTypeMemoryCheckpoint,
		EventID:    900002,
		Diagnostic: &memoryDiagnosticRecord{Payload: json.RawMessage("{")},
	}
	recorder.access.Lock()
	recorder.events = append(recorder.events, good, bad)
	recorder.access.Unlock()

	err = recorder.flush(time.Now())
	require.Error(t, err, "the malformed record must fail the batch")
	afterFailure, readErr := os.ReadFile(eventsPath)
	require.NoError(t, readErr)
	require.Equal(t, beforeBatch, afterFailure,
		"a successful rollback must restore the exact pre-batch file, including the bytes written for the good record")
	recorder.access.Lock()
	require.Len(t, recorder.events, 2, "the whole failed batch must be restored for replay")
	require.Zero(t, recorder.recordsDropped, "a successful rollback loses no record")
	require.False(t, recorder.storageBroken)
	// A newer record appended while the failed batch is being retried must come after it.
	recorder.events = append(recorder.events, eventRecord{Type: eventTypeMemoryCheckpoint, EventID: 900003})
	recorder.events[1].Diagnostic.Payload = json.RawMessage(`{"healed":true}`)
	recorder.access.Unlock()

	require.NoError(t, recorder.flush(time.Now()), "the healed batch must replay")
	var replayed []eventRecord
	allEvents := readJSONLines[eventRecord](t, eventsPath)
	for _, event := range allEvents {
		if event.EventID >= 900001 {
			replayed = append(replayed, event)
		}
	}
	require.Len(t, replayed, 3, "the batch must be replayed exactly once")
	require.Equal(t, []uint64{900001, 900002, 900003}, []uint64{replayed[0].EventID, replayed[1].EventID, replayed[2].EventID},
		"rollback and replay must preserve order and never duplicate the records that reached the file before the error")

	require.NoError(t, recorder.Close())
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	finalEvents := readJSONLines[eventRecord](t, filepath.Join(basePath, ReportsDirectoryName, archives[0].Name(), eventsFileName))
	seen := make(map[uint64]int, len(finalEvents))
	for _, event := range finalEvents {
		seen[event.EventID]++
	}
	for _, id := range []uint64{900001, 900002, 900003} {
		require.Equal(t, 1, seen[id], "event %d must exist exactly once in the completed archive", id)
	}
}
