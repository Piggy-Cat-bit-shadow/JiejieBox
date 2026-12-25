package libbox

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

const r4OOMConfig = `{"log":{"level":"error"},"services":[{"type":"oom-killer","memory_limit":"100m"}]}`

func TestR4PowerReportMemoryPressureMapsTheExistingBand(t *testing.T) {
	require.Equal(t, powerreport.MemoryPressureNormal, mapPowerReportMemoryPressure(tun.MemoryPressureNone))
	require.Equal(t, powerreport.MemoryPressureWarning, mapPowerReportMemoryPressure(tun.MemoryPressureWarning))
	require.Equal(t, powerreport.MemoryPressureCritical, mapPowerReportMemoryPressure(tun.MemoryPressureCritical))
	require.Equal(t, powerreport.MemoryPressureUnknown, mapPowerReportMemoryPressure(tun.MemoryPressure(99)))
}

// R4: PowerReportOptions wires the live existing OOM/Guard pressure band, not a copied state. With
// a real oom-killer service in the StartedService instance context the callback resolves it.
func TestR4PowerReportOptionsProvidesLivePressureCallback(t *testing.T) {
	started, _ := newPlatformEventsTestService(t, r4OOMConfig)
	require.NotNil(t, started.Instance())
	options := PowerReportOptions(started)
	require.NotNil(t, options.MemoryPressure)
	require.NotEqual(t, powerreport.MemoryPressureUnknown, options.MemoryPressure(),
		"the live oom-killer service must resolve to its current band")
	require.Contains(t, []powerreport.MemoryPressure{
		powerreport.MemoryPressureNormal, powerreport.MemoryPressureWarning, powerreport.MemoryPressureCritical,
	}, options.MemoryPressure())
}

func r4PowerArchiveDirs(t *testing.T, root string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(root, powerreport.ReportsDirectoryName))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	var paths []string
	for _, entry := range entries {
		if entry.IsDir() {
			paths = append(paths, filepath.Join(root, powerreport.ReportsDirectoryName, entry.Name()))
		}
	}
	return paths
}

func r4PowerArchiveSkip(t *testing.T, archivePath string) (bool, string) {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(archivePath, "metadata.json"))
	require.NoError(t, err)
	var document struct {
		SamplingStats struct {
			ProfilePayloadSkipped    bool   `json:"profilePayloadSkipped"`
			ProfilePayloadSkipReason string `json:"profilePayloadSkipReason"`
			DraftBudgetReached       bool   `json:"draftBudgetReached"`
		} `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(raw, &document))
	require.True(t, document.SamplingStats.DraftBudgetReached)
	return document.SamplingStats.ProfilePayloadSkipped, document.SamplingStats.ProfilePayloadSkipReason
}

func r4PowerPBOrMissing(t *testing.T, archivePath string) map[string]bool {
	t.Helper()
	entries, err := os.ReadDir(archivePath)
	require.NoError(t, err)
	present := make(map[string]bool)
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".pb") {
			present[entry.Name()] = true
		}
	}
	return present
}

// R4: the real PowerReportOptions ProfileCallback writes six pprof files. A Critical band must
// suppress that whole bundle on every automatic budget seal; the archives stay complete and
// Manager keeps continuing. After pressure returns to Normal the next automatic seal writes the
// six profiles again. This uses the real libbox callback, real recorder worker/budget/Manager.
func TestR4PowerReportCriticalPressureSkipsSixProfileBundle(t *testing.T) {
	started, _ := newPlatformEventsTestService(t, platformEventsConfig)
	options := PowerReportOptions(started)
	var pressure atomic.Uint32
	pressure.Store(uint32(powerreport.MemoryPressureCritical))
	options.MemoryPressure = func() powerreport.MemoryPressure { return powerreport.MemoryPressure(pressure.Load()) }
	options.SampleInterval = time.Millisecond
	options.FlushInterval = 5 * time.Millisecond
	options.FallbackInterval = time.Millisecond
	options.DraftBudgetBytes = 16 << 10
	options.AuxiliarySnapshot = nil
	options.ValidateAuxiliarySnapshot = nil
	options.LogCallback = nil
	// ProfileCallback stays the real six-file writer from PowerReportOptions.

	manager := powerreport.NewManager()
	require.NoError(t, manager.Start(options))
	t.Cleanup(func() { _ = manager.Close() })

	require.Eventually(t, func() bool { return len(r4PowerArchiveDirs(t, sWorkingPath)) >= 2 }, 20*time.Second, 5*time.Millisecond,
		"the low-budget recorder did not automatically seal enough segments")
	criticalArchives := r4PowerArchiveDirs(t, sWorkingPath)
	for _, archivePath := range criticalArchives {
		skipped, reason := r4PowerArchiveSkip(t, archivePath)
		require.True(t, skipped, "automatic seal under Critical must record the skipped profile payload")
		require.Equal(t, "memory-pressure-critical", reason)
		require.Empty(t, r4PowerPBOrMissing(t, archivePath), "no six-profile bundle or CPU profile may be written at Critical")
		_, markerErr := os.Stat(filepath.Join(archivePath, "report.complete"))
		require.NoError(t, markerErr, "degraded diagnostics must leave a complete readable archive")
	}

	before := make(map[string]bool, len(criticalArchives))
	for _, archivePath := range criticalArchives {
		before[filepath.Base(archivePath)] = true
	}
	pressure.Store(uint32(powerreport.MemoryPressureNormal))
	var recovered string
	require.Eventually(t, func() bool {
		for _, archivePath := range r4PowerArchiveDirs(t, sWorkingPath) {
			if before[filepath.Base(archivePath)] {
				continue
			}
			if skipped, _ := r4PowerArchiveSkip(t, archivePath); !skipped {
				recovered = archivePath
				return true
			}
		}
		return false
	}, 30*time.Second, 10*time.Millisecond, "after pressure recovery an automatic seal must write the profile bundle again")
	profiles := r4PowerPBOrMissing(t, recovered)
	for _, name := range []string{"allocs", "block", "goroutine", "heap", "mutex", "threadcreate"} {
		require.True(t, profiles[name+".pb"], "recovered seal must contain the real six-profile file %s", name)
	}
	require.NoError(t, manager.Close())
}
