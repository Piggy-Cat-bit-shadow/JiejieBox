package wireguard

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service/pause"
	"github.com/sagernet/wireguard-go/conn"
	"github.com/sagernet/wireguard-go/device"

	"github.com/stretchr/testify/require"
)

// These tests exercise the resume/rebind retry state machine without a real socket or network.
// A wireguard-go Device is built over the package's eventless fake tun and a no-op Bind, and the
// upHook/bindUpdateHook seams decide whether Up/BindUpdate succeed. The device is never started, so
// nothing here opens a port or sends a packet.

// resumeTestBind is a conn.Bind with no sockets. The tests replace Up/BindUpdate through the
// endpoint seams, so no method may need to produce a receiver.
type resumeTestBind struct{}

func (b *resumeTestBind) Open(port uint16) ([]conn.ReceiveFunc, uint16, error) {
	return nil, port, nil
}

func (b *resumeTestBind) Close() error { return nil }

func (b *resumeTestBind) SetMark(mark uint32) error { return nil }

func (b *resumeTestBind) Send(bufs [][]byte, ep conn.Endpoint, offset int) error { return nil }

func (b *resumeTestBind) ParseEndpoint(s string) (conn.Endpoint, error) {
	return nil, errors.New("resumeTestBind does not parse endpoints")
}

func (b *resumeTestBind) BatchSize() int { return 1 }

func (b *resumeTestBind) SetReservedForEndpoint(destination netip.AddrPort, reserved [3]byte) {}

type resumeTestSeams struct {
	access sync.Mutex
	// upCalls and bindCalls count the endpoint's device transitions, including the injected
	// failures; the counters are the witness that an event really retried or did not.
	upCalls   int
	bindCalls int
	upErr     error
	bindErr   error
	lastUp    *device.Device

	upEntered   chan struct{}
	upRelease   chan struct{}
	bindEntered chan struct{}
	bindRelease chan struct{}
}

func (s *resumeTestSeams) up(wgDevice *device.Device) error {
	s.access.Lock()
	s.upCalls++
	s.lastUp = wgDevice
	err := s.upErr
	entered, release := s.upEntered, s.upRelease
	s.access.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if release != nil {
		<-release
	}
	return err
}

func (s *resumeTestSeams) bind(wgDevice *device.Device) error {
	s.access.Lock()
	s.bindCalls++
	err := s.bindErr
	entered, release := s.bindEntered, s.bindRelease
	s.access.Unlock()
	if entered != nil {
		select {
		case entered <- struct{}{}:
		default:
		}
	}
	if release != nil {
		<-release
	}
	return err
}

func (s *resumeTestSeams) setUpError(err error) {
	s.access.Lock()
	s.upErr = err
	s.access.Unlock()
}

func (s *resumeTestSeams) setBindError(err error) {
	s.access.Lock()
	s.bindErr = err
	s.access.Unlock()
}

func (s *resumeTestSeams) setBindGate(entered chan struct{}, release chan struct{}) {
	s.access.Lock()
	s.bindEntered = entered
	s.bindRelease = release
	s.access.Unlock()
}

func (s *resumeTestSeams) setUpGate(entered chan struct{}, release chan struct{}) {
	s.access.Lock()
	s.upEntered = entered
	s.upRelease = release
	s.access.Unlock()
}

func (s *resumeTestSeams) counts() (up int, bind int) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.upCalls, s.bindCalls
}

func (s *resumeTestSeams) lastUpDevice() *device.Device {
	s.access.Lock()
	defer s.access.Unlock()
	return s.lastUp
}

type resumeRetryFixture struct {
	endpoint *Endpoint
	device   *device.Device
	seams    *resumeTestSeams
}

func newResumeTestDevice(t *testing.T, ctx context.Context) *device.Device {
	t.Helper()
	wgDevice := device.NewDevice(ctx, newEventlessDevice(), &resumeTestBind{}, &device.Logger{
		Verbosef: func(string, ...any) {},
		Errorf:   func(string, ...any) {},
	}, 1)
	t.Cleanup(wgDevice.Close)
	return wgDevice
}

func newResumeRetryFixture(t *testing.T) *resumeRetryFixture {
	t.Helper()
	ctx := context.Background()
	wgDevice := newResumeTestDevice(t, ctx)
	endpoint, err := NewEndpoint(EndpointOptions{
		Context:    ctx,
		Logger:     log.NewNOPFactory().Logger(),
		Tag:        "wg-resume-fake",
		PrivateKey: testPrivateKey,
	})
	require.NoError(t, err)
	require.NoError(t, endpoint.Initialize(nil))
	seams := &resumeTestSeams{}
	endpoint.stateAccess.Lock()
	endpoint.device.Store(wgDevice)
	endpoint.everPublished = true
	endpoint.addressingReady = true
	endpoint.upHook = seams.up
	endpoint.bindUpdateHook = seams.bind
	endpoint.stateAccess.Unlock()
	t.Cleanup(func() { _ = endpoint.Close() })
	return &resumeRetryFixture{endpoint: endpoint, device: wgDevice, seams: seams}
}

func (f *resumeRetryFixture) pendingResumeError() error {
	f.endpoint.stateAccess.Lock()
	defer f.endpoint.stateAccess.Unlock()
	return f.endpoint.resumeErr
}

func (f *resumeRetryFixture) networkPaused() bool {
	f.endpoint.stateAccess.Lock()
	defer f.endpoint.stateAccess.Unlock()
	return f.endpoint.networkPaused
}

func (f *resumeRetryFixture) upCalls() int {
	up, _ := f.seams.counts()
	return up
}

func resumeTestDial(t *testing.T, endpoint *Endpoint) {
	t.Helper()
	// The stack is intentionally not started; what matters is that DialContext reaches the
	// resume/beginUse path before the dial itself fails. Any error is from the unstarted stack.
	_, _ = endpoint.DialContext(context.Background(), "tcp",
		M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 80))
}

// A failed Up from SetIdle(false) must not be forgotten, and the next real activity retries it.
// The failure keeps the old suspended state and leaves the probe gate closed.
func TestFailedResumeUpIsRememberedAndRetriedByNextActivity(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	injected := errors.New("injected resume Up failure")

	fixture.seams.setUpError(injected)
	endpoint.suspended.Store(true)
	endpoint.SetIdle(false)

	require.Equal(t, 1, fixture.upCalls())
	require.ErrorIs(t, fixture.pendingResumeError(), injected)
	require.True(t, endpoint.suspended.Load(),
		"a failed resume must not clear the old suspended state")
	require.Same(t, fixture.device, endpoint.device.Load(),
		"a failed resume must not replace or clear the published device")

	// A background probe is still refused and must not be the thing that retries the resume.
	_, err := endpoint.DialContext(adapter.ContextWithBackgroundProbe(context.Background()), "tcp",
		M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 80))
	require.ErrorIs(t, err, adapter.ErrResourceSuspended)
	require.Equal(t, 1, fixture.upCalls(), "the refused probe must not trigger an Up")

	// The next demand retries the remembered transition; clearing the injected error lets it heal.
	fixture.seams.setUpError(nil)
	resumeTestDial(t, endpoint)
	require.Equal(t, 2, fixture.upCalls())
	require.NoError(t, fixture.pendingResumeError())
	require.False(t, endpoint.suspended.Load())
}

// A failed Up on the network-wake callback is remembered; a pause does not clear the error and a
// later wake retries it until it succeeds.
func TestFailedNetworkWakeResumeIsRetriedByNetworkEvent(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	first := errors.New("network wake resume failure")
	second := errors.New("network wake resume failure again")

	fixture.seams.setUpError(first)
	endpoint.onPauseUpdated(pause.EventNetworkPause)
	require.True(t, fixture.networkPaused())
	endpoint.onPauseUpdated(pause.EventNetworkWake)
	require.False(t, fixture.networkPaused())
	require.Equal(t, 1, fixture.upCalls())
	require.ErrorIs(t, fixture.pendingResumeError(), first)
	require.False(t, endpoint.suspended.Load(),
		"the old suspended state was false and must stay false after the failure")

	// Pausing again keeps the remembered failure and does not Up.
	endpoint.onPauseUpdated(pause.EventNetworkPause)
	require.ErrorIs(t, fixture.pendingResumeError(), first)
	require.Equal(t, 1, fixture.upCalls())

	fixture.seams.setUpError(second)
	endpoint.onPauseUpdated(pause.EventNetworkWake)
	require.Equal(t, 2, fixture.upCalls())
	require.ErrorIs(t, fixture.pendingResumeError(), second)

	fixture.seams.setUpError(nil)
	endpoint.onPauseUpdated(pause.EventNetworkWake)
	require.Equal(t, 3, fixture.upCalls())
	require.NoError(t, fixture.pendingResumeError())
}

// A forced BindUpdate failure is returned and remembered; every existing entry point (network
// wake, activity, the next BindUpdate) retries Up instead of treating the down device as healthy.
func TestFailedBindUpdateIsRememberedAndRetriedByExistingEntryPoints(t *testing.T) {
	t.Run("network wake", func(t *testing.T) {
		fixture := newResumeRetryFixture(t)
		injected := errors.New("injected BindUpdate failure")
		fixture.seams.setBindError(injected)

		err := fixture.endpoint.BindUpdate()
		require.ErrorIs(t, err, injected, "a forced bind failure must still be reported to the caller")
		up, bind := fixture.seams.counts()
		require.Zero(t, up)
		require.Equal(t, 1, bind)
		require.ErrorIs(t, fixture.pendingResumeError(), injected)
		require.Same(t, fixture.device, fixture.endpoint.device.Load(),
			"the published device must remain the same so the retry can find it")

		fixture.seams.setUpError(nil)
		fixture.endpoint.onPauseUpdated(pause.EventNetworkWake)
		up, bind = fixture.seams.counts()
		require.Equal(t, 1, up, "the network event must retry Up")
		require.Equal(t, 1, bind, "the retry must not call BindUpdate again")
		require.NoError(t, fixture.pendingResumeError())
	})

	t.Run("next BindUpdate", func(t *testing.T) {
		fixture := newResumeRetryFixture(t)
		injected := errors.New("injected BindUpdate failure")
		fixture.seams.setBindError(injected)
		require.ErrorIs(t, fixture.endpoint.BindUpdate(), injected)

		fixture.seams.setUpError(nil)
		fixture.seams.setBindError(errors.New("must not be called while a resume is pending"))
		require.NoError(t, fixture.endpoint.BindUpdate())
		up, bind := fixture.seams.counts()
		require.Equal(t, 1, up)
		require.Equal(t, 1, bind)
		require.NoError(t, fixture.pendingResumeError())
	})

	t.Run("next activity", func(t *testing.T) {
		fixture := newResumeRetryFixture(t)
		injected := errors.New("injected BindUpdate failure")
		fixture.seams.setBindError(injected)
		require.ErrorIs(t, fixture.endpoint.BindUpdate(), injected)

		fixture.seams.setUpError(nil)
		resumeTestDial(t, fixture.endpoint)
		require.Equal(t, 1, fixture.upCalls())
		require.NoError(t, fixture.pendingResumeError())
	})
}

// The existing device-wake goroutine retries a failed resume, but a deliberate idle (which clears
// the pending error) still prevents a wake from bringing the endpoint up.
func TestDeviceWakeRetriesPendingResumeButNotIdle(t *testing.T) {
	t.Run("retries pending", func(t *testing.T) {
		fixture := newResumeRetryFixture(t)
		endpoint := fixture.endpoint
		injected := errors.New("resume failure before device wake")
		fixture.seams.setUpError(injected)
		endpoint.suspended.Store(true)
		endpoint.SetIdle(false)
		require.ErrorIs(t, fixture.pendingResumeError(), injected)
		require.Equal(t, 1, fixture.upCalls())

		fixture.seams.setUpError(nil)
		endpoint.onDeviceWake(pause.EventDeviceWake)
		require.Eventually(t, func() bool {
			return fixture.upCalls() == 2
		}, 2*time.Second, 2*time.Millisecond, "the device wake must retry the pending resume")
		require.NoError(t, fixture.pendingResumeError())
		require.False(t, endpoint.suspended.Load())
		require.False(t, endpoint.WorkerResident())
	})

	t.Run("skips explicit idle", func(t *testing.T) {
		fixture := newResumeRetryFixture(t)
		endpoint := fixture.endpoint
		fixture.seams.setUpError(errors.New("resume failure before idle"))
		endpoint.suspended.Store(true)
		endpoint.SetIdle(false)
		require.NotNil(t, fixture.pendingResumeError())

		fixture.seams.setUpError(nil)
		endpoint.SetIdle(true) // explicit idle supersedes the pending resume
		require.NoError(t, fixture.pendingResumeError())
		require.True(t, endpoint.suspended.Load())
		before := fixture.upCalls()

		endpoint.onDeviceWake(pause.EventDeviceWake)
		endpoint.onPauseUpdated(pause.EventNetworkWake)
		endpoint.rebindOnWake()
		require.Never(t, func() bool {
			return fixture.upCalls() != before
		}, 100*time.Millisecond, 5*time.Millisecond,
			"neither a device wake nor a network wake may Up a deliberately idle endpoint")
		require.True(t, endpoint.suspended.Load())

		// A real resume still retries because suspended itself records that the device is down.
		endpoint.SetIdle(false)
		require.Equal(t, before+1, fixture.upCalls())
		require.NoError(t, fixture.pendingResumeError())
		require.False(t, endpoint.suspended.Load())
	})
}

// Close clears the remembered error and every retry entry point becomes inert. The delayed
// failure of an in-flight BindUpdate does not resurrect the closed endpoint or record stale state.
func TestFailedResumeIsClearedByCloseAndLateFailureCannotRevive(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	injected := errors.New("resume failure before Close")
	fixture.seams.setUpError(injected)
	endpoint.suspended.Store(true)
	endpoint.SetIdle(false)
	require.ErrorIs(t, fixture.pendingResumeError(), injected)

	require.NoError(t, endpoint.Close())
	require.NoError(t, fixture.pendingResumeError(), "Close must clear the pending resume error")
	require.Nil(t, endpoint.device.Load())
	before := fixture.upCalls()

	endpoint.onPauseUpdated(pause.EventNetworkWake)
	endpoint.onDeviceWake(pause.EventDeviceWake)
	endpoint.rebindOnWake()
	endpoint.SetIdle(false)
	require.Never(t, func() bool {
		return fixture.upCalls() != before
	}, 100*time.Millisecond, 5*time.Millisecond, "no retry may run after Close")

	_, err := endpoint.DialContext(context.Background(), "tcp", M.SocksaddrFrom(netip.MustParseAddr("10.0.0.1"), 80))
	require.ErrorIs(t, err, os.ErrClosed)
	require.ErrorIs(t, endpoint.BindUpdate(), os.ErrClosed)
	require.ErrorIs(t, endpoint.WritePackets([][]byte{make([]byte, 40)}), os.ErrClosed)
	require.NoError(t, endpoint.Close(), "Close remains idempotent")

	t.Run("late bind failure after Close", func(t *testing.T) {
		late := newResumeRetryFixture(t)
		entered := make(chan struct{}, 1)
		release := make(chan struct{})
		late.seams.setBindGate(entered, release)
		late.seams.setBindError(errors.New("late bind failure"))
		result := make(chan error, 1)
		go func() {
			result <- late.endpoint.BindUpdate()
		}()
		<-entered
		require.NoError(t, late.endpoint.Close())
		close(release)
		require.Error(t, <-result)
		require.NoError(t, late.pendingResumeError(),
			"a failure reported after Close must not be recorded")
		require.Nil(t, late.endpoint.device.Load())
		beforeLate := late.upCalls()
		late.endpoint.onPauseUpdated(pause.EventNetworkWake)
		late.endpoint.rebindOnWake()
		late.endpoint.SetIdle(false)
		require.Zero(t, beforeLate)
		require.Zero(t, late.upCalls())
	})
}

// An explicit idle that lands while BindUpdate is failing wins: the late failure must not create
// a pending resume that a wake would act on while the endpoint is idle.
func TestLateBindFailureAfterExplicitIdleDoesNotRevive(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	entered := make(chan struct{}, 1)
	release := make(chan struct{})
	fixture.seams.setBindGate(entered, release)
	fixture.seams.setBindError(errors.New("late bind failure"))
	result := make(chan error, 1)
	go func() {
		result <- endpoint.BindUpdate()
	}()
	<-entered

	endpoint.SetIdle(true)
	require.True(t, endpoint.suspended.Load())
	close(release)
	require.Error(t, <-result)
	require.NoError(t, fixture.pendingResumeError(),
		"a failure belonging to a suspended endpoint must not be recorded")
	require.True(t, endpoint.suspended.Load())

	before := fixture.upCalls()
	endpoint.onPauseUpdated(pause.EventNetworkWake)
	endpoint.onDeviceWake(pause.EventDeviceWake)
	endpoint.rebindOnWake()
	require.Never(t, func() bool {
		return fixture.upCalls() != before
	}, 100*time.Millisecond, 5*time.Millisecond, "idle must keep the wake paths from Upping")

	fixture.seams.setUpError(nil)
	endpoint.SetIdle(false)
	require.Equal(t, before+1, fixture.upCalls())
	require.NoError(t, fixture.pendingResumeError())
	require.False(t, endpoint.suspended.Load())
}

// After a release, the old device's failure is gone; publishing a new device clears any old
// error and later retries act on the new device only.
func TestPublishingANewDeviceClearsTheOldFailure(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	injected := errors.New("bind failure before release")
	fixture.seams.setBindError(injected)
	require.ErrorIs(t, endpoint.BindUpdate(), injected)
	require.ErrorIs(t, fixture.pendingResumeError(), injected)

	// Make the fixture eligible for the lazy release, then suspend: the old device is released and
	// the remembered failure belongs to nobody.
	endpoint.stateAccess.Lock()
	endpoint.lazyEligible = true
	endpoint.stateAccess.Unlock()
	endpoint.SetIdle(true)
	published, released := endpoint.lazyState()
	require.False(t, published)
	require.True(t, released)
	require.NoError(t, fixture.pendingResumeError())

	oldCalls := fixture.upCalls()
	endpoint.onPauseUpdated(pause.EventNetworkWake)
	endpoint.rebindOnWake()
	require.Equal(t, oldCalls, fixture.upCalls(), "a released chain must not Up its old device")

	newDevice := newResumeTestDevice(t, context.Background())
	endpoint.stateAccess.Lock()
	endpoint.publishLocked(newDevice, nil)
	endpoint.stateAccess.Unlock()
	require.Same(t, newDevice, endpoint.device.Load())
	require.NoError(t, fixture.pendingResumeError())

	fixture.seams.setUpError(nil)
	endpoint.SetIdle(false)
	require.Equal(t, oldCalls+1, fixture.upCalls())
	require.Same(t, newDevice, fixture.seams.lastUpDevice(),
		"the retry must target the new device, not the released one")
	require.NoError(t, fixture.pendingResumeError())
}

// Concurrent events and activity after one failure serialize on the endpoint state lock: the first
// success clears the error, so the rest do not issue duplicate Up transitions, and no recovery
// worker is started by the retry mechanism.
func TestConcurrentResumeRetriesDoNotDuplicateUpOrWorkers(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	injected := errors.New("resume failure before concurrent retries")
	fixture.seams.setUpError(injected)
	endpoint.suspended.Store(true)
	endpoint.SetIdle(false)
	require.ErrorIs(t, fixture.pendingResumeError(), injected)
	require.Equal(t, 1, fixture.upCalls())

	fixture.seams.setUpError(nil)
	const workers = 24
	start := make(chan struct{})
	var waitGroup sync.WaitGroup
	waitGroup.Add(workers)
	for index := 0; index < workers; index++ {
		go func(index int) {
			defer waitGroup.Done()
			<-start
			switch index % 4 {
			case 0:
				endpoint.SetIdle(false)
			case 1:
				_ = endpoint.resumeForCaller(context.Background())
			case 2:
				endpoint.rebindOnWake()
			case 3:
				// BindUpdate after the first success is a normal bind update, not another resume;
				// the seam returns nil so it is harmless.
				_ = endpoint.BindUpdate()
			}
		}(index)
	}
	close(start)
	waitGroup.Wait()

	require.Equal(t, 2, fixture.upCalls(),
		"one failed attempt plus exactly one successful retry; the success must clear the error")
	require.NoError(t, fixture.pendingResumeError())
	require.False(t, endpoint.suspended.Load())
	require.False(t, endpoint.WorkerResident(), "the retry path must not start a recovery worker")
	require.Zero(t, goroutineCensus(t, endpoint))
}

// The recovery worker's rebind must not claim success by reopening a bind on a device that a
// failed resume left down: it retries the remembered resume first, and a failure stays remembered
// for the existing wake/activity entry points.
func TestRebindStaleRetriesPendingResumeBeforeReopeningTheBind(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	first := errors.New("BindUpdate failure before recovery")
	second := errors.New("resume failure during recovery")

	fixture.seams.setBindError(first)
	require.ErrorIs(t, endpoint.BindUpdate(), first)
	require.ErrorIs(t, fixture.pendingResumeError(), first)

	// RebindStale must retry Up, not the bind, while the resume error is pending.
	fixture.seams.setBindError(errors.New("BindUpdate must not run while the device is down"))
	fixture.seams.setUpError(second)
	err := endpoint.RebindStale(context.Background(), adapter.RebindSessionExpired)
	require.ErrorIs(t, err, second)
	require.Equal(t, 1, fixture.upCalls())
	require.ErrorIs(t, fixture.pendingResumeError(), second)

	// The next recovery retries again; success clears the error.
	fixture.seams.setUpError(nil)
	require.NoError(t, endpoint.RebindStale(context.Background(), adapter.RebindSessionExpired))
	require.Equal(t, 2, fixture.upCalls())
	require.NoError(t, fixture.pendingResumeError())

	// A cancel that arrives before the socket work does not call Up and leaves the error intact.
	later := errors.New("another bind failure")
	fixture.seams.setBindError(later)
	require.ErrorIs(t, endpoint.BindUpdate(), later)
	require.ErrorIs(t, fixture.pendingResumeError(), later)
	before := fixture.upCalls()
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	require.ErrorIs(t, endpoint.RebindStale(ctx, adapter.RebindSessionExpired), context.Canceled)
	require.Equal(t, before, fixture.upCalls())
	require.ErrorIs(t, fixture.pendingResumeError(), later)

	// Paused network and explicit idle are lifecycle refusals for a recovery, not a reason to Up.
	endpoint.stateAccess.Lock()
	endpoint.networkPaused = true
	endpoint.stateAccess.Unlock()
	require.ErrorIs(t, endpoint.RebindStale(context.Background(), adapter.RebindSessionExpired), errRebindNotPossible)
	require.Equal(t, before, fixture.upCalls())
	endpoint.stateAccess.Lock()
	endpoint.networkPaused = false
	endpoint.stateAccess.Unlock()
	endpoint.SetIdle(true)
	require.NoError(t, fixture.pendingResumeError())
	require.ErrorIs(t, endpoint.RebindStale(context.Background(), adapter.RebindSessionExpired), errRebindNotPossible)
	require.Equal(t, before, fixture.upCalls())
}

// Repeated failed/successful retry cycles leave no recovery worker behind.
func TestRepeatedResumeRetryCyclesDoNotLeakAWorker(t *testing.T) {
	fixture := newResumeRetryFixture(t)
	endpoint := fixture.endpoint
	injected := errors.New("repeated resume failure")
	for cycle := 0; cycle < 20; cycle++ {
		fixture.seams.setUpError(injected)
		endpoint.suspended.Store(true)
		endpoint.SetIdle(false)
		require.ErrorIs(t, fixture.pendingResumeError(), injected)
		fixture.seams.setUpError(nil)
		endpoint.SetIdle(false)
		require.NoError(t, fixture.pendingResumeError())
	}
	require.Equal(t, 40, fixture.upCalls())
	require.False(t, endpoint.WorkerResident())
	require.Zero(t, goroutineCensus(t, endpoint))
}
