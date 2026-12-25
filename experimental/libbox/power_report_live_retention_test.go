package libbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"

	"github.com/stretchr/testify/require"
)

func d21r3PowerDirStats(root string) (int64, int) {
	entries, err := os.ReadDir(root)
	if err != nil {
		return 0, 0
	}
	var total int64
	count := 0
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		count++
		total += reportPathSize(filepath.Join(root, entry.Name()))
	}
	return total, count
}

func d21r3CopyTree(t *testing.T, source, destination string) {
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

// D21-R3: the libbox callback wired by PowerReportOptions prunes older power archives after each
// budget seal, while the Manager continues recording. With a 4 MiB budget and a 4.4 KiB
// auxiliary payload, 20 seals produce >80 MiB of archives; without runtime pruning that would
// keep growing linearly (R2 showed 7d/249.6 MB). The test checks the real directory after every
// prune, then after the explicit Close: total bytes are bounded, old segments were removed, the
// newest report remains complete, and the surviving continuation pointer names a pruned report
// (so the reader must call the chain truncated).
func TestPowerReportBudgetSealRetentionKeepsDirectoryBounded(t *testing.T) {
	started, _ := newPlatformEventsTestService(t, platformEventsConfig)
	options := PowerReportOptions(started)
	reportsPath := filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName)
	const budget = int64(4 << 20)
	auxPayload := json.RawMessage(`{"pad":"` + strings.Repeat("x", 4400) + `"}`)
	options.SampleInterval = time.Millisecond
	options.FlushInterval = 50 * time.Millisecond
	options.FallbackInterval = time.Millisecond
	options.DraftBudgetBytes = budget
	options.AuxiliarySnapshot = func() powerreport.AuxiliaryMemorySnapshot {
		return powerreport.AuxiliaryMemorySnapshot{
			Provider: "r3.equivalent", Generation: "r3-generation",
			ObservedAt: time.Now(), Completeness: powerreport.DiagnosticComplete, Data: auxPayload,
		}
	}
	options.ValidateAuxiliarySnapshot = func(powerreport.AuxiliaryMemorySnapshot) bool { return true }
	// Profiles/logs are not the subject here; dropping them keeps the test about the retention
	// callback and avoids several pprof dumps per 4 MiB segment.
	options.ProfileCallback = func(string) {}
	options.LogCallback = nil
	require.NotNil(t, options.OnDraftBudgetSealed, "PowerReportOptions must inject the retention callback")
	originalCallback := options.OnDraftBudgetSealed

	var seals atomic.Int64
	var maxAfterPrune atomic.Int64
	var mu sync.Mutex
	var sealPaths []string
	var firstReportID, lastReportID string
	options.OnDraftBudgetSealed = func(reportPath string) {
		originalCallback(reportPath)
		total, count := d21r3PowerDirStats(reportsPath)
		for {
			observed := maxAfterPrune.Load()
			if total <= observed || maxAfterPrune.CompareAndSwap(observed, total) {
				break
			}
		}
		raw, _ := os.ReadFile(filepath.Join(reportPath, "metadata.json"))
		var metadata struct {
			MemoryDiagnostics struct {
				ReportID string `json:"reportId"`
			} `json:"memoryDiagnostics"`
		}
		_ = json.Unmarshal(raw, &metadata)
		mu.Lock()
		sealPaths = append(sealPaths, reportPath)
		if firstReportID == "" {
			firstReportID = metadata.MemoryDiagnostics.ReportID
		}
		lastReportID = metadata.MemoryDiagnostics.ReportID
		mu.Unlock()
		number := seals.Add(1)
		t.Logf("D21R3_SEAL n=%d path=%s reportId=%s dirTotal=%d dirCount=%d", number,
			filepath.Base(reportPath), metadata.MemoryDiagnostics.ReportID, total, count)
	}

	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(options))
	t.Cleanup(func() { _ = manager.Close() })
	require.Eventually(t, func() bool { return seals.Load() >= 20 }, 3*time.Minute, 20*time.Millisecond,
		"the low-threshold run did not seal 20 segments")
	require.NoError(t, manager.Close())
	// An explicit Manager.Close must not start another segment afterwards.
	require.Nil(t, manager.Recorder())
	time.Sleep(50 * time.Millisecond)
	require.Nil(t, manager.Recorder(), "Manager.Close must not trigger a continuation")

	finalTotal, finalCount := d21r3PowerDirStats(reportsPath)
	entries, err := os.ReadDir(reportsPath)
	require.NoError(t, err)
	type reportInfo struct {
		name         string
		size         int64
		reportID     string
		continuation string
	}
	reports := make([]reportInfo, 0, len(entries))
	presentIDs := make(map[string]bool, len(entries))
	var maxArchive int64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		archivePath := filepath.Join(reportsPath, entry.Name())
		raw, readErr := os.ReadFile(filepath.Join(archivePath, "metadata.json"))
		require.NoError(t, readErr)
		var metadata struct {
			MemoryDiagnostics struct {
				ReportID       string `json:"reportId"`
				ContinuationOf string `json:"continuationOf"`
			} `json:"memoryDiagnostics"`
		}
		require.NoError(t, json.Unmarshal(raw, &metadata))
		_, markerErr := os.Stat(filepath.Join(archivePath, "report.complete"))
		require.NoError(t, markerErr, "every surviving archive must be complete")
		size := reportPathSize(archivePath)
		if size > maxArchive {
			maxArchive = size
		}
		reports = append(reports, reportInfo{
			name: entry.Name(), size: size,
			reportID: metadata.MemoryDiagnostics.ReportID, continuation: metadata.MemoryDiagnostics.ContinuationOf,
		})
		presentIDs[metadata.MemoryDiagnostics.ReportID] = true
	}
	require.Greater(t, seals.Load(), int64(finalCount),
		"runtime retention must have removed older seals; without it the directory would keep them all")
	require.LessOrEqual(t, finalTotal, int64(64<<20)+maxArchive,
		"after runtime pruning the directory must be within the soft 64 MiB budget plus the newest archive")
	require.Less(t, maxArchive, int64(64<<20), "no single surviving segment may exceed the directory budget")

	mu.Lock()
	firstPath := sealPaths[0]
	firstIDCopy := firstReportID
	lastIDCopy := lastReportID
	mu.Unlock()
	_, err = os.Stat(firstPath)
	require.True(t, os.IsNotExist(err), "the oldest sealed segment must have been removed by retention")
	require.False(t, presentIDs[firstIDCopy], "the oldest reportId must no longer be present")
	require.True(t, presentIDs[lastIDCopy], "the most recently sealed report must remain")
	truncated := 0
	for _, report := range reports {
		if report.continuation != "" && !presentIDs[report.continuation] {
			truncated++
		}
	}
	require.Greater(t, truncated, 0,
		"after pruning, a surviving continuationOf must point to a removed segment (reader must mark the chain truncated)")
	t.Logf("D21R3_CLEANUP seals=%d finalCount=%d finalTotal=%d maxArchive=%d maxAfterPrune=%d firstSeal=%s lastReportId=%s truncatedLinks=%d budget=%d",
		seals.Load(), finalCount, finalTotal, maxArchive, maxAfterPrune.Load(), firstIDCopy, lastIDCopy, truncated, budget)

	if directory := os.Getenv("D21R3_ARTIFACT_DIR"); directory != "" {
		require.NoError(t, os.MkdirAll(directory, 0o777))
		d21r3CopyTree(t, reportsPath, filepath.Join(directory, "cleanup-run"))
	}
}

// D21-R3 default-budget compressed SevenDay equivalent: the shipped 32 MiB threshold and the
// real PowerReportOptions callback, with sampling compressed to 1 ms and flush to 100 ms. Eight
// real budget seals produce about 250 MiB (the R2 no-cleanup 168h burst+aux total was 249.6 MB),
// so this run proves runtime retention keeps that continuous run bounded with the default
// threshold. It is a time-compressed equivalent, NOT a wall-clock seven-day test.
func TestPowerReportDefaultBudgetSevenDayEquivalentCompressed(t *testing.T) {
	if os.Getenv("D21R3_DEFAULT7D") != "1" {
		t.Skip("set D21R3_DEFAULT7D=1 for the compressed default-budget 7d-equivalent run (~1 minute)")
	}
	started, _ := newPlatformEventsTestService(t, platformEventsConfig)
	options := PowerReportOptions(started)
	reportsPath := filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName)
	auxPayload := json.RawMessage(`{"pad":"` + strings.Repeat("x", 4400) + `"}`)
	options.SampleInterval = time.Millisecond
	options.FlushInterval = 100 * time.Millisecond
	options.FallbackInterval = time.Millisecond
	// DraftBudgetBytes deliberately stays zero -> shipped default 32 MiB.
	options.AuxiliarySnapshot = func() powerreport.AuxiliaryMemorySnapshot {
		return powerreport.AuxiliaryMemorySnapshot{
			Provider: "r3.7d.equivalent", Generation: "r3-7d-generation",
			ObservedAt: time.Now(), Completeness: powerreport.DiagnosticComplete, Data: auxPayload,
		}
	}
	options.ValidateAuxiliarySnapshot = func(powerreport.AuxiliaryMemorySnapshot) bool { return true }
	options.ProfileCallback = func(string) {}
	options.LogCallback = nil
	require.NotNil(t, options.OnDraftBudgetSealed)
	originalCallback := options.OnDraftBudgetSealed
	var seals atomic.Int64
	options.OnDraftBudgetSealed = func(reportPath string) {
		originalCallback(reportPath)
		number := seals.Add(1)
		total, count := d21r3PowerDirStats(reportsPath)
		if number <= 8 || number%8 == 0 {
			t.Logf("D21R3_7D_SEAL n=%d dirTotal=%d dirCount=%d", number, total, count)
		}
	}
	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(options))
	t.Cleanup(func() { _ = manager.Close() })
	require.Eventually(t, func() bool { return seals.Load() >= 8 }, 5*time.Minute, 50*time.Millisecond,
		"the compressed default-budget 7d-equivalent run did not reach 8 seals")
	require.NoError(t, manager.Close())
	finalTotal, finalCount := d21r3PowerDirStats(reportsPath)
	entries, err := os.ReadDir(reportsPath)
	require.NoError(t, err)
	var maxArchive int64
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		archivePath := filepath.Join(reportsPath, entry.Name())
		_, markerErr := os.Stat(filepath.Join(archivePath, "report.complete"))
		require.NoError(t, markerErr)
		if size := reportPathSize(archivePath); size > maxArchive {
			maxArchive = size
		}
	}
	require.Greater(t, seals.Load(), int64(finalCount)-1, "runtime retention must have removed older segments")
	require.LessOrEqual(t, finalTotal, int64(64<<20)+maxArchive)
	require.Less(t, maxArchive, int64(64<<20))
	t.Logf("D21R3_7D_DEFAULT seals=%d finalCount=%d finalTotal=%d maxArchive=%d defaultBudgetBytes=%d",
		seals.Load(), finalCount, finalTotal, maxArchive, 32<<20)
	if directory := os.Getenv("D21R3_7D_ARTIFACT_DIR"); directory != "" {
		require.NoError(t, os.MkdirAll(directory, 0o777))
		d21r3CopyTree(t, reportsPath, filepath.Join(directory, "seven-day-run"))
	}
}
