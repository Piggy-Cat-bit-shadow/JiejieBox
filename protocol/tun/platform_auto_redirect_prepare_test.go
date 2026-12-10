package tun

import (
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

// platformPreparerFake is the explicit preparation path a bound Android client implements. The
// embedded platformProbeFake supplies the rest of the platform interface so the same value can be
// registered in the Box context.
type platformPreparerFake struct {
	*platformProbeFake
	code         int32
	err          error
	delay        time.Duration
	finished     chan struct{}
	prepareCalls int
}

func (f *platformPreparerFake) PreparePlatformAutoRedirect() (int32, error) {
	f.prepareCalls++
	if f.delay > 0 {
		time.Sleep(f.delay)
	}
	if f.finished != nil {
		f.finished <- struct{}{}
	}
	return f.code, f.err
}

// forceAndroidPreparedPath makes the package decision describe an Android app process (non-zero
// UID) on the test host. The production decision reads runtime.GOOS and os.Getuid once per
// construction; these are variables precisely so this can be exercised without a device.
func forceAndroidPreparedPath(t *testing.T, uid int) {
	t.Helper()
	previousRequiresPreparation := platformAutoRedirectRequiresPreparation
	previousUID := platformAutoRedirectProcessUID
	platformAutoRedirectRequiresPreparation = true
	platformAutoRedirectProcessUID = func() int { return uid }
	t.Cleanup(func() {
		platformAutoRedirectRequiresPreparation = previousRequiresPreparation
		platformAutoRedirectProcessUID = previousUID
	})
}

// TestPreparedPlatformAutoRedirectIsConsumedByTheFirstConstruction is the acceptance that the
// old async design could not meet: the preparation is the constructor's input, so a new wrapper's
// first TUN build takes the platform path instead of committing to the process-internal one.
func TestPreparedPlatformAutoRedirectIsConsumedByTheFirstConstruction(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	recorder := installTestAutoRedirectConstructors(t)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectPrepared}
	ctx := newPlatformProbeTestContext(t, platformInterface)
	token := "prepare:test:1"

	require.NoError(t, PreparePlatformAutoRedirect(platformInterface, token))
	ctx = ContextWithPlatformAutoRedirectToken(ctx, token)
	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())

	require.Equal(t, int32(1), recorder.platformCalls.Load(), "the first construction must take the platform path")
	require.Zero(t, recorder.tunCalls.Load(), "a prepared true must never fall through to the process-internal path")
}

// TestUnpreparedAndroidAutoRedirectIsAnExplicitError covers the case that used to fail later as
// "auto_redirect requires root" after the whole service had been torn down. On Android the
// constructor must refuse to select the internal implementation when no preparation was consumed.
func TestUnpreparedAndroidAutoRedirectIsAnExplicitError(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectPrepared}
	ctx := newPlatformProbeTestContext(t, platformInterface)

	_, err := NewInbound(ctx, nil, log.NewNOPFactory().Logger(), "tun-in", platformProbeTestOptions())
	require.ErrorContains(t, err, "not prepared")
}

// TestPrepareNoRootFailsBeforeTheConstructor is the first half of the "keep the healthy instance"
// contract: a platform answer of "no Root service" is an error at the preparation boundary, not a
// value the constructor discovers after the old instance has been closed.
func TestPrepareNoRootFailsBeforeTheConstructor(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectNoRoot}
	err := PreparePlatformAutoRedirect(platformInterface, "prepare:test:2")
	require.ErrorContains(t, err, "does not provide a Root service")
}

// TestPrepareDenialIsDistinctFromNoRoot pins the user-visible classification the old boolean query
// could not carry.
func TestPrepareDenialIsDistinctFromNoRoot(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectDenied}
	err := PreparePlatformAutoRedirect(platformInterface, "prepare:test:3")
	require.ErrorContains(t, err, "authorization was refused")
}

// TestPreparePlatformAutoRedirectReportsPlatformFailure keeps "could not find out" distinct from
// "the platform said no": a failed probe must reach the caller, not be flattened into a false
// capability and then into the internal path.
func TestPreparePlatformAutoRedirectReportsPlatformFailure(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{
		platformProbeFake: &platformProbeFake{},
		code:              platformAutoRedirectUnknown,
		err:               errors.New("probe failed"),
	}
	err := PreparePlatformAutoRedirect(platformInterface, "prepare:test:4")
	require.ErrorContains(t, err, "probe failed")
}

// TestPreparePlatformAutoRedirectIsBounded pins the kernel-side watchdog. The platform call has
// no context; the preparation abandons the wait and invalidates the late answer so it cannot
// satisfy the next start.
func TestPreparePlatformAutoRedirectIsBounded(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	previousTimeout := platformAutoRedirectPrepareTimeout
	platformAutoRedirectPrepareTimeout = 20 * time.Millisecond
	t.Cleanup(func() {
		platformAutoRedirectPrepareTimeout = previousTimeout
	})
	platformInterface := &platformPreparerFake{
		platformProbeFake: &platformProbeFake{},
		code:              platformAutoRedirectPrepared,
		delay:             250 * time.Millisecond,
	}
	err := PreparePlatformAutoRedirect(platformInterface, "prepare:test:5")
	require.ErrorContains(t, err, "timed out")
}

// TestPreparePlatformAutoRedirectRejectsLateAnswerAfterTimeout is the second half of the bounded
// preparation: the abandoned platform call must not publish into the entry a later start reads.
func TestPreparePlatformAutoRedirectRejectsLateAnswerAfterTimeout(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	previousTimeout := platformAutoRedirectPrepareTimeout
	platformAutoRedirectPrepareTimeout = 20 * time.Millisecond
	t.Cleanup(func() {
		platformAutoRedirectPrepareTimeout = previousTimeout
	})
	finished := make(chan struct{}, 2)
	platformInterface := &platformPreparerFake{
		platformProbeFake: &platformProbeFake{},
		code:              platformAutoRedirectPrepared,
		delay:             120 * time.Millisecond,
		finished:          finished,
	}
	require.Error(t, PreparePlatformAutoRedirect(platformInterface, "prepare:test:6"))

	// Wait for the abandoned call itself to return; the test must observe the call, not an
	// `inflight` flag the explicit preparation path does not use. The channel send also orders the
	// delay reset after the goroutine's read, which is what the race detector needs.
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the abandoned platform call never returned")
	}
	platformInterface.delay = 0
	require.NoError(t, PreparePlatformAutoRedirect(platformInterface, "prepare:test:6"))
	select {
	case <-finished:
	case <-time.After(2 * time.Second):
		t.Fatal("the replacement platform call never returned")
	}
	capability, err := consumePreparedPlatformAutoRedirect(platformInterface, "prepare:test:6")
	require.NoError(t, err)
	require.NotNil(t, capability)
	platformAutoRedirectCache.release(capability)
}

// TestPrepareTokenMismatchIsNotConsumed keeps a preparation for one apply from satisfying another.
func TestPrepareTokenMismatchIsNotConsumed(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectPrepared}
	require.NoError(t, PreparePlatformAutoRedirect(platformInterface, "prepare:test:7"))
	_, err := consumePreparedPlatformAutoRedirect(platformInterface, "prepare:test:other")
	require.ErrorContains(t, err, "not prepared for this start")
}

// TestReleasedPreparationIsNotConsumed covers the cancel/stop cleanup path: the daemon's deferred
// release must leave nothing for a later constructor to consume.
func TestReleasedPreparationIsNotConsumed(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectPrepared}
	require.NoError(t, PreparePlatformAutoRedirect(platformInterface, "prepare:test:8"))
	ReleasePreparedPlatformAutoRedirect(platformInterface, "prepare:test:8")
	_, err := consumePreparedPlatformAutoRedirect(platformInterface, "prepare:test:8")
	require.ErrorContains(t, err, "not prepared for this start")
}

// TestRecheckKeepsAReadyAnswer pins the path where the Binder is still alive: the pre-teardown
// recheck must not consume the answer the constructor is about to read.
func TestRecheckKeepsAReadyAnswer(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectPrepared}
	require.NoError(t, PreparePlatformAutoRedirect(platformInterface, "prepare:test:9"))
	require.NoError(t, RecheckPreparedPlatformAutoRedirect(platformInterface, "prepare:test:9"))
	capability, err := consumePreparedPlatformAutoRedirect(platformInterface, "prepare:test:9")
	require.NoError(t, err)
	require.NotNil(t, capability)
	platformAutoRedirectCache.release(capability)
}

// TestRecheckRejectsAStaleReady is the Binder-death window: the first preparation was ready, but
// the recheck sees the Root service gone. The close-old step must not proceed.
func TestRecheckRejectsAStaleReady(t *testing.T) {
	forceAndroidPreparedPath(t, 2000)
	platformInterface := &platformPreparerFake{platformProbeFake: &platformProbeFake{}, code: platformAutoRedirectPrepared}
	require.NoError(t, PreparePlatformAutoRedirect(platformInterface, "prepare:test:10"))
	platformInterface.code = platformAutoRedirectBinderFell
	err := RecheckPreparedPlatformAutoRedirect(platformInterface, "prepare:test:10")
	require.ErrorContains(t, err, "Root service disconnected")
	_, err = consumePreparedPlatformAutoRedirect(platformInterface, "prepare:test:10")
	require.ErrorContains(t, err, "not prepared for this start")
}

// TestAndroidRootProcessKeepsTheInternalPath pins the other side of the gate: a CLI-style process
// that really runs as uid 0 can still use sing-tun's internal redirect. It must not be forced
// through the app's preparation path, and it must not call the preparer.
func TestAndroidRootProcessKeepsTheInternalPath(t *testing.T) {
	forceAndroidPreparedPath(t, 0)
	recorder := installTestAutoRedirectConstructors(t)
	platformInterface := &platformPreparerFake{
		platformProbeFake: &platformProbeFake{},
		code:              platformAutoRedirectNoRoot,
	}
	ctx := newPlatformProbeTestContext(t, platformInterface)

	buildPlatformProbeInbound(t, ctx, log.NewNOPFactory().Logger())

	require.Equal(t, int32(1), recorder.tunCalls.Load(), "uid 0 keeps the process-internal path")
	require.Zero(t, platformInterface.prepareCalls, "a root process must not request the app preparation")
}
