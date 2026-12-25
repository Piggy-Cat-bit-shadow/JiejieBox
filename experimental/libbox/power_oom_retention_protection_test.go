package libbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"

	"github.com/stretchr/testify/require"
)

func d21r2WriteSizedReport(t *testing.T, path string, size int64, modTime time.Time) {
	t.Helper()
	require.NoError(t, os.MkdirAll(path, 0o777))
	filePath := filepath.Join(path, "payload.bin")
	require.NoError(t, os.WriteFile(filePath, nil, 0o666))
	require.NoError(t, os.Truncate(filePath, size))
	require.NoError(t, os.Chtimes(path, modTime, modTime))
}

// D21-R2: PowerReportOptions -> pruneReports must not remove the newest (or only) power report
// just because one long recording exceeds the soft 64 MiB directory budget. The real options
// builder is called; an older report is still removed by the size loop as the positive control.
func TestPowerReportOptionsPruneKeepsNewestOversizedReport(t *testing.T) {
	started, _ := newPlatformEventsTestService(t, platformEventsConfig)
	reportsPath := filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName)
	now := time.Now()
	oldPath := filepath.Join(reportsPath, "2026-01-02T03-04-05")
	newestPath := filepath.Join(reportsPath, "2026-01-02T04-04-05")
	d21r2WriteSizedReport(t, oldPath, 2<<20, now.Add(-3*time.Hour))
	d21r2WriteSizedReport(t, newestPath, 65<<20, now.Add(-2*time.Hour))
	require.Equal(t, newestPath, newestReportPath(reportsPath))

	_ = PowerReportOptions(started)

	info, err := os.Stat(filepath.Join(newestPath, "payload.bin"))
	require.NoError(t, err, "the newest oversized power report must survive PowerReportOptions pruning")
	require.EqualValues(t, 65<<20, info.Size())
	_, err = os.Stat(oldPath)
	require.True(t, os.IsNotExist(err), "the older power report must still be pruned by the size bound")
}

// D21-R2 positive control: ordinary expired power reports are still removed through the same
// real PowerReportOptions path; only the newest archive is protected.
func TestPowerReportOptionsPrunesExpiredPowerReport(t *testing.T) {
	started, _ := newPlatformEventsTestService(t, platformEventsConfig)
	reportsPath := filepath.Join(sWorkingPath, powerreport.ReportsDirectoryName)
	now := time.Now()
	expiredPath := filepath.Join(reportsPath, "2026-01-02T03-04-05")
	newestPath := filepath.Join(reportsPath, "2026-01-02T04-04-05")
	d21r2WriteSizedReport(t, expiredPath, 16, now.Add(-31*24*time.Hour))
	d21r2WriteSizedReport(t, newestPath, 16, now.Add(-time.Hour))

	_ = PowerReportOptions(started)

	_, err := os.Stat(expiredPath)
	require.True(t, os.IsNotExist(err), "an expired power report must still be removed")
	_, err = os.Stat(newestPath)
	require.NoError(t, err, "the newest power report must stay")
}

// D21-R2: the shared pruneReports path with no keepPath is intentionally unchanged for report
// types that still call it that way: a directory over the soft size bound can still be removed.
// The protection for Power and OOM lives in their callers' explicit keepPath.
func TestPruneReportsWithoutKeepStillEnforcesTotalSize(t *testing.T) {
	dir := t.TempDir()
	now := time.Now()
	writeReportDir(t, dir, "only", now.Add(-time.Hour), 400)
	policy := testRetentionPolicy()
	policy.maxTotalBytes = 300
	pruneReportsWithPolicy(dir, "", now, policy)
	require.False(t, reportDirNames(t, dir)["only"], "empty keepPath keeps the old generic behavior")
}

// D21-R2: PromoteOOMDraftAt -> prune must keep the just-promoted OOM report even when retained
// heap dumps push it over the soft 64 MiB budget. The draft mtime is deliberately older than a
// pre-existing archive: protection must not rely on "newest by mtime". The old report is still
// removed, and the promoted report's bytes are untouched.
func d21r2MakeOversizedOOMDraft(t *testing.T, workingPath string, now time.Time) (olderPath, draftPath string) {
	t.Helper()
	reportsPath := filepath.Join(workingPath, oomkiller.ReportsDirectoryName)
	olderPath = filepath.Join(reportsPath, "2026-01-02T03-04-05")
	d21r2WriteSizedReport(t, olderPath, 2<<20, now.Add(-time.Hour))

	draftPath = filepath.Join(workingPath, oomkiller.DraftDirectoryName)
	require.NoError(t, os.MkdirAll(draftPath, 0o777))
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, "events.jsonl"), []byte("{\"t\":\"pressure\"}\n"), 0o666))
	metadata, err := json.Marshal(map[string]string{
		"appVersion": sAppVersion, "appMarketingVersion": sAppMarketingVersion,
	})
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(draftPath, "metadata.json"), metadata, 0o666))
	heapPath := filepath.Join(draftPath, "heap.pb")
	require.NoError(t, os.WriteFile(heapPath, nil, 0o666))
	require.NoError(t, os.Truncate(heapPath, 65<<20))
	// The just-promoted archive name follows this draft mtime; keep it older than the existing
	// archive so "newest by mtime" would not identify it.
	require.NoError(t, os.Chtimes(draftPath, now.Add(-3*time.Hour), now.Add(-3*time.Hour)))
	return olderPath, draftPath
}

func d21r2AssertOversizedOOMPromoted(t *testing.T, workingPath, olderPath, draftPath string) {
	t.Helper()
	reportsPath := filepath.Join(workingPath, oomkiller.ReportsDirectoryName)
	entries, err := os.ReadDir(reportsPath)
	require.NoError(t, err)
	require.Len(t, entries, 1, "only the just-promoted OOM report should remain")
	promotedPath := filepath.Join(reportsPath, entries[0].Name())
	info, err := os.Stat(filepath.Join(promotedPath, "heap.pb"))
	require.NoError(t, err, "the just-promoted oversized OOM report must survive the size prune")
	require.EqualValues(t, 65<<20, info.Size(), "the retained heap bytes must be untouched")
	_, err = os.Stat(olderPath)
	require.True(t, os.IsNotExist(err), "the older OOM report must still be removed")
	_, err = os.Stat(draftPath)
	require.True(t, os.IsNotExist(err), "promotion must consume the draft")
}

func TestPromoteOOMDraftAtKeepsJustPromotedOversizedReport(t *testing.T) {
	previousVersion, previousMarketing := sAppVersion, sAppMarketingVersion
	sAppVersion, sAppMarketingVersion = "r2-test-version", "r2-test-marketing"
	t.Cleanup(func() { sAppVersion, sAppMarketingVersion = previousVersion, previousMarketing })

	workingPath := t.TempDir()
	olderPath, draftPath := d21r2MakeOversizedOOMDraft(t, workingPath, time.Now())
	PromoteOOMDraftAt(workingPath)
	d21r2AssertOversizedOOMPromoted(t, workingPath, olderPath, draftPath)
}

// D21-R2: the sWorkingPath caller used at process boot has the same explicit just-promoted
// keepPath protection as PromoteOOMDraftAt.
func TestPromoteOOMDraftKeepsJustPromotedOversizedReport(t *testing.T) {
	previousVersion, previousMarketing := sAppVersion, sAppMarketingVersion
	sAppVersion, sAppMarketingVersion = "r2-test-version", "r2-test-marketing"
	previousWorking := sWorkingPath
	sWorkingPath = t.TempDir()
	t.Cleanup(func() {
		sAppVersion, sAppMarketingVersion = previousVersion, previousMarketing
		sWorkingPath = previousWorking
	})

	olderPath, draftPath := d21r2MakeOversizedOOMDraft(t, sWorkingPath, time.Now())
	PromoteOOMDraft()
	d21r2AssertOversizedOOMPromoted(t, sWorkingPath, olderPath, draftPath)
}
