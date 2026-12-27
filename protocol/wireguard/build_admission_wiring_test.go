package wireguard

// The production adapter must install the Manager's heavy-build admission on the transport it
// creates. These tests use a sentinel admission rather than a real budget so a dial proves the
// wiring itself: the callback runs before any buildDevice, sees construction-time context values,
// and propagates its error/marker.

import (
	"context"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

type admissionMarkerKey struct{}
type admissionMarkerValue struct{}

type sentinelOutboundManager struct {
	adapter.OutboundManager
	called     atomic.Bool
	markerSeen atomic.Bool
}

func (m *sentinelOutboundManager) AcquireHeavyExpansionBuild(ctx context.Context) (func(), error) {
	m.called.Store(true)
	if _, ok := ctx.Value(admissionMarkerKey{}).(admissionMarkerValue); ok {
		m.markerSeen.Store(true)
	}
	<-ctx.Done()
	return nil, ctx.Err()
}

func TestProtocolWireGuardEndpointInstallsHeavyBuildAdmission(t *testing.T) {
	networkManager, err := route.NewNetworkManager(context.Background(), log.NewNOPFactory().NewLogger("wg-admission-nm"), option.RouteOptions{}, option.DNSOptions{})
	require.NoError(t, err)
	admission := &sentinelOutboundManager{}
	ctx := service.ContextWithDefaultRegistry(context.Background())
	ctx = service.ContextWith[adapter.NetworkManager](ctx, networkManager)
	ctx = service.ContextWith[adapter.OutboundManager](ctx, admission)
	ctx = context.WithValue(ctx, admissionMarkerKey{}, admissionMarkerValue{})

	created, err := NewEndpoint(ctx, nil, log.NewNOPFactory().NewLogger("wg-admission-wiring"), "wg-admission-wiring",
		option.WireGuardEndpointOptions{
			MTU:        1408,
			Address:    badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.0.0.1/24")},
			PrivateKey: "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=",
			Peers: []option.WireGuardPeer{{
				Address:    "192.0.2.1",
				Port:       51820,
				PublicKey:  "yMfGxcTDwsHAv769vLu6ubi3trW0s7KxsK+urayrqqk=",
				AllowedIPs: []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
			}},
		})
	require.NoError(t, err)
	endpoint, ok := created.(*Endpoint)
	require.True(t, ok)
	scope := adapter.NewScope(context.Background(), log.NewNOPFactory().NewLogger("wg-admission-scope"))
	t.Cleanup(func() { _ = scope.Close() })
	require.NoError(t, endpoint.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, endpoint.Start(adapter.StartStateStart, scope))
	require.NoError(t, endpoint.Start(adapter.StartStatePostStart, scope))
	require.False(t, endpoint.endpoint.HeavyChainState().Published, "cold Start must still not build")
	require.True(t, endpoint.endpoint.HeavyChainState().Released)

	// The sentinel waits for the dial context's cancellation; cancel it to prove the returned
	// admission context retained the caller's Done channel.
	dialCtx, cancel := context.WithCancel(context.Background())
	dialDone := make(chan error, 1)
	go func() {
		_, dialErr := endpoint.DialContext(dialCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("10.0.0.9", 80))
		dialDone <- dialErr
	}()
	require.Eventually(t, admission.called.Load, 2*time.Second, 10*time.Millisecond)
	require.True(t, admission.markerSeen.Load(), "construction-time context values must reach admission")
	cancel()
	select {
	case dialErr := <-dialDone:
		require.ErrorIs(t, dialErr, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("dial did not return after the admission context cancelled")
	}
	require.False(t, endpoint.endpoint.HeavyChainState().Published, "a refused admission must not build")
}
