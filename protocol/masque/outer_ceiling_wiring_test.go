//go:build with_quic

package masque

// T06 / E08: the OUTER QUIC packet of a MASQUE tunnel must carry a HARD CEILING, not only a
// preferred initial size.
//
// # What was wrong
//
// The constructor already proved a lower-tunnel capacity and clamped `initial_packet_size` to it,
// but it wrote only that preference. `InitialPacketSizeCeiling` - the field the pinned quic-go
// caps path-MTU growth with - was never written, so after the handshake PMTUD could grow the outer
// packet past what the detour carries. The symptom is the worst kind: the connection is up, and
// the path then drops the larger datagrams (measured on this tree for the same root cause in
// hysteria2 and TUIC; see protocol/hysteria2/hard_ceiling_wire_test.go and
// protocol/tuic/path_ceiling_test.go).
//
// # Why these assertions are at the quic.Config
//
// The value travels MASQUE constructor -> transport/http.ClientOptions -> http3 client ->
// quic.Config -> pinned quic-go. Each link is in a different package, and every earlier version of
// this fix could have looked applied while being dropped between two of them. The pinned library's
// side - that a non-zero InitialPacketSizeCeiling caps the size quic-go sends - is the pin's own
// contract and has its own wire test (quic-go/config_ceiling_wire_test.go); what this file owns is
// that the number reaches the field the pin reads.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// fixedMTUEndpoint publishes a fixed inner IP capacity, which is what a detour must expose for the
// upper protocol to prove a number.
type fixedMTUEndpoint struct {
	adapter.Endpoint
	mtu uint32
}

func (e *fixedMTUEndpoint) PortMTU() uint32 { return e.mtu }

// detourEndpointManagerStub resolves the one endpoint a detour names. It embeds the interface so
// the methods this test does not use stay unimplemented, which fails loudly if the constructor
// starts consulting another one.
type detourEndpointManagerStub struct {
	adapter.EndpointManager
	endpoints map[string]adapter.Endpoint
}

func (m *detourEndpointManagerStub) Get(tag string) (adapter.Endpoint, bool) {
	endpoint, loaded := m.endpoints[tag]
	return endpoint, loaded
}

// detourOutboundManagerStub satisfies the detour dialer's construction-time dependency. The dialer
// resolves the detour outbound lazily, on the first Dial, and these endpoints are never started or
// dialled, so nothing is looked up here.
type detourOutboundManagerStub struct {
	adapter.OutboundManager
}

// buildDetourEndpoint runs the REAL client constructor with a detour naming a fixed-MTU tunnel.
func buildDetourEndpoint(t *testing.T, detourMTU uint32, configuredSize, configuredCeiling int) *ClientEndpoint {
	t.Helper()
	ctx := newTestRegistryContext(nil)
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &detourEndpointManagerStub{
		endpoints: map[string]adapter.Endpoint{
			"detour-tunnel": &fixedMTUEndpoint{mtu: detourMTU},
		},
	})
	ctx = service.ContextWith[adapter.OutboundManager](ctx, &detourOutboundManagerStub{})
	endpointOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{
			Server:     "masque.example",
			ServerPort: 443,
		},
		DialerOptions: option.DialerOptions{
			AbstractDialerOptions: option.AbstractDialerOptions{
				DomainResolver: &option.DomainResolveOptions{Server: "dns-bootstrap"},
			},
			Detour: "detour-tunnel",
		},
		Version: 3,
		Path:    "/",
	}
	endpointOptions.HTTP3Options.InitialPacketSize = configuredSize
	endpointOptions.HTTP3Options.InitialPacketSizeCeiling = configuredCeiling
	tlsOptions := newBootstrapTLSOptions()
	endpointOptions.TLS = &tlsOptions

	instance, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "masque-outer-ceiling", endpointOptions)
	require.NoError(t, err)
	endpoint, isClient := instance.(*ClientEndpoint)
	require.True(t, isClient, "the constructor must return a client endpoint, got %T", instance)
	return endpoint
}

// TestAProvenDetourCeilingReachesTheQUICConfig is the regression for T06/E08.
//
// A 1280-byte IPv6 tunnel leaves 1280 - 40 - 8 = 1232 bytes of QUIC payload. The endpoint must pass
// BOTH the clamped initial size and the ceiling itself, and it must turn PMTUD off: growth past a
// size the path was proven to carry is exactly the behaviour this fix removes.
func TestAProvenDetourCeilingReachesTheQUICConfig(t *testing.T) {
	endpoint := buildDetourEndpoint(t, 1280, 0, 0)

	config, isHTTP3 := endpoint.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3, "the endpoint must have built an HTTP/3 client from its options")

	require.EqualValues(t, 1232, config.InitialPacketSize,
		"the outer packet must be clamped to what the detour proves: 1280 - 40 (IPv6) - 8 (UDP)")
	require.EqualValues(t, 1232, config.InitialPacketSizeCeiling,
		"the CEILING itself must reach quic.Config; clamping only the preferred size leaves PMTUD "+
			"free to grow the packet past what the detour carries")
	require.True(t, config.DisablePathMTUDiscovery,
		"a path whose capacity is already known must not be probed for a larger one; growth is "+
			"capped by the ceiling either way, but leaving PMTUD on would probe a known path")
}

// TestTheCeilingDoesNotRaiseAnOperatorsLowerCeiling pins the precedence between the two hard
// caps: the operator may configure a stricter one, and a proven path capacity must not relax it.
func TestTheCeilingDoesNotRaiseAnOperatorsLowerCeiling(t *testing.T) {
	// The operator declared 1200 (the QUIC minimum) and the detour proves 1232.
	endpoint := buildDetourEndpoint(t, 1500, 0, 1200)

	config, isHTTP3 := endpoint.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.EqualValues(t, 1200, config.InitialPacketSizeCeiling,
		"a configured ceiling below the proven capacity is the STRICTER statement and must survive; "+
			"raising it to 1232 would silently widen the operator's own bound")
	require.EqualValues(t, 1200, config.InitialPacketSize,
		"and the preferred size must be clamped by that same ceiling")
}

// TestNoKnownPathLeavesTheCeilingAtZero is the compatibility half: a direct dial (no detour) has
// nothing proven, so no ceiling may be invented.
func TestNoKnownPathLeavesTheCeilingAtZero(t *testing.T) {
	endpoint := buildDetourEndpoint(t, 1280, 0, 0)
	// Rebuild without the detour by using the constructor that never sets one.
	ctx := newTestRegistryContext(nil)
	endpointOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "masque.example", ServerPort: 443},
		DialerOptions: option.DialerOptions{
			AbstractDialerOptions: option.AbstractDialerOptions{
				DomainResolver: &option.DomainResolveOptions{Server: "dns-bootstrap"},
			},
		},
		Version: 3,
		Path:    "/",
	}
	tlsOptions := newBootstrapTLSOptions()
	endpointOptions.TLS = &tlsOptions
	instance, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "masque-direct", endpointOptions)
	require.NoError(t, err)
	direct, isClient := instance.(*ClientEndpoint)
	require.True(t, isClient)
	require.NotSame(t, endpoint, direct)

	config, isHTTP3 := direct.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.Zero(t, config.InitialPacketSizeCeiling,
		"an unknown path has no proven capacity, so there is no ceiling to write")
	require.EqualValues(t, masque.DefaultMTU+masque.QUICPacketOverhead, config.InitialPacketSize,
		"and the direct dial keeps its previous default outer size, unchanged")
	require.False(t, config.DisablePathMTUDiscovery,
		"with no proven capacity the operator's PMTUD policy is the only one in play")
}
