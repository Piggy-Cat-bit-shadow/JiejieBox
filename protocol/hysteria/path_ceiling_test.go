package hysteria

// The hysteria v1 path-capacity chain: a proven detour capacity must reach the outer QUIC packet.
//
// # The leak this closes
//
// hysteria2, TUIC and MASQUE all size their own QUIC packet against `dialer.DetourPathCapacity`: a
// detour is a tunnel the connection travels INSIDE, so what it proves is a hard physical capacity,
// not a preference. Hysteria v1 was the last QUIC protocol in this tree that never consulted the
// helper, so the same "server is reached through a 1280-byte tunnel" configuration worked on
// hysteria2/TUIC and produced a first flight the tunnel dropped on v1 - the handshake never
// completed, and the only symptom was "not ready".
//
// # Why the assertions are at the option set AND at quic.Config
//
// The number travels constructor -> sing-quic's ApplyQUICOptions -> quic-go. Asserting only the
// option set would pass even if the applier started ignoring the field (the v1 base builder did not
// even copy `initial_packet_size_ceiling` before this change); asserting only the config would pass
// even if the constructor stopped computing the capacity. Both halves are driven through the
// production functions - the constructor's builder and the same sing-quic applier the pinned
// hysteria v1 client calls.

import (
	"context"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// fixedMTUEndpoint publishes a fixed inner IP capacity, which is what an upper protocol needs
// before the lower tunnel is started.
type fixedMTUEndpoint struct {
	adapter.Endpoint
	mtu uint32
}

func (e *fixedMTUEndpoint) PortMTU() uint32 { return e.mtu }

// wireGuardLikeEndpoint also declares the transport framing WireGuard adds inside the inner packet.
type wireGuardLikeEndpoint struct {
	fixedMTUEndpoint
	overhead uint32
}

func (e *wireGuardLikeEndpoint) PortEncapOverhead() uint32 { return e.overhead }

type detourEndpointManagerStub struct {
	adapter.EndpointManager
	endpoints map[string]adapter.Endpoint
}

func (m *detourEndpointManagerStub) Get(tag string) (adapter.Endpoint, bool) {
	endpoint, loaded := m.endpoints[tag]
	return endpoint, loaded
}

func detourContext(endpoints map[string]adapter.Endpoint) context.Context {
	ctx := service.ContextWithDefaultRegistry(context.Background())
	return service.ContextWith[adapter.EndpointManager](ctx, &detourEndpointManagerStub{endpoints: endpoints})
}

// TestTheHysteriaPathCeilingFollowsTheDetour drives the production builder over the same detour
// shapes TUIC and hysteria2 are tested with. The family is undecided at construction, so the
// helper always takes the IPv6 header budget (40 + 8).
func TestTheHysteriaPathCeilingFollowsTheDetour(t *testing.T) {
	testCases := []struct {
		name              string
		detour            string
		endpoints         map[string]adapter.Endpoint
		configuredInitial int
		configuredCeiling int
		userDisablePMTUD  bool
		wantInitial       int
		wantCeiling       int
		wantDisablePMTUD  bool
	}{
		{
			name:              "no detour: the configured values are untouched",
			configuredInitial: 1400,
			wantInitial:       1400,
			wantDisablePMTUD:  false,
		},
		{
			name:        "no detour and nothing configured: zero keeps the library default",
			wantInitial: 0,
		},
		{
			name:      "a 1280-byte Masque tunnel supplies the preference",
			detour:    "masque-us",
			endpoints: map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}},
			// 1280 - 40 - 8 = 1232.
			wantInitial:      1232,
			wantCeiling:      1232,
			wantDisablePMTUD: true,
		},
		{
			name:              "the operator asked for more than the path carries",
			detour:            "masque-us",
			endpoints:         map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}},
			configuredInitial: 1400,
			wantInitial:       1232,
			wantCeiling:       1232,
			wantDisablePMTUD:  true,
		},
		{
			name:   "a WireGuard tunnel also costs its own transport framing",
			detour: "wg-1",
			endpoints: map[string]adapter.Endpoint{
				"wg-1": &wireGuardLikeEndpoint{fixedMTUEndpoint: fixedMTUEndpoint{mtu: 1408}, overhead: 32},
			},
			configuredInitial: 1400,
			// 1408 - 48 - 32 = 1328.
			wantInitial:      1328,
			wantCeiling:      1328,
			wantDisablePMTUD: true,
		},
		{
			name:              "the operator's lower ceiling is the stricter statement",
			detour:            "masque-us",
			endpoints:         map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}},
			configuredCeiling: 1200,
			wantInitial:       1200,
			wantCeiling:       1200,
			wantDisablePMTUD:  true,
		},
		{
			name:              "an unknown detour tag proves nothing",
			detour:            "not-configured",
			configuredInitial: 1400,
			wantInitial:       1400,
		},
		{
			name:              "the operator's ceiling now takes effect without a detour",
			configuredInitial: 1400,
			configuredCeiling: 1300,
			wantInitial:       1300,
			wantCeiling:       1300,
		},
		{
			name:              "the operator's ceiling supplies the preference without a detour",
			configuredCeiling: 1300,
			wantInitial:       1300,
			wantCeiling:       1300,
		},
		{
			name:              "the operator's PMTUD policy is honoured with no proven path",
			configuredInitial: 1400,
			userDisablePMTUD:  true,
			wantInitial:       1400,
			wantDisablePMTUD:  true,
		},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			options := option.HysteriaOutboundOptions{
				DialerOptions: option.DialerOptions{Detour: testCase.detour},
			}
			options.InitialPacketSize = testCase.configuredInitial
			options.InitialPacketSizeCeiling = testCase.configuredCeiling
			options.DisablePathMTUDiscovery = testCase.userDisablePMTUD
			quicOptions, err := buildOutboundQUICOptions(detourContext(testCase.endpoints), nil, options)
			require.NoError(t, err)
			require.Equal(t, testCase.wantInitial, quicOptions.InitialPacketSize)
			require.Equal(t, testCase.wantCeiling, quicOptions.InitialPacketSizeCeiling)
			require.Equal(t, testCase.wantDisablePMTUD, quicOptions.DisablePathMTUDiscovery)
		})
	}
}

// TestAnInvalidOperatorCeilingIsRefused pins the bound that only becomes reachable once the ceiling
// is actually applied: below QUIC's 1200-byte minimum no Initial can be sent, and quic-go raises an
// Initial below 1200 only to have this ceiling lower it again.
func TestAnInvalidOperatorCeilingIsRefused(t *testing.T) {
	_, err := buildOutboundQUICOptions(context.Background(), nil, option.HysteriaOutboundOptions{
		QUICOptions: option.QUICOptions{InitialPacketSizeCeiling: 1000},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "initial_packet_size_ceiling must be 0 (unset) or at least")
}

// TestAPathTooSmallForAQUICInitialIsRefused is the other end of the arithmetic: below QUIC's
// 1200-byte minimum there is no conforming handshake to send, so it is a construction error and not
// a clamped number. The judgement is on the PROVEN CEILING, which is the number the error names.
func TestAPathTooSmallForAQUICInitialIsRefused(t *testing.T) {
	// 1232 - 48 = 1184.
	_, err := buildOutboundQUICOptions(detourContext(map[string]adapter.Endpoint{
		"tiny": &fixedMTUEndpoint{mtu: 1232},
	}), nil, option.HysteriaOutboundOptions{
		DialerOptions: option.DialerOptions{Detour: "tiny"},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "cannot carry a standard QUIC handshake")
	require.Contains(t, err.Error(), "1184 bytes",
		"the message must name the proven ceiling it judged")
	require.NotContains(t, err.Error(), "initial_packet_size",
		"no operator value is wrong here; the path is")
}

// TestTheHysteriaPathCeilingReachesTheQUICConfig is the second link: the same applier the pinned
// hysteria v1 client calls (sing-quic/hysteria/client.go:71-81) carries both numbers into
// quic.Config, where the pinned quic-go caps path-MTU growth with them.
func TestTheHysteriaPathCeilingReachesTheQUICConfig(t *testing.T) {
	options := option.HysteriaOutboundOptions{
		DialerOptions: option.DialerOptions{Detour: "masque-us"},
	}
	quicOptions, err := buildOutboundQUICOptions(detourContext(map[string]adapter.Endpoint{
		"masque-us": &fixedMTUEndpoint{mtu: 1280},
	}), nil, options)
	require.NoError(t, err)

	quicConfig := &quic.Config{}
	qtls.ApplyQUICOptions(quicConfig, quicOptions)
	require.EqualValues(t, 1232, quicConfig.InitialPacketSize,
		"the first flight must fit the path the detour proved")
	require.EqualValues(t, 1232, quicConfig.InitialPacketSizeCeiling,
		"and the ceiling must be the same number, or path-MTU discovery could grow past it")
	require.True(t, quicConfig.DisablePathMTUDiscovery)
}

// TestThePolicyAndThePathCeilingCoexist pins the two independent Half-Box decisions on ONE option
// set: the receive windows come from the Box policy, the packet sizes from the detour, and neither
// may overwrite the other.
func TestThePolicyAndThePathCeilingCoexist(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(detourContext(map[string]adapter.Endpoint{
		"masque-us": &fixedMTUEndpoint{mtu: 1280},
	}), windows)
	quicOptions, err := buildOutboundQUICOptions(ctx, nil, option.HysteriaOutboundOptions{
		DialerOptions: option.DialerOptions{Detour: "masque-us"},
	})
	require.NoError(t, err)
	require.Equal(t, windows.InitialStream, quicOptions.InitialStreamReceiveWindow)
	require.Equal(t, windows.MaxConnection, quicOptions.MaxConnectionReceiveWindow)
	require.Equal(t, 1232, quicOptions.InitialPacketSize)
	require.Equal(t, 1232, quicOptions.InitialPacketSizeCeiling)
}
