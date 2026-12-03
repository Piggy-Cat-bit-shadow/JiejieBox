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
//   - the cache entry leaves the map with its last Inbound, and a probe still running when the
//     last Inbound closes removes it when it returns.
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

// probeCacheEntry returns the capability entry the cache currently holds for platformInterface.
func probeCacheEntry(platformInterface adapter.PlatformInterface) *platformAutoRedirectCapability {
	entry, loaded := platformAutoRedirectCapabilities.Load(platformInterface)
	if !loaded {
		return nil
	}
	return entry.(*platformAutoRedirectCapability)
}

// probeInFlight reports whether the entry for platformInterface still has a platform call running.
func probeInFlight(platformInterface adapter.PlatformInterface) bool {
	capability := probeCacheEntry(platformInterface)
	if capability == nil {
		return false
	}
	capability.access.Lock()
	defer capability.access.Unlock()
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
	require.Eventually(t, func() bool { return probeCacheEntry(probe) == nil }, 2*time.Second, time.Millisecond,
		"the closed inbounds' entry must be removed when the probe returns")
}

// TestPlatformAutoRedirectCapabilityEntryIsReleasedOnClose covers the cache's lifecycle: the entry
// leaves the map with its last Inbound, but not before a probe that is still running comes back.
func TestPlatformAutoRedirectCapabilityEntryIsReleasedOnClose(t *testing.T) {
	withPlatformProbeTimeout(t, 40*time.Millisecond)
	installTestAutoRedirectConstructors(t)
	probe := &gatedPlatformProbe{release: make(chan struct{})}
	logger := newRecordingContextLogger()
	ctx := newPlatformProbeTestContext(t, probe)

	inbound := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	require.Eventually(t, func() bool { return probe.calls.Load() == 1 }, 2*time.Second, time.Millisecond)
	require.NotNil(t, probeCacheEntry(probe), "the constructor must have stored a cache entry")

	require.NoError(t, inbound.Close())
	require.NotNil(t, probeCacheEntry(probe),
		"the entry must outlive Close while its platform call is still running; deleting it here would duplicate the call")
	require.True(t, probeInFlight(probe))

	// The platform call returns after the last reference was dropped, so the probe is what removes
	// the entry.
	close(probe.release)
	require.Eventually(t, func() bool { return probeCacheEntry(probe) == nil }, 2*time.Second, time.Millisecond,
		"the probe must remove the entry when it returns and no Inbound references it")

	// The next Box start resolves from scratch, with exactly one new probe and no stale answer.
	second := buildPlatformProbeInboundUnmanaged(t, ctx, logger)
	require.Eventually(t, func() bool { return probe.calls.Load() == 2 }, 2*time.Second, time.Millisecond,
		"a released entry must be recreated by the next construction")
	require.Eventually(t, func() bool { return !probeInFlight(probe) }, 2*time.Second, time.Millisecond,
		"the recreated probe returns immediately because its release is already closed")
	require.NoError(t, second.Close())
	require.Eventually(t, func() bool { return probeCacheEntry(probe) == nil }, 2*time.Second, time.Millisecond,
		"the recreated entry must be released the same way")
}
