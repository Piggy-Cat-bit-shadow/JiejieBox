package powerreport

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// D21-R: a real read-only file is used as the write fault. The append fails, the rollback cannot
// truncate the read-only file either, so the recorder must mark storage broken, count the dropped
// batch, keep the readable prefix, and refuse to publish a completion marker. Recovery must then
// quarantine the draft without destroying it, and the next recording must still start.
func TestReadOnlyTimelineFailsFlushRollbackAndKeepsDraftIncomplete(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	timelinePath := filepath.Join(basePath, DraftDirectoryName, timelineFileName)
	eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(eventsPath)
		return err == nil && len(content) > 0
	}, 5*time.Second, 10*time.Millisecond)
	recorder.access.Lock()
	recorder.sampleLocked(time.Now())
	recorder.access.Unlock()
	require.NoError(t, recorder.flush(time.Now()), "the first row must create the real timeline prefix")
	prefix, err := os.ReadFile(timelinePath)
	require.NoError(t, err)

	require.NoError(t, os.Chmod(timelinePath, 0o444))
	t.Cleanup(func() { _ = os.Chmod(timelinePath, 0o666) })
	recorder.access.Lock()
	recorder.sampleLocked(time.Now())
	require.Len(t, recorder.rows, 1)
	recorder.access.Unlock()
	err = recorder.flush(time.Now())
	require.Error(t, err, "the read-only timeline must reject the append")
	recorder.access.Lock()
	require.True(t, recorder.storageBroken, "a failed rollback must be a one-way storage-broken state")
	require.Empty(t, recorder.rows, "a batch whose rollback failed must not be replayed into a possibly partial file")
	require.NotZero(t, recorder.recordsDropped, "the lost record must be counted, not silent")
	recorder.access.Unlock()

	unchanged, err := os.ReadFile(timelinePath)
	require.NoError(t, err)
	require.Equal(t, prefix, unchanged, "the read-only file must not have been changed by the failed append/rollback")

	require.NoError(t, os.Chmod(timelinePath, 0o666))
	closeErr := recorder.Close()
	require.Error(t, closeErr)
	require.Contains(t, closeErr.Error(), "recording incomplete")
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	_, statErr := os.Stat(filepath.Join(draftPath, completionMarkerFileName))
	require.True(t, os.IsNotExist(statErr), "an incomplete recording must not leave a completion marker")
	_, statErr = os.Stat(filepath.Join(basePath, ReportsDirectoryName))
	require.True(t, os.IsNotExist(statErr), "an incomplete recording must not be archived")

	require.NoError(t, RecoverStaleDraft(basePath))
	quarantined := ""
	entries, err := os.ReadDir(basePath)
	require.NoError(t, err)
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "power_draft.incomplete-") {
			quarantined = filepath.Join(basePath, entry.Name())
		}
	}
	require.NotEmpty(t, quarantined, "the incomplete draft must be quarantined: %v", entries)
	quarantinedTimeline, err := os.ReadFile(filepath.Join(quarantined, timelineFileName))
	require.NoError(t, err)
	require.True(t, bytes.HasPrefix(quarantinedTimeline, prefix), "the valid prefix must survive recovery")
	_, statErr = os.Stat(filepath.Join(quarantined, completionMarkerFileName))
	require.True(t, os.IsNotExist(statErr))

	// Recovery must not block the next recording. It archives normally.
	next := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, next.Start())
	require.NoError(t, next.Close())
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1, "the recording after an incomplete draft must archive normally")
	_, statErr = os.Stat(filepath.Join(quarantined, timelineFileName))
	require.NoError(t, statErr, "starting the next recording must not delete the quarantined evidence")
}
