package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type d21r2Archive struct {
	name string
	path string
	size int64
	meta struct {
		SamplingStats     samplingStats              `json:"samplingStats"`
		MemoryDiagnostics *memoryDiagnosticsMetadata `json:"memoryDiagnostics"`
	}
	timelineRows int
	events       []eventRecord
}

func d21r2DirSize(t *testing.T, root string) int64 {
	t.Helper()
	var total int64
	require.NoError(t, filepath.WalkDir(root, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		total += info.Size()
		return nil
	}))
	return total
}

func d21r2CopyTree(t *testing.T, source, destination string) {
	t.Helper()
	require.NoError(t, filepath.WalkDir(source, func(path string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		relative, err := filepath.Rel(source, path)
		if err != nil {
			return err
		}
		target := filepath.Join(destination, relative)
		if entry.IsDir() {
			return os.MkdirAll(target, 0o777)
		}
		content, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		return os.WriteFile(target, content, 0o666)
	}))
}

func d21r2ReadArchives(t *testing.T, basePath string) []d21r2Archive {
	t.Helper()
	reportsPath := filepath.Join(basePath, ReportsDirectoryName)
	entries, err := os.ReadDir(reportsPath)
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	archives := make([]d21r2Archive, 0, len(entries))
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		archivePath := filepath.Join(reportsPath, entry.Name())
		archives = append(archives, d21r2Archive{
			name: entry.Name(), path: archivePath, size: d21r2DirSize(t, archivePath),
		})
		raw, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
		require.NoError(t, err)
		require.NoError(t, json.Unmarshal(raw, &archives[len(archives)-1].meta))
		timeline, err := os.ReadFile(filepath.Join(archivePath, timelineFileName))
		require.NoError(t, err)
		archives[len(archives)-1].timelineRows = strings.Count(string(timeline), "\n")
		archives[len(archives)-1].events = readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	}
	return archives
}

// D21-R2: a single draft is bounded. With a 96 KiB test threshold and a 4.4 KiB auxiliary
// payload, the real worker fills, flushes, seals by the normal Close path, and Manager starts a
// fresh reportId linked by continuationOf. The chain, the archived bytes, the start
// classification, the completion markers and a critical fact recorded after an ordinary-event
// flood are all checked on real files. The budget is deliberately tiny so several segments are
// produced in a fraction of a second; the shipped default is 32 MiB.
func TestDraftBudgetSealsAndManagerContinuesSegments(t *testing.T) {
	basePath := t.TempDir()
	budget := int64(96 << 10)
	auxPayload := json.RawMessage(`{"pad":"` + strings.Repeat("x", 4400) + `"}`)
	provider := func() AuxiliaryMemorySnapshot {
		return AuxiliaryMemorySnapshot{
			Provider: "r2.cost.equivalent", Generation: "r2-generation",
			ObservedAt: time.Now(), Completeness: DiagnosticComplete, Data: auxPayload,
		}
	}
	options := Options{
		BasePath:                  basePath,
		GateInterval:              time.Hour,
		SampleInterval:            2 * time.Millisecond,
		FlushInterval:             5 * time.Millisecond,
		FallbackInterval:          2 * time.Millisecond,
		StartClassification:       StartClassificationColdServiceStart,
		DraftBudgetBytes:          budget,
		AuxiliarySnapshot:         provider,
		ValidateAuxiliarySnapshot: func(AuxiliaryMemorySnapshot) bool { return true },
	}
	manager := NewManager()
	require.NoError(t, manager.Start(options))
	t.Cleanup(func() { _ = manager.Close() })
	initial := manager.Recorder()
	require.NotNil(t, initial)
	require.Equal(t, budget, initial.draftBudgetBytes)

	// At least two budget seals = at least three segments in the chain (initial, continuation,
	// continuation). The last segment may still be the active one when we close below.
	require.Eventually(t, func() bool {
		return manager.Recorder() != initial && len(d21r2ReadArchives(t, basePath)) >= 2
	}, 20*time.Second, 5*time.Millisecond, "the small draft budget never sealed and rotated")

	// Flood ordinary events on whatever recorder is active and retry if a rotation wins the race;
	// the critical checkpoint and action diagnostic must still be accepted by the existing
	// priority policy and survive to one of the archived segments.
	criticalOwner := ""
	deadline := time.Now().Add(15 * time.Second)
	for time.Now().Before(deadline) {
		recorder := manager.Recorder()
		if recorder == nil || recorder.draftBudgetSealed.Load() {
			time.Sleep(time.Millisecond)
			continue
		}
		for range 600 {
			recorder.RecordScreenState(false)
		}
		if recorder.RecordMemoryCheckpoint(MemoryCheckpoint{
			Name: "r2-critical-checkpoint", ActionID: "r2-critical-action",
			Generation: "r2-generation", Urgent: true,
		}) {
			if recorder.RecordMemoryDiagnostic(MemoryDiagnosticEvent{
				Kind: "oom.reclaim", ActionID: "r2-critical-action",
				Generation: "r2-generation", Urgent: true,
				Payload: map[string]any{"marker": "r2-critical-diagnostic"},
			}) {
				criticalOwner = recorder.reportID
				break
			}
		}
		time.Sleep(time.Millisecond)
	}
	require.NotEmpty(t, criticalOwner, "the critical checkpoint/action was never accepted")

	// Let the accepting segment rotate once more, then close the active segment normally.
	require.Eventually(t, func() bool {
		recorder := manager.Recorder()
		return recorder != nil && recorder.reportID != criticalOwner
	}, 20*time.Second, 5*time.Millisecond)
	require.NoError(t, manager.Close())

	archives := d21r2ReadArchives(t, basePath)
	require.GreaterOrEqual(t, len(archives), 3, "expected a chain of several budget segments")
	byID := make(map[string]*d21r2Archive, len(archives))
	var maxArchive int64
	for index := range archives {
		archive := &archives[index]
		if archive.size > maxArchive {
			maxArchive = archive.size
		}
		_, err := os.Stat(filepath.Join(archive.path, completionMarkerFileName))
		require.NoError(t, err, "a sealed segment must be archived through the normal complete path")
		_, err = os.Stat(filepath.Join(archive.path, "report.status.json"))
		require.True(t, os.IsNotExist(err), "a complete archive must not carry an incomplete annotation")
		require.NotNil(t, archive.meta.MemoryDiagnostics)
		require.Equal(t, budget, archive.meta.SamplingStats.DraftBudgetBytes)
		require.Zero(t, archive.meta.SamplingStats.RecordsDropped)
		require.Greater(t, archive.timelineRows, 0)
		require.Greater(t, len(archive.events), 0)
		_, duplicate := byID[archive.meta.MemoryDiagnostics.ReportID]
		require.False(t, duplicate, "every segment must have a fresh reportId")
		byID[archive.meta.MemoryDiagnostics.ReportID] = archive
	}
	// The seal threshold is checked after a flush and the final sample/metadata/profile tail is
	// added by Close. Quantify that bounded tail rather than pretending the archive is exactly
	// the threshold: these are real bytes on this host, recorded in the test log.
	require.LessOrEqual(t, maxArchive, budget*3, "the sealed archive must stay within a bounded multiple of the threshold")
	t.Logf("D21R2_BUDGET budget=%d archives=%d maxArchive=%d totalArchive=%d", budget, len(archives), maxArchive, func() int64 {
		var total int64
		for _, archive := range archives {
			total += archive.size
		}
		return total
	}())

	// Reconstruct the continuation chain from reportId -> continuationOf, not from directory
	// names (same-second rotations get suffix names). Every archive must be in one chain.
	var first *d21r2Archive
	for index := range archives {
		archive := &archives[index]
		if archive.meta.MemoryDiagnostics.ContinuationOf == "" {
			require.Nil(t, first, "only one segment may start a chain")
			first = archive
		}
	}
	require.NotNil(t, first)
	chain := make([]*d21r2Archive, 0, len(archives))
	seen := make(map[string]bool, len(archives))
	current := first
	segment := 0
	for current != nil {
		require.False(t, seen[current.meta.MemoryDiagnostics.ReportID], "the continuation chain must not loop")
		seen[current.meta.MemoryDiagnostics.ReportID] = true
		chain = append(chain, current)
		if segment == 0 {
			require.Nil(t, current.meta.MemoryDiagnostics.ContinuationGapMS)
		} else {
			require.NotNil(t, current.meta.MemoryDiagnostics.ContinuationGapMS,
				"a continuation must carry its explicit measured gap")
			require.GreaterOrEqual(t, *current.meta.MemoryDiagnostics.ContinuationGapMS, int64(0))
		}
		// Budget-reached is allowed to be true on the final segment too (Close can win after the
		// seal decision); all non-final segments in a chain must have been sealed by the budget.
		if segment < len(archives)-1 {
			require.True(t, current.meta.SamplingStats.DraftBudgetReached,
				"a non-final segment must have been sealed by the draft budget")
			require.GreaterOrEqual(t, current.meta.SamplingStats.DraftBytesAtSeal, budget)
		}
		var startFound bool
		for _, event := range current.events {
			if event.Type == eventTypeMemoryCheckpoint && event.Diagnostic != nil && event.Diagnostic.Checkpoint == "report-start" {
				startFound = true
				wantClassification := StartClassificationMidSession
				if segment == 0 {
					wantClassification = StartClassificationColdServiceStart
				}
				require.Equal(t, wantClassification, event.Diagnostic.StartClassification)
			}
		}
		require.True(t, startFound, "every segment must record its own report-start checkpoint")
		segment++
		next := (*d21r2Archive)(nil)
		for index := range archives {
			candidate := &archives[index]
			if candidate.meta.MemoryDiagnostics.ContinuationOf == current.meta.MemoryDiagnostics.ReportID {
				require.Nil(t, next, "a reportId must not be continued twice")
				next = candidate
			}
		}
		current = next
	}
	require.Len(t, chain, len(archives), "every archived segment must belong to the continuation chain")

	var criticalCheckpoint, criticalDiagnostic int
	for _, archive := range archives {
		for _, event := range archive.events {
			if event.Diagnostic == nil {
				continue
			}
			if event.Diagnostic.ActionID != "r2-critical-action" {
				continue
			}
			switch event.Diagnostic.Kind {
			case "oom.reclaim":
				criticalDiagnostic++
			case "memory-checkpoint":
				if event.Diagnostic.Checkpoint == "r2-critical-checkpoint" {
					criticalCheckpoint++
				}
			}
		}
	}
	require.Equal(t, 1, criticalCheckpoint, "the critical checkpoint must survive exactly once")
	require.Equal(t, 1, criticalDiagnostic, "the critical action diagnostic must survive exactly once")
	require.Equal(t, criticalOwner, func() string {
		for _, archive := range archives {
			for _, event := range archive.events {
				if event.Diagnostic != nil && event.Diagnostic.ActionID == "r2-critical-action" {
					return archive.meta.MemoryDiagnostics.ReportID
				}
			}
		}
		return ""
	}(), "the critical fact must be in the segment that accepted it")

	// Recovery on the same directory and a fresh recording must leave the chain intact and add
	// one more complete report.
	require.NoError(t, RecoverStaleDraft(basePath))
	beforeRestart := len(archives)
	restart := NewManager()
	require.NoError(t, restart.Start(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Millisecond,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	}))
	require.NoError(t, restart.Close())
	require.Len(t, d21r2ReadArchives(t, basePath), beforeRestart+1,
		"a later recording must add a report without disturbing the segments")

	if directory := os.Getenv("D21R2_ARTIFACT_DIR"); directory != "" {
		require.NoError(t, os.MkdirAll(directory, 0o777))
		d21r2CopyTree(t, filepath.Join(basePath, ReportsDirectoryName), filepath.Join(directory, "budget-chain"))
	}
}

// D21-R2: if the seal's ordinary Close cannot prove completeness (the same storageBroken state a
// failed rollback sets), no report.complete and no archive are written, Manager does not continue
// into a new segment, and the draft is left for the ordinary quarantine recovery. A limited disk
// is never reported as saved.
func TestDraftBudgetSealFailureDoesNotForgeCompletionOrRestart(t *testing.T) {
	basePath := t.TempDir()
	budget := int64(8 << 10)
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: 2 * time.Millisecond,
		FlushInterval: 3 * time.Millisecond, FallbackInterval: 2 * time.Millisecond,
		DraftBudgetBytes: budget,
	}))
	recorder := manager.Recorder()
	require.NotNil(t, recorder)
	// Induce the pre-existing one-way storage-broken state before the budget is reached. The
	// real rollback-failure path that sets it is covered by fault_readonly_test.go.
	recorder.access.Lock()
	recorder.storageBroken = true
	recorder.access.Unlock()
	require.Eventually(t, func() bool { return manager.Recorder() == nil }, 15*time.Second, 5*time.Millisecond,
		"a failed seal must detach the recorder instead of continuing")
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	if err == nil {
		require.Empty(t, archives, "a failed seal must not publish a complete archive")
	} else {
		require.True(t, os.IsNotExist(err))
	}
	draftPath := filepath.Join(basePath, DraftDirectoryName)
	_, err = os.Stat(filepath.Join(draftPath, completionMarkerFileName))
	require.True(t, os.IsNotExist(err), "a failed seal must not leave report.complete")
	require.NoError(t, manager.Close(), "Close after a failed seal is a no-op")
	require.NoError(t, RecoverStaleDraft(basePath))
	entries, err := os.ReadDir(basePath)
	require.NoError(t, err)
	quarantined := false
	for _, entry := range entries {
		if entry.IsDir() && strings.HasPrefix(entry.Name(), "power_draft.incomplete-") {
			quarantined = true
			_, statErr := os.Stat(filepath.Join(basePath, entry.Name(), completionMarkerFileName))
			require.True(t, os.IsNotExist(statErr))
		}
	}
	require.True(t, quarantined, "the budget-seal failure must be recoverable as an incomplete draft")
}

// D21-R2: a second Close while the first is still flushing must wait for the first result instead
// of returning success before the archive exists. The same result object/error is returned to
// every waiter, including a later repeat.
func TestConcurrentCloseWaitersSeeTheSameCompletedArchive(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, GateInterval: time.Hour, SampleInterval: time.Hour,
		FlushInterval: time.Hour, FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	t.Cleanup(func() { _ = recorder.Close() })
	eventsPath := filepath.Join(basePath, DraftDirectoryName, eventsFileName)
	require.Eventually(t, func() bool {
		content, err := os.ReadFile(eventsPath)
		return err == nil && len(content) > 0
	}, 5*time.Second, 10*time.Millisecond)

	recorder.flushAccess.Lock()
	first := make(chan error, 1)
	go func() { first <- recorder.Close() }()
	require.Eventually(t, func() bool {
		recorder.access.Lock()
		defer recorder.access.Unlock()
		return recorder.closed
	}, 5*time.Second, time.Millisecond)
	second := make(chan error, 1)
	go func() { second <- recorder.Close() }()
	select {
	case err := <-second:
		recorder.flushAccess.Unlock()
		t.Fatalf("the second Close returned %v while the first was still blocked in its final flush", err)
	case <-time.After(150 * time.Millisecond):
	}
	recorder.flushAccess.Unlock()
	require.NoError(t, <-first)
	require.NoError(t, <-second)
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1, "both waiters must observe the archive created by the first Close")
	require.NoError(t, recorder.Close(), "a later Close returns the same successful result")

	// Error results are shared too: a failed Close must not become a silent success on retry.
	failed := NewRecorder(Options{BasePath: t.TempDir()})
	require.NoError(t, failed.Start())
	failed.access.Lock()
	failed.storageBroken = true
	failed.access.Unlock()
	firstErr := failed.Close()
	require.Error(t, firstErr)
	require.Contains(t, firstErr.Error(), "recording incomplete")
	require.Error(t, failed.Close())
	require.Equal(t, firstErr.Error(), failed.Close().Error())
}
