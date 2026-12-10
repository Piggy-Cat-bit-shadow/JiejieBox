package powerreport

import (
	"encoding/json"
	"runtime/metrics"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// The v1/v2 contract: one snapshot feeds both shapes, and the v2 shape must distinguish a
// measured zero from a metric this build does not publish.
func TestMemorySnapshotFeedsBothShapes(t *testing.T) {
	recorder := NewRecorder(Options{})
	snapshot := recorder.readMemorySnapshot(time.Now())

	require.NotEmpty(t, snapshot.SampleID)
	require.GreaterOrEqual(t, snapshot.SkewMS, int64(0))
	require.Equal(t, memoryStatusOK, snapshot.GoStatus,
		"this toolchain publishes every metric in memoryMetricNames; a partial status here means a name drifted")
	require.NotNil(t, snapshot.Go)
	require.NotNil(t, snapshot.Go.Total)
	require.NotNil(t, snapshot.Go.Live)
	require.NotNil(t, snapshot.Go.Objects)
	require.NotNil(t, snapshot.Go.Released,
		"released is a real class and may legitimately read 0; it must still be present")

	// The legacy v1 fields are populated from this same snapshot, not re-read later.
	require.Equal(t, *snapshot.Go.Total, snapshot.legacyGoTotal())
	require.Equal(t, *snapshot.Go.Live, snapshot.legacyGoLive())
	if snapshot.Process != nil && snapshot.Process.Footprint != nil {
		require.Equal(t, *snapshot.Process.Footprint, snapshot.legacyFootprint())
	}
}

// A metric name this Go version does not publish must be absent and named, never written as 0.
func TestMetricReadDistinguishesZeroFromMissing(t *testing.T) {
	var missing metrics.Sample
	value, ok := readMetricUint(missing)
	require.False(t, ok)
	require.Nil(t, value)

	// A real metric read proves the positive branch. The value itself is irrelevant; what is
	// proven is that a published metric returns a non-nil pointer, including when the value is 0.
	samples := []metrics.Sample{{Name: "/sched/goroutines:goroutines"}}
	metrics.Read(samples)
	value, ok = readMetricUint(samples[0])
	require.True(t, ok)
	require.NotNil(t, value)
}

// The v2 JSON must keep a measured zero visible. omitempty on a pointer drops the key when the
// pointer is nil, which is the correct "not measured" shape; a non-nil pointer to 0 must be kept.
func TestMeasuredZeroIsWritten(t *testing.T) {
	zero := uint64(0)
	snapshot := &memorySnapshotV2{
		SampleID:      "s1",
		GoStatus:      memoryStatusOK,
		ProcessStatus: memoryStatusOK,
		Go:            &goMemoryV2{Released: &zero},
		Process:       &processMemoryV2{Footprint: &zero},
	}
	content, err := json.Marshal(snapshot)
	require.NoError(t, err)
	require.Contains(t, string(content), `"released":0`)
	require.Contains(t, string(content), `"footprint":0`)

	empty := &memorySnapshotV2{SampleID: "s2", GoStatus: memoryStatusPartial, ProcessStatus: memoryStatusUnavailable}
	content, err = json.Marshal(empty)
	require.NoError(t, err)
	require.NotContains(t, string(content), `"released"`)
	require.NotContains(t, string(content), `"footprint"`)
}

// The metric list is the schema: a duplicate or an empty name would make two fields read the
// same value or fail at metrics.Read.
func TestMemoryMetricNamesAreUnique(t *testing.T) {
	seen := make(map[string]int, metricCount)
	for index, name := range memoryMetricNames {
		require.NotEmpty(t, name, "metric index %d", index)
		previous, duplicated := seen[name]
		require.False(t, duplicated, "metric %q appears at %d and %d", name, previous, index)
		seen[name] = index
	}
	samples := newMemoryMetrics()
	require.Len(t, samples, metricCount)
	for index, sample := range samples {
		require.Equal(t, memoryMetricNames[index], sample.Name)
	}
}
