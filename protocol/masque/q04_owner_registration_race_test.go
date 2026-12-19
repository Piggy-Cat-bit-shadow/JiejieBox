//go:build with_quic

package masque

// Retirement x flow-registration interleaving, with a real loopback HTTP/3 tunnel.
//
// ServerEndpoint.NewConnectionEx used to read the owning session token (OwnerForSource) and
// register the flow in a second, separate lock acquisition. If session retirement ran between
// those two steps, closeOwner scanned a registry that did not yet contain the flow; the flow was
// then registered with an owner that would never be closed again (a leaked server-side flow).
//
// The test pauses NewConnectionEx at the exact window with the test hook, retires the session
// through the real client suspend path, waits for ReleaseSessionOwner to finish its scan, then
// lets the blocked lookup+registration continue. A registered flow must be rejected now; a
// healthy second session must still register its flow normally and have it reclaimed on
// retirement.

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	transportMasque "github.com/sagernet/sing-box/transport/masque"
	"github.com/stretchr/testify/require"
)

func TestRetiredOwnerRejectsFlowRegisteredAfterLookup(t *testing.T) {
	requireHTTP3Client(t)
	echoPort := startCarrierEcho(t)
	router := &userCaptureCarrierRouter{users: make(chan string, 16)}
	serverEndpoint, port := startQ04TwoUserServer(t, router, true)

	staticAddress := netip.MustParseAddr("192.168.50.5")
	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	registrations := make(chan bool, 16)
	releaseDone := make(chan *transportMasque.SessionOwner, 1)

	serverEndpoint.testAfterOwnerLookupHook = func(source netip.Addr, owner *transportMasque.SessionOwner) {
		if source != staticAddress {
			return
		}
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	serverEndpoint.testAfterFlowRegistrationHook = func(source netip.Addr, accepted bool) {
		if source == staticAddress {
			select {
			case registrations <- accepted:
			default:
			}
		}
	}
	serverEndpoint.testReleaseSessionOwnerDoneHook = func(owner *transportMasque.SessionOwner) {
		select {
		case releaseDone <- owner:
		default:
		}
	}

	alice := startQ04ClientAs(t, port, "alice", "alice-password", func(options *option.MASQUEClientEndpointOptions) {
		options.Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix("192.168.50.5/32")}
		options.AdvertiseRoutes = []netip.Prefix{netip.MustParsePrefix("192.168.50.0/24")}
	})
	bob := startQ04ClientAs(t, port, "bob", "bob-password", nil)
	waitQ04Configured(t, alice)
	waitQ04Configured(t, bob)

	destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), echoPort)
	dialCtx, cancelDial := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancelDial()
	dialDone := make(chan error, 1)
	go func() {
		conn, err := alice.DialContext(dialCtx, N.NetworkTCP, destination)
		if err == nil {
			_ = conn.Close()
		}
		dialDone <- err
	}()

	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the flow never reached the lookup/registration window")
	}

	// Retire alice's session while the flow is paused after its owner lookup. Suspend is the real
	// product path used by the other session-release tests.
	alice.SetKeepIdleConnections(false)
	select {
	case owner := <-releaseDone:
		require.NotNil(t, owner)
	case <-time.After(10 * time.Second):
		t.Fatal("session retirement did not complete its owner release scan")
	}

	// Let the paused flow continue with the owner it looked up before retirement.
	close(release)
	select {
	case accepted := <-registrations:
		require.False(t, accepted,
			"a flow whose owner was already retired must not be registered (its owner will never be closed again)")
	case <-time.After(10 * time.Second):
		t.Fatal("the paused flow registration never completed")
	}

	serverEndpoint.flows.access.Lock()
	for conn, entry := range serverEndpoint.flows.flows {
		if entry.source == staticAddress {
			t.Errorf("a retired-owner flow was left in the registry: %p", conn)
		}
	}
	serverEndpoint.flows.access.Unlock()
	require.Zero(t, router.flows.Load(), "a rejected retired-owner flow must not reach the router")

	cancelDial()
	select {
	case <-dialDone:
	case <-time.After(10 * time.Second):
		t.Fatal("the cancelled dial did not return")
	}

	// Healthy control: bob's session is untouched and his new flow still registers and is
	// reclaimed when his own session retires.
	bobConn := carrierRoundTrip(t, bob, destination, "bob-still-works")
	_ = bobConn.Close()
	select {
	case user := <-router.users:
		require.Equal(t, "bob", user)
	case <-time.After(10 * time.Second):
		t.Fatal("the healthy session's flow never reached the router")
	}
	require.GreaterOrEqual(t, router.flows.Load(), int32(1))
	serverEndpoint.flows.access.Lock()
	liveFlows := len(serverEndpoint.flows.flows)
	serverEndpoint.flows.access.Unlock()
	require.GreaterOrEqual(t, liveFlows, 1, "a healthy session's new flow must still be registered")

	beforeClosed := router.closed.Load()
	bob.SetKeepIdleConnections(false)
	require.Eventually(t, func() bool { return router.closed.Load() > beforeClosed },
		10*time.Second, 10*time.Millisecond,
		"the healthy session's flow must still be reclaimed when that session retires")
	require.Eventually(t, func() bool {
		serverEndpoint.flows.access.Lock()
		defer serverEndpoint.flows.access.Unlock()
		return len(serverEndpoint.flows.flows) == 0 && len(serverEndpoint.flows.packets) == 0
	}, 10*time.Second, 10*time.Millisecond, "the flow registry must be empty after both sessions retired")
}
