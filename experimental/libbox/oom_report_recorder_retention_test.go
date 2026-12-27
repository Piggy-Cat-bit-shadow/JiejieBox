package libbox

import (
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/oomkiller"
)

// r245OOMOptions builds the production OOM recorder options with the reporter callbacks that
// need a live StartedService removed, and points them at a synthetic temp base.
func r245OOMOptions(basePath string) oomkiller.RecorderOptions {
	options := OOMRecorderOptions(nil)
	options.BasePath = basePath
	options.LogCallback = nil
	options.SnapshotCallback = nil
	options.LightSnapshotCallback = nil
	options.MetadataCallback = nil
	options.OwnerCallback = nil
	return options
}

func r245SeedArchives(t *testing.T, reports string, count int, first time.Time) {
	t.Helper()
	if err := os.MkdirAll(reports, 0o777); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < count; i++ {
		path := filepath.Join(reports, "old-"+time.Duration(i).String())
		if err := os.MkdirAll(path, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(path, "metadata.json"), []byte("{}"), 0o666); err != nil {
			t.Fatal(err)
		}
		at := first.Add(time.Duration(i) * time.Second)
		if err := os.Chtimes(path, at, at); err != nil {
			t.Fatal(err)
		}
	}
}

func r245DirCount(t *testing.T, reports string) int {
	t.Helper()
	entries, err := os.ReadDir(reports)
	if err != nil {
		t.Fatal(err)
	}
	count := 0
	for _, entry := range entries {
		if entry.IsDir() {
			count++
		}
	}
	return count
}

func r245DirNames(t *testing.T, reports string) map[string]struct{} {
	t.Helper()
	names := map[string]struct{}{}
	entries, err := os.ReadDir(reports)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			names[entry.Name()] = struct{}{}
		}
	}
	return names
}

func r245NewDir(t *testing.T, reports string, before map[string]struct{}) string {
	t.Helper()
	for name := range r245DirNames(t, reports) {
		if _, ok := before[name]; !ok {
			return name
		}
	}
	return ""
}

func r245SeedDraft(t *testing.T, basePath string, at time.Time) {
	t.Helper()
	draft := filepath.Join(basePath, oomkiller.DraftDirectoryName)
	if err := os.MkdirAll(draft, 0o777); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(draft, "events.jsonl"), []byte("{\"t\":\"pressure\"}\n"), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(draft, "metadata.json"), []byte(`{"appVersion":"r245-test","appMarketingVersion":"r245"}`), 0o666); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(draft, at, at); err != nil {
		t.Fatal(err)
	}
}

// assertR245Bound: pruneReports protects its keepPath from candidates, so the steady state is at
// most reportRetentionMaxCount eligible archives plus the one protected archive just produced.
func assertR245Bound(t *testing.T, what, reports, kept string) {
	t.Helper()
	count := r245DirCount(t, reports)
	t.Logf("R245 %s: 25 aged archives + 1 new archive -> %d dirs (kept=%s)", what, count, kept)
	if count > reportRetentionMaxCount+1 {
		t.Fatalf("%s archive count %d exceeds retention bound %d (+1 protected)", what, count, reportRetentionMaxCount)
	}
	if _, err := os.Stat(filepath.Join(reports, kept)); err != nil {
		t.Fatalf("%s: just-archived report was evicted: %v", what, err)
	}
}

func r245AppVersions(t *testing.T) {
	t.Helper()
	previousVersion, previousMarketing := sAppVersion, sAppMarketingVersion
	sAppVersion, sAppMarketingVersion = "r245-test", "r245"
	t.Cleanup(func() { sAppVersion, sAppMarketingVersion = previousVersion, previousMarketing })
}

// R2-45: manual WriteReport copies a new archive into oom_reports and the recorder must hand that
// exact archive to the shared retention policy. Before the hook the directory grew by one report
// per trigger forever (26 dirs with 25 seeded archives, where the bound is 20+1 protected).
func TestOOMReportManualWriteAppliesArchiveRetention(t *testing.T) {
	r245AppVersions(t)
	base := t.TempDir()
	reports := filepath.Join(base, oomkiller.ReportsDirectoryName)
	r245SeedArchives(t, reports, 25, time.Now().Add(-2*time.Hour))
	before := r245DirNames(t, reports)
	recorder := oomkiller.NewRecorder(r245OOMOptions(base))
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	if err := recorder.WriteReport(); err != nil {
		t.Fatal(err)
	}
	kept := r245NewDir(t, reports, before)
	if kept == "" {
		t.Fatal("manual WriteReport did not create an archive")
	}
	assertR245Bound(t, "manual WriteReport", reports, kept)
}

// R2-45: Recorder.Start promotes a stale draft itself. The draft's mtime names the archive, so an
// old draft produces an archive older than every existing one: it must still be the protected
// keepPath (not guessed from mtime) and the count must be bounded.
func TestOOMReportStartPromotionAppliesArchiveRetention(t *testing.T) {
	r245AppVersions(t)
	base := t.TempDir()
	reports := filepath.Join(base, oomkiller.ReportsDirectoryName)
	r245SeedArchives(t, reports, 25, time.Now().Add(-2*time.Hour))
	before := r245DirNames(t, reports)
	r245SeedDraft(t, base, time.Now().Add(-3*time.Hour))
	recorder := oomkiller.NewRecorder(r245OOMOptions(base))
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	kept := r245NewDir(t, reports, before)
	if kept == "" {
		t.Fatal("Start did not promote the stale draft")
	}
	assertR245Bound(t, "Start promotion", reports, kept)
}

// R2-45: Windows CommandServer switches the per-user working directory with Relocate, which
// promotes a draft in the new base. That archive must be retained-bounded too.
func TestOOMReportRelocatePromotionAppliesArchiveRetention(t *testing.T) {
	r245AppVersions(t)
	first := t.TempDir()
	second := t.TempDir()
	reports := filepath.Join(second, oomkiller.ReportsDirectoryName)
	r245SeedArchives(t, reports, 25, time.Now().Add(-2*time.Hour))
	before := r245DirNames(t, reports)
	r245SeedDraft(t, second, time.Now().Add(-3*time.Hour))
	recorder := oomkiller.NewRecorder(r245OOMOptions(first))
	recorder.Start()
	t.Cleanup(func() { _ = recorder.Close() })
	recorder.Relocate(second)
	kept := r245NewDir(t, reports, before)
	if kept == "" {
		t.Fatal("Relocate did not promote the stale draft")
	}
	assertR245Bound(t, "Relocate promotion", reports, kept)
}
