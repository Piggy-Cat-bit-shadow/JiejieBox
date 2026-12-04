//go:build with_quic

package masque

// T06/E08's FOLLOW-UP: the ceiling must track the detour it was computed from, not a constant, and
// a configuration change must switch it rather than inherit it.
//
// The 02 lane proved one detour MTU (1280 -> 1232) and the operator-lower-ceiling precedence. What
// that leaves unproven is the two ways the number can be wrong in the field:
//
//   - the detour's inner MTU is a CONFIGURED number, so the same code must derive 1452 from 1500 and
//     1232 from 1280. A test at one MTU cannot distinguish "computed" from "coincidentally 1232";
//   - a configuration reload that points the tunnel at a DIFFERENT detour - or at one whose capacity
//     cannot be proven, such as a group - constructs a new endpoint. The new ceiling must be the new
//     detour's, and must not survive from the old one.
//
// The last case is the honest boundary of T06: with an opaque detour there is NO equivalent ceiling to
// invent. The constructor keeps its previous behaviour (configured size, operator's PMTUD policy), and
// the only available bound is the operator's own `initial_packet_size_ceiling`. That is asserted
// rather than described so it cannot silently turn into a claim.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/transport/masque"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// opaqueDetourEndpoint is a detour whose capacity is NOT a fixed, provable number: a group whose
// selected member can change, a transport that discovers its own MTU, or an endpoint that simply does
// not publish one. Embedding the interface keeps it from accidentally growing the capability.
type opaqueDetourEndpoint struct {
	adapter.Endpoint
}

// buildOuterCeilingEndpoint runs the real client constructor over the given detour namespace.
func buildOuterCeilingEndpoint(t *testing.T, detour string, endpoints map[string]adapter.Endpoint, configuredSize, configuredCeiling int) (*ClientEndpoint, error) {
	t.Helper()
	ctx := newTestRegistryContext(nil)
	ctx = service.ContextWith[adapter.EndpointManager](ctx, &detourEndpointManagerStub{endpoints: endpoints})
	ctx = service.ContextWith[adapter.OutboundManager](ctx, &detourOutboundManagerStub{})
	endpointOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{Server: "masque.example", ServerPort: 443},
		DialerOptions: option.DialerOptions{
			AbstractDialerOptions: option.AbstractDialerOptions{
				DomainResolver: &option.DomainResolveOptions{Server: "dns-bootstrap"},
			},
			Detour: detour,
		},
		Version: 3,
		Path:    "/",
	}
	endpointOptions.HTTP3Options.InitialPacketSize = configuredSize
	endpointOptions.HTTP3Options.InitialPacketSizeCeiling = configuredCeiling
	tlsOptions := newBootstrapTLSOptions()
	endpointOptions.TLS = &tlsOptions

	instance, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "masque-ceiling-tracking", endpointOptions)
	if err != nil {
		return nil, err
	}
	endpoint, isClient := instance.(*ClientEndpoint)
	require.True(t, isClient, "the constructor must return a client endpoint, got %T", instance)
	return endpoint, nil
}

// TestTheOuterCeilingTracksTheDetoursMTU drives the same constructor over several proven detour
// capacities. The unproven family is IPFamilyUnknown inside PathCapacity, which is deliberately sized
// as IPv6: the ceiling is always innerMTU - 40 (IPv6) - 8 (UDP).
func TestTheOuterCeilingTracksTheDetoursMTU(t *testing.T) {
	testCases := []struct {
		detourMTU uint32
		ceiling   int
		initial   int
	}{
		// Bigger than the tunnel needs: the default preference (1280 + 51) is kept, the ceiling
		// records what the path actually carries.
		{detourMTU: 1500, ceiling: 1452, initial: 1331},
		{detourMTU: 1400, ceiling: 1352, initial: 1331},
		// Exactly the default inner MTU: the preference is one byte over the proven capacity and
		// both fields converge on it.
		{detourMTU: 1280, ceiling: 1232, initial: 1232},
	}
	for _, testCase := range testCases {
		endpoint, err := buildOuterCeilingEndpoint(t, "detour-tunnel",
			map[string]adapter.Endpoint{"detour-tunnel": &fixedMTUEndpoint{mtu: testCase.detourMTU}},
			0, 0)
		require.NoError(t, err, "detour MTU %d", testCase.detourMTU)
		config, isHTTP3 := endpoint.httpClient.HTTP3QUICConfig()
		require.True(t, isHTTP3)
		require.EqualValues(t, testCase.ceiling, config.InitialPacketSizeCeiling,
			"detour MTU %d must yield its own ceiling", testCase.detourMTU)
		require.EqualValues(t, testCase.initial, config.InitialPacketSize,
			"detour MTU %d must yield its own clamped initial size", testCase.detourMTU)
		require.True(t, config.DisablePathMTUDiscovery)
	}
}

// TestAPathTooSmallForAQUICInitialIsRefused pins the other end of the same arithmetic: a proven
// capacity below QUIC's 1200-byte minimum is a configuration-level impossibility, so it is a
// construction error and not a silently clamped number.
func TestAPathTooSmallForAQUICInitialIsRefused(t *testing.T) {
	// 1232 - 40 - 8 = 1184, below the 1200 QUIC requires of an Initial.
	_, err := buildOuterCeilingEndpoint(t, "detour-tunnel",
		map[string]adapter.Endpoint{"detour-tunnel": &fixedMTUEndpoint{mtu: 1232}}, 0, 0)
	require.Error(t, err)
	require.Contains(t, err.Error(), "cannot carry a standard QUIC handshake")
}

// TestSwitchingTheDetourRecomputesRatherThanInherits is the reload case. A tunnel that moved from a
// 1500-byte detour to a 1280-byte one must be capped at the new capacity, and one that moved to an
// opaque detour must lose the cap entirely instead of carrying the old number forward.
func TestSwitchingTheDetourRecomputesRatherThanInherits(t *testing.T) {
	wide, err := buildOuterCeilingEndpoint(t, "detour-wide",
		map[string]adapter.Endpoint{"detour-wide": &fixedMTUEndpoint{mtu: 1500}}, 0, 0)
	require.NoError(t, err)
	wideConfig, isHTTP3 := wide.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.EqualValues(t, 1452, wideConfig.InitialPacketSizeCeiling)

	narrow, err := buildOuterCeilingEndpoint(t, "detour-narrow",
		map[string]adapter.Endpoint{"detour-narrow": &fixedMTUEndpoint{mtu: 1280}}, 0, 0)
	require.NoError(t, err)
	narrowConfig, isHTTP3 := narrow.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.EqualValues(t, 1232, narrowConfig.InitialPacketSizeCeiling,
		"the new detour's capacity must replace the old one; inheriting 1452 would send the narrower "+
			"tunnel packets it cannot carry")

	opaque, err := buildOuterCeilingEndpoint(t, "detour-group",
		map[string]adapter.Endpoint{"detour-group": &opaqueDetourEndpoint{}}, 0, 0)
	require.NoError(t, err)
	opaqueConfig, isHTTP3 := opaque.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.Zero(t, opaqueConfig.InitialPacketSizeCeiling,
		"an opaque detour proves nothing, so the previous detour's ceiling must NOT be carried over")
	require.False(t, opaqueConfig.DisablePathMTUDiscovery,
		"and the operator's PMTUD policy is the only one in play again")
	require.EqualValues(t, masque.DefaultMTU+masque.QUICPacketOverhead, opaqueConfig.InitialPacketSize,
		"the default outer preference is preserved for an unprovable detour")
}

// TestAnOpaqueDetourDependsOnTheOperatorsCeiling is the boundary made explicit: when the detour cannot
// prove a number, there is no equivalent ceiling, and the only bound is the operator's own.
func TestAnOpaqueDetourDependsOnTheOperatorsCeiling(t *testing.T) {
	endpoint, err := buildOuterCeilingEndpoint(t, "detour-group",
		map[string]adapter.Endpoint{"detour-group": &opaqueDetourEndpoint{}}, 1200, 1200)
	require.NoError(t, err)
	config, isHTTP3 := endpoint.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.EqualValues(t, 1200, config.InitialPacketSizeCeiling,
		"the operator's ceiling is the only available bound over an opaque detour and must reach "+
			"quic.Config")
	require.EqualValues(t, 1200, config.InitialPacketSize)
	require.False(t, config.DisablePathMTUDiscovery,
		"nothing proved the path, so the constructor must not override the operator's PMTUD policy")
}
