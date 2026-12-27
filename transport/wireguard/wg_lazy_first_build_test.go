package wireguard

// R3-B18 / R2-03 Phase A: cold-lazy first Start for the lazyEligible shape.
//
// The first Start starts only the stack and records the same deferred state a released chain
// uses; the existing beginUse single-flight builds/publishes the heavy wireguard-go Device on the
// first real demand. These are deterministic transport-level proofs; the adapter residency view
// (M01) and the real pair/W5 release/rebuild tests stay in their own files.

import (
	"context"
	"errors"
	"net/netip"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

func coldLazyDialSingle(t *testing.T, endpoint *Endpoint, timeout time.Duration) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	conn, err := endpoint.DialContext(ctx, N.NetworkTCP, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.9"), 80))
	if conn != nil {
		_ = conn.Close()
	}
	return err
}

func TestColdLazyFirstStartPublishesNothingAndFirstDialBuildsOnce(t *testing.T) {
	endpoint := lazySinglePeerEndpoint(t, "wg-cold-first")
	require.True(t, endpoint.lazyEligible, "fixture must be the lazyEligible shape")
	require.NoError(t, endpoint.Start(false))

	published, released := endpoint.lazyState()
	require.False(t, published, "the first Start(false) must not publish a heavy Device")
	require.True(t, released, "the cold endpoint is in the deferred/rebuilt-on-demand state")
	state := endpoint.HeavyChainState()
	require.True(t, state.Eligible)
	require.False(t, state.Published)
	require.True(t, state.Released)
	require.Nil(t, endpoint.device.Load())
	require.True(t, endpoint.stackStarted, "the cheap stack is started at Start")

	var builds atomic.Int32
	endpoint.buildDeviceHook = func() error {
		builds.Add(1)
		return nil
	}
	err := coldLazyDialSingle(t, endpoint, 200*time.Millisecond)
	if err != nil {
		require.ErrorIs(t, err, context.DeadlineExceeded, "the fixture has no reachable peer")
	}
	published, released = endpoint.lazyState()
	require.True(t, published, "the first dial must build and publish the Device")
	require.False(t, released)
	require.EqualValues(t, 1, builds.Load(), "the first dial must build exactly once")
	require.Equal(t, 0, endpoint.HeavyChainState().ActiveUses)

	// A second demand on the now-published Device must not call the rebuild/build hook again.
	_ = coldLazyDialSingle(t, endpoint, 50*time.Millisecond)
	require.EqualValues(t, 1, builds.Load(), "a published Device is reused, not rebuilt")
	require.Equal(t, 0, endpoint.HeavyChainState().ActiveUses)
}

func TestColdLazyConcurrentFirstUsesBuildOnce(t *testing.T) {
	endpoint := lazySinglePeerEndpoint(t, "wg-cold-concurrent")
	require.NoError(t, endpoint.Start(false))
	require.False(t, endpoint.HeavyChainState().Published)

	var builds atomic.Int32
	entered := make(chan struct{})
	unblock := make(chan struct{})
	var enterOnce sync.Once
	endpoint.buildDeviceHook = func() error {
		builds.Add(1)
		enterOnce.Do(func() { close(entered) })
		<-unblock
		return nil
	}

	const workers = 8
	start := make(chan struct{})
	results := make(chan error, workers)
	var waitGroup sync.WaitGroup
	for worker := 0; worker < workers; worker++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			release, err := endpoint.beginUse(context.Background())
			if err != nil {
				results <- err
				return
			}
			release()
			results <- nil
		}()
	}
	close(start)
	<-entered
	close(unblock)
	waitGroup.Wait()
	close(results)
	for err := range results {
		require.NoError(t, err)
	}
	require.EqualValues(t, 1, builds.Load(), "concurrent first demands must share one build")
	require.True(t, endpoint.HeavyChainState().Published)
	require.Equal(t, 0, endpoint.HeavyChainState().ActiveUses)
}

func TestColdLazyListenPortStillBuildsAtStart(t *testing.T) {
	privateKey, _ := lazyKeyPair(t)
	_, peerPublicKey := lazyKeyPair(t)
	endpoint, err := NewEndpoint(EndpointOptions{
		Context:    context.Background(),
		Logger:     log.NewNOPFactory().Logger(),
		Dialer:     lazyDialer(t),
		Tag:        "wg-cold-listen",
		PrivateKey: privateKey,
		MTU:        1408,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		ListenPort: freeUDPPort(t),
		Peers: []PeerOptions{{
			Endpoint:   M.ParseSocksaddrHostPort("192.0.2.1", 51820),
			PublicKey:  peerPublicKey,
			AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
		}},
	})
	require.NoError(t, err)
	require.False(t, endpoint.lazyEligible, "listen_port must never be lazyEligible")
	require.NoError(t, endpoint.Initialize(nil))
	t.Cleanup(func() { _ = endpoint.Close() })
	require.NoError(t, endpoint.Start(false))
	state := endpoint.HeavyChainState()
	require.True(t, state.Published, "a listening endpoint must still build/publish at Start")
	require.NotNil(t, endpoint.device.Load())
	require.False(t, state.Released)
}

func TestColdLazyCancelAndFailedFirstBuildStayRetryable(t *testing.T) {
	endpoint := lazySinglePeerEndpoint(t, "wg-cold-retry")
	require.NoError(t, endpoint.Start(false))

	var builds atomic.Int32
	endpoint.buildDeviceHook = func() error {
		builds.Add(1)
		return nil
	}
	canceled, cancel := context.WithCancel(context.Background())
	cancel()
	_, err := endpoint.DialContext(canceled, N.NetworkTCP, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.9"), 80))
	require.ErrorIs(t, err, context.Canceled)
	require.EqualValues(t, 0, builds.Load(), "an already-cancelled demand must not build")
	published, released := endpoint.lazyState()
	require.False(t, published)
	require.True(t, released)
	require.Equal(t, 0, endpoint.HeavyChainState().ActiveUses)

	injected := errors.New("injected cold build failure")
	endpoint.buildDeviceHook = func() error {
		builds.Add(1)
		return injected
	}
	_, err = endpoint.DialContext(context.Background(), N.NetworkTCP, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.9"), 80))
	require.ErrorIs(t, err, injected, "the failed first build must reach the caller")
	require.EqualValues(t, 1, builds.Load())
	published, released = endpoint.lazyState()
	require.False(t, published, "a failed first build publishes nothing")
	require.True(t, released, "a failed first build stays retryable")
	require.Equal(t, 0, endpoint.HeavyChainState().ActiveUses)

	endpoint.buildDeviceHook = nil
	_ = coldLazyDialSingle(t, endpoint, 200*time.Millisecond)
	state := endpoint.HeavyChainState()
	require.True(t, state.Published, "the next demand after a failure must build and publish")
	require.False(t, state.Released)
	require.Equal(t, 0, state.ActiveUses, "a failed/cancelled dial must not leak a use lease")

	endpoint.SetIdle(true)
	require.False(t, endpoint.HeavyChainState().Published, "the built chain releases on idle as before")
	require.True(t, endpoint.HeavyChainState().Released)
}

func TestColdLazyCloseDuringFirstBuildNeverPublishes(t *testing.T) {
	endpoint := lazySinglePeerEndpoint(t, "wg-cold-close")
	require.NoError(t, endpoint.Start(false))

	entered := make(chan struct{})
	unblock := make(chan struct{})
	endpoint.buildDeviceHook = func() error {
		close(entered)
		<-unblock
		return nil
	}
	dialResult := make(chan error, 1)
	go func() {
		_, err := endpoint.DialContext(context.Background(), N.NetworkTCP, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.9"), 80))
		dialResult <- err
	}()
	<-entered
	require.NoError(t, endpoint.Close())
	close(unblock)
	err := <-dialResult
	require.ErrorIs(t, err, os.ErrClosed, "a first build that lost to Close must not hand out a connection")
	state := endpoint.HeavyChainState()
	require.False(t, state.Published, "Close must win: nothing may be published after it")
	require.Equal(t, 0, state.ActiveUses)
	require.NoError(t, endpoint.Close(), "Close stays idempotent")
}

func TestColdLazyWakeProbeAndRebindDoNotBuildButRecordPause(t *testing.T) {
	endpoint := lazySinglePeerEndpoint(t, "wg-cold-hooks")
	require.NoError(t, endpoint.Start(false))

	var builds atomic.Int32
	endpoint.buildDeviceHook = func() error {
		builds.Add(1)
		return nil
	}
	probeContext := adapter.ContextWithBackgroundProbe(context.Background())
	_, err := endpoint.DialContext(probeContext, N.NetworkTCP, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.9"), 80))
	require.ErrorIs(t, err, adapter.ErrResourceSuspended, "a probe must not be the first build's demand")
	require.NoError(t, endpoint.BindUpdate(), "a network hook on a cold endpoint is a no-op")
	require.ErrorIs(t, endpoint.RebindStale(context.Background(), adapter.RebindHandshakeGiveUp), errRebindNotPossible)

	endpoint.SetIdle(false)
	published, released := endpoint.lazyState()
	require.False(t, published, "a wake with no traffic stays lazy")
	require.True(t, released)
	_, err = endpoint.DialContext(probeContext, N.NetworkTCP, M.SocksaddrFrom(netip.MustParseAddr("10.0.0.9"), 80))
	require.ErrorIs(t, err, adapter.ErrResourceSuspended)
	require.NoError(t, endpoint.BindUpdate())
	require.ErrorIs(t, endpoint.RebindStale(context.Background(), adapter.RebindHandshakeGiveUp), errRebindNotPossible)
	require.EqualValues(t, 0, builds.Load(), "wake/probe/rebind hooks must never build the cold chain")

	// The pause flag is endpoint state while the Device is still absent; a wake before the first
	// dial must clear it again so the first build does not inherit a stale paused value.
	endpoint.onPauseUpdated(pause.EventNetworkPause)
	endpoint.stateAccess.Lock()
	paused := endpoint.networkPaused
	endpoint.stateAccess.Unlock()
	require.True(t, paused)
	require.EqualValues(t, 0, builds.Load())
	publishedAfterPause, _ := endpoint.lazyState()
	require.False(t, publishedAfterPause)
	endpoint.onPauseUpdated(pause.EventNetworkWake)
	endpoint.stateAccess.Lock()
	paused = endpoint.networkPaused
	endpoint.stateAccess.Unlock()
	require.False(t, paused)

	release, beginErr := endpoint.beginUse(context.Background())
	require.NoError(t, beginErr, "real demand still builds the cold endpoint")
	release()
	require.EqualValues(t, 1, builds.Load())
	require.True(t, endpoint.HeavyChainState().Published)
}
