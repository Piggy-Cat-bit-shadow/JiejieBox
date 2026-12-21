//go:build with_quic

package masque

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

func startQ05ClientWithGuard(t *testing.T, port uint16, version int, guard *resourceguard.Guard) (*ClientEndpoint, *adapter.Scope) {
	t.Helper()
	logger := log.NewNOPFactory().Logger()
	clientOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
		Version:       version,
		Path:          "/",
		Username:      connectIPUser,
		Password:      connectIPPassword,
	}
	clientOptions.TLS = &option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true}
	clientContext := service.ContextWithDefaultRegistry(context.Background())
	clientContext = service.ContextWith[adapter.NetworkManager](clientContext, &stubNetworkManager{})
	if guard != nil {
		clientContext = resourceguard.NewContext(clientContext, guard)
	}
	created, err := NewClientEndpoint(clientContext, nil, logger, "connect-ip-guarded", clientOptions)
	require.NoError(t, err)
	clientEndpoint := created.(*ClientEndpoint)
	scope := adapter.NewScope(context.Background(), logger)
	require.NoError(t, clientEndpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, clientEndpoint.Start(adapter.StartStatePostStart, scope))
	t.Cleanup(func() { _ = scope.Close() })
	return clientEndpoint, scope
}

// TestQ05SharedGuardSaturationCancellationAndRecovery combines the still-live
// Q05 shared server/device/router consumers with the process creation gate.
// A healthy steady endpoint keeps one TCP flow, UDP echo and real DNS service
// through the shared router while another endpoint's H3 or H2 creation is
// waiting behind a held permit. Closing the waiting scope must cancel only
// its admission waiter; a fresh endpoint then establishes on the same guard
// and carries all three traffic kinds again.
func TestQ05SharedGuardSaturationCancellationAndRecovery(t *testing.T) {
	for _, carrier := range []struct {
		name          string
		serverVersion int
		clientVersion int
		wantTransport uint32
	}{
		{name: "http3", serverVersion: 3, clientVersion: 3, wantTransport: uint32(transportHTTP.TunnelTransportHTTP3)},
		{name: "http2", serverVersion: 2, clientVersion: 2, wantTransport: uint32(transportHTTP.TunnelTransportHTTP2)},
	} {
		t.Run(carrier.name, func(t *testing.T) {
			requireHTTP3Client(t)
			echoPort := startCarrierEcho(t)
			dnsAddr := startQ05DNSServer(t)
			router := &q05MixRouter{dnsAddr: dnsAddr}
			_, port := startConnectIPServerWithVersion(t, netip.MustParsePrefix(connectIPPrefix), router, carrier.serverVersion)

			destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.0"), echoPort)
			udpDestination := netip.AddrPortFrom(netip.MustParseAddr("10.42.0.0"), 5353)
			dnsDestination := netip.AddrPortFrom(netip.MustParseAddr("10.42.0.0"), 53)

			steady, _ := startQ05ClientWithGuard(t, port, carrier.clientVersion, nil)
			waitForSessionReady(t, steady, 30*time.Second)
			require.Equal(t, carrier.wantTransport, steady.sessionTransport.Load())
			steadyConn := carrierRoundTrip(t, steady, destination, "steady-start")
			t.Cleanup(func() { _ = steadyConn.Close() })

			guard := resourceguard.NewGuard(resourceguard.Config{
				Limit: 1, Queue: 4, Wait: 5 * time.Second,
			}, func() resourceguard.Level { return resourceguard.LevelNormal })
			base := resourceguard.NewContext(context.Background(), guard)
			held, err := guard.Acquire(base, resourceguard.ClassNormal)
			require.NoError(t, err)

			waiting, waitingScope := startQ05ClientWithGuard(t, port, carrier.clientVersion, guard)
			require.Eventually(t, func() bool { return guard.Stats().Gate.Waiters == 1 },
				5*time.Second, time.Millisecond, "the guarded endpoint never queued at the creation gate")
			require.False(t, waiting.state.Load().configured, "a tunnel was configured while its creation was denied")
			require.Zero(t, waiting.sessionTransport.Load(), "a saturated creation must not publish a carrier")

			// The healthy endpoint and the shared server/router keep serving
			// all three real traffic kinds while the other endpoint is queued.
			q05PingConn(t, steadyConn, []byte("steady-tcp-during-saturation"))
			q05UDPEcho(t, steady, udpDestination, []byte("steady-udp-during-saturation"))
			q05DNSUDP(t, steady, dnsDestination)
			q05PingConn(t, steadyConn, []byte("steady-tcp-after-other-traffic"))

			closeResult := make(chan error, 1)
			go func() { closeResult <- waitingScope.Close() }()
			select {
			case err = <-closeResult:
				require.NoError(t, err)
			case <-time.After(5 * time.Second):
				t.Fatal("closing the saturated endpoint did not return")
			}
			require.Eventually(t, func() bool { return guard.Stats().Gate.Waiters == 0 },
				5*time.Second, time.Millisecond, "Close did not withdraw the rejected creation waiter")
			canceledStats := guard.Stats().Gate
			require.EqualValues(t, 1, canceledStats.Canceled, "Close must cancel, not timeout, the queued admission")
			require.EqualValues(t, 1, canceledStats.Admitted, "the canceled creation must never be admitted")
			require.Zero(t, canceledStats.TimedOut)
			require.Zero(t, waiting.sessionTransport.Load())
			require.False(t, waiting.state.Load().configured)

			// The other consumer did not lose its healthy flow or shared router.
			q05PingConn(t, steadyConn, []byte("steady-tcp-after-cancel"))
			q05UDPEcho(t, steady, udpDestination, []byte("steady-udp-after-cancel"))

			held.Release()
			require.Eventually(t, func() bool {
				stats := guard.Stats().Gate
				return stats.Inflight == 0 && stats.Released == 1 && stats.Waiters == 0
			}, 5*time.Second, time.Millisecond, "the explicit held permit was not returned")

			fresh, freshScope := startQ05ClientWithGuard(t, port, carrier.clientVersion, guard)
			waitForSessionReady(t, fresh, 30*time.Second)
			require.Equal(t, carrier.wantTransport, fresh.sessionTransport.Load(),
				"the fresh endpoint did not recover on the expected carrier")
			freshConn := carrierRoundTrip(t, fresh, destination, "fresh-tcp-after-cancel")
			q05PingConn(t, freshConn, []byte("fresh-tcp-second"))
			require.NoError(t, freshConn.Close())
			q05UDPEcho(t, fresh, udpDestination, []byte("fresh-udp-after-cancel"))
			q05DNSUDP(t, fresh, dnsDestination)
			q05PingConn(t, steadyConn, []byte("steady-tcp-with-fresh-peer"))

			stats := guard.Stats().Gate
			require.EqualValues(t, 2, stats.Admitted, "one held permit plus one real fresh creation")
			require.EqualValues(t, 2, stats.Released)
			require.EqualValues(t, 1, stats.Canceled)
			require.Zero(t, stats.Refused)
			require.Zero(t, stats.TimedOut)
			require.Zero(t, stats.Inflight)
			require.Zero(t, stats.Waiters)
			require.NoError(t, freshScope.Close())
			t.Logf("carrier=%s final guard stats=%+v router TCP=%d/%d UDP=%d/%d DNS=%d",
				carrier.name, stats, router.flows.Load(), router.closed.Load(),
				router.udpFlows.Load(), router.udpClosed.Load(), router.dnsQueries.Load())
		})
	}
}
