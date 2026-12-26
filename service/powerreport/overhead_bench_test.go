package powerreport

import (
	"testing"
	"time"
)

// These benchmarks isolate the work installed on a stream's Read/Write path while a
// Power Report recorder is live. With recording off, DefaultDialer leaves the connection
// unwrapped: there is no per-chunk closure, counter, clock read or atomic. The off arm
// executes the same loop with a real nil recorder variable and the same input.
func benchmarkTrafficHotPath(b *testing.B, enabled bool) {
	var recorder *Recorder
	var outboundCounter, dnsCounter *TrafficCounter
	attribution := &Attribution{Outbound: "proxy", DNS: "dns-out"}
	var sink uint64
	if enabled {
		recorder = NewRecorder(Options{
			GateInterval:     time.Hour,
			SampleInterval:   time.Hour,
			FlushInterval:    time.Hour,
			FallbackInterval: time.Hour,
		})
		recorder.active.Store(true) // isolated hot path; this microbench starts no worker
		registry := map[trafficKey]*TrafficCounter{}
		outboundCounter = new(TrafficCounter)
		dnsCounter = new(TrafficCounter)
		registry[trafficKey{kind: TrafficOutbound, tag: "proxy"}] = outboundCounter
		registry[trafficKey{kind: TrafficDNSTransport, tag: "dns-out"}] = dnsCounter
		recorder.traffic = registry
	}
	const chunkSize = 4096
	b.ReportAllocs()
	b.SetBytes(chunkSize)
	b.ResetTimer()
	for range b.N {
		if recorder != nil {
			if recorder.Touch(DirectionInbound, chunkSize, attribution) {
				outboundCounter.CountIn(chunkSize)
				dnsCounter.CountIn(chunkSize)
			}
		} else {
			sink += chunkSize
		}
	}
	b.StopTimer()
	if recorder != nil {
		if sink += outboundCounter.inBytes.Load() + dnsCounter.inBytes.Load(); sink == 0 {
			b.Fatal("enabled traffic counters did not advance")
		}
	}
	if sink == 0 {
		b.Fatal("empty benchmark body")
	}
}

func BenchmarkPowerReportTrafficHotPath(b *testing.B) {
	b.Run("off_no_per_chunk_hooks", func(b *testing.B) { benchmarkTrafficHotPath(b, false) })
	b.Run("on_counters_and_touch", func(b *testing.B) { benchmarkTrafficHotPath(b, true) })
	b.Run("stopped_existing_hooks", func(b *testing.B) {
		recorder := NewRecorder(Options{GateInterval: time.Hour, SampleInterval: time.Hour, FlushInterval: time.Hour, FallbackInterval: time.Hour})
		outboundCounter := new(TrafficCounter)
		attribution := &Attribution{Outbound: "proxy"}
		// The old closure still holds recorder/outboundCounter, but Close flipped the gate.
		recorder.active.Store(false)
		var sink int64
		b.ReportAllocs()
		b.ResetTimer()
		for range b.N {
			if recorder.Touch(DirectionInbound, 4096, attribution) {
				outboundCounter.CountIn(4096)
			} else {
				sink++
			}
		}
		if sink == 0 || outboundCounter.inBytes.Load() != 0 {
			b.Fatal("stopped hook must skip both Touch work and counters")
		}
	})
}

// Many stream goroutines share the recorder's activity clock and an outbound tag's
// TrafficCounter. This arm exposes cache-line contention that a single-goroutine loop hides.
func BenchmarkPowerReportTrafficHotPathParallel(b *testing.B) {
	recorder := NewRecorder(Options{GateInterval: time.Hour, SampleInterval: time.Hour, FlushInterval: time.Hour, FallbackInterval: time.Hour})
	recorder.active.Store(true)
	outboundCounter := new(TrafficCounter)
	attribution := &Attribution{Outbound: "proxy"}
	b.ReportAllocs()
	b.SetBytes(4096)
	b.ResetTimer()
	b.RunParallel(func(pb *testing.PB) {
		for pb.Next() {
			outboundCounter.CountIn(4096)
			recorder.Touch(DirectionInbound, 4096, attribution)
		}
	})
}

// Touch updates lastActivity at most once per activity-refresh second. Under sustained
// traffic every refresh currently allocates a breakRecord even when the gate/sample do not
// use it. Measure the steady per-chunk path directly; allocs/op exposes the periodic record.
func BenchmarkPowerReportTouchHotPath(b *testing.B) {
	recorder := NewRecorder(Options{
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	})
	recorder.active.Store(true)
	recorder.baseTime = recorder.baseTime.Add(-2 * time.Second)
	attribution := &Attribution{Outbound: "proxy"}
	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		recorder.Touch(DirectionInbound, 4096, attribution)
	}
	b.StopTimer()
	if recorder.lastActivity.Load() == 0 {
		b.Fatal("Touch did not refresh activity")
	}
}

// A profile opportunity is built only when the existing cadence/quota/pressure gates pass.
// The allocation observed here must stay zero when pressure is Critical.
func BenchmarkPowerReportProfileOpportunityGates(b *testing.B) {
	now := time.Now()
	for _, testCase := range []struct {
		name     string
		pressure func() MemoryPressure
		prepare  func(*Recorder)
	}{
		{name: "off_nil_pressure", pressure: nil},
		{name: "normal_eligible", pressure: func() MemoryPressure { return MemoryPressureNormal }},
		{name: "critical_suppressed", pressure: func() MemoryPressure { return MemoryPressureCritical }},
		{name: "interval_not_elapsed", pressure: func() MemoryPressure { return MemoryPressureNormal }, prepare: func(r *Recorder) { r.lastProfileAt = now }},
		{name: "profiles_full_not_better", pressure: func() MemoryPressure { return MemoryPressureNormal }, prepare: func(r *Recorder) {
			r.profiles = []profileEntry{{rate: 2000, path: "a"}, {rate: 1900, path: "b"}, {rate: 1800, path: "c"}}
		}},
	} {
		b.Run(testCase.name, func(b *testing.B) {
			recorder := NewRecorder(Options{MemoryPressure: testCase.pressure})
			recorder.lastProfileAt = now.Add(-time.Hour)
			if testCase.prepare != nil {
				testCase.prepare(recorder)
			}
			b.ReportAllocs()
			b.ResetTimer()
			for range b.N {
				recorder.access.Lock()
				request := recorder.requestProfileLocked(now, 1000)
				recorder.access.Unlock()
				if request != nil && testCase.name != "normal_eligible" && testCase.name != "off_nil_pressure" {
					b.Fatal("unexpected eligible request")
				}
			}
		})
	}
}
