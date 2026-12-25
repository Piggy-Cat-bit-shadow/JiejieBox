package powerreport

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestHeapProfileStatusDistinguishesDisabledEmptyFailedAndValid(t *testing.T) {
	now := time.Unix(1700000000, 123456789)
	disabled := collectHeapProfileStatus(now, 0, true, func() (int, error) {
		t.Fatal("disabled sampling must not query the profiler")
		return 0, nil
	})
	require.False(t, disabled.SamplingEnabled)
	require.False(t, disabled.Available)
	require.False(t, disabled.ValidSamples)
	require.Nil(t, disabled.SampleRecords)
	require.Contains(t, disabled.FailureReason, "MemProfileRate=0")
	require.True(t, disabled.ExternalProfileWriterConfigured)
	require.Equal(t, "since-process-start", disabled.SamplingWindow)
	require.Equal(t, "2023-11-14T22:13:20.123456789Z", disabled.ObservedAt)

	empty := collectHeapProfileStatus(now, 512*1024, false, func() (int, error) { return 0, nil })
	require.True(t, empty.SamplingEnabled)
	require.True(t, empty.Available)
	require.NotNil(t, empty.SampleRecords)
	require.Zero(t, *empty.SampleRecords)
	require.False(t, empty.ValidSamples)
	require.Contains(t, empty.FailureReason, "no sampled records")

	failed := collectHeapProfileStatus(now, 512*1024, false, func() (int, error) {
		return 0, errors.New("profile reader unavailable")
	})
	require.True(t, failed.SamplingEnabled)
	require.False(t, failed.Available)
	require.False(t, failed.ValidSamples)
	require.Nil(t, failed.SampleRecords)
	require.Contains(t, failed.FailureReason, "query failed")
	require.Contains(t, failed.FailureReason, "profile reader unavailable")

	valid := collectHeapProfileStatus(now, 512*1024, false, func() (int, error) { return 7, nil })
	require.True(t, valid.Available)
	require.True(t, valid.ValidSamples)
	require.NotNil(t, valid.SampleRecords)
	require.Equal(t, 7, *valid.SampleRecords)
	require.Empty(t, valid.FailureReason)
}

func TestCompletedArchiveRecordsActualRuntimeHeapSamplingStatus(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour, FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	require.NoError(t, recorder.Close())
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	raw, err := os.ReadFile(filepath.Join(basePath, ReportsDirectoryName, archives[0].Name(), metadataFileName))
	require.NoError(t, err)
	var document struct {
		MemoryDiagnostics memoryDiagnosticsMetadata `json:"memoryDiagnostics"`
	}
	require.NoError(t, json.Unmarshal(raw, &document))
	status := document.MemoryDiagnostics.HeapProfileStatus
	require.NotNil(t, status)
	require.Equal(t, "runtime.MemProfile", status.Source)
	require.Equal(t, "since-process-start", status.SamplingWindow)
	require.NotEmpty(t, status.ObservedAt)
	require.Equal(t, runtime.MemProfileRate, status.SamplingRateBytes,
		"the status must read the actual runtime setting, not a build tag or file name")
	require.Equal(t, runtime.MemProfileRate > 0, status.SamplingEnabled)
	require.False(t, status.ExternalProfileWriterConfigured)
	if runtime.MemProfileRate > 0 {
		require.True(t, status.Available)
		require.NotNil(t, status.SampleRecords)
		require.Positive(t, *status.SampleRecords, "this test process has sampled allocations")
		require.True(t, status.ValidSamples)
		require.Empty(t, status.FailureReason)
	} else {
		require.False(t, status.Available)
		require.False(t, status.ValidSamples)
		require.NotEmpty(t, status.FailureReason)
	}
}

func TestReportStartRecordsDeclaredLifecycleClassification(t *testing.T) {
	for _, scenario := range []struct {
		classification string
		want           string
	}{
		{StartClassificationColdServiceStart, StartClassificationColdServiceStart},
		{StartClassificationMidSession, StartClassificationMidSession},
		{"", StartClassificationUnspecified},
		{"made-up", StartClassificationUnspecified},
	} {
		t.Run(scenario.want+"-"+scenario.classification, func(t *testing.T) {
			basePath := t.TempDir()
			recorder := NewRecorder(Options{
				BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour,
				FallbackInterval: time.Hour, StartClassification: scenario.classification,
			})
			require.NoError(t, recorder.Start())
			require.NoError(t, recorder.Close())
			archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
			require.NoError(t, err)
			require.Len(t, archives, 1)
			events := readJSONLines[eventRecord](t,
				filepath.Join(basePath, ReportsDirectoryName, archives[0].Name(), eventsFileName))
			var found bool
			for _, event := range events {
				if event.Diagnostic == nil || event.Diagnostic.Checkpoint != "report-start" {
					continue
				}
				found = true
				require.Equal(t, scenario.want, event.Diagnostic.StartClassification)
			}
			require.True(t, found)
		})
	}
}

func TestExternalProfileWriterIsRecordedAsConfigurationOnly(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath: basePath, SampleInterval: time.Hour, FlushInterval: time.Hour,
		FallbackInterval: time.Hour, ProfileCallback: func(string) {},
	})
	require.NoError(t, recorder.Start())
	require.NoError(t, recorder.Close())
	archives, err := os.ReadDir(filepath.Join(basePath, ReportsDirectoryName))
	require.NoError(t, err)
	require.Len(t, archives, 1)
	raw, err := os.ReadFile(filepath.Join(basePath, ReportsDirectoryName, archives[0].Name(), metadataFileName))
	require.NoError(t, err)
	var document struct {
		MemoryDiagnostics memoryDiagnosticsMetadata `json:"memoryDiagnostics"`
	}
	require.NoError(t, json.Unmarshal(raw, &document))
	status := document.MemoryDiagnostics.HeapProfileStatus
	require.NotNil(t, status)
	require.True(t, status.ExternalProfileWriterConfigured)
	require.False(t, strings.Contains(strings.ToLower(status.Source), ".pb"),
		"the recorder reports runtime sampling, not proof of an exported file")
}
