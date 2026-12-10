package powerreport

import (
	"encoding/json"
	"testing"
	"time"
)

// The sampling cost is the number that decides whether this collector can ship enabled by default.
// These benchmarks measure the work a single sample adds, not the report's disk size.
func BenchmarkReadMemorySnapshot(b *testing.B) {
	recorder := NewRecorder(Options{})
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		_ = recorder.readMemorySnapshot(time.Now())
	}
}

func BenchmarkSampleLocked(b *testing.B) {
	recorder := NewRecorder(Options{
		BasePath:         b.TempDir(),
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	if err := recorder.Start(); err != nil {
		b.Fatal(err)
	}
	defer recorder.Close()
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		recorder.access.Lock()
		_ = recorder.sampleLocked(time.Now())
		recorder.access.Unlock()
	}
}

// RowBytes is the on-disk size one timeline row adds. It is reported as a metric rather than
// inferred from the struct, because JSON is what the report actually stores.
func BenchmarkTimelineRowBytes(b *testing.B) {
	recorder := NewRecorder(Options{})
	recorder.access.Lock()
	_ = recorder.sampleLocked(time.Now())
	var row timelineRow
	if len(recorder.rows) > 0 {
		row = recorder.rows[len(recorder.rows)-1]
	}
	recorder.access.Unlock()
	content, err := json.Marshal(row)
	if err != nil {
		b.Fatal(err)
	}
	b.ResetTimer()
	for range b.N {
		_, _ = json.Marshal(row)
	}
	// ReportMetric is set AFTER the loop: ResetTimer clears custom metrics together with the
	// elapsed time and the allocation counters.
	b.ReportMetric(float64(len(content)), "bytes/row")
}
