//go:build with_tailscale

package route

// L06, the real-endpoint half: the five production on-demand endpoints, constructed from their real
// constructors and driven through the real reference manager.
//
// # Why this file exists after the shared-layer matrix
//
// route/reference_on_demand_matrix_test.go proves the DECISION table: five kinds x three states,
// driven through the real manager with a recording endpoint that models each kind's suspend action.
// R5 accepted that and kept L06 in VERIFY, because the thing a model cannot show is whether the real
// implementations accept what the manager sends them.
//
// They can, and the reason is worth recording because this window first got it wrong: every
// production endpoint constructs with a nil router. What wireguard needs is an
// `adapter.NetworkManager` in the context (its constructor asks for the interface finder), which
// this file supplies with the REAL manager from this package rather than a stub.
//
// # What each cell asserts, and what it does not
//
// It asserts that the real endpoint's own SetKeepIdleConnections runs when the manager decides, in
// both directions, and that the verdicts the manager computed reach it. It does NOT assert that a
// live tunnel of that protocol drops and comes back: that needs a peer per protocol, and it stays on
// the six-piece record. The decorator records the call and then DELEGATES, so a real implementation
// that panics on an unstarted endpoint fails this test rather than being masked.

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/protocol/masque"
	"github.com/sagernet/sing-box/protocol/openconnect"
	"github.com/sagernet/sing-box/protocol/openvpn"
	"github.com/sagernet/sing-box/protocol/tailscale"
	"github.com/sagernet/sing-box/protocol/wireguard"
	"github.com/sagernet/sing/common/json/badoption"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
	"github.com/sagernet/sing/service/pause"

	"github.com/stretchr/testify/require"
)

// recordingOnDemand records every verdict and then delegates to the real implementation.
type recordingOnDemand struct {
	adapter.OnDemandEndpoint

	access   sync.Mutex
	verdicts []bool
}

func (r *recordingOnDemand) SetKeepIdleConnections(keep bool) {
	r.access.Lock()
	r.verdicts = append(r.verdicts, keep)
	r.access.Unlock()
	r.OnDemandEndpoint.SetKeepIdleConnections(keep)
}

func (r *recordingOnDemand) recorded() []bool {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]bool(nil), r.verdicts...)
}

// realEndpointManager serves one constructed endpoint to the reference manager.
type realEndpointManager struct {
	adapter.EndpointManager
	endpoint adapter.Endpoint
}

func (m *realEndpointManager) Endpoints() []adapter.Endpoint {
	return []adapter.Endpoint{m.endpoint}
}

func (m *realEndpointManager) Get(tag string) (adapter.Endpoint, bool) {
	if tag == m.endpoint.Tag() {
		return m.endpoint, true
	}
	return nil, false
}

// newRealEndpointsContext is the construction context all five need: the REAL network manager from
// this package (not a stub), so nothing here can accept a configuration the product rejects.
func newRealEndpointsContext(t *testing.T) context.Context {
	t.Helper()
	networkManager, err := NewNetworkManager(context.Background(), logger.NOP(),
		option.RouteOptions{}, option.DNSOptions{})
	require.NoError(t, err)
	ctx := service.ContextWith[adapter.NetworkManager](context.Background(), networkManager)
	// tailscale resolves its detour through this manager; with no detour configured it is never
	// asked, but the empty manager keeps the context shape the production wiring has.
	ctx = service.ContextWith[adapter.OutboundManager](ctx, outbound.NewManager(outbound.NewRegistry(), nil, ""))
	return ctx
}

// buildRealEndpoints constructs the five production endpoints with the options their own package
// fixtures use. A constructor error fails the cell: "could not build it" is not "it works".
func buildRealEndpoints(t *testing.T, tag string) map[string]adapter.Endpoint {
	t.Helper()
	ctx := newRealEndpointsContext(t)
	nopLogger := log.NewNOPFactory().NewLogger(tag)
	built := make(map[string]adapter.Endpoint, 5)

	// A WireGuard endpoint cannot be anonymous: the constructor refuses a config without a private
	// key, and a peer is what makes it a tunnel rather than a local device. Both keys here are valid
	// 32-byte base64 values that are never used for a handshake - the endpoint is constructed and
	// suspended, never started.
	const (
		wireGuardTestPrivateKey = "yAnz5TF+lXXJte14tji3zlMNq+hd2rYUIgJBgB3fBmk="
		wireGuardTestPublicKey  = "xTIBA5rboUvnH4htodjb6e697QjLERt1NAB4mZqp8Dg="
	)
	wireGuardEndpoint, err := wireguard.NewEndpoint(ctx, nil, nopLogger, "wg0", option.WireGuardEndpointOptions{
		OnDemand:   true,
		PrivateKey: wireGuardTestPrivateKey,
		Peers: []option.WireGuardPeer{
			{
				Address: "127.0.0.1", Port: 51820, PublicKey: wireGuardTestPublicKey,
				AllowedIPs: option.LegacyListable[netip.Prefix]{netip.MustParsePrefix("10.0.0.0/8")},
			},
		},
	})
	require.NoError(t, err, "wireguard: the real constructor must accept a nil router with a real NetworkManager")
	built[C.TypeWireGuard] = wireGuardEndpoint

	openVPNEndpoint, err := openvpn.NewClientEndpoint(ctx, nil, nopLogger, "ovpn0", option.OpenVPNClientEndpointOptions{
		OnDemand:      true,
		ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 1194},
		Network:       "tcp",
		// The constructor refuses a config with no trust anchor: it wants either a CA or a peer
		// fingerprint. A fingerprint is the cheaper one here - it is a string, so no certificate has
		// to be generated for a test that never performs a handshake.
		TLS: &option.OpenVPNOutboundTLSOptions{
			PeerFingerprint: badoption.Listable[string]{
				"0000000000000000000000000000000000000000000000000000000000000000",
			},
		},
	})
	require.NoError(t, err, "openvpn: construction does not dial")
	built[C.TypeOpenVPNClient] = openVPNEndpoint

	openConnectEndpoint, err := openconnect.NewEndpoint(ctx, nil, nopLogger, "oc0", option.OpenConnectEndpointOptions{
		OnDemand: true,
		Server:   "https://127.0.0.1:4443",
		TLS:      option.OpenConnectTLSOptions{Insecure: true},
	})
	require.NoError(t, err, "openconnect: construction does not dial")
	built[C.TypeOpenConnect] = openConnectEndpoint

	tailscaleEndpoint, err := tailscale.NewEndpoint(ctx, nil, nopLogger, "ts0", option.TailscaleEndpointOptions{
		OnDemand:       true,
		StateDirectory: t.TempDir(),
	})
	require.NoError(t, err, "tailscale: construction does not dial")
	built[C.TypeTailscale] = tailscaleEndpoint

	// Server/ServerPort and TLS are promoted fields, so they cannot appear in the literal under the
	// module's language version; the package's own fixture sets them the same way.
	masqueOptions := option.MASQUEClientEndpointOptions{
		OnDemand: true,
		Version:  3,
		Path:     "/",
	}
	masqueOptions.Server = "127.0.0.1"
	masqueOptions.ServerPort = 443
	masqueOptions.TLS = &option.OutboundTLSOptions{Enabled: true, Insecure: true}
	masqueEndpoint, err := masque.NewClientEndpoint(ctx, nil, nopLogger, "mq0", masqueOptions)
	require.NoError(t, err, "masque: construction does not dial")
	built[C.TypeMASQUEClient] = masqueEndpoint

	return built
}

// TestTheRealEndpointsAcceptWhatTheManagerSends is L06's real-endpoint half.
//
// One case per production kind. Each builds the real endpoint, wraps it so the calls are visible,
// puts it in front of a real reference manager, and drives the three states the plan names. The
// assertions are about the REAL implementation: the decorator delegates, so a kind whose
// SetKeepIdleConnections cannot run before Start fails here.
func TestTheRealEndpointsAcceptWhatTheManagerSends(t *testing.T) {
	for typeName, built := range buildRealEndpoints(t, "real-endpoint") {
		typeName, built := typeName, built
		t.Run(typeName, func(t *testing.T) {
			onDemand, isOnDemand := built.(adapter.OnDemandEndpoint)
			require.True(t, isOnDemand, "%s must be the interface the pass drives", typeName)
			require.True(t, onDemand.OnDemand(),
				"%s built with on_demand=true must report it; otherwise no pass would ever drive it", typeName)

			recorder := &recordingOnDemand{OnDemandEndpoint: onDemand}
			manager := &realEndpointManager{endpoint: recorder}

			pauseManager := &fakePauseManager{}
			inbound := &publishReferrerInbound{}
			inbound.setReferences(recorder.Tag())
			ctx := service.ContextWith[adapter.OutboundManager](context.Background(), mustOutboundManager(t, manager))
			ctx = service.ContextWith[pause.Manager](ctx, pauseManager)
			ctx = service.ContextWith[adapter.EndpointManager](ctx, manager)
			ctx = service.ContextWith[adapter.InboundManager](ctx, &publishInboundManager{inbound: inbound})
			ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
			ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &reuseTestDNSTransportManager{})
			ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})

			reference := NewReferenceManager(ctx, log.NewNOPFactory().NewLogger("reference"), option.Options{})
			scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
			require.NoError(t, reference.Start(adapter.StartStateStarted, scope))
			t.Cleanup(func() { require.NoError(t, scope.Close()) })
			require.True(t, reference.waitApplied(5*time.Second),
				"%s: the initial pass never delivered a verdict", typeName)

			require.Equal(t, []bool{true}, recorder.recorded(),
				"%s: a referenced on-demand endpoint starts allowed to keep its tunnel", typeName)

			// State 2: the device pauses and nothing is carrying traffic -> the real endpoint is told
			// to suspend, and the call must actually reach it.
			pauseManager.DevicePause()
			require.Eventually(t, func() bool {
				verdicts := recorder.recorded()
				return len(verdicts) == 2 && verdicts[1] == false
			}, 5*time.Second, time.Millisecond,
				"%s: the pause never reached the real implementation; got %v", typeName, recorder.recorded())

			// State 3: the wake restores it.
			pauseManager.DeviceWake()
			require.Eventually(t, func() bool {
				verdicts := recorder.recorded()
				return len(verdicts) == 3 && verdicts[2] == true
			}, 5*time.Second, time.Millisecond,
				"%s: the wake never reached the real implementation; got %v", typeName, recorder.recorded())

			require.Equal(t, []bool{true, false, true}, recorder.recorded(),
				"%s: the real endpoint must receive exactly one suspend and one resume across a pause", typeName)
		})
	}
}

// TestTheRealEndpointsKeepACarryingTunnelThroughAPause is the cell R6 found missing.
//
// The case above covers three states - initial keep, idle pause suspending, wake restoring - and R6
// pointed out that the plan's THIRD state, "a tunnel that is carrying traffic keeps its transport
// across a pause", was still only proven in the shared-layer model. A model cell is not the real
// endpoint's answer, so this drives the same five real endpoints through the carrying half.
//
// The assertion is the absence of a verdict, and that is the point: `keep` does not change, so the
// manager returns early and the real `SetKeepIdleConnections` is never called again. A kind that was
// told to suspend here would appear as a second verdict - which is exactly the failure the five
// production implementations turn into a torn-down tunnel.
func TestTheRealEndpointsKeepACarryingTunnelThroughAPause(t *testing.T) {
	for typeName, built := range buildRealEndpoints(t, "real-busy") {
		typeName, built := typeName, built
		t.Run(typeName, func(t *testing.T) {
			onDemand := built.(adapter.OnDemandEndpoint)
			recorder := &recordingOnDemand{OnDemandEndpoint: onDemand}
			manager := &realEndpointManager{endpoint: recorder}

			pauseManager := &fakePauseManager{}
			inbound := &publishReferrerInbound{}
			inbound.setReferences(recorder.Tag())
			ctx := service.ContextWith[adapter.OutboundManager](context.Background(), mustOutboundManager(t, manager))
			ctx = service.ContextWith[pause.Manager](ctx, pauseManager)
			ctx = service.ContextWith[adapter.EndpointManager](ctx, manager)
			ctx = service.ContextWith[adapter.InboundManager](ctx, &publishInboundManager{inbound: inbound})
			ctx = service.ContextWith[adapter.ServiceManager](ctx, &reuseTestServiceManager{})
			ctx = service.ContextWith[adapter.DNSTransportManager](ctx, &reuseTestDNSTransportManager{})
			ctx = service.ContextWith[adapter.NetworkManager](ctx, &reuseTestNetworkManager{})

			reference := NewReferenceManager(ctx, log.NewNOPFactory().NewLogger("reference"), option.Options{})
			scope := adapter.NewScope(ctx, log.NewNOPFactory().Logger())
			require.NoError(t, reference.Start(adapter.StartStateStarted, scope))
			t.Cleanup(func() { require.NoError(t, scope.Close()) })
			require.True(t, reference.waitApplied(5*time.Second))

			// The flow marks the tunnel as carrying payload; that is what the pause must respect.
			slot := reference.onDemandActivitySlot([]adapter.Outbound{recorder})
			require.NotNil(t, slot,
				"%s: a flow through a real on-demand endpoint must resolve an activity record", typeName)

			pauseManager.DevicePause()
			require.Eventually(t, func() bool {
				_, armed := reference.recheckDeadline()
				return armed
			}, 5*time.Second, time.Millisecond,
				"%s: the pause that kept a carrying tunnel never armed the activity deadline", typeName)

			require.Equal(t, []bool{true}, recorder.recorded(),
				"%s: a carrying real endpoint must receive no suspend at all; got %v", typeName, recorder.recorded())
		})
	}
}

// The endpoint manager is passed IN rather than left nil: the reference manager reaches on-demand
// endpoints through the outbound manager's endpoint manager, so a nil one makes every endpoint look
// unreferenced and the walk suspends a tunnel it should have kept. (The shared-layer fixture passes
// it the same way; the first version of this file did not, and every cell failed with the first
// verdict already false.)
func mustOutboundManager(t *testing.T, endpoints adapter.EndpointManager) *outbound.Manager {
	t.Helper()
	return outbound.NewManager(outbound.NewRegistry(), endpoints, "")
}
