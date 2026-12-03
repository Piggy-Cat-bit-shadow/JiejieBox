package tun

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	tun "github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// B2-11: the TUN constructor must not wait for the platform's root probe.
//
// The Android client used to answer UsePlatformAutoRedirect by blocking in runBlocking on the su
// round trip while RootClient.rootAvailable was still null. NewInbound calls that query on its
// construction path, so a cold start paid the round trip before sing-tun had built anything, and a
// device without root paid it only to fall back to the process-internal redirect. These tests pin
// the replacement contract:
//
//   - construction returns with the process-internal path and never waits for the probe;
//   - a probe that answers false keeps the process-internal path, including on a rebuild;
//   - a probe that fails does not fail the construction, and the failure is recorded once;
//   - once a probe answers true, the NEXT construction uses the platform path;
//   - every construction re-probes, so the first answer cannot stick.
//
// The platform-specific constructors are swapped for recorders (autoRedirectPlatformConstructor /
// autoRedirectTunConstructor in inbound.go) so the branch can be observed on a host without
// nftables or SO_MARK. The decision and the timer are the production ones.

// platformProbeFake is a platform integration whose auto-redirect capability query is the slow,
// controllable part of a TUN construction. The embedded nil interface is deliberate: a constructor
// that asks it for anything these tests did not expect panics here instead of silently reading a
// zero value.
type platformProbeFake struct {
	adapter.PlatformInterface

	// firstDelay makes the first query slow, which is the cold-start Android probe.
	firstDelay time.Duration
	// gate holds the first query until the test releases it, for deterministic ordering.
	gate chan struct{}

	value     atomic.Bool
	calls     atomic.Int32
	completed atomic.Bool
}

func (f *platformProbeFake) UsePlatformInterface() bool { return false }

func (f *platformProbeFake) UnderNetworkExtension() bool { return false }

func (f *platformProbeFake) UsePlatformAutoRedirect() bool {
	call := f.calls.Add(1)
	if call == 1 {
		if f.firstDelay > 0 {
			time.Sleep(f.firstDelay)
		}
		if f.gate != nil {
			<-f.gate
		}
	}
	f.completed.Store(true)
	return f.value.Load()
}

// platformProbeErrorFake answers through the optional error-reporting interface instead of the
// bool one, which is how a platform whose probe can fail reports "could not find out".
type platformProbeErrorFake struct {
	platformProbeFake
	err error
}

func (f *platformProbeErrorFake) ProbePlatformAutoRedirect() (bool, error) {
	f.calls.Add(1)
	if f.gate != nil {
		<-f.gate
	}
	f.completed.Store(true)
	return false, f.err
}

// blockingPlatformProbeFake never answers until the test releases it.
type blockingPlatformProbeFake struct {
	adapter.PlatformInterface
	release chan struct{}
}

func (f *blockingPlatformProbeFake) UsePlatformAutoRedirect() bool {
	<-f.release
	return false
}

// panickingPlatformProbeFake stands in for a platform call that throws across the binding
// boundary.
type panickingPlatformProbeFake struct {
	adapter.PlatformInterface
}

func (f *panickingPlatformProbeFake) UsePlatformAutoRedirect() bool {
	panic("probe exploded")
}

// recordingContextLogger records Error calls. Everything else is the NOP logger.
type recordingContextLogger struct {
	log.ContextLogger
	access sync.Mutex
	errors []string
}

func newRecordingContextLogger() *recordingContextLogger {
	return &recordingContextLogger{ContextLogger: log.NewNOPFactory().Logger()}
}

func (l *recordingContextLogger) Error(args ...any) {
	l.access.Lock()
	l.errors = append(l.errors, fmt.Sprint(args...))
	l.access.Unlock()
}

func (l *recordingContextLogger) errorCount() int {
	l.access.Lock()
	defer l.access.Unlock()
	return len(l.errors)
}

func (l *recordingContextLogger) firstError() string {
	l.access.Lock()
	defer l.access.Unlock()
	if len(l.errors) == 0 {
		return ""
	}
	return l.errors[0]
}

// testAutoRedirectConstructors records which constructor the production decision picked.
type testAutoRedirectConstructors struct {
	platformCalls atomic.Int32
	tunCalls      atomic.Int32
	tunOptions    []tun.AutoRedirectOptions
}

func (r *testAutoRedirectConstructors) internalOptions() []tun.AutoRedirectOptions {
	return r.tunOptions
}

func installTestAutoRedirectConstructors(t *testing.T) *testAutoRedirectConstructors {
	t.Helper()
	recorder := &testAutoRedirectConstructors{}
	previousPlatform := autoRedirectPlatformConstructor
	previousTun := autoRedirectTunConstructor
	autoRedirectPlatformConstructor = func(inbound *Inbound) (tun.AutoRedirect, error) {
		recorder.platformCalls.Add(1)
		return &recordingAutoRedirect{}, nil
	}
	autoRedirectTunConstructor = func(options tun.AutoRedirectOptions) (tun.AutoRedirect, error) {
		recorder.tunCalls.Add(1)
		recorder.tunOptions = append(recorder.tunOptions, options)
		return &recordingAutoRedirect{}, nil
	}
	t.Cleanup(func() {
		autoRedirectPlatformConstructor = previousPlatform
		autoRedirectTunConstructor = previousTun
	})
	return recorder
}

func newPlatformProbeTestContext(t *testing.T, platformInterface adapter.PlatformInterface) context.Context {
	t.Helper()
	ctx := service.ContextWithDefaultRegistry(context.Background())
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &stackNetworkManagerStub{})
	ctx = service.ContextWith[adapter.PlatformInterface](ctx, platformInterface)
	return ctx
}

func platformProbeTestOptions() option.TunInboundOptions {
	return option.TunInboundOptions{
		MTU:          9000,
		AutoRoute:    true,
		AutoRedirect: true,
	}
}

func buildPlatformProbeInbound(t *testing.T, ctx context.Context, logger log.ContextLogger) *Inbound {
	t.Helper()
	inbound, err := NewInbound(ctx, nil, logger, "tun-in", platformProbeTestOptions())
	require.NoError(t, err)
	typed, isTun := inbound.(*Inbound)
	require.True(t, isTun)
	t.Cleanup(func() {
		require.NoError(t, typed.Close())
	})
	return typed
}

// waitForPlatformProbe waits until the cache holds want and no probe is in flight. The construction
// sets inflight before it returns, so a caller that reaches this after NewInbound cannot observe the
// pre-probe state by accident.
func waitForPlatformProbe(t *testing.T, platformInterface adapter.PlatformInterface, want bool) {
	t.Helper()
	require.Eventually(t, func() bool {
		entry, loaded := platformAutoRedirectCapabilities.Load(platformInterface)
		if !loaded {
			return false
		}
		capability := entry.(*platformAutoRedirectCapability)
		capability.access.Lock()
		defer capability.access.Unlock()
		return !capability.inflight && capability.value == want
	}, 10*time.Second, 2*time.Millisecond)
}

// TestTUNConstructorDoesNotWaitForPlatformRootProbe is acceptance item 1: a construction whose
// platform probe takes two seconds must return in well under 50 ms, commit to the process-internal
// path, and use the platform path once the probe resolves (acceptance item 4).
func TestTUNConstructorDoesNotWaitForPlatformRootProbe(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	platformInterface := &platformProbeFake{firstDelay: 2 * time.Second}
	platformInterface.value.Store(true)
	ctx := newPlatformProbeTestContext(t, platformInterface)

	started := time.Now()
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	elapsed := time.Since(started)
	t.Logf("TUN construction returned in %d us while the platform probe is sleeping 2s", elapsed.Microseconds())

	require.Less(t, elapsed, 50*time.Millisecond,
		"the TUN constructor waited for the platform root probe")
	require.Equal(t, int32(1), recorder.tunCalls.Load(),
		"an unresolved capability must commit to the process-internal path without waiting")
	require.Zero(t, recorder.platformCalls.Load())
	require.False(t, platformInterface.completed.Load(),
		"the probe must still be running when the constructor returns")

	waitForPlatformProbe(t, platformInterface, true)
	require.True(t, platformInterface.completed.Load())

	// Acceptance item 4: the probe resolved true in the background, so the next construction, which
	// stands for a service reload or the next Box start, takes the platform path.
	rebuildStarted := time.Now()
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	rebuildElapsed := time.Since(rebuildStarted)
	t.Logf("rebuild after the cached answer resolved returned in %d us", rebuildElapsed.Microseconds())
	require.Less(t, rebuildElapsed, 50*time.Millisecond,
		"the rebuild must read the cached answer, not wait for a fresh probe")
	require.Equal(t, int32(1), recorder.platformCalls.Load(),
		"the rebuild after the probe resolved must use the platform path")
	require.Equal(t, int32(1), recorder.tunCalls.Load(),
		"the process-internal constructor must not be used again")
}

// TestPlatformAutoRedirectWithoutRootUsesProcessInternalPath is acceptance item 2: a false answer
// selects the process-internal redirect, keeps selecting it on a rebuild, and neither construction
// panics.
func TestPlatformAutoRedirectWithoutRootUsesProcessInternalPath(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	platformInterface := &platformProbeFake{gate: make(chan struct{})}
	ctx := newPlatformProbeTestContext(t, platformInterface)

	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(1), recorder.tunCalls.Load(),
		"a false capability must select the process-internal redirect")
	require.Zero(t, recorder.platformCalls.Load())
	require.Len(t, recorder.internalOptions(), 1)
	require.IsType(t, (*autoRedirectHandler)(nil), recorder.internalOptions()[0].Handler,
		"the process-internal constructor must receive the inbound's own handler")
	require.False(t, platformInterface.completed.Load(),
		"the decision must not be made from a probe the constructor waited for")

	close(platformInterface.gate)
	waitForPlatformProbe(t, platformInterface, false)

	// A resolved "no root" is a real answer: a rebuild must not turn into the platform path.
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(2), recorder.tunCalls.Load())
	require.Zero(t, recorder.platformCalls.Load())
}

// TestPlatformAutoRedirectProbeFailureFallsBackAndIsRecorded is acceptance item 3: a probe that
// fails does not fail the construction, falls back to the internal path, and records one error.
func TestPlatformAutoRedirectProbeFailureFallsBackAndIsRecorded(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	logger := newRecordingContextLogger()
	platformInterface := &platformProbeErrorFake{
		platformProbeFake: platformProbeFake{gate: make(chan struct{})},
		err:               errors.New("su: permission denied"),
	}
	ctx := newPlatformProbeTestContext(t, platformInterface)

	buildPlatformProbeInbound(t, ctx, logger)
	require.Equal(t, int32(1), recorder.tunCalls.Load(),
		"a failed probe must fall back to the process-internal redirect")
	require.Zero(t, recorder.platformCalls.Load())
	require.Zero(t, logger.errorCount(), "nothing may be logged before the probe fails")

	close(platformInterface.gate)
	require.Eventually(t, func() bool { return logger.errorCount() == 1 },
		10*time.Second, 2*time.Millisecond, "the failed probe must be recorded exactly once")
	require.Contains(t, logger.firstError(), "su: permission denied")
	waitForPlatformProbe(t, platformInterface, false)

	// One probe, one record: a failure is not retried by the same construction.
	require.Equal(t, 1, logger.errorCount())

	// The failure leaves the cached value alone; the platform is still not used.
	buildPlatformProbeInbound(t, ctx, newRecordingContextLogger())
	require.Equal(t, int32(2), recorder.tunCalls.Load())
	require.Zero(t, recorder.platformCalls.Load())
}

// TestPlatformAutoRedirectCapabilityIsReProbedOnEveryRebuild pins the "must not stick" rule in both
// directions: a false that becomes true is picked up, and a true that becomes false is picked up
// too. Each construction reads the cache and starts one refresh, so after a completed probe the
// following construction sees the new value.
func TestPlatformAutoRedirectCapabilityIsReProbedOnEveryRebuild(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	platformInterface := &platformProbeFake{}
	ctx := newPlatformProbeTestContext(t, platformInterface)

	// First answer: no platform path.
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(1), recorder.tunCalls.Load())
	waitForPlatformProbe(t, platformInterface, false)

	// Root granted: the next construction still reads false, but its probe resolves true, so the
	// construction after that uses the platform path.
	platformInterface.value.Store(true)
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(2), recorder.tunCalls.Load())
	waitForPlatformProbe(t, platformInterface, true)

	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(1), recorder.platformCalls.Load())
	waitForPlatformProbe(t, platformInterface, true)

	// Root revoked: the same path must carry the new answer the other way.
	platformInterface.value.Store(false)
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(2), recorder.platformCalls.Load())
	waitForPlatformProbe(t, platformInterface, false)

	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())
	require.Equal(t, int32(3), recorder.tunCalls.Load())
	require.Equal(t, int32(2), recorder.platformCalls.Load())
}

// TestPlatformAutoRedirectCapabilityIsPerPlatformInterface keeps two Boxes in one process from
// reading each other's answer.
func TestPlatformAutoRedirectCapabilityIsPerPlatformInterface(t *testing.T) {
	recorder := installTestAutoRedirectConstructors(t)
	rooted := &platformProbeFake{}
	rooted.value.Store(true)
	unrooted := &platformProbeFake{}
	rootedContext := newPlatformProbeTestContext(t, rooted)
	unrootedContext := newPlatformProbeTestContext(t, unrooted)

	buildPlatformProbeInbound(t, rootedContext, log.NewNOPFactory().Logger())
	waitForPlatformProbe(t, rooted, true)
	buildPlatformProbeInbound(t, rootedContext, log.NewNOPFactory().Logger())
	require.Equal(t, int32(1), recorder.platformCalls.Load())

	internalBefore := recorder.tunCalls.Load()
	buildPlatformProbeInbound(t, unrootedContext, log.NewNOPFactory().Logger())
	require.Equal(t, internalBefore+1, recorder.tunCalls.Load(),
		"one platform interface's answer must not be reused for another")
	require.Equal(t, int32(1), recorder.platformCalls.Load())
	waitForPlatformProbe(t, unrooted, false)
}

// TestPlatformAutoRedirectProbeTimeoutFallsBack covers the audit's timeout case without sleeping
// for the production timeout.
func TestPlatformAutoRedirectProbeTimeoutFallsBack(t *testing.T) {
	platformInterface := &blockingPlatformProbeFake{release: make(chan struct{})}
	started := time.Now()
	value, err := probePlatformAutoRedirect(platformInterface, 20*time.Millisecond)
	require.ErrorContains(t, err, "timed out")
	require.False(t, value)
	require.Less(t, time.Since(started), time.Second)
	close(platformInterface.release)
}

// TestPlatformAutoRedirectProbePanicIsRecorded keeps a foreign implementation's panic from taking
// the process down from a background probe.
func TestPlatformAutoRedirectProbePanicIsRecorded(t *testing.T) {
	value, err := probePlatformAutoRedirect(&panickingPlatformProbeFake{}, time.Second)
	require.ErrorContains(t, err, "probe panicked")
	require.False(t, value)
}
