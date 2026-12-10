package powerreport

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type schemaTestMetadata struct {
	AppVersion string `json:"appVersion"`
	Source     string `json:"source"`
}

// The document is v2 and self-describing: the caller's metadata is preserved, the sampling plan is
// present and the stats are final only after Close.
func TestMetadataCarriesSchemaPlanAndStats(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		Metadata:         schemaTestMetadata{AppVersion: "0.1.60", Source: "NetworkExtension"},
		GateInterval:     time.Hour,
		SampleInterval:   time.Minute,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
		BurstInterval:    5 * time.Second,
		BurstDuration:    2 * time.Minute,
		BurstCooldown:    5 * time.Minute,
		BurstMaxPerHour:  12,
	})
	require.NoError(t, recorder.Start())
	require.NoError(t, recorder.Close())

	content, err := os.ReadFile(newestReportFile(t, basePath, metadataFileName))
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(content, &document))

	require.EqualValues(t, powerReportSchemaVersion, document["schemaVersion"])
	require.Equal(t, "0.1.60", document["appVersion"], "the caller's metadata must be preserved")
	require.Equal(t, "NetworkExtension", document["source"])

	plan, isPlan := document["samplingPlan"].(map[string]any)
	require.True(t, isPlan, "samplingPlan must be an object: %v", document["samplingPlan"])
	require.EqualValues(t, 60000, plan["regularIntervalMs"])
	require.EqualValues(t, 5000, plan["burstIntervalMs"])
	require.EqualValues(t, 120000, plan["burstDurationMs"])
	require.EqualValues(t, 300000, plan["burstCooldownMs"])
	require.EqualValues(t, 12, plan["burstMaxPerHour"])

	stats, isStats := document["samplingStats"].(map[string]any)
	require.True(t, isStats)
	require.EqualValues(t, 0, stats["burstsStarted"])
	require.EqualValues(t, 0, stats["burstsSuppressed"])
}

// A nil metadata object still produces a valid v2 document: the schema keys do not depend on the
// caller supplying one.
func TestMetadataWithoutCallerObjectIsStillV2(t *testing.T) {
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

	content, err := os.ReadFile(newestReportFile(t, basePath, metadataFileName))
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(content, &document))
	require.EqualValues(t, powerReportSchemaVersion, document["schemaVersion"])
	require.Contains(t, document, "samplingPlan")
	require.Contains(t, document, "samplingStats")
}

func newestReportFile(t *testing.T, basePath string, name string) string {
	t.Helper()
	reportsRoot := filepath.Join(basePath, ReportsDirectoryName)
	entries, err := os.ReadDir(reportsRoot)
	require.NoError(t, err)
	require.NotEmpty(t, entries)
	return filepath.Join(reportsRoot, entries[len(entries)-1].Name(), name)
}

type bigIntegerMetadata struct {
	Counter uint64 `json:"counter"`
}

// The caller's JSON is preserved as raw text: an integer above 2^53 must not be rounded by a trip
// through `any`.
func TestMetadataPreservesLargeIntegers(t *testing.T) {
	basePath := t.TempDir()
	recorder := NewRecorder(Options{
		BasePath:         basePath,
		Metadata:         bigIntegerMetadata{Counter: 9007199254740993},
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	require.NoError(t, recorder.Start())
	require.NoError(t, recorder.Close())

	content, err := os.ReadFile(newestReportFile(t, basePath, metadataFileName))
	require.NoError(t, err)
	require.Contains(t, string(content), `"counter":9007199254740993`)
}
