package oomkiller

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	runtimeDebug "runtime/debug"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// readRecorderEventMaps reads the report's own events.jsonl as generic JSON rather than through
// eventRecord, so a test can assert what an older or newer reader actually sees on disk.
func readRecorderEventMaps(t *testing.T, draftPath string) []map[string]any {
	t.Helper()
	file, err := os.Open(filepath.Join(draftPath, eventsFileName))
	require.NoError(t, err)
	defer file.Close()
	var events []map[string]any
	scanner := bufio.NewScanner(file)
	scanner.Buffer(make([]byte, 0, 64*1024), 1<<20)
	for scanner.Scan() {
		var event map[string]any
		require.NoError(t, json.Unmarshal(scanner.Bytes(), &event))
		events = append(events, event)
	}
	require.NoError(t, scanner.Err())
	return events
}

func recorderSnapshotEvents(t *testing.T, events []map[string]any) []map[string]any {
	t.Helper()
	var snapshots []map[string]any
	for _, event := range events {
		if event["t"] == eventTypeSnapshot {
			snapshots = append(snapshots, event)
		}
	}
	return snapshots
}

func recorderEventInt(t *testing.T, event map[string]any, field string) int64 {
	t.Helper()
	value, ok := event[field].(float64)
	require.True(t, ok, "event must carry numeric %s; got %v", field, event[field])
	return int64(value)
}

func startHeapDumpRecorder(t *testing.T) (*Recorder, string) {
	t.Helper()
	basePath := t.TempDir()
	recorder := NewRecorder(RecorderOptions{BasePath: basePath})
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	return recorder, filepath.Join(basePath, DraftDirectoryName)
}

// TestRecorderHeapDumpKeepsOneFilePerSnapshot is the pre-fix counterexample: the old writer
// renamed every dump to the same oom_draft/heap.dump, so the second snapshot destroyed the first
// and there was no field a reader could use to associate a dump with its snapshot. A dump is
// ~23-25 MiB on the device (A0), so replacing one is real data loss.
func TestRecorderHeapDumpKeepsOneFilePerSnapshot(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	// This test is about two distinct dumps surviving; disable retention so the size of the
	// test process's own heap cannot decide the outcome.
	recorder.heapDumpMaxCount = 100
	recorder.heapDumpMaxBytes = 1 << 40

	markers := make([]string, 2)
	for i := range markers {
		markers[i] = fmt.Sprintf("a1-diag-heap-marker-%d-%d", i, time.Now().UnixNano())
		keep := []string{markers[i]}
		require.NoError(t, recorder.snapshot(SnapshotReasonReset,
			memorySample{usage: 8 << 20, available: 2 << 20, availableKnown: true}, true, true))
		runtime.KeepAlive(keep)
	}

	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 2)

	hashes := make(map[string]bool, len(snapshots))
	dumpFiles := 0
	for i, event := range snapshots {
		prefix, ok := event["prefix"].(string)
		require.True(t, ok && prefix != "", "snapshot event carries a prefix")
		wantFile := prefix + ".heap.dump"
		file, ok := event["heapDumpFile"].(string)
		require.True(t, ok, "snapshot event must name its heap dump file: %v", event)
		require.Equal(t, wantFile, file)
		require.Equal(t, true, event["heapDump"])

		path := filepath.Join(draftPath, wantFile)
		info, err := os.Stat(path)
		require.NoError(t, err, "snapshot %d's heap dump must still exist after the next dump", i+1)
		require.Greater(t, info.Size(), int64(0))

		content, err := os.ReadFile(path)
		require.NoError(t, err)
		require.True(t, strings.HasPrefix(string(content), "go1.7 heap dump\n"),
			"dump must carry the legacy heap profile header")
		require.Equal(t, byte(0), content[len(content)-1],
			"dump must end with the legacy EOF tag (write errors are ignored inside the runtime)")
		require.True(t, strings.Contains(string(content), markers[i]),
			"dump %d must contain the marker alive during snapshot %d", i+1, i+1)
		sum := sha256.Sum256(content)
		hashes[hex.EncodeToString(sum[:])] = true
	}
	require.Len(t, hashes, 2, "two dumps must not be byte-identical copies")

	entries, err := os.ReadDir(draftPath)
	require.NoError(t, err)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".heap.dump") {
			dumpFiles++
		}
	}
	require.Equal(t, 2, dumpFiles, "each snapshot must leave its own .heap.dump file")
	_, err = os.Stat(filepath.Join(draftPath, legacyHeapDumpFileName))
	require.True(t, os.IsNotExist(err), "a new report must not keep overwriting a shared heap.dump name")
}

// TestRecorderHeapDumpEventRecordsBytesAndDuration is the second pre-fix counterexample: the
// event only had heapDump:true. There was no way to tell how large the file was, how long the
// synchronous write blocked the caller, or whether an attempted dump failed.
func TestRecorderHeapDumpEventRecordsBytesAndDuration(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	require.NoError(t, recorder.snapshot(SnapshotReasonReset,
		memorySample{usage: 8 << 20, available: 2 << 20, availableKnown: true}, true, true))

	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 1)
	event := snapshots[0]

	file, ok := event["heapDumpFile"].(string)
	require.True(t, ok, "snapshot event must name its heap dump file: %v", event)
	info, err := os.Stat(filepath.Join(draftPath, file))
	require.NoError(t, err)

	require.Equal(t, info.Size(), recorderEventInt(t, event, "heapDumpBytes"))
	require.Equal(t, "ok", event["heapDumpResult"])
	require.Equal(t, true, event["heapDump"])
	require.Greater(t, recorderEventInt(t, event, "heapDumpDurationNs"), int64(0),
		"duration must come from a real monotonic measurement, not an absent or zero placeholder")
	require.Greater(t, recorderEventInt(t, event, "heapDumpRetainedCount"), int64(0))
	require.Equal(t, int64(56<<20), recorderEventInt(t, event, "heapDumpBudgetBytes"))
	require.GreaterOrEqual(t, recorderEventInt(t, event, "heapDumpRetainedBytes"), info.Size())
	t.Logf("host real heap dump via recorder: bytes=%d durationNs=%d",
		info.Size(), recorderEventInt(t, event, "heapDumpDurationNs"))
}

// TestRecorderHeapDumpDefaultBudgetValues checks that no override selects the production
// constants, and that one real dump above and below that byte budget is handled consistently.
// The actual count/byte eviction logic is driven deterministically by the override tests below.
func TestRecorderHeapDumpDefaultBudgetValues(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	require.Equal(t, maxRetainedHeapDumps, recorder.heapDumpRetentionCount())
	require.Equal(t, int64(maxRetainedHeapDumpBytes), recorder.heapDumpRetentionBytes())
	require.Equal(t, int64(56<<20), recorder.heapDumpRetentionBytes())
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 1)
	event := snapshots[0]
	size := recorderEventInt(t, event, "heapDumpBytes")
	require.Equal(t, int64(56<<20), recorderEventInt(t, event, "heapDumpBudgetBytes"))
	require.Equal(t, int64(1), recorderEventInt(t, event, "heapDumpRetainedCount"))
	require.Equal(t, size, recorderEventInt(t, event, "heapDumpRetainedBytes"))
	require.Equal(t, size > int64(56<<20), event["heapDumpBudgetExceeded"] == true,
		"only a dump larger than the entire budget may be marked as exceeding it")
}

// TestRecorderHeapDumpByteBudgetEvictsOldestAndReportsIt sets the byte budget to exactly the
// first dump's size. Adding the second dump exceeds it by one or more bytes, so the older dump
// must go and the event must say so.
func TestRecorderHeapDumpByteBudgetEvictsOldestAndReportsIt(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	recorder.heapDumpMaxCount = 10
	recorder.heapDumpMaxBytes = 1 << 40
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 1)
	firstFile := snapshots[0]["heapDumpFile"].(string)
	firstInfo, err := os.Stat(filepath.Join(draftPath, firstFile))
	require.NoError(t, err)

	recorder.heapDumpMaxBytes = firstInfo.Size()
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 2)
	event := snapshots[1]
	secondFile := event["heapDumpFile"].(string)
	secondInfo, err := os.Stat(filepath.Join(draftPath, secondFile))
	require.NoError(t, err)

	evicted, ok := event["heapDumpEvicted"].([]any)
	require.True(t, ok)
	require.Equal(t, []any{firstFile}, evicted)
	require.Equal(t, firstInfo.Size(), recorderEventInt(t, event, "heapDumpEvictedBytes"))
	require.Equal(t, int64(1), recorderEventInt(t, event, "heapDumpRetainedCount"))
	require.Equal(t, secondInfo.Size(), recorderEventInt(t, event, "heapDumpRetainedBytes"))
	require.Equal(t, firstInfo.Size(), recorderEventInt(t, event, "heapDumpBudgetBytes"))
	require.Equal(t, secondInfo.Size() > firstInfo.Size(), event["heapDumpBudgetExceeded"] == true)
	_, err = os.Stat(filepath.Join(draftPath, firstFile))
	require.True(t, os.IsNotExist(err))
}

// TestRecorderHeapDumpNeverEvictsTheNewestDumpOverBudget is the negative control for the byte
// cap: a dump larger than the whole budget is retained, counted, and marked as over budget.
func TestRecorderHeapDumpNeverEvictsTheNewestDumpOverBudget(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	recorder.heapDumpMaxCount = 10
	recorder.heapDumpMaxBytes = 1
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 1)
	event := snapshots[0]
	require.Equal(t, true, event["heapDumpBudgetExceeded"] == true)
	require.Equal(t, int64(1), recorderEventInt(t, event, "heapDumpRetainedCount"))
	firstFile := event["heapDumpFile"].(string)
	firstInfo, err := os.Stat(filepath.Join(draftPath, firstFile))
	require.NoError(t, err)
	require.Equal(t, firstInfo.Size(), recorderEventInt(t, event, "heapDumpRetainedBytes"))

	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 2)
	event = snapshots[1]
	secondFile := event["heapDumpFile"].(string)
	_, err = os.Stat(filepath.Join(draftPath, secondFile))
	require.NoError(t, err, "the just-written dump must survive its own over-budget retention pass")
	evicted, ok := event["heapDumpEvicted"].([]any)
	require.True(t, ok)
	require.Equal(t, []any{firstFile}, evicted)
	require.Equal(t, int64(1), recorderEventInt(t, event, "heapDumpRetainedCount"))
	require.Equal(t, true, event["heapDumpBudgetExceeded"] == true)
}

// TestPruneHeapDumpsBoundaryKeepsNewestAndUnrelatedFiles drives the retention pass with
// synthetic entries so the exact-boundary case (retained == budget) needs no 56 MiB fixture.
func TestPruneHeapDumpsBoundaryKeepsNewestAndUnrelatedFiles(t *testing.T) {
	draftPath := t.TempDir()
	names := []string{
		"snapshot-1-reset.heap.dump",
		"snapshot-2-reset.heap.dump",
		"snapshot-3-reset.heap.dump",
	}
	for _, name := range names {
		require.NoError(t, os.WriteFile(filepath.Join(draftPath, name), make([]byte, 10), 0o666))
	}
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, "unrelated.heap.dump"), make([]byte, 5), 0o666))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, "notes.txt"), []byte("keep"), 0o666))

	recorder := NewRecorder(RecorderOptions{BasePath: draftPath})
	recorder.draftPath = draftPath
	for _, name := range names {
		recorder.heapDumps = append(recorder.heapDumps, retainedHeapDump{name: name, bytes: 10})
		recorder.heapDumpsBytes += 10
	}
	evicted, evictedBytes := recorder.pruneHeapDumpsLocked(names[2], 99, 20)
	require.Equal(t, []string{names[0]}, evicted)
	require.Equal(t, int64(10), evictedBytes)
	require.Equal(t, int64(20), recorder.heapDumpsBytes,
		"a retained set exactly equal to the byte budget is within budget")
	require.Len(t, recorder.heapDumps, 2)
	for _, name := range []string{names[1], names[2], "unrelated.heap.dump", "notes.txt"} {
		_, err := os.Stat(filepath.Join(draftPath, name))
		require.NoError(t, err, "%s must survive", name)
	}
	_, err := os.Stat(filepath.Join(draftPath, names[0]))
	require.True(t, os.IsNotExist(err))

	evicted, _ = recorder.pruneHeapDumpsLocked(names[2], 1, 1<<30)
	require.Equal(t, []string{names[1]}, evicted)
	require.Len(t, recorder.heapDumps, 1)
	require.Equal(t, names[2], recorder.heapDumps[0].name)
	_, err = os.Stat(filepath.Join(draftPath, "unrelated.heap.dump"))
	require.NoError(t, err, "retention must never delete files it did not write")

	require.NoError(t, os.Remove(filepath.Join(draftPath, names[2])))
	evicted, _ = recorder.pruneHeapDumpsLocked(names[2], 1, 1<<30)
	require.Empty(t, evicted)
	require.Empty(t, recorder.heapDumps, "a missing dump must not stay in the retained registry")
	require.Zero(t, recorder.heapDumpsBytes)
}

// TestRecorderHeapDumpFailureKeepsTheLastGoodDumpAndLeavesNoTemp simulates the runtime's
// silent short write (WriteHeapDump ignores write(2) errors) and checks that the old good dump
// is byte-identical afterwards, no partial file is left, and a later retry still works.
func TestRecorderHeapDumpFailureKeepsTheLastGoodDumpAndLeavesNoTemp(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 1)
	firstFile := snapshots[0]["heapDumpFile"].(string)
	firstContent, err := os.ReadFile(filepath.Join(draftPath, firstFile))
	require.NoError(t, err)

	cases := []struct {
		name  string
		write func(*os.File)
	}{
		{"empty", func(*os.File) {}},
		{"partial", func(file *os.File) { _, _ = file.WriteString("go1.7 heap dump\npartial") }},
	}
	for _, tc := range cases {
		recorder.heapDumpWriter = tc.write
		require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true),
			"%s write must fail the dump, not the snapshot", tc.name)
		snapshots = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
		event := snapshots[len(snapshots)-1]
		require.False(t, event["heapDump"] == true, "%s: heapDump must stay false", tc.name)
		require.Equal(t, "failed", event["heapDumpResult"])
		errorText, ok := event["heapDumpError"].(string)
		require.True(t, ok && errorText != "", "%s: the failure reason must be recorded", tc.name)
		_, hasFile := event["heapDumpFile"]
		require.False(t, hasFile, "%s: a failed dump must not claim a dump file", tc.name)
		_, hasBytes := event["heapDumpBytes"]
		require.False(t, hasBytes, "%s: a failed dump has no retained file bytes", tc.name)
		_, hasDuration := event["heapDumpDurationNs"].(float64)
		require.True(t, hasDuration, "%s: a failed attempt must still carry its measured duration", tc.name)

		after, readErr := os.ReadFile(filepath.Join(draftPath, firstFile))
		require.NoError(t, readErr, "%s: the previous good dump must still exist", tc.name)
		require.Equal(t, firstContent, after, "%s: the previous good dump must be byte-identical", tc.name)
		entries, readDirErr := os.ReadDir(draftPath)
		require.NoError(t, readDirErr)
		for _, entry := range entries {
			require.False(t, strings.HasSuffix(entry.Name(), ".tmp"),
				"%s: failed attempt left a temporary file %s", tc.name, entry.Name())
		}
	}

	recorder.heapDumpWriter = nil
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	snapshots = recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	last := snapshots[len(snapshots)-1]
	require.Equal(t, "ok", last["heapDumpResult"])
	require.Equal(t, "snapshot-4-reset.heap.dump", last["heapDumpFile"],
		"two failed attempts consumed sequence numbers 2 and 3; the retry is snapshot 4")
	_, err = os.Stat(filepath.Join(draftPath, last["heapDumpFile"].(string)))
	require.NoError(t, err)
}

// TestRecorderHeapDumpSkipIsVisibleAndBoundedToDumpRequests makes the existing silence at the
// automatic snapshot limits observable for a requested dump, without adding an event for every
// pressure callback that never asked for one.
func TestRecorderHeapDumpSkipIsVisibleAndBoundedToDumpRequests(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	recorder.automaticSnapshots = maxAutomaticSnapshots
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, false))
	events := readRecorderEventMaps(t, draftPath)
	require.Empty(t, recorderSnapshotEvents(t, events))
	var skip map[string]any
	for _, event := range events {
		if event["t"] == eventTypeHeapDumpSkip {
			skip = event
		}
	}
	require.NotNil(t, skip, "the suppressed dump must be visible")
	require.Equal(t, "skipped", skip["heapDumpResult"])
	require.Equal(t, "automatic-snapshot-cap", skip["heapDumpSkipReason"])
	require.Equal(t, SnapshotReasonReset, skip["reason"])
	entries, err := os.ReadDir(draftPath)
	require.NoError(t, err)
	for _, entry := range entries {
		require.False(t, strings.HasSuffix(entry.Name(), ".heap.dump"))
	}

	recorder.automaticSnapshots = 0
	recorder.lastSnapshotAt[SnapshotReasonPressure] = time.Now()
	before := len(events)
	require.NoError(t, recorder.snapshot(SnapshotReasonPressure, memorySample{usage: 8 << 20}, false, false))
	events = readRecorderEventMaps(t, draftPath)
	require.Len(t, events, before, "a pressure snapshot that never asked for a dump stays silent")

	recorder.lastSnapshotAt[SnapshotReasonReset] = time.Now()
	require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, false))
	events = readRecorderEventMaps(t, draftPath)
	require.Len(t, events, before+1)
	last := events[len(events)-1]
	require.Equal(t, eventTypeHeapDumpSkip, last["t"])
	require.Equal(t, "min-interval", last["heapDumpSkipReason"])
	require.Equal(t, "skipped", last["heapDumpResult"])
}

// TestRecorderConcurrentSnapshotsKeepDistinctHeapDumps lets two forced snapshots race; the
// snapshot lock must serialize them into distinct sequence numbers and distinct files.
func TestRecorderConcurrentSnapshotsKeepDistinctHeapDumps(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	recorder.heapDumpMaxCount = 100
	recorder.heapDumpMaxBytes = 1 << 40
	var waitGroup sync.WaitGroup
	errs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			errs <- recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true)
		}()
	}
	waitGroup.Wait()
	close(errs)
	for err := range errs {
		require.NoError(t, err)
	}
	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 2)
	sequences := map[int64]bool{}
	files := map[string]bool{}
	for _, event := range snapshots {
		sequence := recorderEventInt(t, event, "seq")
		require.False(t, sequences[sequence], "two snapshots shared sequence %d", sequence)
		sequences[sequence] = true
		file := event["heapDumpFile"].(string)
		require.False(t, files[file])
		files[file] = true
		info, err := os.Stat(filepath.Join(draftPath, file))
		require.NoError(t, err)
		require.Greater(t, info.Size(), int64(0))
	}
}

// TestRecorderCloseWaitsForInFlightHeapDump covers a lifecycle race: Close takes snapshotAccess
// too, so it must not delete the draft under a dump that is still writing.
func TestRecorderCloseWaitsForInFlightHeapDump(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(RecorderOptions{BasePath: basePath})
	recorder.Start()
	entered := make(chan struct{})
	release := make(chan struct{})
	recorder.heapDumpWriter = func(file *os.File) {
		close(entered)
		<-release
		runtimeDebug.WriteHeapDump(file.Fd())
	}
	snapshotDone := make(chan error, 1)
	go func() {
		snapshotDone <- recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true)
	}()
	<-entered
	closeDone := make(chan error, 1)
	go func() { closeDone <- recorder.Close() }()
	select {
	case <-closeDone:
		t.Fatal("Close returned while a heap dump was still in flight")
	case <-time.After(100 * time.Millisecond):
	}
	close(release)
	require.NoError(t, <-snapshotDone)
	require.NoError(t, <-closeDone)
	_, err := os.Stat(filepath.Join(basePath, DraftDirectoryName))
	require.True(t, os.IsNotExist(err), "Close removes the draft only after the in-flight snapshot finished")
}

// TestRecorderWriteReportArchivesTheBoundedHeapDumpSet follows the real manual report path:
// WriteReport adds a forced manual snapshot, retention drops an older dump before the copy, and
// the archived report carries exactly the bounded set and stays under the 64 MiB directory cap
// for this host fixture.
func TestRecorderWriteReportArchivesTheBoundedHeapDumpSet(t *testing.T) {
	recorder, draftPath := startHeapDumpRecorder(t)
	// Pin the retention bounds so the test process's own heap size cannot make a single dump
	// exceed the production byte budget and change how many dumps are archived.
	recorder.heapDumpMaxCount = 2
	recorder.heapDumpMaxBytes = 1 << 40
	for i := 0; i < 3; i++ {
		require.NoError(t, recorder.snapshot(SnapshotReasonReset, memorySample{usage: 8 << 20}, true, true))
	}
	require.NoError(t, recorder.WriteReport())

	snapshots := recorderSnapshotEvents(t, readRecorderEventMaps(t, draftPath))
	require.Len(t, snapshots, 4)
	last := snapshots[3]
	require.Equal(t, SnapshotReasonManual, last["reason"])
	require.Equal(t, "ok", last["heapDumpResult"])
	require.Equal(t, int64(2), recorderEventInt(t, last, "heapDumpRetainedCount"))
	retainedBytes := recorderEventInt(t, last, "heapDumpRetainedBytes")

	reportsDir := filepath.Join(filepath.Dir(draftPath), ReportsDirectoryName)
	reportEntries, err := os.ReadDir(reportsDir)
	require.NoError(t, err)
	require.Len(t, reportEntries, 1)
	archivePath := filepath.Join(reportsDir, reportEntries[0].Name())

	var dumpCount int
	var dumpBytes int64
	archived := map[string]bool{}
	entries, err := os.ReadDir(archivePath)
	require.NoError(t, err)
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), ".heap.dump") {
			dumpCount++
			info, infoErr := entry.Info()
			require.NoError(t, infoErr)
			dumpBytes += info.Size()
			archived[entry.Name()] = true
		}
	}
	require.Equal(t, 2, dumpCount, "the archive must not contain the evicted dump")
	require.Equal(t, retainedBytes, dumpBytes)
	evicted, ok := last["heapDumpEvicted"].([]any)
	require.True(t, ok)
	require.Equal(t, []any{snapshots[1]["heapDumpFile"].(string)}, evicted,
		"the manual snapshot's retention pass evicts the oldest retained dump before the copy")
	for _, index := range []int{2, 3} {
		name := snapshots[index]["heapDumpFile"].(string)
		require.True(t, archived[name], "the archive must contain %s", name)
	}
	for _, index := range []int{0, 1} {
		name := snapshots[index]["heapDumpFile"].(string)
		require.False(t, archived[name], "the archive must not contain evicted %s", name)
	}

	var archiveBytes int64
	require.NoError(t, filepath.WalkDir(archivePath, func(_ string, entry os.DirEntry, walkErr error) error {
		if walkErr != nil || !entry.Type().IsRegular() {
			return nil
		}
		info, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		archiveBytes += info.Size()
		return nil
	}))
	require.GreaterOrEqual(t, archiveBytes, dumpBytes)
	require.Less(t, archiveBytes-dumpBytes, int64(1<<20),
		"apart from the two dumps a report contains only the small event/timeline text files")
}

// TestCrisisResetSnapshotSkipsSynchronousHeapDump reaches the recorder through the real crisis
// reset code (adaptiveTimer.runCrisisReclaim). The fixture's reset collection brings the
// footprint from 46 MiB to 40 MiB: below the 45 MiB trigger, exactly the condition that used to
// pass heapDump=true and block the single reclaim executor on a stop-the-world full dump. P0
// makes the automatic reset snapshot skip the full dump, records that skip, and leaves manual
// WriteReport as the full-dump path. (The pre-P0 test of the old behavior passed before the
// timer change; see logs/pre-p0-crisis-reset-dump-enabled.log.)
func TestCrisisResetSnapshotSkipsSynchronousHeapDump(t *testing.T) {
	fixture := newCrisisCheapFixture(t, 46)
	recorder, draftPath := startHeapDumpRecorder(t)
	recorder.heapDumpMaxCount = 100
	recorder.heapDumpMaxBytes = 1 << 40
	fixture.adaptiveTimer.recorder = recorder
	fixture.adaptiveTimer.freeOSMemory = func() {
		if fixture.collections.Add(1) == 2 {
			fixture.usage.Store(40 * 1024 * 1024)
		}
	}

	fixture.runCrisis(t)
	require.Equal(t, int32(1), fixture.resets.Load(), "the fixture must reach the destructive reset")
	require.Equal(t, int32(2), fixture.collections.Load())
	waitRecorderDiagnosticsSettled(t, recorder)

	events := readRecorderEventMaps(t, draftPath)
	var resetEvent, snapshotEvent, skipEvent map[string]any
	for _, event := range events {
		switch event["t"] {
		case eventTypeReset:
			resetEvent = event
		case eventTypeSnapshot:
			snapshotEvent = event
		case eventTypeHeapDumpSkip:
			skipEvent = event
		}
	}
	require.NotNil(t, resetEvent, "the reset was recorded")
	require.NotNil(t, snapshotEvent, "the post-reset snapshot was recorded")
	require.Equal(t, SnapshotReasonReset, snapshotEvent["reason"])
	require.NotNil(t, skipEvent, "the automatic reset dump must be recorded as skipped")
	require.Equal(t, "skipped", skipEvent["heapDumpResult"])
	require.Equal(t, crisisResetHeapDumpSkipReason, skipEvent["heapDumpSkipReason"])
	require.Equal(t, SnapshotReasonReset, skipEvent["reason"])
	require.NotEqual(t, true, snapshotEvent["heapDump"], "must not claim heapDump:true without a file")
	_, hasDumpFile := snapshotEvent["heapDumpFile"]
	require.False(t, hasDumpFile, "a skipped dump must not name a dump file")
	_, hasDumpResult := snapshotEvent["heapDumpResult"]
	require.False(t, hasDumpResult, "a snapshot that did not request a dump has no dump result")
	require.NotEmpty(t, snapshotEvent["runtime"], "the ordinary post-reset snapshot is still recorded")
	entries, err := os.ReadDir(draftPath)
	require.NoError(t, err)
	for _, entry := range entries {
		require.False(t, strings.HasSuffix(entry.Name(), ".heap.dump"),
			"automatic crisis reset must not write a synchronous heap dump file (found %s)", entry.Name())
	}
	require.NotEmpty(t, resetEvent["t"])
	require.Equal(t, int64(40<<20), recorderEventInt(t, resetEvent, "memoryAfterBytes"),
		"the reset's recorded after-state is the still-below-trigger sample that used to allow the dump")
}
