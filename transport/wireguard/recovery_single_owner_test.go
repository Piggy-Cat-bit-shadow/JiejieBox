package wireguard

// F05: the endpoint's lease-owned recovery is the ONLY rebind owner for a WireGuard consumer.
//
// # Why these tests use a real socket and a real peer
//
// The two recovery implementations look identical when each is exercised through its own seam:
// the main endpoint's session-state callback/coordinator lease is unit-tested by recovery_test.go,
// and the pinned wireguard-go fork's give-up self-heal is unit-tested by its own device tests.
// What neither unit test can see is that BOTH are enabled in the assembled consumer at once:
//
//   - the fork's timers (expiredRetransmitHandshake) call selfHealRebind -> device.BindUpdate
//     directly, without the endpoint's generation/lease window;
//   - the main endpoint's SetSessionStateFunc -> recoveryLoop -> RebindStale -> BindUpdate is a
//     second, independently debounced path.
//
// A socket-level counter is therefore the witness: each successfully opened bind is one
// `udp4` listener-control entry of the dialer the endpoint was built with (StdNetBind.Open asks
// for udp4 exactly once per attempt). One stale series must reopen the socket once, through the
// coordinator (registration.RebindCount() == 1), whether the series was started by TUN traffic or
// by the initial persistent-keepalive handshake. A second open means a second recovery owner ran.
//
// The real peer side is a synthetic-key wireguard-go Device on loopback with an in-memory tun, so
// "the healthy peer still carries business" and "the next packet really crosses the recovered
// socket" are actual decrypted inner packets, not state assertions. No real key material is used.

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/base64"
	"errors"
	"net"
	"net/netip"
	"strconv"
	"sync/atomic"
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/runtimecoord"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/control"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/sagernet/wireguard-go/conn"
	wgDevice "github.com/sagernet/wireguard-go/device"

	"github.com/stretchr/testify/require"
)

// ---------------------------------------------------------------------------------------------
// Fixture: the endpoint's real standard bind, with the per-attempt socket counter
// ---------------------------------------------------------------------------------------------

// recoveryProbeDialer exposes the listener-control hook of the endpoint's standard bind. The
// endpoint requires the UDPListener capability to choose StdNetBind; a dialer without it takes
// ClientBind and never reaches this hook, so the counter would stay zero and the test fails
// loudly rather than passing vacuously.
type recoveryProbeDialer struct {
	gate  *socketGate
	udp4  atomic.Int64
	udp6  atomic.Int64
	other atomic.Int64
}

var _ N.Dialer = (*recoveryProbeDialer)(nil)

func (d *recoveryProbeDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	var dialer net.Dialer
	return dialer.DialContext(ctx, network, destination.String())
}

func (d *recoveryProbeDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	var listenConfig net.ListenConfig
	return listenConfig.ListenPacket(ctx, N.NetworkUDP, "0.0.0.0:0")
}

func (d *recoveryProbeDialer) UDPListenerControl() (control.Func, bool) {
	return func(network, address string, rawConn syscall.RawConn) error {
		switch network {
		case "udp4":
			d.udp4.Add(1)
		case "udp6":
			d.udp6.Add(1)
		default:
			d.other.Add(1)
		}
		return d.gate.enter()
	}, false
}

type recoverySingleOwnerFixture struct {
	endpoint    *Endpoint
	coordinator *runtimecoord.Coordinator
	gate        *socketGate
	dialer      *recoveryProbeDialer
	device      *wgDevice.Device
	startedPort uint16
}

func newRecoverySingleOwnerFixture(t *testing.T, listenPort uint16, peers []PeerOptions, configure func(*Endpoint)) *recoverySingleOwnerFixture {
	t.Helper()
	gate := newSocketGate()
	dialer := &recoveryProbeDialer{gate: gate}
	coordinator := runtimecoord.New()
	ctx := service.ContextWith[*runtimecoord.Coordinator](
		pause.WithDefaultManager(context.Background()), coordinator)
	endpoint, err := NewEndpoint(EndpointOptions{
		Context:    ctx,
		Logger:     log.NewNOPFactory().Logger(),
		Tag:        "wg-f05-recovery-" + strconv.FormatInt(rebindFixtureCounter.Add(1), 10),
		Dialer:     dialer,
		MTU:        1420,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.66.0.2/24")},
		PrivateKey: testPrivateKey,
		ListenPort: listenPort,
		Peers:      peers,
	})
	require.NoError(t, err)
	require.NoError(t, endpoint.Initialize(nil))
	if configure != nil {
		configure(endpoint)
	}
	require.NoError(t, endpoint.Start(false))
	// An ephemeral (listen_port 0) endpoint with IP peers is lazyEligible and starts cold; the
	// fixture describes a published Device, so make the first demand explicitly. A pinned-listening
	// or otherwise ineligible shape is already built and this only takes/releases a use.
	buildRelease, buildErr := endpoint.beginUse(context.Background())
	require.NoError(t, buildErr, "the recovery fixture must own a published Device")
	buildRelease()
	wgDevice := endpoint.device.Load()
	require.NotNil(t, wgDevice)
	require.IsType(t, &conn.StdNetBind{}, wgDevice.Bind(),
		"the fixture must exercise the standard bind whose listener control carries the counter")
	port := endpoint.currentListenPort(wgDevice)
	require.NotZero(t, port, "a started endpoint must hold a real socket")
	fixture := &recoverySingleOwnerFixture{
		endpoint:    endpoint,
		coordinator: coordinator,
		gate:        gate,
		dialer:      dialer,
		device:      wgDevice,
		startedPort: port,
	}
	t.Cleanup(func() {
		gate.release()
		_ = endpoint.Close()
		_ = coordinator.Close()
	})
	return fixture
}

func (f *recoverySingleOwnerFixture) sessionState(publicKey *ecdh.PublicKey) (wgDevice.PeerSessionState, bool) {
	var noiseKey wgDevice.NoisePublicKey
	copy(noiseKey[:], publicKey.Bytes())
	recovery := &f.endpoint.recovery
	recovery.access.Lock()
	defer recovery.access.Unlock()
	session, loaded := recovery.peers[noiseKey]
	if !loaded {
		return 0, false
	}
	return session.state, true
}

func (f *recoverySingleOwnerFixture) pendingResumeError() error {
	f.endpoint.stateAccess.Lock()
	defer f.endpoint.stateAccess.Unlock()
	return f.endpoint.resumeErr
}

func (f *recoverySingleOwnerFixture) livePort() uint16 {
	return f.endpoint.currentListenPort(f.device)
}

// ---------------------------------------------------------------------------------------------
// Fixture: a synthetic-key real WireGuard responder on loopback
// ---------------------------------------------------------------------------------------------

type mockWGResponder struct {
	device    *wgDevice.Device
	tun       *framingTun
	port      uint16
	publicKey *ecdh.PublicKey
}

func testPrivateKeyECDH(t *testing.T) *ecdh.PrivateKey {
	t.Helper()
	raw, err := base64.StdEncoding.DecodeString(testPrivateKey)
	require.NoError(t, err)
	key, err := ecdh.X25519().NewPrivateKey(raw)
	require.NoError(t, err)
	return key
}

func newMockWGResponder(t *testing.T) *mockWGResponder {
	t.Helper()
	serverKey := mustGenerateKey(t)
	clientKey := testPrivateKeyECDH(t)
	tun := newFramingTun(1420)
	logger := &wgDevice.Logger{
		Verbosef: func(string, ...any) {},
		Errorf:   func(format string, args ...any) { t.Logf("mock wireguard-go: "+format, args...) },
	}
	wgDeviceInstance := wgDevice.NewDevice(context.Background(), tun, conn.NewStdNetBind(nil), logger, 2)
	config := replayDeviceConfig(serverKey, 0, clientKey.PublicKey(), "10.66.0.2/32", "")
	require.NoError(t, wgDeviceInstance.IpcSet(config))
	require.NoError(t, wgDeviceInstance.Up())
	port := requireServerPort(t, wgDeviceInstance)
	t.Cleanup(wgDeviceInstance.Close)
	return &mockWGResponder{
		device:    wgDeviceInstance,
		tun:       tun,
		port:      port,
		publicKey: serverKey.PublicKey(),
	}
}

func mockPeerOption(t *testing.T, port uint16, publicKey *ecdh.PublicKey, allowedIP string, keepalive option.AWGRange) PeerOptions {
	t.Helper()
	return PeerOptions{
		Endpoint:                    M.ParseSocksaddrHostPort("127.0.0.1", port),
		PublicKey:                   base64.StdEncoding.EncodeToString(publicKey.Bytes()),
		AllowedIPs:                  []netip.Prefix{netip.MustParsePrefix(allowedIP)},
		PersistentKeepaliveInterval: keepalive,
	}
}

func dialThroughTunnel(t *testing.T, endpoint *Endpoint, destination netip.AddrPort) net.Conn {
	t.Helper()
	conn, err := endpoint.DialContext(context.Background(), N.NetworkUDP,
		M.SocksaddrFrom(destination.Addr(), destination.Port()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return conn
}

func awaitMockPayload(t *testing.T, responder *mockWGResponder, payload string, within time.Duration) {
	t.Helper()
	timer := time.NewTimer(within)
	defer timer.Stop()
	want := []byte(payload)
	for {
		select {
		case packet := <-responder.tun.received:
			if bytes.Contains(packet, want) {
				return
			}
		case <-timer.C:
			t.Fatalf("the real peer never received the decrypted inner payload %q within %s", payload, within)
		}
	}
}

// ---------------------------------------------------------------------------------------------
// F05 recovery: one owner, two peers, fixed and ephemeral ports
// ---------------------------------------------------------------------------------------------

// TestRecoveryHasOneOwnerAcrossTwoPeersAndPortModes drives the assembled consumer exactly as the
// product does: real shared UDP socket, two synthetic-key peers. Peer B is a real responder and
// stays healthy; peer A is unreachable, so its handshake series becomes stale.
//
// The fork's retry timer is shortened through the public UAPI (rekey_timeout=1) so a surviving
// self-heal path acts inside the test. One stale series must produce exactly ONE socket reopen,
// must consume the coordinator lease, must keep a pinned listen_port, must move an ephemeral
// port, and must not disturb the healthy peer's real traffic.
func TestRecoveryHasOneOwnerAcrossTwoPeersAndPortModes(t *testing.T) {
	for _, pinned := range []bool{false, true} {
		name := "ephemeral"
		if pinned {
			name = "pinned"
		}
		t.Run(name, func(t *testing.T) {
			responder := newMockWGResponder(t)
			var listenPort uint16
			if pinned {
				listenPort = freeUDPPort(t)
			}
			stalePeerKey := mustGenerateKey(t)
			peers := []PeerOptions{
				mockPeerOption(t, responder.port, responder.publicKey, "10.66.0.3/32", ""),
				{
					Endpoint:   M.ParseSocksaddrHostPort("127.0.0.1", 1),
					PublicKey:  base64.StdEncoding.EncodeToString(stalePeerKey.PublicKey().Bytes()),
					AllowedIPs: []netip.Prefix{netip.MustParsePrefix("10.66.0.1/32")},
				},
			}
			fixture := newRecoverySingleOwnerFixture(t, listenPort, peers, func(endpoint *Endpoint) {
				endpoint.recovery.settle = 100 * time.Millisecond
				endpoint.recovery.poll = 10 * time.Millisecond
			})

			startOpens := fixture.dialer.udp4.Load()
			require.GreaterOrEqual(t, startOpens, int64(1),
				"Start must open a udp4 listener; the counter is the per-bind witness")
			// Shorten the pinned fork's retry timer through its public UAPI. A self-heal that is
			// still enabled then fires after earlyGiveUpMinAttempts(3) * 1s, inside this test.
			require.NoError(t, fixture.device.IpcSet("rekey_timeout=1\nmax_handshake_attempts=50\n"))

			// Healthy peer B: establish the real session and carry a first inner packet.
			healthy := dialThroughTunnel(t, fixture.endpoint, netip.MustParseAddrPort("10.66.0.3:9999"))
			_, err := healthy.Write([]byte("healthy-before"))
			require.NoError(t, err)
			awaitMockPayload(t, responder, "healthy-before", 10*time.Second)
			require.Eventually(t, func() bool {
				state, loaded := fixture.sessionState(responder.publicKey)
				return loaded && state == wgDevice.PeerSessionEstablished
			}, 3*time.Second, 5*time.Millisecond, "the healthy peer's session state must be observed")

			// Unreachable peer A: this TUN packet starts a handshake series that never completes.
			stale := dialThroughTunnel(t, fixture.endpoint, netip.MustParseAddrPort("10.66.0.1:9999"))
			_, err = stale.Write([]byte("stale-a"))
			require.NoError(t, err)
			require.Eventually(t, func() bool {
				state, loaded := fixture.sessionState(stalePeerKey.PublicKey())
				return loaded && state == wgDevice.PeerSessionHandshake
			}, 2*time.Second, 5*time.Millisecond, "the stale handshake must arm the main early trigger")

			require.Eventually(t, func() bool { return fixture.dialer.udp4.Load() >= startOpens+1 }, 3*time.Second, 5*time.Millisecond,
				"the lease-owned early trigger must reopen the bind once")
			require.Eventually(t, func() bool {
				if pinned {
					return fixture.livePort() == listenPort
				}
				return fixture.livePort() != fixture.startedPort
			}, 2*time.Second, 5*time.Millisecond)
			require.EqualValues(t, 1, fixture.endpoint.registration.RebindCount(),
				"the recovery must consume the coordinator's lease, not bypass it")

			// Wait past the fork's early self-heal point (3 unanswered initiations at 1s spacing).
			// A second owner would open the socket a second time here. The main recovery worker
			// already returned after its one lease; nothing should move.
			// Each retry carries up to 334ms of jitter, so the third retry can land at ~4s.
			forkEarlyDeadline := time.Now().Add(6 * time.Second)
			for fixture.dialer.udp4.Load() == startOpens+1 && time.Now().Before(forkEarlyDeadline) {
				time.Sleep(20 * time.Millisecond)
			}
			require.EqualValues(t, startOpens+1, fixture.dialer.udp4.Load(),
				"one stale handshake series must reopen the real socket exactly once (start + one lease rebind); "+
					"a third open is the pinned fork's unleased self-heal running beside the endpoint's recovery")
			require.EqualValues(t, 1, fixture.endpoint.registration.RebindCount())
			if pinned {
				require.Equal(t, listenPort, fixture.livePort(), "a pinned listen_port must not move")
			} else {
				require.NotEqual(t, fixture.startedPort, fixture.livePort(), "an ephemeral rebind must move the port")
			}

			// The healthy peer's session is keyed, not socket-bound: real business must still
			// cross the shared socket that was reopened for the stale peer.
			_, err = healthy.Write([]byte("healthy-after"))
			require.NoError(t, err)
			awaitMockPayload(t, responder, "healthy-after", 10*time.Second)
		})
	}
}

// TestRecoveryObservesPersistentKeepaliveHandshakeBeforeUp covers the registration ordering:
// Start brings the device Up (bindListenPort) BEFORE it registers SetSessionStateFunc. A peer
// with persistent_keepalive sends its first handshake initiation synchronously inside Up; the
// callback is not replayed, so that Handshake transition was lost and the main early trigger
// could not arm. The fork's self-heal was then the only path that reacted (bypassing the lease).
//
// The real device's Up() must deliver the transition to the endpoint: the session exists right
// after Start, the lease-owned early trigger fires WITHOUT any TUN traffic, and the fork's
// shortened timer does not add a second open.
func TestRecoveryObservesPersistentKeepaliveHandshakeBeforeUp(t *testing.T) {
	peerKey := mustGenerateKey(t)
	peers := []PeerOptions{{
		Endpoint:                    M.ParseSocksaddrHostPort("127.0.0.1", 1),
		PublicKey:                   base64.StdEncoding.EncodeToString(peerKey.PublicKey().Bytes()),
		AllowedIPs:                  []netip.Prefix{netip.MustParsePrefix("10.66.0.1/32")},
		PersistentKeepaliveInterval: option.AWGRange("25"),
	}}
	fixture := newRecoverySingleOwnerFixture(t, 0, peers, func(endpoint *Endpoint) {
		endpoint.recovery.settle = 100 * time.Millisecond
		endpoint.recovery.poll = 10 * time.Millisecond
	})
	// The keepalive-driven initiation already ran inside Up(), before Start returned. Its
	// Handshake transition must have been delivered to the endpoint's session table.
	state, loaded := fixture.sessionState(peerKey.PublicKey())
	require.True(t, loaded,
		"the Handshake transition raised by the initial keepalive inside Up() was lost: "+
			"SetSessionStateFunc was registered after Up() and is never replayed")
	require.Equal(t, wgDevice.PeerSessionHandshake, state)

	startOpens := fixture.dialer.udp4.Load()
	require.GreaterOrEqual(t, startOpens, int64(1))
	require.NoError(t, fixture.device.IpcSet("rekey_timeout=1\nmax_handshake_attempts=50\n"))
	// No TUN traffic is sent at all: only the initial keepalive's handshake exists.
	require.Eventually(t, func() bool { return fixture.dialer.udp4.Load() >= startOpens+1 }, 2*time.Second, 5*time.Millisecond,
		"the recorded initial keepalive handshake must arm the lease-owned early trigger without TUN traffic")
	require.EqualValues(t, 1, fixture.endpoint.registration.RebindCount(),
		"the initial keepalive recovery must be owned by the endpoint's coordinator lease")
	require.Eventually(t, func() bool { return fixture.livePort() != fixture.startedPort },
		2*time.Second, 5*time.Millisecond, "the lease-owned recovery must pick a fresh ephemeral port")
}

// TestRecoveryMainBindFailureIsRememberedAndRetriedWithRealBusiness pins the failure contract the
// second recovery layer used to bypass:
//
//   - the endpoint's BindUpdate fails on a real socket open failure -> it takes the device Down
//     and records resumeErr;
//   - a direct wireguard-go BindUpdate() on that down device returns nil WITHOUT opening a
//     socket (the fork's self-heal calls exactly this and used to log "Rebound socket" and spend
//     its 90s window) -> the endpoint's resumeErr and missing socket remain the truth;
//   - the device-wake path retries Up (not a lease rebind), reopens the socket, and a real inner
//     packet crosses to the synthetic-key peer again.
func TestRecoveryMainBindFailureIsRememberedAndRetriedWithRealBusiness(t *testing.T) {
	responder := newMockWGResponder(t)
	peers := []PeerOptions{mockPeerOption(t, responder.port, responder.publicKey, "10.66.0.3/32", "")}
	fixture := newRecoverySingleOwnerFixture(t, 0, peers, func(endpoint *Endpoint) {
		endpoint.recovery.settle = 50 * time.Millisecond
		endpoint.recovery.poll = 10 * time.Millisecond
	})
	require.EqualValues(t, 1, fixture.dialer.udp4.Load())
	healthy := dialThroughTunnel(t, fixture.endpoint, netip.MustParseAddrPort("10.66.0.3:9999"))
	_, err := healthy.Write([]byte("before-failure"))
	require.NoError(t, err)
	awaitMockPayload(t, responder, "before-failure", 10*time.Second)

	// Inject a real listener-control failure for the next socket Open.
	failure := errors.New("injected listener-control failure")
	fixture.gate.failWith(func() error { return failure })
	fixture.endpoint.sessionStateChanged(mustNoiseKey(t, responder.publicKey), wgDevice.PeerSessionExpired)
	require.Eventually(t, func() bool { return fixture.pendingResumeError() != nil },
		3*time.Second, 5*time.Millisecond, "the failed rebind must be recorded on the endpoint")
	require.ErrorIs(t, fixture.pendingResumeError(), failure)
	require.Zero(t, fixture.livePort(), "the failed bind must leave no listening socket")
	opensAfterFailure := fixture.dialer.udp4.Load()
	require.Greater(t, opensAfterFailure, int64(1))

	// This is the exact call the pinned fork's self-heal makes. On the down device it is a
	// no-op returning nil: no socket, no recovery. It must not clear the endpoint's failure.
	require.NoError(t, fixture.device.BindUpdate())
	require.Equal(t, opensAfterFailure, fixture.dialer.udp4.Load(),
		"BindUpdate on a down device must not be mistaken for a reopened socket")
	require.ErrorIs(t, fixture.pendingResumeError(), failure)
	require.Zero(t, fixture.livePort())

	// Remove the failure and let the existing wake entry point retry the Up transition.
	fixture.gate.succeed()
	fixture.endpoint.onDeviceWake(pause.EventDeviceWake)
	require.Eventually(t, func() bool {
		return fixture.pendingResumeError() == nil && fixture.livePort() != 0
	}, 3*time.Second, 5*time.Millisecond, "device wake must retry the pending resume and reopen the socket")
	require.Greater(t, fixture.dialer.udp4.Load(), opensAfterFailure)

	// The next real business packet needs a fresh handshake (peer.Stop dropped the keys) and
	// must cross the recovered socket to the synthetic-key responder.
	after := dialThroughTunnel(t, fixture.endpoint, netip.MustParseAddrPort("10.66.0.3:9999"))
	_, err = after.Write([]byte("after-recovery"))
	require.NoError(t, err)
	awaitMockPayload(t, responder, "after-recovery", 10*time.Second)
}

func mustNoiseKey(t *testing.T, publicKey *ecdh.PublicKey) wgDevice.NoisePublicKey {
	t.Helper()
	raw := publicKey.Bytes()
	require.Len(t, raw, wgDevice.NoisePublicKeySize)
	var key wgDevice.NoisePublicKey
	copy(key[:], raw)
	return key
}

// TestRecoveryRespectsNetworkPauseWithoutConsumingTheLease covers the pause half of the same
// lifecycle ownership. EventNetworkPause takes the device down and sets networkPaused; a recovery
// arriving while the network is deliberately paused cannot open a socket (BindUpdate on a down
// device returns nil without opening one). It must be refused, and refusing it must not consume
// the coordinator's lease/window, or the first failure after the network comes back would be
// silently coalesced away.
func TestRecoveryRespectsNetworkPauseWithoutConsumingTheLease(t *testing.T) {
	t.Run("direct rebind and recovery worker", func(t *testing.T) {
		endpoint, _, rebinds := newRecoveryEndpoint(t, true)
		endpoint.stateAccess.Lock()
		endpoint.networkPaused = true
		endpoint.stateAccess.Unlock()

		require.ErrorIs(t,
			endpoint.RebindStale(context.Background(), adapter.RebindSessionExpired),
			errRebindNotPossible, "a network-paused endpoint must refuse a recovery without touching the device")
		endpoint.sessionStateChanged(testPeer, wgDevice.PeerSessionExpired)
		time.Sleep(150 * time.Millisecond)
		require.Zero(t, rebinds.Load(), "the recovery worker must not act while the network is paused")
		require.Zero(t, endpoint.registration.RebindCount(),
			"a refused recovery while paused must not consume the coordinator lease/window")

		// Positive control: once the network resumes, the same stale evidence still earns its lease.
		endpoint.stateAccess.Lock()
		endpoint.networkPaused = false
		endpoint.stateAccess.Unlock()
		endpoint.sessionStateChanged(testPeer, wgDevice.PeerSessionExpired)
		require.Eventually(t, func() bool { return rebinds.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
		require.EqualValues(t, 1, endpoint.registration.RebindCount())
	})
	t.Run("device wake", func(t *testing.T) {
		fixture := newResumeRetryFixture(t)
		endpoint := fixture.endpoint
		endpoint.recovery.access.Lock()
		endpoint.recovery.peers[testPeer] = &peerSession{state: wgDevice.PeerSessionExpired, stale: true}
		endpoint.recovery.access.Unlock()
		endpoint.stateAccess.Lock()
		endpoint.networkPaused = true
		endpoint.stateAccess.Unlock()

		endpoint.rebindOnWake()
		time.Sleep(100 * time.Millisecond)
		require.Zero(t, endpoint.registration.RebindCount(),
			"a device wake while the network is paused must not spend a recovery lease")
		up, bind := fixture.seams.counts()
		require.Zero(t, bind)
		require.Zero(t, up)

		endpoint.stateAccess.Lock()
		endpoint.networkPaused = false
		endpoint.stateAccess.Unlock()
		endpoint.rebindOnWake()
		require.Eventually(t, func() bool { return endpoint.registration.RebindCount() == 1 },
			2*time.Second, 5*time.Millisecond, "a wake on a live network must still earn its recovery")
	})
}
