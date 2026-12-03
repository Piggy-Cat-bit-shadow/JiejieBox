package tun

// B2-11 / P1-2: the in-flight boundary of the platform auto-redirect capability probe.
//
// The probe is what decides whether a TUN construction takes the platform's own auto-redirect or
// the process-internal one. It runs in the background because the Android implementation blocks in
// runBlocking on the su round trip; see platform_auto_redirect_async_test.go for the latency half.
//
// This file pins the half the second review found missing. The implementation used to bound the
// probe with a timeout and clear the in-flight flag when the timeout fired, while the worker stayed
// blocked inside the platform method. The next TUN construction then started a SECOND real platform
// call on the same object, and each further rebuild added one. The cases below drive that exact
// shape with a gated platform object:
//
//   - a timeout does not release the in-flight slot: rebuilds after the overdue report start no
//     second call, and only the platform call's return lets the next probe run;
//   - the cached answer is last-known: a cached true survives a hanging probe, false is the
//     first-use default, and a probe that errors leaves the previous value alone and is retried;
//   - concurrent constructions of one platform object start exactly one probe;
//   - the cache entry is keyed by the wrapper and survives the Inbounds that used it, so the serial
//     reload of daemon/started_service.go (close, then build with the same wrapper) keeps the warm
//     answer; reclamation is bounded (LRU) rather than reference-driven, and an entry with a call in
//     flight is never evicted.
//
// The overdue timer is shortened through platformAutoRedirectProbeTimeout (a variable with the
// production 15s default). The probe itself is the production call path, and the platform
// constructors are the recorders from platform_auto_redirect_async_test.go, so the decision between
// the platform and process-internal paths is observed as production makes it.

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// gatedPlatformProbe blocks every platform call until release is closed and counts the calls. The
// call is real, running, and has no cancellation: precisely the condition that used to be
// abandoned by the timeout.
type gatedPlatformProbe struct {
	adapter.PlatformInterface
	release  chan struct{}
	value    bool
	calls    atomic.Int32
	returned atomic.Int32
}

func (f *gatedPlatformProbe) UsePlatformInterface() bool { return false }

func (f *gatedPlatformProbe) UnderNetworkExtension() bool { return false }

func (f *gatedPlatformProbe) UsePlatformAutoRedirect() bool {
	f.calls.Add(1)
	<-f.release
	f.returned.Add(1)
	return f.value
}

// answeredThenGatedProbe answers the first call immediately and blocks every later one, which is
// how "the cache already holds an answer" is combined with "the next probe hangs".
type answeredThenGatedProbe struct {
	adapter.PlatformInterface
	release  chan struct{}
	value    bool
	calls    atomic.Int32
	blocked  atomic.Bool
	returned atomic.Int32
}

func (f *answeredThenGatedProbe) UsePlatformInterface() bool { return false }

func (f *answeredThenGatedProbe) UnderNetworkExtension() bool { return false }

func (f *answeredThenGatedProbe) UsePlatformAutoRedirect() bool {
	if f.calls.Add(1) == 1 {
		f.returned.Add(1)
		return f.value
	}
	f.blocked.Store(true)
	<-f.release
	f.returned.Add(1)
	return f.value
}

// errorThenTrueProbe reports "could not find out" on the first call and a real answer afterwards,
// through the optional error-reporting interface.
type errorThenTrueProbe struct {
	adapter.PlatformInterface
	calls atomic.Int32
}

func (f *errorThenTrueProbe) UsePlatformInterface() bool { return false }

func (f *errorThenTrueProbe) UnderNetworkExtension() bool { return false }

func (f *errorThenTrueProbe) ProbePlatformAutoRedirect() (bool, error) {
	if f.calls.Add(1) == 1 {
		return false, errors.New("su: permission denied")
	}
	return true, nil
}

// withPlatformProbeTimeout shortens the overdue report for one test. The timer only reports, so this
// changes how quickly the test observes the report - not how long the platform call may run. The
// constructor reads the variable synchronously and passes the value to the probe goroutine, so no
// goroutine reads it after the test body has returned.
func withPlatformProbeTimeout(t *testing.T, timeout time.Duration) {
	t.Helper()
	previous := platformAutoRedirectProbeTimeout
	platformAutoRedirectProbeTimeout = timeout
	t.Cleanup(func() {
		platformAutoRedirectProbeTimeout = previous
	})
}

// buildPlatformProbeInboundUnmanaged builds the inbound without registering a Close, for tests that
// close it themselves or that need several of them alive at once.
func buildPlatformProbeInboundUnmanaged(t *testing.T, ctx context.Context, logger log.ContextLogger) *Inbound {
	t.Helper()
	inbound, err := NewInbound(ctx, nil, logger, "tun-in", platformProbeTestOptions())
	require.NoError(t, err)
	typed, isTun := inbound.(*Inbound)
	require.True(t, isTun)
	return typed
}

// withPlatformCapabilityCapacity shrinks the cache bound for one test. The bound is a field of the
// cache guarded by the cache lock, so probe goroutines re-checking it never read it unsynchronized.
func withPlatformCapabilityCapacity(t *testing.T, capacity int) {
	t.Helper()
	platformAutoRedirectCache.access.Lock()
	previous := platformAutoRedirectCache.capacity
	platformAutoRedirectCache.capacity = capacity
	platformAutoRedirectCache.access.Unlock()
	t.Cleanup(func() {
		platformAutoRedirectCache.access.Lock()
		platformAutoRedirectCache.capacity = previous
		platformAutoRedirectCache.evictLocked(nil)
		platformAutoRedirectCache.access.Unlock()
	})
}

// platformCapabilityCapacity returns the cache's current bound under its lock.
func platformCapabilityCapacity() int {
	platformAutoRedirectCache.access.Lock()
	defer platformAutoRedirectCache.access.Unlock()
	return platformAutoRedirectCache.capacity
}

// probeCacheEntry returns the capability entry the cache currently holds for platformInterface.
func probeCacheEntry(platformInterface adapter.PlatformInterface) *platformAutoRedirectCapability {
	return platformAutoRedirectCache.cached(platformInterface)
}

// probeInFlight reports whether the entry for platformInterface still has a platform call running.
func probeInFlight(platformInterface adapter.PlatformInterface) bool {
	capability := probeCacheEntry(platformInterface)
	if capability == nil {
		return false
	}
	platformAutoRedirectCache.access.Lock()
	defer platformAutoRedirectCache.access.Unlock()
	return capability.inflight
}

// TestPlatformAutoRedirectProbeDoesNotOverlapAfterTimeout is the audited case: the platform call
// outlives the overdue report, and the constructions that follow it must not start a second call.
func TestPlatformAutoRedirectProbeDoesNotOverlapAfterTimeout(t *testing.T) {
	withPlatformProbeTimeout(t, 40*time.Millisecond)
	recorder := installTestAutoRedirectConstructors(t)
	probe := &gatedPlatformProbe{release: make(chan struct{})}
	logger := newRecordingContextLogger()
	ctx := newPlatformProbeTestContext(t, probe)

	first := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	require.Eventually(t, func() bool { return probe.calls.Load() == 1 }, 2*time.Second, time.Millisecond,
		"the first construction must start the platform probe")
	require.Eventually(t, func() bool { return logger.errorCount() == 1 }, 2*time.Second, time.Millisecond,
		"the probe must be reported as overdue while the platform call is still blocked")
	require.Zero(t, probe.returned.Load(), "the platform call is still blocked")

	// These constructions run AFTER the overdue report. Each one reads the cached false, so each one
	// takes the process-internal path, and none of them may start a real platform call while the
	// first one is still running.
	second := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	third := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() {
		require.NoError(t, second.Close())
		require.NoError(t, third.Close())
	})
	require.Never(t, func() bool { return probe.calls.Load() > 1 }, 250*time.Millisecond, 5*time.Millisecond,
		"a second real platform call started while the first one had not returned")
	require.Equal(t, int32(1), probe.calls.Load())
	require.Equal(t, int32(3), recorder.tunCalls.Load(),
		"an unresolved capability keeps selecting the process-internal path")
	require.Zero(t, recorder.platformCalls.Load())
	require.True(t, probeInFlight(probe), "the in-flight slot must survive the overdue report")
	require.Contains(t, logger.firstError(), "still running")

	// Only the platform call's return releases the slot, and only then may the next construction
	// probe again.
	close(probe.release)
	require.Eventually(t, func() bool { return probe.returned.Load() == 1 }, 2*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return !probeInFlight(probe) }, 2*time.Second, time.Millisecond,
		"the in-flight slot must be released when the platform call returns")

	fourth := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, fourth.Close()) })
	require.Eventually(t, func() bool { return probe.calls.Load() == 2 }, 2*time.Second, time.Millisecond,
		"the construction after the real return must probe again")
}

// TestPlatformAutoRedirectProbeTimeoutKeepsCachedTrue is the failure-policy half: a slow probe must
// not downgrade an already-true answer to the process-internal path.
func TestPlatformAutoRedirectProbeTimeoutKeepsCachedTrue(t *testing.T) {
	withPlatformProbeTimeout(t, 40*time.Millisecond)
	recorder := installTestAutoRedirectConstructors(t)
	probe := &answeredThenGatedProbe{release: make(chan struct{}), value: true}
	logger := newRecordingContextLogger()
	ctx := newPlatformProbeTestContext(t, probe)

	first := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	waitForPlatformProbe(t, probe, true)

	// This construction reads the resolved true and starts the next probe, which hangs.
	second := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	require.Equal(t, int32(1), recorder.platformCalls.Load(), "a cached true must select the platform path")
	require.Eventually(t, func() bool { return probe.blocked.Load() }, 2*time.Second, time.Millisecond,
		"the second probe must be running and blocked")
	require.Eventually(t, func() bool { return logger.errorCount() == 1 }, 2*time.Second, time.Millisecond,
		"the blocked probe must be reported as overdue")

	// The audit asked whether a timeout falls back to false. It must not: the value is the last
	// answer a probe received, and this probe has not answered.
	third := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, third.Close()) })
	require.Equal(t, int32(2), recorder.platformCalls.Load(),
		"a timeout must not fall back from a cached true to the process-internal path")
	require.Never(t, func() bool { return probe.calls.Load() > 2 }, 200*time.Millisecond, 5*time.Millisecond,
		"a new platform call started while the hanging probe had not returned")
	require.Contains(t, logger.firstError(), "still running")

	close(probe.release)
	require.Eventually(t, func() bool { return probe.returned.Load() == 2 }, 2*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return !probeInFlight(probe) }, 2*time.Second, time.Millisecond)
}

// TestPlatformAutoRedirectProbeErrorKeepsDefaultFalseAndRetries pins the error policy: a first probe
// that could not find out leaves the default false, and the next construction probes again.
func TestPlatformAutoRedirectProbeErrorKeepsDefaultFalseAndRetries(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	probe := &errorThenTrueProbe{}
	logger := newRecordingContextLogger()
	ctx := newPlatformProbeTestContext(t, probe)

	first := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	require.Eventually(t, func() bool { return logger.errorCount() == 1 }, 2*time.Second, time.Millisecond,
		"the failed probe must be recorded")
	require.Contains(t, logger.firstError(), "su: permission denied")
	require.Equal(t, int32(1), recorder.tunCalls.Load(),
		"a first probe that errored must keep the default false")
	require.Zero(t, recorder.platformCalls.Load())

	// The failed call has returned, so the slot is free: the next construction probes again instead
	// of treating the failure as an answer.
	second := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	require.Eventually(t, func() bool { return probe.calls.Load() == 2 }, 2*time.Second, time.Millisecond,
		"a failed probe must be retried by the next construction")
	waitForPlatformProbe(t, probe, true)

	third := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, third.Close()) })
	require.Equal(t, int32(1), recorder.platformCalls.Load(),
		"the answer from the retried probe must be used")
	require.Equal(t, 1, logger.errorCount(), "one failed attempt is logged once per attempt")
}

// TestPlatformAutoRedirectConcurrentConstructionsStartOneProbe pins the in-flight cap under
// concurrency: one platform object, many simultaneous constructions, one real call.
func TestPlatformAutoRedirectConcurrentConstructionsStartOneProbe(t *testing.T) {
	withPlatformProbeTimeout(t, 5*time.Second)
	recorder := installTestAutoRedirectConstructors(t)
	probe := &gatedPlatformProbe{release: make(chan struct{})}
	logger := newRecordingContextLogger()
	ctx := newPlatformProbeTestContext(t, probe)

	const builders = 8
	inbounds := make([]*Inbound, builders)
	buildErrors := make(chan error, builders)
	var waitGroup sync.WaitGroup
	start := make(chan struct{})
	for slot := range inbounds {
		waitGroup.Add(1)
		go func(slot int) {
			defer waitGroup.Done()
			<-start
			inbound, err := NewInbound(ctx, nil, logger, "tun-in", platformProbeTestOptions())
			if err != nil {
				buildErrors <- err
				return
			}
			inbounds[slot] = inbound.(*Inbound)
		}(slot)
	}
	close(start)
	waitGroup.Wait()
	close(buildErrors)
	for err := range buildErrors {
		require.NoError(t, err)
	}
	for _, inbound := range inbounds {
		require.NotNil(t, inbound)
		require.NoError(t, inbound.Close())
	}

	require.Eventually(t, func() bool { return probe.calls.Load() == 1 }, 2*time.Second, time.Millisecond,
		"the concurrent constructions must start the platform probe exactly once")
	require.Never(t, func() bool { return probe.calls.Load() > 1 }, 200*time.Millisecond, 5*time.Millisecond,
		"a concurrent construction started a second real platform call")
	require.Equal(t, int32(builders), recorder.tunCalls.Load(),
		"every construction read the unresolved default")
	close(probe.release)
	require.Eventually(t, func() bool { return !probeInFlight(probe) }, 2*time.Second, time.Millisecond,
		"the probe must finish after the platform call returns")
	require.NotNil(t, probeCacheEntry(probe),
		"closing every Inbound must not remove the entry: a serial reload reuses the same wrapper")
}

// TestPlatformAutoRedirectCapabilitySurvivesSerialReload is the third review's regression. The daemon
// reloads a whole Box by closing the old instance (daemon/started_service.go:684) and then building
// the new one (:763) against the SAME platform wrapper registered by NewCommandServer. The warm true
// answer has to survive that order; otherwise the new TUN silently drops to the process-internal
// redirect even though the wrapper still owns the platform path.
func TestPlatformAutoRedirectCapabilitySurvivesSerialReload(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	probe := &answeredThenGatedProbe{release: make(chan struct{}), value: true}
	logger := newRecordingContextLogger()
	ctx := newPlatformProbeTestContext(t, probe)

	first := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	require.Equal(t, int32(1), recorder.tunCalls.Load(), "the cold construction uses the internal path")
	waitForPlatformProbe(t, probe, true)

	// Production order: close the old instance first, without any Inbound left referencing the entry.
	require.NoError(t, first.Close())
	require.NotNil(t, probeCacheEntry(probe), "the entry must outlive the Inbound that resolved it")

	second := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	require.Equal(t, int32(1), recorder.platformCalls.Load(),
		"the same wrapper on a serial reload lost its known true capability and selected the internal redirect")
	require.Equal(t, int32(1), recorder.tunCalls.Load(), "the reload must not fall back to the internal path")

	// The reload starts the next probe (the previous call has returned). That probe is bounded like
	// any other: a further construction while it is in flight must not start a second real call.
	require.Eventually(t, func() bool { return probe.blocked.Load() }, 2*time.Second, time.Millisecond,
		"the reload must have started the next probe")
	third := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, third.Close()) })
	require.Equal(t, int32(2), recorder.platformCalls.Load(), "the wrapped wrapper stays on the platform path")
	require.Never(t, func() bool { return probe.calls.Load() > 2 }, 200*time.Millisecond, 5*time.Millisecond,
		"a second real platform call started while the reload's probe had not returned")
	require.Equal(t, int32(1), recorder.tunCalls.Load())

	close(probe.release)
	require.Eventually(t, func() bool { return probe.returned.Load() == 2 }, 2*time.Second, time.Millisecond)
	require.Eventually(t, func() bool { return !probeInFlight(probe) }, 2*time.Second, time.Millisecond)
}

// TestPlatformAutoRedirectCapabilityCacheIsBounded covers the reclamation half. Entries outlive their
// Inbounds, so the only thing that keeps a process which reloads Boxes from retaining one entry per
// wrapper forever is the bound: once a new wrapper pushes the cache over the capacity, the least
// recently used entry is evicted.
func TestPlatformAutoRedirectCapabilityCacheIsBounded(t *testing.T) {
	withPlatformCapabilityCapacity(t, 2)
	recorder := installTestAutoRedirectConstructors(t)
	logger := newRecordingContextLogger()

	wrappers := make([]*platformProbeFake, 3)
	for index := range wrappers {
		wrappers[index] = &platformProbeFake{}
		wrappers[index].value.Store(true)
		ctx := newPlatformProbeTestContext(t, wrappers[index])
		inbound := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
		waitForPlatformProbe(t, wrappers[index], true)
		require.NoError(t, inbound.Close())
	}

	require.Nil(t, probeCacheEntry(wrappers[0]),
		"the least recently used entry must be evicted when the cache exceeds its bound")
	require.NotNil(t, probeCacheEntry(wrappers[1]), "the newest entries must be retained")
	require.NotNil(t, probeCacheEntry(wrappers[2]))
	require.LessOrEqual(t, platformAutoRedirectCache.entryCount(), 2,
		"the cache must stay within its bound once no probe is in flight")

	// The evicted wrapper is reclaimed, not broken: its next construction resolves from scratch, and
	// once that probe answers the wrapper is warm again.
	evictedContext := newPlatformProbeTestContext(t, wrappers[0])
	rebuild := buildPlatformProbeInboundUnmanaged(t, evictedContext, logger)
	t.Cleanup(func() { require.NoError(t, rebuild.Close()) })
	require.Eventually(t, func() bool { return wrappers[0].calls.Load() == 2 }, 2*time.Second, time.Millisecond,
		"an evicted wrapper must be probed again instead of reading a stale answer")
	require.Zero(t, recorder.platformCalls.Load(), "the first construction after eviction starts cold")
	waitForPlatformProbe(t, wrappers[0], true)
	warm := buildPlatformProbeInboundUnmanaged(t, evictedContext, logger)
	t.Cleanup(func() { require.NoError(t, warm.Close()) })
	require.Equal(t, int32(1), recorder.platformCalls.Load(),
		"the re-probed answer must warm the wrapper again")
}

// TestPlatformAutoRedirectCapabilityCacheConvergesAfterBurst is the fourth review's first
// counterexample. Eviction used to run only when a new wrapper was inserted, so a burst of probes
// that all started while the cache was already over its bound found no candidate at insert time
// (every entry was in flight), and neither their completion nor the return of their references ever
// reclaimed anything. The probes are released only after every reference is gone, which is exactly
// the "all calls finished and all Inbounds closed, then settle" state the review checks.
func TestPlatformAutoRedirectCapabilityCacheConvergesAfterBurst(t *testing.T) {
	logger := newRecordingContextLogger()
	cache := &platformAutoRedirectCapabilityCache{
		capacity: 2,
		entries:  make(map[adapter.PlatformInterface]*platformAutoRedirectCapability),
	}
	release := make(chan struct{})
	t.Cleanup(func() {
		select {
		case <-release:
		default:
			close(release)
		}
	})

	capacity := cache.capacity
	entries := make([]*platformAutoRedirectCapability, 0, capacity+1)
	for index := 0; index < capacity+1; index++ {
		platform := &platformProbeFake{gate: release}
		platform.value.Store(true)
		_, entry := cache.acquire(platform, logger)
		entries = append(entries, entry)
	}
	require.Equal(t, capacity+1, cache.entryCount(), "entries with a running probe must be protected")

	for _, entry := range entries {
		cache.release(entry)
	}
	close(release)
	require.Eventually(t, func() bool {
		cache.access.Lock()
		defer cache.access.Unlock()
		for _, entry := range entries {
			if entry.inflight {
				return false
			}
		}
		return true
	}, 2*time.Second, time.Millisecond, "the burst's probes must finish")
	require.LessOrEqual(t, cache.entryCount(), capacity,
		"finished and unreferenced entries must be reclaimed without a new wrapper insert")
	t.Logf("burst settled at entryCount=%d (capacity %d)", cache.entryCount(), capacity)
}

// TestPlatformAutoRedirectCapabilitySurvivesCachePressure is the fourth review's second
// counterexample. With every cached wrapper still referenced by a live Inbound, the old eviction
// fallback removed a referenced entry, so the serial reload of a still-live wrapper lost its known
// true capability and silently selected the process-internal redirect.
func TestPlatformAutoRedirectCapabilitySurvivesCachePressure(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	logger := newRecordingContextLogger()
	capacity := platformCapabilityCapacity()

	platforms := make([]*platformProbeFake, 0, capacity)
	inbounds := make([]*Inbound, 0, capacity)
	for index := 0; index < capacity; index++ {
		platform := &platformProbeFake{}
		platform.value.Store(true)
		platforms = append(platforms, platform)
		inbound := buildPlatformProbeInboundUnmanaged(t, newPlatformProbeTestContext(t, platform), logger)
		inbounds = append(inbounds, inbound)
		t.Cleanup(func() { require.NoError(t, inbound.Close()) })
		waitForPlatformProbe(t, platform, true)
	}

	// One wrapper more than the cache can hold, with every entry still referenced.
	cold := &platformProbeFake{}
	coldInbound := buildPlatformProbeInboundUnmanaged(t, newPlatformProbeTestContext(t, cold), logger)
	t.Cleanup(func() { require.NoError(t, coldInbound.Close()) })
	waitForPlatformProbe(t, cold, false)

	// The production order: close the old Inbound, then rebuild with the same wrapper.
	require.NoError(t, inbounds[0].Close())
	rebuild := buildPlatformProbeInboundUnmanaged(t, newPlatformProbeTestContext(t, platforms[0]), logger)
	t.Cleanup(func() { require.NoError(t, rebuild.Close()) })
	require.Equal(t, int32(1), recorder.platformCalls.Load(),
		"cache pressure discarded the known true capability of a still-live wrapper before serial reload")

	// Settle the pressure: every reference is returned and every probe has finished. The cache may
	// have exceeded its bound while the wrappers were live, but nothing unreferenced is left to keep
	// it there.
	require.NoError(t, coldInbound.Close())
	for _, inbound := range inbounds[1:] {
		require.NoError(t, inbound.Close())
	}
	require.NoError(t, rebuild.Close())
	require.Eventually(t, func() bool {
		return platformAutoRedirectCache.entryCount() <= capacity
	}, 2*time.Second, time.Millisecond,
		"the cache must return to its bound once the pressure's references are returned")
	t.Logf("pressure settled at entryCount=%d (capacity %d)", platformAutoRedirectCache.entryCount(), capacity)
}

// blockedRefreshPlatformProbe answers the first platform call immediately and holds the second one
// until the test releases it. The second call is the one the first reload starts, and it publishes
// while the wrapper is between Inbounds - the ordered window the fifth review pins.
type blockedRefreshPlatformProbe struct {
	platformProbeFake
	refreshStarted chan struct{}
	returnRefresh  chan struct{}
}

func (f *blockedRefreshPlatformProbe) UsePlatformAutoRedirect() bool {
	if f.calls.Add(1) == 2 {
		close(f.refreshStarted)
		<-f.returnRefresh
	}
	return f.value.Load()
}

// TestPlatformAutoRedirectCapabilitySurvivesRefreshInReloadWindow is the fifth review's ordered
// counterexample: close the wrapper's Inbound, let its refresh publish true from the close-to-build
// window, then rebuild with the same wrapper. Both reloads must select the platform branch.
//
// The publication used to be the eviction pass that reclaimed the just-closed entry, because it was
// the only unreferenced one while the other eight wrappers were in use. An event now never evicts the
// entry it reports on, and a pinned wrapper is skipped entirely, so the rebuild still reads true.
func TestPlatformAutoRedirectCapabilitySurvivesRefreshInReloadWindow(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	logger := newRecordingContextLogger()
	probe := &blockedRefreshPlatformProbe{
		refreshStarted: make(chan struct{}),
		returnRefresh:  make(chan struct{}),
	}
	t.Cleanup(func() {
		select {
		case <-probe.returnRefresh:
		default:
			close(probe.returnRefresh)
		}
	})
	probe.value.Store(true)
	ctx := newPlatformProbeTestContext(t, probe)

	first := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, first.Close()) })
	waitForPlatformProbe(t, probe, true)

	for index := 0; index < platformAutoRedirectCapabilityCapacity; index++ {
		other := &platformProbeFake{}
		otherInbound := buildPlatformProbeInboundUnmanaged(t, newPlatformProbeTestContext(t, other), logger)
		t.Cleanup(func() { require.NoError(t, otherInbound.Close()) })
		waitForPlatformProbe(t, other, false)
	}
	require.Equal(t, platformAutoRedirectCapabilityCapacity+1, platformAutoRedirectCache.entryCount())

	require.NoError(t, first.Close())
	second := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	require.Equal(t, int32(1), recorder.platformCalls.Load(),
		"the first reload must select the cached platform redirect")
	select {
	case <-probe.refreshStarted:
	case <-time.After(2 * time.Second):
		t.Fatal("the reload's refresh did not start")
	}
	capability := probeCacheEntry(probe)
	require.NotNil(t, capability)
	require.NoError(t, second.Close())
	require.Equal(t, platformAutoRedirectCapabilityCapacity+1, platformAutoRedirectCache.entryCount(),
		"the closed wrapper's entry must survive while its refresh is still running")

	close(probe.returnRefresh)
	require.Eventually(t, func() bool {
		platformAutoRedirectCache.access.Lock()
		defer platformAutoRedirectCache.access.Unlock()
		return !capability.inflight
	}, 2*time.Second, time.Millisecond, "the refresh must publish before the next build")
	t.Logf("after refresh publication: entryCount=%d", platformAutoRedirectCache.entryCount())

	third := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	t.Cleanup(func() { require.NoError(t, third.Close()) })
	require.Equal(t, int32(2), recorder.platformCalls.Load(),
		"the second reload must select the cached platform redirect after a true refresh in the close-to-build window")
}

// TestPlatformAutoRedirectHandoffPinProtectsAndReleases covers the explicit handoff protection the
// daemon holds across close-to-build: a pinned wrapper is never evicted even when every reference is
// returned and it is the only reclaimable entry, its probe still updates the answer, and the unpin
// makes the cache converge to its bound again.
func TestPlatformAutoRedirectHandoffPinProtectsAndReleases(t *testing.T) {
	withPlatformCapabilityCapacity(t, 1)
	installTestAutoRedirectConstructors(t)
	logger := newRecordingContextLogger()
	pinned := &platformProbeFake{}
	pinned.value.Store(true)
	pinnedContext := newPlatformProbeTestContext(t, pinned)
	first := buildPlatformProbeInboundUnmanaged(t, pinnedContext, logger)
	waitForPlatformProbe(t, pinned, true)

	other := &platformProbeFake{}
	otherInbound := buildPlatformProbeInboundUnmanaged(t, newPlatformProbeTestContext(t, other), logger)
	t.Cleanup(func() { require.NoError(t, otherInbound.Close()) })
	waitForPlatformProbe(t, other, false)
	require.Equal(t, 2, platformAutoRedirectCache.entryCount(), "both wrappers are live and over the bound")

	PinPlatformAutoRedirect(pinned)
	require.Equal(t, 1, PlatformAutoRedirectPinCount(pinned))
	require.NoError(t, first.Close())

	// The pinned entry keeps updating while the handoff is in progress: the next probe publishes the
	// new answer and must not be mistaken for the end of the protection.
	pinned.value.Store(false)
	second := buildPlatformProbeInboundUnmanaged(t, pinnedContext, logger)
	t.Cleanup(func() { require.NoError(t, second.Close()) })
	waitForPlatformProbe(t, pinned, false)
	require.Equal(t, 1, PlatformAutoRedirectPinCount(pinned), "publishing must not release the pin")
	require.NoError(t, second.Close())
	require.NoError(t, otherInbound.Close())

	require.Equal(t, 2, platformAutoRedirectCache.entryCount(),
		"a pinned entry keeps the cache over its bound after every reference is returned")
	UnpinPlatformAutoRedirect(pinned)
	require.Zero(t, PlatformAutoRedirectPinCount(pinned))
	require.Eventually(t, func() bool {
		return platformAutoRedirectCache.entryCount() <= 1
	}, 2*time.Second, time.Millisecond, "unpin must let the cache converge to its bound")
	t.Logf("after unpin: entryCount=%d", platformAutoRedirectCache.entryCount())
}
