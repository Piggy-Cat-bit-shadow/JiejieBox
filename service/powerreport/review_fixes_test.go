package powerreport

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A window whose end time passed but whose worker has not finalized it must not let the next
// trigger open a fresh window: the cooldown applies from the real end.
func TestBurstExpiredWindowIsFinalizedBeforeTheCooldownCheck(t *testing.T) {
	recorder := NewRecorder(Options{BurstCooldown: time.Hour, BurstDuration: time.Second})
	recorder.started = true
	recorder.burstUntil = time.Now().Add(-time.Second)

	recorder.armBurstLocked("close-all", time.Now())

	require.EqualValues(t, 0, recorder.burstsStarted, "an expired window must not be replaced without the cooldown")
	require.EqualValues(t, 1, recorder.burstsSuppressed)
	require.True(t, recorder.burstCooldownAt.After(time.Now()))
	require.True(t, recorder.burstUntil.IsZero())
}

// A profile request built before the burst can still be started after it. The start is the last
// gate, and it must refuse.
func TestStartProfileRefusesDuringABurst(t *testing.T) {
	recorder := NewRecorder(Options{})
	recorder.burstUntil = time.Now().Add(time.Minute)
	path := filepath.Join(t.TempDir(), "cpu.pb")

	recorder.startProfile(&profileRequest{writePath: path})

	require.Nil(t, recorder.profileFile)
	_, err := os.Stat(path)
	require.True(t, os.IsNotExist(err), "a refused profile must not leave its file behind")
}

// A gap in the tracker's availability closes the baseline: the next available sample must not
// report every closure of the gap as one window.
func TestConnectionStatsGapClosesTheBaseline(t *testing.T) {
	stats := ConnectionStats{Generation: "a", Active: 3, Closed: 10, Available: true}
	recorder := NewRecorder(Options{ConnectionStats: func() ConnectionStats { return stats }})

	var row timelineRow
	recorder.attachConnectionStatsLocked(&row)

	unavailable := ConnectionStats{}
	stats = unavailable
	row = timelineRow{}
	recorder.attachConnectionStatsLocked(&row)
	require.Nil(t, row.TrackedActiveConnections)
	require.False(t, recorder.hasConnBaseline)

	stats = ConnectionStats{Generation: "a", Active: 5, Closed: 40, Available: true}
	row = timelineRow{}
	recorder.attachConnectionStatsLocked(&row)
	require.NotNil(t, row.TrackedActiveConnections)
	require.Nil(t, row.TrackedConnectionsClosed, "the first sample after a gap is a new baseline")
}

func TestGoStatusClassification(t *testing.T) {
	total := uint64(1)
	require.Equal(t, memoryStatusOK, goStatusFor(&goMemoryV2{Total: &total}, nil))
	require.Equal(t, memoryStatusPartial, goStatusFor(&goMemoryV2{Total: &total}, []string{"missing"}))
	require.Equal(t, memoryStatusUnavailable, goStatusFor(&goMemoryV2{}, []string{"total", "live"}))
}

// A failed archive keeps the draft: it is the only copy of the recording.
func TestFinalizeDraftFailureKeepsTheDraft(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	recordPath := filepath.Join(draftPath, timelineFileName)
	require.NoError(t, os.WriteFile(recordPath, []byte("{}\n"), 0o666))

	// Make the destination impossible: the reports path is occupied by a regular file.
	require.NoError(t, os.WriteFile(filepath.Join(basePath, ReportsDirectoryName), []byte("occupied"), 0o666))

	err := finalizeDraft(draftPath)
	require.Error(t, err)
	_, statErr := os.Stat(recordPath)
	require.NoError(t, statErr, "the draft must survive a failed archive")
}

// A draft left by a previous failed archive is not deleted by the next Start: it is archived when
// possible, so the only copy of that session is not lost to a new recording.
func TestStartRecoversACompleteDraft(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, timelineFileName), []byte("{}\n"), 0o666))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, completionMarkerFileName), []byte("complete"), 0o666))

	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })

	reportsRoot := filepath.Join(basePath, ReportsDirectoryName)
	entries, err := os.ReadDir(reportsRoot)
	require.NoError(t, err)
	require.Len(t, entries, 1, "the recovered draft must be archived, not discarded")
	recovered, err := os.ReadFile(filepath.Join(reportsRoot, entries[0].Name(), timelineFileName))
	require.NoError(t, err)
	require.Equal(t, "{}\n", string(recovered))
}

// When a COMPLETE draft cannot be archived, Start quarantines it as unarchived instead of
// overwriting it, and the data survives the quarantine.
func TestStartQuarantinesADraftWhenArchivingFails(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, timelineFileName), []byte("{}\n"), 0o666))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, completionMarkerFileName), []byte("complete"), 0o666))
	// Occupy the reports path so the archive cannot be created.
	require.NoError(t, os.WriteFile(filepath.Join(basePath, ReportsDirectoryName), []byte("occupied"), 0o666))

	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })

	entries, err := os.ReadDir(basePath)
	require.NoError(t, err)
	const unarchivedPrefix = "power_draft.unarchived-"
	quarantinedPath := ""
	for _, entry := range entries {
		if len(entry.Name()) > len(unarchivedPrefix) && entry.Name()[:len(unarchivedPrefix)] == unarchivedPrefix {
			quarantinedPath = filepath.Join(basePath, entry.Name())
		}
	}
	require.NotEmpty(t, quarantinedPath, "a complete but unarchivable draft must be quarantined as unarchived: %v", entries)
	// The content survives: quarantine moves, it does not touch the record.
	recovered, err := os.ReadFile(filepath.Join(quarantinedPath, timelineFileName))
	require.NoError(t, err)
	require.Equal(t, "{}\n", string(recovered))
}

// A failed flush must not publish an incomplete report: the draft stays, Close returns the error,
// and no archive appears.
func TestFailedFlushKeepsTheDraftAndSkipsTheArchive(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())

	// Replace the timeline file with a directory: the append can no longer open it.
	timelinePath := filepath.Join(basePath, DraftDirectoryName, timelineFileName)
	os.Remove(timelinePath)
	require.NoError(t, os.Mkdir(timelinePath, 0o777))

	// Produce one row, then flush it into the broken path.
	recorder.access.Lock()
	recorder.sampleLocked(time.Now())
	recorder.access.Unlock()
	err := recorder.flush(time.Now())
	require.Error(t, err)
	recorder.access.Lock()
	require.Empty(t, recorder.rows, "a batch whose rollback failed must be dropped, not replayed into a corrupt file")
	require.NotZero(t, recorder.recordsDropped, "the drop must be counted, not silent")
	recorder.access.Unlock()

	// The failure was transient: the path is writable again. The recorder must still refuse to
	// publish, because the earlier rollback failure left an unproven file.
	require.NoError(t, os.Remove(timelinePath))
	err = recorder.Close()
	require.Error(t, err)
	require.Contains(t, err.Error(), "recording incomplete")
	_, statErr := os.Stat(filepath.Join(basePath, ReportsDirectoryName))
	require.True(t, os.IsNotExist(statErr), "an incomplete recording must not be archived")
}

// A draft WITHOUT the completion marker is quarantined, not archived: the recorder itself said the
// recording may be missing its tail, and a report must not claim otherwise.
func TestStartQuarantinesAnIncompleteDraft(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, timelineFileName), []byte("{}\n"), 0o666))

	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })

	_, statErr := os.Stat(filepath.Join(basePath, ReportsDirectoryName))
	require.True(t, os.IsNotExist(statErr), "an incomplete draft must not be archived")

	entries, err := os.ReadDir(basePath)
	require.NoError(t, err)
	quarantined := false
	for _, entry := range entries {
		if len(entry.Name()) > len("power_draft.incomplete-") && entry.Name()[:len("power_draft.incomplete-")] == "power_draft.incomplete-" {
			quarantined = true
		}
	}
	require.True(t, quarantined, "the incomplete draft must be quarantined: %v", entries)
}

// Close must not wait on the producer lock while it renders or writes its final document: an event
// producer that runs concurrently with a Close would otherwise be the one that blocks it.
func TestCloseDoesNotBlockOnConcurrentEventProducers(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())

	var producers sync.WaitGroup
	for range 8 {
		producers.Add(1)
		go func() {
			defer producers.Done()
			for range 25 {
				recorder.RecordCloseAllRequested("op", nil)
			}
		}()
	}

	closed := make(chan error, 1)
	go func() { closed <- recorder.Close() }()
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(10 * time.Second):
		t.Fatal("Close blocked behind concurrent event producers")
	}
	producers.Wait()
}

// A draft holding only the marker's temporary file is incomplete: recovery must quarantine it.
func TestStartQuarantinesADraftWithOnlyAMarkerTemporaryFile(t *testing.T) {
	basePath := t.TempDir()
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, completionMarkerFileName+".tmp"), []byte("partial"), 0o666))

	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })

	_, statErr := os.Stat(filepath.Join(basePath, ReportsDirectoryName))
	require.True(t, os.IsNotExist(statErr), "a temporary marker is not a completion proof")
}

// A successful Close publishes an atomic marker and leaves no temporary file behind.
func TestSuccessfulClosePublishesAnAtomicMarker(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	require.NoError(t, recorder.Close())

	entries, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, entries, 1)
	reportPath := filepath.Join(basePath, ReportsDirectoryName, entries[0].Name())
	_, err = os.Stat(filepath.Join(reportPath, completionMarkerFileName))
	require.NoError(t, err)
	_, err = os.Stat(filepath.Join(reportPath, completionMarkerFileName+".tmp"))
	require.True(t, os.IsNotExist(err))
}

// The quarantined evidence is bounded: the newest drafts survive, older ones are removed.
func TestPruneQuarantinedDraftsKeepsTheNewest(t *testing.T) {
	basePath := t.TempDir()
	now := time.Now()
	for index := 0; index < maxQuarantinedDrafts+3; index++ {
		path := filepath.Join(basePath, fmt.Sprintf("power_draft.incomplete-20260101T0000%02d", index))
		require.NoError(t, os.MkdirAll(path, 0o777))
		at := now.Add(time.Duration(index) * time.Minute)
		require.NoError(t, os.Chtimes(path, at, at))
	}
	pruneQuarantinedDrafts(basePath, "")

	entries, err := os.ReadDir(basePath)
	require.NoError(t, err)
	require.Len(t, entries, maxQuarantinedDrafts)
	newest := filepath.Join(basePath, fmt.Sprintf("power_draft.incomplete-20260101T0000%02d", maxQuarantinedDrafts+2))
	_, err = os.Stat(newest)
	require.NoError(t, err, "the newest quarantined draft must survive pruning")
}

// The draft a recovery just quarantined must survive pruning even when its directory mtime is
// older than every existing quarantine: a rename does not guarantee a fresh mtime.
func TestRecoveryKeepsTheDraftItJustQuarantined(t *testing.T) {
	basePath := t.TempDir()
	now := time.Now()
	for index := 0; index < maxQuarantinedDrafts; index++ {
		path := filepath.Join(basePath, fmt.Sprintf("power_draft.incomplete-newer-%02d", index))
		require.NoError(t, os.MkdirAll(path, 0o777))
		at := now.Add(time.Hour + time.Duration(index)*time.Minute)
		require.NoError(t, os.Chtimes(path, at, at))
	}

	draftPath := filepath.Join(basePath, DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, timelineFileName), []byte("evidence\n"), 0o666))
	old := now.Add(-24 * time.Hour)
	require.NoError(t, os.Chtimes(draftPath, old, old))

	require.NoError(t, RecoverStaleDraft(basePath))

	entries, err := os.ReadDir(basePath)
	require.NoError(t, err)
	quarantinedCount := 0
	foundEvidence := false
	for _, entry := range entries {
		if !strings.HasPrefix(entry.Name(), "power_draft.incomplete-") {
			continue
		}
		quarantinedCount++
		content, readErr := os.ReadFile(filepath.Join(basePath, entry.Name(), timelineFileName))
		if readErr == nil && string(content) == "evidence\n" {
			foundEvidence = true
		}
	}
	require.True(t, foundEvidence, "the just-quarantined draft must survive pruning")
	require.LessOrEqual(t, quarantinedCount, maxQuarantinedDrafts)
}
