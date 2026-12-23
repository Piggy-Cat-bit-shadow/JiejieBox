//go:build linux

package oomkiller

import (
	"os"
	"runtime"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// m16CountingCopyOwnerBatch counts the owner's atomic Remaining() reads. With no poll during the
// measurement window, only the completion watcher reads it, so the delta is a reproducible tick
// counter independent of wall-clock scheduling jitter.
type m16CountingCopyOwnerBatch struct {
	*m16CopyOwnerBatch
	calls atomic.Uint64
}

func (b *m16CountingCopyOwnerBatch) Remaining() int {
	b.calls.Add(1)
	return b.m16CopyOwnerBatch.Remaining()
}

func m16WatchProcessUsage(t *testing.T) (time.Duration, uint64) {
	t.Helper()
	var usage syscall.Rusage
	if err := syscall.Getrusage(syscall.RUSAGE_SELF, &usage); err != nil {
		t.Fatalf("getrusage: %v", err)
	}
	cpu := time.Duration(usage.Utime.Sec)*time.Second + time.Duration(usage.Utime.Usec)*time.Microsecond
	cpu += time.Duration(usage.Stime.Sec)*time.Second + time.Duration(usage.Stime.Usec)*time.Microsecond
	var memory runtime.MemStats
	runtime.ReadMemStats(&memory)
	return cpu, memory.TotalAlloc
}

// TestMemoryDirectorFlowReturnWatcherBackoffMeasurement is the reproducible M13 watcher
// regression. A stuck copy-owner batch (Remaining > 0, disposal channel open) keeps the watcher
// alive but makes no progress. The old 2 ms ticker produced ~500 Remaining reads/s and ~56 B/tick.
// The adaptive watcher starts at 2 ms and doubles to <=100 ms when a tick observes no progress, so
// this window must be far below 500 Hz. The strict <1% CPU / low-allocation assertions are gated by
// JJB_WATCHER_PERF_STRICT=1 (used for the recorded evidence run; normal/race suites stay robust
// under shared CI load). It also proves timer.stop() does not wait for the watcher while the old
// ledger still records the late completion after the stop.
func TestMemoryDirectorFlowReturnWatcherBackoffMeasurement(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	counting := &m16CountingCopyOwnerBatch{m16CopyOwnerBatch: batch}
	owner.receipt.CopyOwners = counting
	wireM16FlowReturnOwner(timer, owner)

	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID
	host.poll() // consume immediate receipt; the handles remain stuck
	require.Equal(t, 2, batch.Remaining())
	baselineCalls := counting.calls.Load()
	require.Eventually(t, func() bool { return counting.calls.Load() > baselineCalls }, time.Second, time.Millisecond,
		"the completion watcher must be running for the stuck flow")

	// Give the exponential ramp time to reach its 100 ms cap, then measure a full window with no
	// timer poll. Only the watcher's Remaining() reads and its t.access bookkeeping happen here.
	time.Sleep(700 * time.Millisecond)
	startCalls := counting.calls.Load()
	startCPU, startAlloc := m16WatchProcessUsage(t)
	started := time.Now()
	time.Sleep(1200 * time.Millisecond)
	elapsed := time.Since(started)
	endCalls := counting.calls.Load()
	endCPU, endAlloc := m16WatchProcessUsage(t)
	ticks := endCalls - startCalls
	rate := float64(ticks) / elapsed.Seconds()
	cpu := endCPU - startCPU
	alloc := endAlloc - startAlloc
	t.Logf("stuck flow watcher: ticks=%d elapsed=%s rate=%.2f/s cpu=%s (%.3f%% single core) alloc=%d bytes (%.2f B/tick)",
		ticks, elapsed, rate, cpu, 100*float64(cpu)/float64(elapsed), alloc, float64(alloc)/float64(max(ticks, 1)))
	require.Greater(t, ticks, uint64(0), "the watcher must still be alive during the stuck window")
	require.Less(t, rate, 100.0, "backed-off watcher must be far below the old ~500 Hz rate")
	if os.Getenv("JJB_WATCHER_PERF_STRICT") == "1" {
		require.Less(t, float64(cpu)/float64(elapsed), 0.01, "stuck watcher CPU must be <1%% single core")
		require.Less(t, alloc, uint64(16*1024), "stuck watcher allocation must be bounded (old ~28KB/s)")
	}

	// Stop must not wait for the watcher. The old timer ledger must still accept the real delayed
	// completion (copy owners + disposal closed after stop), proving the cross-stop path still
	// exists while it is now cheap.
	stopStarted := time.Now()
	timer.stop()
	stopElapsed := time.Since(stopStarted)
	t.Logf("timer.stop() with a stuck watcher returned in %s", stopElapsed)
	require.Less(t, stopElapsed, 100*time.Millisecond, "stop must not wait for the completion watcher")
	afterStopCalls := counting.calls.Load()
	require.Eventually(t, func() bool { return counting.calls.Load() > afterStopCalls }, time.Second, time.Millisecond,
		"the old watcher must survive stop to capture a late completion")
	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool {
		record := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
		return record.CompletedAt != nil && record.State == memoryDirectorFlowReturnStateCompleted
	}, 2*time.Second, time.Millisecond, "the stopped old instance must still record its late completion")
}

// TestMemoryDirectorFlowReturnWatcherFastCompletionLatency guards the normal path: starting from
// the same accepted flow return, completing copy owners + disposal immediately after the receipt
// must still be observed promptly (the old fast path converted to an event-like short latency).
func TestMemoryDirectorFlowReturnWatcherFastCompletionLatency(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	wireM16FlowReturnOwner(timer, owner)
	decision := m16DriveFlowReturnAction(t, host, owner)
	actionID := decision.Action.ActionID
	host.poll() // consume immediate receipt while the handles are still open

	started := time.Now()
	batch.remaining.Store(0)
	close(disposal)
	require.Eventually(t, func() bool {
		record := m16FlowReturnFromReport(t, m16Report(t, host), actionID)
		return record.CompletedAt != nil && record.State == memoryDirectorFlowReturnStateCompleted
	}, 2*time.Second, time.Millisecond)
	elapsed := time.Since(started)
	t.Logf("normal terminal completion latency from watcher start (completion signaled after receipt): %s", elapsed)
	require.Less(t, elapsed, 500*time.Millisecond, "the initial fast 2 ms cadence must observe normal completion promptly")
}

// TestMemoryDirectorFlowReturnWatcherWallLimitMeasurement is the opt-in 2 minute wall-limit
// measurement used for the M13 evidence run (JJB_WATCHER_PERF_WALL=1). It proves the backed-off
// watcher still exits at the 2 minute wall bound and reports the full-window tick/CPU/allocation
// totals for direct comparison with the old 59,996 ticks / 9.814 CPU-s / 3.391 MB numbers.
func TestMemoryDirectorFlowReturnWatcherWallLimitMeasurement(t *testing.T) {
	if os.Getenv("JJB_WATCHER_PERF_WALL") != "1" {
		t.Skip("set JJB_WATCHER_PERF_WALL=1 for the 2 minute watcher wall measurement")
	}
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	disposal := make(chan struct{})
	owner, batch := newM16FlowReturnOwner(2, disposal)
	counting := &m16CountingCopyOwnerBatch{m16CopyOwnerBatch: batch}
	owner.receipt.CopyOwners = counting
	wireM16FlowReturnOwner(timer, owner)
	decision := m16DriveFlowReturnAction(t, host, owner)
	host.poll()
	require.Equal(t, 2, batch.Remaining())
	_ = decision
	// The watcher started on the executor's Accepted return, slightly before host.poll returned.
	started := time.Now()
	startCPU, startAlloc := m16WatchProcessUsage(t)
	initialCalls := counting.calls.Load()
	require.Eventually(t, func() bool { return counting.calls.Load() > initialCalls }, time.Second, time.Millisecond)

	// Wait until well past the 2 minute wall limit, then verify no further ticks occur.
	time.Sleep(memoryDirectorFlowReturnWatchWallLimit + 2*time.Second)
	callsAtExit := counting.calls.Load()
	time.Sleep(500 * time.Millisecond)
	require.Equal(t, callsAtExit, counting.calls.Load(), "the backed-off watcher must exit at its 2 minute wall limit")
	endCPU, endAlloc := m16WatchProcessUsage(t)
	elapsed := time.Since(started)
	t.Logf("stuck watcher 2m wall: ticks=%d elapsed=%s avgRate=%.2f/s cpu=%s alloc=%d bytes",
		callsAtExit-initialCalls, elapsed,
		float64(callsAtExit-initialCalls)/elapsed.Seconds(), endCPU-startCPU, endAlloc-startAlloc)
	require.Less(t, callsAtExit-initialCalls, uint64(5000), "2 minute stuck watcher must be far below the old 59,996 ticks")
	if os.Getenv("JJB_WATCHER_PERF_STRICT") == "1" {
		require.Less(t, float64(endCPU-startCPU)/float64(elapsed), 0.01, "2 minute stuck watcher CPU must be <1%% single core")
		require.Less(t, endAlloc-startAlloc, uint64(128*1024), "2 minute stuck watcher allocation must be far below 3.391 MB")
	}
}
