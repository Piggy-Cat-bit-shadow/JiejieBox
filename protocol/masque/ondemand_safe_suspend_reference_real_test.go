//go:build with_quic

package masque

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/route"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/observable"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"
	"github.com/stretchr/testify/require"
)

type suspendReferenceEndpointManager struct {
	adapter.EndpointManager
	endpoint *ClientEndpoint
}

func (m *suspendReferenceEndpointManager) Endpoints() []adapter.Endpoint {
	return []adapter.Endpoint{m.endpoint}
}

type suspendReferenceOutboundManager struct {
	adapter.OutboundManager
	endpoint *ClientEndpoint
	hook     *observable.Subscriber[struct{}]
}

func (m *suspendReferenceOutboundManager) Default() adapter.Outbound     { return m.endpoint }
func (m *suspendReferenceOutboundManager) Outbounds() []adapter.Outbound { return nil }
func (m *suspendReferenceOutboundManager) Outbound(tag string) (adapter.Outbound, bool) {
	if tag != m.endpoint.Tag() {
		return nil, false
	}
	return m.endpoint, true
}
func (m *suspendReferenceOutboundManager) AddGraphUpdateHook(hook *observable.Subscriber[struct{}]) {
	m.hook = hook
}

type suspendReferenceInboundManager struct{ adapter.InboundManager }

func (*suspendReferenceInboundManager) Inbounds() []adapter.Inbound { return nil }

type suspendReferenceServiceManager struct{ adapter.ServiceManager }

func (*suspendReferenceServiceManager) Services() []adapter.Service { return nil }

type suspendReferenceDNSManager struct{ adapter.DNSTransportManager }

func (*suspendReferenceDNSManager) Default() adapter.DNSTransport      { return nil }
func (*suspendReferenceDNSManager) Transports() []adapter.DNSTransport { return nil }

func TestReferenceManagerDrivesRealMASQUESuspendResumeAndReassert(t *testing.T) {
	requireHTTP3Client(t)
	_, port := startRoutedConnectIPServer(t, netip.MustParsePrefix(connectIPPrefix), &udpEchoRouter{})
	endpoint := startOnDemandConnectIPClient(t, port)
	ctx := pause.WithDefaultManager(context.Background())
	pm := service.FromContext[pause.Manager](ctx)
	policy := power.DefaultPolicy()
	policy.OnDemandIdleAfter = 100 * time.Millisecond
	governor := power.NewGovernor(policy)
	t.Cleanup(governor.Close)
	ctx = service.ContextWith[*power.Governor](ctx, governor)
	out := &suspendReferenceOutboundManager{endpoint: endpoint}
	ctx = service.ContextWith[adapter.OutboundManager](ctx, out)
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &suspendReferenceEndpointManager{endpoint: endpoint})
	ctx = service.ContextWith[adapter.InboundManager](ctx, &suspendReferenceInboundManager{})
	ctx = service.ContextWith[adapter.ServiceManager](ctx, &suspendReferenceServiceManager{})
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &suspendReferenceDNSManager{})
	ctx = service.ContextWith[adapter.NetworkManager](ctx, &stubNetworkManager{})
	logger := log.NewNOPFactory().Logger()
	reference := route.NewReferenceManager(ctx, logger, option.Options{})
	scope := adapter.NewScope(ctx, logger)
	require.NoError(t, reference.Start(adapter.StartStateStarted, scope))
	t.Cleanup(func() { require.NoError(t, scope.Close()) })
	waitForSessionReady(t, endpoint, 20*time.Second)
	dest := M.SocksaddrFrom(netip.AddrFrom4([4]byte{10, 42, 0, 0}), 5353)
	dialAndEcho := func(message string) {
		t.Helper()
		socket, err := endpoint.ListenPacket(context.Background(), dest)
		require.NoError(t, err)
		defer socket.Close()
		require.NoError(t, socket.SetDeadline(time.Now().Add(5*time.Second)))
		_, err = socket.WriteTo([]byte(message), net.UDPAddrFromAddrPort(netip.AddrPortFrom(dest.Addr, dest.Port)))
		require.NoError(t, err)
		data := make([]byte, 128)
		n, _, err := socket.ReadFrom(data)
		require.NoError(t, err)
		require.Equal(t, message, string(data[:n]))
	}
	dialAndEcho("before-pause")
	before := endpoint.client.ResidencyLedger().Terminated
	pm.DevicePause()
	require.Eventually(t, func() bool {
		return endpoint.client.ResidencyLedger().Terminated == before+1 && !endpoint.client.Ready()
	}, 5*time.Second, 5*time.Millisecond, "real reference manager must suspend on expiry of endpoint-local activity")
	pm.DeviceWake()
	waitForSessionReady(t, endpoint, 20*time.Second)
	dialAndEcho("after-device-wake")
	pm.DevicePause()
	require.Eventually(t, func() bool {
		return endpoint.client.ResidencyLedger().Terminated == before+2 && !endpoint.client.Ready()
	}, 5*time.Second, 5*time.Millisecond)
	// A detour-only demand while still paused wakes the endpoint without any route activity slot.
	dialAndEcho("detour-wake-same-pause")
	require.True(t, endpoint.client.Ready())
	// An ordinary graph update is the production reassert trigger.
	out.hook.Emit(struct{}{})
	require.Eventually(t, func() bool {
		return endpoint.client.ResidencyLedger().Terminated == before+3 && !endpoint.client.Ready()
	}, 5*time.Second, 5*time.Millisecond, "the ordinary pass must reassert safe suspension on the new generation")
}
