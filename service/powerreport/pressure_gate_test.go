package powerreport

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func r4ArchiveDirs(t *testing.T, basePath string) []string {
	t.Helper()
	entries, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	if os.IsNotExist(err) {
		return nil
	}
	require.NoError(t, err)
	paths := make([]string, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() {
			paths = append(paths, filepath.Join(basePath, ReportsDirectoryName, entry.Name()))
		}
	}
	return paths
}

func r4ArchiveStats(t *testing.T, archivePath string) samplingStats {
	t.Helper()
	raw, err := os.ReadFile(filepath.Join(archivePath, metadataFileName))
	require.NoError(t, err)
	var document struct {
		SamplingStats samplingStats `json:"samplingStats"`
	}
	require.NoError(t, json.Unmarshal(raw, &document))
	return document.SamplingStats
}

func r4ArchiveProfileFiles(t *testing.T, archivePath string) []string {
	t.Helper()
	entries, err := os.ReadDir(archivePath)
	require.NoError(t, err)
	var profiles []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.HasSuffix(entry.Name(), ".pb") {
			profiles = append(profiles, entry.Name())
		}
	}
	return profiles
}

// R4: a Critical pressure band suppresses an otherwise-eligible CPU profile opportunity at the
// request gate, records the reason, and consumes neither the candidate list nor the interval. The
// pre-existing burst and quota gates still win before the pressure gate (no pressure reason is
// recorded when they reject first). After pressure returns to Normal the next opportunity runs.
func TestR4CriticalPressureSuppressesEligibleProfileRequest(t *testing.T) {
	var pressure atomic.Uint32
	pressure.Store(uint32(MemoryPressureCritical))
	recorder := NewRecorder(Options{MemoryPressure: func() MemoryPressure { return MemoryPressure(pressure.Load()) }})
	now := time.Now()
	recorder.lastProfileAt = now.Add(-time.Hour) // quota/cadence available
	recorder.burstUntil = now.Add(-time.Minute)  // a burst already ended
	// The old gates still reject before pressure: an active burst records no pressure reason.
	recorder.burstUntil = now.Add(time.Minute)
	recorder.access.Lock()
	require.Nil(t, recorder.requestProfileLocked(now, 1000))
	require.Empty(t, recorder.profileSkips, "a burst rejection must not be re-labelled as pressure")
	recorder.burstUntil = time.Time{}
	recorder.burstUntil = now.Add(-time.Minute)

	// A full candidate list with a lower rate is rejected by the quota gate before pressure.
	recorder.profiles = []profileEntry{{rate: 5000, path: "a"}, {rate: 4000, path: "b"}, {rate: 3000, path: "c"}}
	require.Nil(t, recorder.requestProfileLocked(now, 100))
	require.Empty(t, recorder.profileSkips, "a quota rejection must not be re-labelled as pressure")
	recorder.profiles = nil

	require.Nil(t, recorder.requestProfileLocked(now, 1000), "Critical pressure must skip a would-otherwise-start CPU profile")
	require.EqualValues(t, 1, recorder.profileSkips[profileSkipReasonMemoryPressureCritical])
	require.Empty(t, recorder.profiles, "the skipped request must not reserve a candidate slot")
	require.True(t, recorder.lastProfileAt.Equal(now.Add(-time.Hour)), "the skipped request must not consume the interval")
	recorder.access.Unlock()

	pressure.Store(uint32(MemoryPressureNormal))
	recorder.access.Lock()
	request := recorder.requestProfileLocked(time.Now(), 1000)
	recorder.access.Unlock()
	require.NotNil(t, request, "a later opportunity after pressure recovery must still be eligible")
	require.Equal(t, 1000.0, request.rate)
}

// R4: pressure can rise after a request was built and before pprof starts. startProfile rechecks at
// the actual start point, leaves no file/profile/timer, records the reason and lets a later normal
// request start for real.
func TestR4PressureRaisedAfterRequestRechecksAtActualStart(t *testing.T) {
	var pressure atomic.Uint32
	pressure.Store(uint32(MemoryPressureNormal))
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:       basePath,
		MemoryPressure: func() MemoryPressure { return MemoryPressure(pressure.Load()) },
	})
	require.NoError(t, os.MkdirAll(recorder.draftPath, 0o777))
	recorder.access.Lock()
	request := recorder.requestProfileLocked(time.Now(), 1000)
	recorder.access.Unlock()
	require.NotNil(t, request)

	pressure.Store(uint32(MemoryPressureCritical))
	recorder.startProfile(request)

	recorder.access.Lock()
	require.Nil(t, recorder.profileFile, "no CPU profile may be running after the start-point recheck")
	require.Empty(t, recorder.profiles, "a skipped start must not reserve a candidate")
	require.True(t, recorder.lastProfileAt.IsZero(), "a skipped start must not consume the interval")
	require.EqualValues(t, 1, recorder.profileSkips[profileSkipReasonMemoryPressureCritical])
	recorder.access.Unlock()
	_, err := os.Stat(request.writePath)
	require.True(t, os.IsNotExist(err), "the skipped start must remove its candidate file")

	pressure.Store(uint32(MemoryPressureNormal))
	recorder.access.Lock()
	request = recorder.requestProfileLocked(time.Now(), 1000)
	recorder.access.Unlock()
	require.NotNil(t, request)
	recorder.startProfile(request)
	recorder.access.Lock()
	require.NotNil(t, recorder.profileFile, "Normal pressure after recovery must allow the actual CPU profile")
	require.Len(t, recorder.profiles, 1)
	recorder.access.Unlock()
	recorder.stopProfile()
	recorder.access.Lock()
	require.Nil(t, recorder.profileFile)
	recorder.access.Unlock()
}

// R4: a Critical band makes the automatic draft-budget seal skip the profile payload (here a
// would-be six-file callback), records the reason in metadata, still writes a complete readable
// archive/continuation, and keeps Manager continuing. After pressure recovers a later automatic
// seal writes the payload again.
func TestR4CriticalPressureSkipsAutomaticSealProfilesAndRecovers(t *testing.T) {
	basePath := t.TempDir()
	var pressure atomic.Uint32
	pressure.Store(uint32(MemoryPressureCritical))
	var profileWrites atomic.Int64
	manager := NewManager()
	require.NoError(t, manager.Start(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Millisecond,
		FlushInterval:    5 * time.Millisecond,
		FallbackInterval: time.Millisecond,
		DraftBudgetBytes: 12 << 10,
		MemoryPressure:   func() MemoryPressure { return MemoryPressure(pressure.Load()) },
		ProfileCallback:  func(string) { profileWrites.Add(1) },
	}))
	t.Cleanup(func() { _ = manager.Close() })

	require.Eventually(t, func() bool { return len(r4ArchiveDirs(t, basePath)) >= 2 }, 20*time.Second, 5*time.Millisecond,
		"the low-budget recorder did not automatically seal enough segments")
	criticalArchives := r4ArchiveDirs(t, basePath)
	require.Zero(t, profileWrites.Load(), "automatic seals at Critical must not invoke the profile writer")
	for _, archivePath := range criticalArchives {
		stats := r4ArchiveStats(t, archivePath)
		require.True(t, stats.DraftBudgetReached)
		require.True(t, stats.ProfilePayloadSkipped, "automatic seal must record that the payload was skipped")
		require.Equal(t, profileSkipReasonMemoryPressureCritical, stats.ProfilePayloadSkipReason)
		require.Zero(t, stats.RecordsDropped)
		_, markerErr := os.Stat(filepath.Join(archivePath, completionMarkerFileName))
		require.NoError(t, markerErr, "a degraded diagnostic payload must not lose the complete archive")
		require.Empty(t, r4ArchiveProfileFiles(t, archivePath), "no CPU/pprof file may be written at Critical")
		readJSONLines[eventRecord](t, filepath.Join(archivePath, eventsFileName))
	}

	beforeRecovery := make(map[string]bool, len(criticalArchives))
	for _, archivePath := range criticalArchives {
		beforeRecovery[filepath.Base(archivePath)] = true
	}
	pressure.Store(uint32(MemoryPressureNormal))
	var recoveredArchive string
	require.Eventually(t, func() bool {
		for _, archivePath := range r4ArchiveDirs(t, basePath) {
			if beforeRecovery[filepath.Base(archivePath)] {
				continue
			}
			if stats := r4ArchiveStats(t, archivePath); !stats.ProfilePayloadSkipped && stats.DraftBudgetReached {
				recoveredArchive = archivePath
				return true
			}
		}
		return false
	}, 20*time.Second, 5*time.Millisecond, "after pressure recovery an automatic seal must write the profile payload again")
	require.NotEmpty(t, recoveredArchive)
	require.NotZero(t, profileWrites.Load(), "the recovered automatic seal must invoke the profile writer")
	require.False(t, r4ArchiveStats(t, recoveredArchive).ProfilePayloadSkipped)
	require.NoError(t, manager.Close())
}

// R4: the manual Close/export path is not degraded by the automatic-seal gate: under the same
// Critical pressure an explicit Close still calls the full profile writer (six files in libbox)
// and records no skip.
func TestR4ExplicitCloseKeepsFullProfilesUnderCriticalPressure(t *testing.T) {
	basePath := t.TempDir()
	var profileWrites atomic.Int64
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
		MemoryPressure:   func() MemoryPressure { return MemoryPressureCritical },
		ProfileCallback: func(path string) {
			profileWrites.Add(1)
			for index := range 6 {
				require.NoError(t, os.WriteFile(filepath.Join(path, fmt.Sprintf("manual-%d.pb", index)), []byte("profile"), 0o666))
			}
		},
	})
	require.NoError(t, recorder.Start())
	require.NoError(t, recorder.Close())
	require.EqualValues(t, 1, profileWrites.Load(), "explicit Close must keep the full manual profile writer")
	archives := r4ArchiveDirs(t, basePath)
	require.Len(t, archives, 1)
	require.Len(t, r4ArchiveProfileFiles(t, archives[0]), 6)
	stats := r4ArchiveStats(t, archives[0])
	require.False(t, stats.ProfilePayloadSkipped, "explicit Close is not the automatic seal path")
	require.Empty(t, stats.ProfilePayloadSkipReason)
	_, markerErr := os.Stat(filepath.Join(archives[0], completionMarkerFileName))
	require.NoError(t, markerErr)
}
