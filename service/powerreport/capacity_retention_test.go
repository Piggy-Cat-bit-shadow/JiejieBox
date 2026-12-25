package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D21-R: the event array is the final bounded buffer before the worker writes it. Ordinary
// platform traffic must never consume the last slots so that an urgent checkpoint or an action
// diagnostic is refused while it is the evidence the report exists to keep. A flood of ordinary
// events is therefore followed by one diagnostic and one checkpoint; both must be accepted, the
// buffer must stay capped, and the drops must be visible in samplingStats.recordsDropped.
func TestCriticalEventsSurviveAnOrdinaryEventFlood(t *testing.T) {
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
	// Start writes report-start and asks the worker for an early flush. Wait for that flush so the
	// flood below competes only with the ordinary events in the in-memory buffer.
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(eventsPath)
		return err == nil && len(content) > 0
	}, 5*time.Second, 10*time.Millisecond)

	// Pause the worker for a deterministic fill: with it running, a worker wake at exactly
	// eventCapacity detaches the full buffer (diagnosticBatchFlushDueLocked) and the next critical
	// event would fit normally. The lost-event window this regression guards is the one before
	// that wake, which the earlier real-worker run reproduced. The same worker is restarted
	// below from its own fields so the flush, Close and archive assertions stay real.
	close(recorder.done)
	<-recorder.workerDone
	for range eventCapacity {
		recorder.RecordScreenState(false)
	}
	recorder.access.Lock()
	require.Equal(t, eventCapacity, len(recorder.events), "the ordinary flood must fill the event buffer")
	recorder.access.Unlock()

	require.True(t, recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{
		Kind:       "oom.reclaim",
		ActionID:   "critical-during-flood",
		Generation: "critical-generation",
		Urgent:     true,
	}), "an urgent action diagnostic must not be refused while the buffer is full of ordinary events")
	require.True(t, recorder.RecordMemoryCheckpoint(MemoryCheckpoint{
		Name:       "critical-checkpoint-during-flood",
		ActionID:   "critical-during-flood",
		Generation: "critical-generation",
		Urgent:     true,
	}), "an urgent checkpoint must not be refused while the buffer is full of ordinary events")

	recorder.access.Lock()
	require.LessOrEqual(t, len(recorder.events), eventCapacity, "the event buffer must never exceed its capacity")
	recorder.access.Unlock()

	recorder.done = make(chan struct{})
	recorder.workerDone = make(chan struct{})
	go recorder.worker()

	// An accepted critical event while the buffer was full must ask the existing worker to flush;
	// otherwise the buffer would keep refusing or evicting ordinary evidence until Close.
	require.Eventually(t, func() bool {
		info, err := os.Stat(eventsPath)
		return err == nil && info.Size() > 64*1024
	}, 5*time.Second, 10*time.Millisecond, "a full buffer must be flushed after a critical event displaced ordinary noise")

	require.NoError(t, recorder.Close())
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	archivePath := filepath.Join(basePath, ReportsDirectoryName, archives[0].Name())
	_, err = os.Stat(filepath.Join(archivePath, completionMarkerFileName))
	require.NoError(t, err)

	rawMetadata, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	var metadata struct {
		SamplingStats samplingStats `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(rawMetadata, &metadata))
	stats := metadata.SamplingStats
	require.NotZero(t, stats.RecordsDropped, "the displaced ordinary records must be counted")
	require.Zero(t, stats.DiagnosticsDropped, "the accepted critical facts were not dropped diagnostics")

	events := readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	var diagnostics, checkpoints, screenOff int
	seenEventID := make(map[uint64]bool, len(events))
	for _, event := range events {
		require.False(t, seenEventID[event.EventID], "evicting an old ordinary event must not renumber or duplicate records")
		seenEventID[event.EventID] = true
		switch event.Type {
		case eventTypeScreenOff:
			screenOff++
		case eventTypeMemoryDiagnostic:
			if event.Diagnostic != nil && event.Diagnostic.Kind == "oom.reclaim" && event.Diagnostic.ActionID == "critical-during-flood" {
				diagnostics++
			}
		case eventTypeMemoryCheckpoint:
			if event.Diagnostic != nil && event.Diagnostic.Checkpoint == "critical-checkpoint-during-flood" {
				checkpoints++
			}
		}
	}
	require.Equal(t, 1, diagnostics, "the urgent action diagnostic must survive to the completed archive")
	require.Equal(t, 1, checkpoints, "the urgent checkpoint must survive to the completed archive")
	require.EqualValues(t, eventCapacity-stats.RecordsDropped, screenOff,
		"only ordinary records may be the victims; every gap must be counted in recordsDropped")
}
