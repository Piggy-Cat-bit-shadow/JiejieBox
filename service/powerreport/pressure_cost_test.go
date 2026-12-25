package powerreport

import (
	"sync/atomic"
	"testing"
	"time"
)

// R4 pressure-gate cost probe, deliberately small (same testing.Benchmark style as the D21-R
// cost_bench_test.go): it measures the admission gate itself, not the heavy profile work the gate
// avoids. "off" is no pressure callback (legacy), "normal"/"critical" are the existing band.
func benchmarkR4PressureGate(b *testing.B, pressure func() MemoryPressure) {
	b.Helper()
	recorder := NewRecorder(Options{MemoryPressure: pressure})
	now := time.Now()
	recorder.lastProfileAt = now.Add(-time.Hour) // otherwise eligible
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		recorder.access.Lock()
		request := recorder.requestProfileLocked(now, 1000)
		recorder.access.Unlock()
		_ = request
	}
}

func BenchmarkR4PressureGateOff(b *testing.B) {
	benchmarkR4PressureGate(b, nil)
}

func BenchmarkR4PressureGateNormal(b *testing.B) {
	benchmarkR4PressureGate(b, func() MemoryPressure { return MemoryPressureNormal })
}

func BenchmarkR4PressureGateCritical(b *testing.B) {
	benchmarkR4PressureGate(b, func() MemoryPressure { return MemoryPressureCritical })
}

// The Critical gate path must not allocate per eligible profile opportunity; the legacy path
// already allocates its candidate request. This is the extra-cost bound for the guard branch.
func TestR4PressureGateCriticalPathHasNoAllocation(t *testing.T) {
	var pressure atomic.Uint32
	pressure.Store(uint32(MemoryPressureCritical))
	recorder := NewRecorder(Options{MemoryPressure: func() MemoryPressure { return MemoryPressure(pressure.Load()) }})
	recorder.lastProfileAt = time.Now().Add(-time.Hour)
	now := time.Now()
	allocs := testing.AllocsPerRun(1000, func() {
		recorder.access.Lock()
		request := recorder.requestProfileLocked(now, 1000)
		recorder.access.Unlock()
		if request != nil {
			panic("critical pressure allowed a profile request")
		}
	})
	if allocs != 0 {
		t.Fatalf("Critical pressure gate allocated %.1f objects per request, want 0", allocs)
	}
}
