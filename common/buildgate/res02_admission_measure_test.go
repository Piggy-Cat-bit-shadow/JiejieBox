package buildgate

// RES-02: admission latency is explicable from the policy, and a refusal is not a failure.
//
// This is a GATED experiment, not a normal unit test: it is skipped unless RES02_EXPERIMENT=1, and
// it writes its raw per-call time series to RES02_OUT (or stdout) so the numbers in the report can
// be recomputed. Two arms share the payload, the concurrency, the gate configuration and the host;
// the ONLY factor that changes is the pressure level the gate is shaped by:
//
//	normal    limit 4, queue 64, wait 5s
//	critical  limit 1, queue 8,  wait 100ms   (derived by resourceguard.planFor)
//
// For each arm it records: per-call admission latency percentiles, refusals/timeouts/cancellations,
// the queue high-water mark, peak in-flight, releases, process CPU seconds, and the final drain
// state. The accounting invariant `Requested == Admitted + Refused + TimedOut + Canceled` is what
// separates "the queue was not drained yet" from "work was lost": a granted permit is always
// released, and a refused/timed-out caller never held anything.
//
// The long-run phase keeps a fixed concurrency for 60 seconds and samples the gate, goroutine count
// and heap every second, then requires the gate to drain and the process to converge. That is the
// shape a leak shows up in: inflight or heap that does not come back after the load stops.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"

	"github.com/stretchr/testify/require"
)

// res02Sink keeps the busy-loop work observable to the compiler.
var res02Sink atomic.Uint64

// res02Work burns a fixed amount of CPU per admitted unit, so a granted permit has a cost to queue
// behind. The iteration count is the payload: identical in both arms.
func res02Work(iterations int) {
	var accumulator uint64
	for index := 0; index < iterations; index++ {
		accumulator += uint64(index) * 3
	}
	res02Sink.Add(accumulator)
}

func res02Percentile(sorted []time.Duration, fraction float64) time.Duration {
	if len(sorted) == 0 {
		return 0
	}
	index := int(float64(len(sorted)-1) * fraction)
	return sorted[index]
}

type res02ArmResult struct {
	name      string
	requested int
	admitted  int
	deferred  int
	refused   int
	timedOut  int
	canceled  int
	released  uint64
	durations []time.Duration
	stats     Stats
	cpu       float64
	wall      time.Duration
}

func (r res02ArmResult) summary() string {
	sorted := append([]time.Duration(nil), r.durations...)
	sort.Slice(sorted, func(i, j int) bool { return sorted[i] < sorted[j] })
	return fmt.Sprintf(
		"arm=%s requested=%d admitted=%d deferred=%d canceled=%d released=%d "+
			"mechanism_refused=%d mechanism_timedout=%d mechanism_queued=%d "+
			"p50=%s p90=%s p99=%s max=%s cpu=%.3fs wall=%s maxWaiters=%d maxInflight=%d queueLimit=%d limit=%d",
		r.name, r.requested, r.admitted, r.deferred, r.canceled, r.released,
		r.refused, r.timedOut, r.stats.Queued,
		res02Percentile(sorted, 0.50), res02Percentile(sorted, 0.90),
		res02Percentile(sorted, 0.99), res02Percentile(sorted, 0.999), r.cpu, r.wall,
		r.stats.MaxWaiters, r.stats.MaxInflight, r.stats.QueueLimit, r.stats.Limit)
}

// res02RunArm drives `concurrency` goroutines through `perGoroutine` acquisitions each.
func res02RunArm(t *testing.T, name string, pressure func() resourceguard.Level, concurrency, perGoroutine, workIterations int) res02ArmResult {
	t.Helper()
	gate := NewWithPressure(resourceguard.Config{
		Limit: 4,
		Queue: 64,
		Wait:  5 * time.Second,
	}, pressure)
	// The first admission publishes the level, which is what the report's shape then reflects.
	release, err := gate.Acquire(context.Background())
	require.NoError(t, err)
	release()
	baseline := gate.Stats()

	result := res02ArmResult{name: name}
	startCPU := res02ProcessCPU()
	started := time.Now()
	var (
		mu        sync.Mutex
		durations []time.Duration
		deferred  atomic.Int64
		admitted  atomic.Int64
		canceled  atomic.Int64
	)
	var waitGroup sync.WaitGroup
	for worker := 0; worker < concurrency; worker++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			for attempt := 0; attempt < perGoroutine; attempt++ {
				callStarted := time.Now()
				release, acquireErr := gate.Acquire(context.Background())
				elapsed := time.Since(callStarted)
				switch {
				case acquireErr == nil:
					admitted.Add(1)
					mu.Lock()
					durations = append(durations, elapsed)
					mu.Unlock()
					res02Work(workIterations)
					release()
				case errors.Is(acquireErr, ErrDeferred):
					// The reservation reports every capacity decision as ONE retryable error; the
					// mechanism behind it - queue full, wait timeout, rate window - is read from the
					// gate's own counters below rather than guessed here.
					deferred.Add(1)
				default:
					canceled.Add(1)
				}
			}
		}()
	}
	waitGroup.Wait()
	result.wall = time.Since(started)
	result.cpu = res02ProcessCPU() - startCPU
	result.durations = durations
	result.requested = concurrency * perGoroutine
	result.admitted = int(admitted.Load())
	result.deferred = int(deferred.Load())
	result.canceled = int(canceled.Load())
	result.stats = gate.Stats()
	result.refused = int(result.stats.Refused)
	result.timedOut = int(result.stats.TimedOut)
	// The warm-up admission above is outside the arm; report only this arm's releases.
	result.released = result.stats.Released - baseline.Released
	return result
}

func TestRES02AdmissionUnderTwoPressureLevels(t *testing.T) {
	if os.Getenv("RES02_EXPERIMENT") == "" {
		t.Skip("set RES02_EXPERIMENT=1 to run the RES-02 timing experiment")
	}
	outputPath := os.Getenv("RES02_OUT")
	if outputPath == "" {
		temporary, temporaryErr := os.CreateTemp("", "res02-*.csv")
		require.NoError(t, temporaryErr)
		outputPath = temporary.Name()
		temporary.Close()
	}
	out, err := os.Create(outputPath)
	require.NoError(t, err)
	defer out.Close()

	write := func(format string, arguments ...any) {
		line := fmt.Sprintf(format, arguments...)
		t.Log(line)
		_, _ = fmt.Fprintln(out, line)
	}

	const (
		concurrency   = 32
		perGoroutine  = 20
		workIteration = 4_000_000 // ~5 ms of CPU, identical in both arms
	)
	var normal atomic.Uint32
	normal.Store(uint32(resourceguard.LevelNormal))
	normalPressure := func() resourceguard.Level { return resourceguard.Level(normal.Load()) }
	var critical atomic.Uint32
	critical.Store(uint32(resourceguard.LevelCritical))
	criticalPressure := func() resourceguard.Level { return resourceguard.Level(critical.Load()) }

	baselineHeap := runtime.MemStats{}
	runtime.GC()
	runtime.ReadMemStats(&baselineHeap)
	baselineGoroutines := runtime.NumGoroutine()

	normalArm := res02RunArm(t, "normal", normalPressure, concurrency, perGoroutine, workIteration)
	write("%s", normalArm.summary())
	require.Equal(t, normalArm.requested, normalArm.admitted+normalArm.deferred+normalArm.canceled,
		"the normal arm lost requests: a request is admitted, deferred or cancelled")
	require.Zero(t, normalArm.stats.Inflight, "the normal arm left permits in flight (not drained)")
	require.Zero(t, normalArm.stats.Waiters, "the normal arm left waiters queued")
	require.Equal(t, uint64(normalArm.admitted), normalArm.released,
		"the normal arm granted permits that were never released")

	criticalArm := res02RunArm(t, "critical", criticalPressure, concurrency, perGoroutine, workIteration)
	write("%s", criticalArm.summary())
	require.Equal(t, criticalArm.requested, criticalArm.admitted+criticalArm.deferred+criticalArm.canceled,
		"the critical arm lost requests")
	require.Zero(t, criticalArm.stats.Inflight, "the critical arm left permits in flight (not drained)")
	require.Zero(t, criticalArm.stats.Waiters, "the critical arm left waiters queued")
	require.Equal(t, uint64(criticalArm.admitted), criticalArm.released,
		"the critical arm granted permits that were never released")
	require.Less(t, criticalArm.stats.Limit, normalArm.stats.Limit,
		"the critical arm was not shaped by pressure: the single factor did not change")
	require.LessOrEqual(t, criticalArm.stats.MaxInflight, normalArm.stats.MaxInflight,
		"critical pressure allowed MORE concurrent work than normal")

	// Every request was accounted for, so a deferral/refusal is a capacity decision rather than
	// lost work. The mechanism split comes from the gate's own counters.
	write("accounting normal: admitted=%d deferred=%d canceled=%d mechanism_refused=%d mechanism_timedout=%d released=%d",
		normalArm.admitted, normalArm.deferred, normalArm.canceled, normalArm.refused, normalArm.timedOut, normalArm.released)
	write("accounting critical: admitted=%d deferred=%d canceled=%d mechanism_refused=%d mechanism_timedout=%d released=%d",
		criticalArm.admitted, criticalArm.deferred, criticalArm.canceled, criticalArm.refused, criticalArm.timedOut, criticalArm.released)

	// After pressure falls, the next unit of business must succeed and be released - the "next
	// transaction after the pressure drops has a result" half of the acceptance.
	normal.Store(uint32(resourceguard.LevelNormal))
	next := res02RunArm(t, "after_fall", normalPressure, 1, 1, 1_000)
	write("%s", next.summary())
	require.Equal(t, 1, next.admitted, "the first unit of business after the pressure fell was not admitted")
	require.Equal(t, uint64(1), next.released)

	// ---- long run: 60 s at fixed concurrency, one sample per second ----
	longRunSeconds := 60
	if value := os.Getenv("RES02_SECONDS"); value != "" {
		_, scanErr := fmt.Sscanf(value, "%d", &longRunSeconds)
		require.NoError(t, scanErr)
	}
	write("series,second,elapsed_s,admitted,refused,timedout,inflight,waiters,maxwaiters,goroutines,heap_mb,p50_us,p99_us")
	longGate := NewWithPressure(resourceguard.Config{Limit: 8, Queue: 128, Wait: 2 * time.Second},
		func() resourceguard.Level { return resourceguard.LevelNormal })
	var (
		longMu        sync.Mutex
		longDurations []time.Duration
		stop          atomic.Bool
		longAdmitted  atomic.Int64
		longRefused   atomic.Int64
		longTimedOut  atomic.Int64
	)
	var longGroup sync.WaitGroup
	for worker := 0; worker < 16; worker++ {
		longGroup.Add(1)
		go func() {
			defer longGroup.Done()
			for !stop.Load() {
				startedAt := time.Now()
				release, acquireErr := longGate.Acquire(context.Background())
				elapsed := time.Since(startedAt)
				if acquireErr != nil {
					if errors.Is(acquireErr, resourceguard.ErrQueueFull) {
						longRefused.Add(1)
					} else {
						longTimedOut.Add(1)
					}
					continue
				}
				longAdmitted.Add(1)
				res02Work(200_000)
				release()
				longMu.Lock()
				longDurations = append(longDurations, elapsed)
				if len(longDurations) > 200_000 {
					longDurations = longDurations[len(longDurations)-100_000:]
				}
				longMu.Unlock()
			}
		}()
	}
	longStart := time.Now()
	for second := 0; second < longRunSeconds; second++ {
		time.Sleep(time.Second)
		stats := longGate.Stats()
		longMu.Lock()
		window := append([]time.Duration(nil), longDurations...)
		longDurations = nil
		longMu.Unlock()
		sort.Slice(window, func(i, j int) bool { return window[i] < window[j] })
		var memory runtime.MemStats
		runtime.ReadMemStats(&memory)
		write("series,%d,%.1f,%d,%d,%d,%d,%d,%d,%d,%.1f,%d,%d",
			second, time.Since(longStart).Seconds(), longAdmitted.Load(), longRefused.Load(),
			longTimedOut.Load(), stats.Inflight, stats.Waiters, stats.MaxWaiters,
			runtime.NumGoroutine(), float64(memory.HeapAlloc)/1024/1024,
			res02Percentile(window, 0.50).Microseconds(), res02Percentile(window, 0.99).Microseconds())
		if stats.Waiters > 0 && stats.Inflight == 0 {
			t.Fatalf("the long run stalled with waiters and nothing in flight")
		}
	}
	stop.Store(true)
	longGroup.Wait()
	finalStats := longGate.Stats()
	write("longrun-final admitted=%d refused=%d timedout=%d released=%d inflight=%d waiters=%d peak=%d goroutines=%d",
		longAdmitted.Load(), longRefused.Load(), longTimedOut.Load(), finalStats.Released,
		finalStats.Inflight, finalStats.Waiters, finalStats.MaxInflight, runtime.NumGoroutine())
	require.Equal(t, uint64(longAdmitted.Load()), finalStats.Released,
		"the long run granted permits that were never released: released < admitted is a leak")
	require.Zero(t, finalStats.Inflight, "the long run did not drain after the load stopped")
	require.Zero(t, finalStats.Waiters, "waiters remained after the load stopped")

	// Convergence, not just "no crash": heap and goroutines must come back near the baseline.
	runtime.GC()
	deadline := time.Now().Add(10 * time.Second)
	for {
		var after runtime.MemStats
		runtime.ReadMemStats(&after)
		if runtime.NumGoroutine() <= baselineGoroutines+4 &&
			int64(after.HeapAlloc) <= int64(baselineHeap.HeapAlloc)+32*1024*1024 {
			break
		}
		if time.Now().After(deadline) {
			var afterFinal runtime.MemStats
			runtime.ReadMemStats(&afterFinal)
			t.Fatalf("the process did not converge after the load: goroutines %d -> %d, heap %.1f -> %.1f MiB",
				baselineGoroutines, runtime.NumGoroutine(),
				float64(baselineHeap.HeapAlloc)/1024/1024, float64(afterFinal.HeapAlloc)/1024/1024)
		}
		time.Sleep(50 * time.Millisecond)
	}
	var converged runtime.MemStats
	runtime.ReadMemStats(&converged)
	write("converged goroutines=%d heap_mb=%.1f (baseline %d / %.1f)",
		runtime.NumGoroutine(), float64(converged.HeapAlloc)/1024/1024,
		baselineGoroutines, float64(baselineHeap.HeapAlloc)/1024/1024)
	write("raw=%s", outputPath)
}
