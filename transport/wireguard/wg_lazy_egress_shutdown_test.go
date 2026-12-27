package wireguard

// R3-B18 / R2-03 Phase A follow-up: egress-pool ownership across a cold first build and Close.
//
// Codex's shutdown probe found that Close during the first beginUse (blocked in buildDeviceHook)
// returned before newBind created the UDP egress pool; the rejected build then left e.egressPool
// non-nil and its interface callback registered. These tests pin the ownership rule at every build
// boundary: Close may return while a build is in progress, but the rejected build's exit cleanup
// must close the pool and unregister any callback the racing bind open re-registered.

import (
	"context"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/dialer"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/x/list"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

type countingInterfaceFinder struct {
	*control.DefaultInterfaceFinder
	registered   atomic.Int32
	unregistered atomic.Int32
	active       atomic.Int32
}

func newCountingInterfaceFinder() *countingInterfaceFinder {
	return &countingInterfaceFinder{DefaultInterfaceFinder: control.NewDefaultInterfaceFinder()}
}

func (f *countingInterfaceFinder) RegisterInterfaceUpdateCallback(callback control.InterfaceUpdateCallback) *list.Element[control.InterfaceUpdateCallback] {
	element := f.DefaultInterfaceFinder.RegisterInterfaceUpdateCallback(callback)
	f.registered.Add(1)
	f.active.Add(1)
	return element
}

func (f *countingInterfaceFinder) UnregisterInterfaceUpdateCallback(element *list.Element[control.InterfaceUpdateCallback]) {
	f.DefaultInterfaceFinder.UnregisterInterfaceUpdateCallback(element)
	f.unregistered.Add(1)
	f.active.Add(-1)
}

type countingEgressNetworkManager struct {
	*egressFixtureNetworkManager
	finder *countingInterfaceFinder
}

func (m *countingEgressNetworkManager) InterfaceFinder() control.InterfaceFinder {
	return m.finder
}

func newEgressProbeEndpoint(t *testing.T, listenPort uint16) (*Endpoint, *countingInterfaceFinder) {
	t.Helper()
	finder := newCountingInterfaceFinder()
	manager := &countingEgressNetworkManager{egressFixtureNetworkManager: &egressFixtureNetworkManager{}, finder: finder}
	ctx := service.ContextWith[adapter.NetworkManager](t.Context(), manager)
	outbound, err := dialer.NewDefault(ctx, option.DialerOptions{})
	require.NoError(t, err)
	_, egressEnabled := outbound.UDPListenerControl()
	require.True(t, egressEnabled, "the fixture dialer must enable the UDP egress pool")
	endpoint, err := NewEndpoint(EndpointOptions{
		Context:    ctx,
		Logger:     log.NewNOPFactory().Logger(),
		Tag:        "wg-review-cold-egress",
		Dialer:     outbound,
		MTU:        1420,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		PrivateKey: testPrivateKey,
		ListenPort: listenPort,
		EgressPoolOptions: tun.UDPEgressPoolOptions{
			Logger:           log.NewNOPFactory().Logger(),
			InterfaceFinder:  finder,
			InterfaceMonitor: manager.InterfaceMonitor(),
			IsExempt:         func() bool { return false },
		},
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddrHostPort("127.0.0.1", 51820),
			PublicKey:  testListenPeerPublicKey,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
		}},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = endpoint.Close() })
	require.NoError(t, endpoint.Initialize(nil))
	return endpoint, finder
}

func waitEgressProbe(t *testing.T, channel <-chan struct{}, what string) {
	t.Helper()
	select {
	case <-channel:
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
	}
}

func awaitBeginUse(t *testing.T, result <-chan error, what string) error {
	t.Helper()
	select {
	case err := <-result:
		return err
	case <-time.After(5 * time.Second):
		t.Fatalf("timed out waiting for %s", what)
		return nil
	}
}

// TestColdLazyEgressCloseBeforeBindIsTheCodexShutdownProbe is the original leak: the first
// beginUse is blocked in buildDeviceHook, Close runs before newBind, then the build resumes. Close
// may not be followed by a pool or callback created after it returned.
func TestColdLazyEgressCloseBeforeBindIsTheCodexShutdownProbe(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, 0)
	require.True(t, endpoint.lazyEligible)
	require.NoError(t, endpoint.Start(false))
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.registered.Load())

	started := make(chan struct{})
	proceed := make(chan struct{})
	endpoint.buildDeviceHook = func() error {
		close(started)
		<-proceed
		return nil
	}
	result := make(chan error, 1)
	go func() {
		release, err := endpoint.beginUse(context.Background())
		if release != nil {
			release()
		}
		result <- err
	}()
	waitEgressProbe(t, started, "the cold build hook")
	require.NoError(t, endpoint.Close())
	close(proceed)
	err := awaitBeginUse(t, result, "the rejected cold build")
	require.ErrorIs(t, err, os.ErrClosed)
	require.False(t, endpoint.HeavyChainState().Published)
	require.Nil(t, endpoint.egressPool, "the pool a build creates after Close must be returned")
	require.Zero(t, finder.registered.Load(), "Close won before newBind: no pool/callback may be created")
	require.Zero(t, finder.active.Load())
	require.NoError(t, endpoint.Close(), "repeat Close stays idempotent")
}

// Close while the build is paused after newBind created the pool but before bind Up registers the
// callback. The resumed build opens the bind against the closed pool (which re-registers a callback);
// its rejected exit cleanup must close the pool again and unregister that late callback.
func TestColdLazyEgressCloseAfterBindCreationUnregistersLateCallback(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, 0)
	require.NoError(t, endpoint.Start(false))
	require.Nil(t, endpoint.egressPool)

	entered := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	endpoint.buildStageHook = func(stage string) {
		if stage != buildStageAfterBind {
			return
		}
		once.Do(func() {
			close(entered)
			<-proceed
		})
	}
	result := make(chan error, 1)
	go func() {
		release, err := endpoint.beginUse(context.Background())
		if release != nil {
			release()
		}
		result <- err
	}()
	waitEgressProbe(t, entered, "the after-bind boundary")
	require.NotNil(t, endpoint.egressPool, "newBind created the pool before the boundary")
	require.Zero(t, finder.active.Load(), "the bind has not opened yet")
	require.NoError(t, endpoint.Close())
	require.NoError(t, endpoint.Close(), "repeat Close while the build is still paused")
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	close(proceed)
	err := awaitBeginUse(t, result, "the build resumed after Close")
	require.ErrorIs(t, err, os.ErrClosed)
	require.False(t, endpoint.HeavyChainState().Published)
	require.Nil(t, endpoint.egressPool, "the rejected build must not leave the pool behind")
	require.Zero(t, finder.active.Load(), "the late callback must be unregistered")
	require.GreaterOrEqual(t, finder.registered.Load(), int32(1), "the resumed bind Up did register on the closed pool")
}

// Close while the build is paused after buildDevice returned: the bind has opened, taken a socket
// and registered the pool's interface callback, but nothing is published yet. Close and the
// rejected build's exit cleanup must both release the pool/callback and no late publish may occur.
func TestColdLazyEgressCloseAfterDeviceBuiltReleasesPoolAndCallback(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, 0)
	require.NoError(t, endpoint.Start(false))

	entered := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	endpoint.buildStageHook = func(stage string) {
		if stage != buildStageAfterDevice {
			return
		}
		once.Do(func() {
			close(entered)
			<-proceed
		})
	}
	result := make(chan error, 1)
	go func() {
		release, err := endpoint.beginUse(context.Background())
		if release != nil {
			release()
		}
		result <- err
	}()
	waitEgressProbe(t, entered, "the after-device boundary")
	require.NotNil(t, endpoint.egressPool)
	require.GreaterOrEqual(t, finder.active.Load(), int32(1), "bind Up registered the pool callback")
	require.Nil(t, endpoint.device.Load(), "the Device is built locally but not published yet")
	require.NoError(t, endpoint.Close())
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load(), "Close unregistered the callback of the unpublished pool")
	close(proceed)
	err := awaitBeginUse(t, result, "the built-but-rejected Device")
	require.ErrorIs(t, err, os.ErrClosed)
	require.False(t, endpoint.HeavyChainState().Published, "no late publish")
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	require.NoError(t, endpoint.Close())
}

// A failed first build after newBind created the pool must return that pool/unregister any callback
// and stay retryable; the retry builds normally and owns a live pool until Close.
func TestColdLazyEgressFailedBuildReturnsPoolAndRetryPublishes(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, 0)
	require.NoError(t, endpoint.Start(false))

	// The production IpcSet parse failure happens after newBind created the pool.
	endpoint.peers[0].allowedIPs = []netip.Prefix{{}}
	_, err := endpoint.beginUse(context.Background())
	require.Error(t, err)
	require.Contains(t, err.Error(), "setup wireguard")
	require.False(t, endpoint.HeavyChainState().Published)
	require.Nil(t, endpoint.egressPool, "a failed build must return the pool it created")
	require.Zero(t, finder.active.Load())

	endpoint.peers[0].allowedIPs = []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")}
	release, err := endpoint.beginUse(context.Background())
	require.NoError(t, err, "the retry must build after the failed first attempt")
	release()
	require.True(t, endpoint.HeavyChainState().Published)
	require.NotNil(t, endpoint.egressPool)
	require.GreaterOrEqual(t, finder.active.Load(), int32(1))
	require.NoError(t, endpoint.Close())
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load(), "Close unregisters the live pool callback")
}

// Close during the EAGER Start build (listen_port shape) after buildDevice returned: the Start
// cleanup path must also close the pool/unregister the callback and never publish.
func TestEagerListenPortCloseDuringStartReleasesPoolAndCallback(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, freeUDPPort(t))
	require.False(t, endpoint.lazyEligible)
	entered := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	endpoint.buildStageHook = func(stage string) {
		if stage != buildStageAfterDevice {
			return
		}
		once.Do(func() {
			close(entered)
			<-proceed
		})
	}
	result := make(chan error, 1)
	go func() { result <- endpoint.Start(false) }()
	waitEgressProbe(t, entered, "the eager Start after-device boundary")
	require.GreaterOrEqual(t, finder.active.Load(), int32(1))
	require.Nil(t, endpoint.device.Load())
	require.NoError(t, endpoint.Close())
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	close(proceed)
	err := awaitBeginUse(t, result, "the rejected eager Start")
	require.ErrorIs(t, err, os.ErrClosed)
	require.False(t, endpoint.HeavyChainState().Published)
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	require.NoError(t, endpoint.Close())
}

// Close during a release/rebuild-on-traffic build: the pool predates this build and stays owned by
// the live endpoint while released. Close at the after-bind boundary then unregisters, the resumed
// bind Up re-registers on the closed pool, and the rejected rebuild's exit cleanup must unregister
// again and leave the endpoint unpublished.
func TestReleasedChainTrafficRebuildCloseReleasesPoolAndCallback(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, 0)
	require.NoError(t, endpoint.Start(false))
	release, err := endpoint.beginUse(context.Background())
	require.NoError(t, err)
	release()
	require.True(t, endpoint.HeavyChainState().Published)
	require.GreaterOrEqual(t, finder.active.Load(), int32(1))

	endpoint.SetIdle(true)
	require.False(t, endpoint.HeavyChainState().Published)
	require.NotNil(t, endpoint.egressPool, "the released chain keeps its pool for the next rebuild")
	require.GreaterOrEqual(t, finder.active.Load(), int32(1))
	endpoint.SetIdle(false)
	require.False(t, endpoint.HeavyChainState().Published)

	entered := make(chan struct{})
	proceed := make(chan struct{})
	var once sync.Once
	endpoint.buildStageHook = func(stage string) {
		if stage != buildStageAfterBind {
			return
		}
		once.Do(func() {
			close(entered)
			<-proceed
		})
	}
	done := make(chan struct{})
	go func() {
		endpoint.rebuildOnTrafficDemand()
		close(done)
	}()
	waitEgressProbe(t, entered, "the traffic-rebuild after-bind boundary")
	require.NotNil(t, endpoint.egressPool)
	require.NoError(t, endpoint.Close())
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	close(proceed)
	waitEgressProbe(t, done, "the rejected traffic rebuild")
	require.False(t, endpoint.HeavyChainState().Published)
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	require.NoError(t, endpoint.Close())
}

// The eager listen_port shape still builds and publishes at Start, including its egress pool and
// callback; Close then releases both.
func TestEagerListenPortEgressPoolIsPublishedThenClosed(t *testing.T) {
	endpoint, finder := newEgressProbeEndpoint(t, freeUDPPort(t))
	require.False(t, endpoint.lazyEligible)
	require.NoError(t, endpoint.Start(false))
	require.True(t, endpoint.HeavyChainState().Published)
	require.NotNil(t, endpoint.device.Load())
	require.NotNil(t, endpoint.egressPool)
	require.GreaterOrEqual(t, finder.active.Load(), int32(1))
	require.NoError(t, endpoint.Close())
	require.Nil(t, endpoint.egressPool)
	require.Zero(t, finder.active.Load())
	require.NoError(t, endpoint.Close())
}
