//go:build with_quic

package masque

// User dimension through a real loopback HTTP/3 CONNECT-IP tunnel.
//
// The server has two authenticated users with disjoint per-user address pools. Two independent
// production client endpoints connect, receive addresses from their own pools and carry real TCP
// and UDP flows. The metadata the server's router observes must name the user whose tunnel carried
// the flow, including when the flow's source address is a client-advertised route (or a static
// local address) rather than one of the server-assigned pool addresses.

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

const (
	q04AlicePool = "10.42.0.64/26"
	q04BobPool   = "10.42.0.128/26"
)

func startQ04TwoUserServer(t *testing.T, router adapter.Router, withPools bool) (*ServerEndpoint, uint16) {
	t.Helper()
	logger := log.NewNOPFactory().Logger()
	certPEM, keyPEM := newLoopbackCertificate(t)
	serverContext := service.ContextWithDefaultRegistry(context.Background())
	serverContext = service.ContextWith[adapter.NetworkManager](serverContext, &stubNetworkManager{})
	users := []option.VPNServerUser{
		{Username: "alice", Password: "alice-password"},
		{Username: "bob", Password: "bob-password"},
	}
	if withPools {
		users[0].Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix(q04AlicePool)}
		users[1].Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix(q04BobPool)}
	}
	created, err := NewServerEndpoint(serverContext, router, logger, "q04-two-user-server",
		option.MASQUEServerEndpointOptions{
			MASQUEEndpointOptions: option.MASQUEEndpointOptions{MTU: 1500},
			ListenOptions: option.ListenOptions{
				Listen:     common.Ptr(badoption.Addr(netip.MustParseAddr("127.0.0.1"))),
				ListenPort: 0,
			},
			Version: badoption.Listable[int]{3},
			Address: badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.42.0.1/24")},
			Path:    "/",
			Users:   users,
			// Static/site-to-site source use is an explicit operator grant now.
			// Alice's fixture address and route both live inside this prefix.
			SourceGrants: map[string][]netip.Prefix{
				"alice": {netip.MustParsePrefix("192.168.50.0/24")},
			},
			InboundTLSOptionsContainer: option.InboundTLSOptionsContainer{
				TLS: &option.InboundTLSOptions{
					Enabled:     true,
					ServerName:  "example.test",
					Certificate: []string{certPEM},
					Key:         badoption.Listable[string]{keyPEM},
				},
			},
		})
	require.NoError(t, err)
	serverEndpoint, isServer := created.(*ServerEndpoint)
	require.True(t, isServer)
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, serverEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, serverEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, serverEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return serverEndpoint, uint16(serverEndpoint.listener.UDPConn().LocalAddr().(*net.UDPAddr).Port)
}

func startQ04ClientAs(t *testing.T, port uint16, username string, password string, configure func(*option.MASQUEClientEndpointOptions)) *ClientEndpoint {
	t.Helper()
	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       3,
		Path:          "/",
		Username:      username,
		Password:      password,
	}
	clientOptions.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.test",
		Insecure:   true,
	}
	if configure != nil {
		configure(&clientOptions)
	}
	clientContext := service.ContextWithDefaultRegistry(context.Background())
	clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
	created, err := NewClientEndpoint(clientContext, nil, logger, "q04-client-"+username, clientOptions)
	require.NoError(t, err)
	clientEndpoint, isClient := created.(*ClientEndpoint)
	require.True(t, isClient)
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, clientEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return clientEndpoint
}

func waitQ04Configured(t *testing.T, endpoint *ClientEndpoint) {
	t.Helper()
	require.Eventually(t, func() bool {
		return endpoint.state.Load().configured
	}, 15*time.Second, 5*time.Millisecond, "tunnel never configured")
}

func TestTwoAuthenticatedUsersGetTheirOwnAddressPoolsAndUserMetadata(t *testing.T) {
	requireHTTP3Client(t)
	echoPort := startCarrierEcho(t)
	router := &userCaptureCarrierRouter{users: make(chan string, 16)}
	_, port := startQ04TwoUserServer(t, router, true)

	alice := startQ04ClientAs(t, port, "alice", "alice-password", nil)
	bob := startQ04ClientAs(t, port, "bob", "bob-password", nil)
	waitQ04Configured(t, alice)
	waitQ04Configured(t, bob)

	aliceAddresses := alice.state.Load().localAddresses
	bobAddresses := bob.state.Load().localAddresses
	t.Logf("alice=%v bob=%v", aliceAddresses, bobAddresses)
	require.NotEmpty(t, aliceAddresses)
	require.NotEmpty(t, bobAddresses)
	alicePool := netip.MustParsePrefix(q04AlicePool)
	bobPool := netip.MustParsePrefix(q04BobPool)
	for _, prefix := range aliceAddresses {
		require.True(t, alicePool.Contains(prefix.Addr()), "alice got %v", prefix)
	}
	for _, prefix := range bobAddresses {
		require.True(t, bobPool.Contains(prefix.Addr()), "bob got %v", prefix)
	}

	destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), echoPort)
	aliceConn := carrierRoundTrip(t, alice, destination, "alice-data")
	_ = aliceConn.Close()
	select {
	case user := <-router.users:
		require.Equal(t, "alice", user)
	case <-time.After(10 * time.Second):
		t.Fatal("no alice flow")
	}
	bobConn := carrierRoundTrip(t, bob, destination, "bob-data")
	_ = bobConn.Close()
	select {
	case user := <-router.users:
		require.Equal(t, "bob", user)
	case <-time.After(10 * time.Second):
		t.Fatal("no bob flow")
	}
}

// TestClientAdvertisedRouteSourceKeepsAuthenticatedUserMetadata is the upstream "client advertised
// routes" shape: the flow's source address is inside a route the client advertised (and its static
// local address), not one of the addresses the server assigned from the pool. The authenticated
// user must still reach the server router's metadata.
func TestClientAdvertisedRouteSourceKeepsAuthenticatedUserMetadata(t *testing.T) {
	requireHTTP3Client(t)
	echoPort := startCarrierEcho(t)
	router := &userCaptureCarrierRouter{users: make(chan string, 16)}
	_, port := startQ04TwoUserServer(t, router, true)

	alice := startQ04ClientAs(t, port, "alice", "alice-password", func(options *option.MASQUEClientEndpointOptions) {
		options.Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix("192.168.50.5/32")}
		options.AdvertiseRoutes = []netip.Prefix{netip.MustParsePrefix("192.168.50.0/24")}
	})
	waitQ04Configured(t, alice)
	t.Logf("alice static addresses=%v routes=%v", alice.state.Load().localAddresses, alice.state.Load().routes)

	destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), echoPort)
	conn := carrierRoundTrip(t, alice, destination, "advertised-route-user")
	_ = conn.Close()
	select {
	case user := <-router.users:
		require.Equal(t, "alice", user, "user metadata must survive a flow whose source is a client-advertised route address")
	case <-time.After(10 * time.Second):
		t.Fatal("no flow from advertised-route source")
	}
}

// TestRetiringSessionReleasesUDPFlowFromClientAdvertisedRouteSource pins the flow-ownership fix.
//
// The old SessionReleaser contract only carried the session's ADDRESS_ASSIGN addresses, so a
// server-side flow whose inner source was a client-advertised-route (or static) address was never
// closed when its session retired: the router's packet connection stayed open on a tunnel that no
// longer existed. UDP is used because it has no FIN that could hide the leak through normal TCP
// shutdown. The control below is the already-working pool-assigned address case.
func TestRetiringSessionReleasesUDPFlowFromClientAdvertisedRouteSource(t *testing.T) {
	requireHTTP3Client(t)
	for _, testCase := range []struct {
		name        string
		static      bool
		destination uint16
	}{
		{name: "client-advertised-route-source", static: true, destination: 5353},
		{name: "pool-assigned-source-control", static: false, destination: 5354},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			router := &udpEchoRouter{}
			_, port := startQ04TwoUserServer(t, router, true)
			var alice *ClientEndpoint
			if testCase.static {
				alice = startQ04ClientAs(t, port, "alice", "alice-password", func(options *option.MASQUEClientEndpointOptions) {
					options.Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix("192.168.50.5/32")}
					options.AdvertiseRoutes = []netip.Prefix{netip.MustParsePrefix("192.168.50.0/24")}
				})
			} else {
				alice = startQ04ClientAs(t, port, "alice", "alice-password", nil)
			}
			waitQ04Configured(t, alice)
			destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), testCase.destination)
			packetConn, err := alice.ListenPacket(context.Background(), destination)
			require.NoError(t, err)
			defer packetConn.Close()
			require.NoError(t, packetConn.SetDeadline(time.Now().Add(15*time.Second)))
			_, err = packetConn.WriteTo([]byte("udp"), net.UDPAddrFromAddrPort(netip.AddrPortFrom(destination.Addr, destination.Port)))
			require.NoError(t, err)
			reply := make([]byte, 64)
			read, _, err := packetConn.ReadFrom(reply)
			require.NoError(t, err)
			require.Equal(t, "udp", string(reply[:read]))
			require.GreaterOrEqual(t, router.echoed.Load(), int32(1))

			alice.SetKeepIdleConnections(false)
			require.Eventually(t, func() bool { return router.closed.Load() >= 1 }, 5*time.Second, 20*time.Millisecond,
				"the server-side UDP flow of the retired session was not closed")
		})
	}
}
