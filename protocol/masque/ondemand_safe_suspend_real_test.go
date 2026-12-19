//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

func startOnDemandConnectIPClient(t *testing.T, port uint16) *ClientEndpoint {
	t.Helper()
	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       3,
		Path:          "/",
		Username:      connectIPUser,
		Password:      connectIPPassword,
		OnDemand:      true,
	}
	clientOptions.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "example.test",
		Insecure:   true,
	}
	clientContext := service.ContextWithDefaultRegistry(context.Background())
	clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
	created, err := NewClientEndpoint(clientContext, nil, logger, "connect-ip-client", clientOptions)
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

// TestSafeSuspendRealPeerIdleReleasesOnceAndDemandBuildsNewGeneration is the real CONNECT-IP
// control: after a genuine demand built the inner stack, the pause permit retires that idle
// session exactly once. A later business demand cannot use its ready publication; it must wait for
// the new generation, which then carries a real UDP datagram in both directions.
func TestSafeSuspendRealPeerIdleReleasesOnceAndDemandBuildsNewGeneration(t *testing.T) {
	requireHTTP3Client(t)
	serverPrefix := netip.MustParsePrefix(connectIPPrefix)
	router := &udpEchoRouter{}
	_, port := startRoutedConnectIPServer(t, serverPrefix, router)
	endpoint := startOnDemandConnectIPClient(t, port)
	waitForSessionReady(t, endpoint, 20*time.Second)
	facade := deferredOf(t, endpoint)
	innerDestination := M.SocksaddrFrom(netip.AddrFrom4([4]byte{10, 42, 0, 0}), 5353)

	firstSocket, err := endpoint.ListenPacket(context.Background(), innerDestination)
	require.NoError(t, err)
	require.True(t, facade.Built())
	oldGeneration := facade.Generation()
	before := endpoint.client.ResidencyLedger().Terminated
	const window = 40 * time.Millisecond
	deadline := time.Now().Add(5 * time.Second)
	for {
		snapshot := endpoint.OnDemandSuspendSnapshot()
		if snapshot != nil && endpoint.TrySuspendOnDemandIdle(snapshot, window, func() bool { return true }) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("an idle real CONNECT-IP session never accepted the safe suspend proposal")
		}
		time.Sleep(10 * time.Millisecond)
	}
	require.False(t, endpoint.client.Ready())
	require.Eventually(t, func() bool { return facade.Diagnostics().Releases == 1 }, 10*time.Second, time.Millisecond,
		"retiring the idle session must release the built inner stack exactly once")
	require.Eventually(t, func() bool { return endpoint.client.ResidencyLedger().Terminated == before+1 },
		10*time.Second, time.Millisecond, "the captured session must terminate exactly once")
	_ = firstSocket.Close()

	secondSocket, err := endpoint.ListenPacket(context.Background(), innerDestination)
	require.NoError(t, err, "the next demand must build and wait for a new ready session")
	defer secondSocket.Close()
	require.True(t, endpoint.client.Ready())
	require.Greater(t, facade.Generation(), oldGeneration)
	require.Equal(t, before+1, endpoint.client.ResidencyLedger().Terminated,
		"the old generation terminated once and the new one is not yet retired")

	payload := []byte("connect-ip-udp-after-safe-suspend")
	require.NoError(t, secondSocket.SetDeadline(time.Now().Add(15*time.Second)))
	_, err = secondSocket.WriteTo(payload, net.UDPAddrFromAddrPort(netip.AddrPortFrom(innerDestination.Addr, innerDestination.Port)))
	require.NoError(t, err)
	reply := make([]byte, 128)
	read, _, err := secondSocket.ReadFrom(reply)
	require.NoError(t, err, "the new generation did not echo the UDP datagram")
	require.Equal(t, payload, reply[:read])
}

// TestSafeSuspendRealPeerRecentTrafficRefusesAndSameGenerationKeepsServing is the negative control.
// A recent bidirectional UDP datagram on a real CONNECT-IP tunnel makes the safe-suspend proposal
// lose to the demand: the same current session stays ready, its generation is unchanged, and a
// second datagram still crosses both ways.
func TestSafeSuspendRealPeerRecentTrafficRefusesAndSameGenerationKeepsServing(t *testing.T) {
	requireHTTP3Client(t)
	serverPrefix := netip.MustParsePrefix(connectIPPrefix)
	router := &udpEchoRouter{}
	_, port := startRoutedConnectIPServer(t, serverPrefix, router)
	endpoint := startOnDemandConnectIPClient(t, port)
	waitForSessionReady(t, endpoint, 20*time.Second)
	facade := deferredOf(t, endpoint)
	innerDestination := M.SocksaddrFrom(netip.AddrFrom4([4]byte{10, 42, 0, 0}), 5353)
	socket, err := endpoint.ListenPacket(context.Background(), innerDestination)
	require.NoError(t, err)
	defer socket.Close()
	require.NoError(t, socket.SetDeadline(time.Now().Add(15*time.Second)))
	roundTrip := func(payload string) {
		_, writeErr := socket.WriteTo([]byte(payload), net.UDPAddrFromAddrPort(netip.AddrPortFrom(innerDestination.Addr, innerDestination.Port)))
		require.NoError(t, writeErr)
		reply := make([]byte, 128)
		read, _, readErr := socket.ReadFrom(reply)
		require.NoError(t, readErr)
		require.Equal(t, payload, string(reply[:read]))
	}
	roundTrip("still-carrying")
	before := endpoint.client.ResidencyLedger().Terminated
	generation := facade.Generation()
	snapshot := endpoint.OnDemandSuspendSnapshot()
	require.NotNil(t, snapshot)
	require.False(t, endpoint.TrySuspendOnDemandIdle(snapshot, time.Minute, func() bool { return true }),
		"a recent real UDP datagram must refuse the safe suspend")
	require.Equal(t, snapshot, endpoint.OnDemandSuspendSnapshot(), "the same current session must stay current")
	require.True(t, endpoint.client.Ready())
	require.Equal(t, before, endpoint.client.ResidencyLedger().Terminated)
	require.Equal(t, generation, facade.Generation())
	roundTrip("still-same-generation")
}

func TestSpeculativelyStartedIdlePeerCanSuspendWithoutBusinessDemand(t *testing.T) {
	requireHTTP3Client(t)
	_, port := startRoutedConnectIPServer(t, netip.MustParsePrefix(connectIPPrefix), &udpEchoRouter{})
	endpoint := startOnDemandConnectIPClient(t, port)
	// The endpoint starts connecting in PostStart even without a business dial. A Box starting
	// while already paused can see this ready generation without ever issuing keep=true.
	waitForSessionReady(t, endpoint, 20*time.Second)
	before := endpoint.client.ResidencyLedger().Terminated
	require.Eventually(t, func() bool {
		snapshot := endpoint.OnDemandSuspendSnapshot()
		return snapshot != nil && endpoint.TrySuspendOnDemandIdle(snapshot, 10*time.Millisecond, func() bool { return true })
	}, 300*time.Millisecond, 5*time.Millisecond,
		"ready idle tunnel with no prior business traffic or demand must not be permanently exempt")
	require.Eventually(t, func() bool { return endpoint.client.ResidencyLedger().Terminated == before+1 },
		time.Second, time.Millisecond)
}
