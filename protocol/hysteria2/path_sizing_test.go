package hysteria2

import (
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

// The two sizing facts a hysteria2 connection is given, enumerated rather than sampled.
//
// This test exists because the wire harness CANNOT see the difference. A direct dial with the
// operator's own `disable_path_mtu_discovery` and a direct dial without it produce the same first
// datagram when no ceiling is set - the fingerprint size wins in both - so a change that silently
// swallowed the flag again would leave every datagram assertion green. It was measured that way:
// the mutation `DisablePathMTUDiscovery: hasCeiling` (the old behaviour, which drops the operator's
// setting) passed the entire wire matrix and every other test in this package.
//
// So the assertion is made where the decision is made, on the real function the outbound calls,
// and it is made one field at a time: a change that starts deriving either fact from the other
// fails here even when the derived value suits the configuration under test.

func TestTheCeilingAndThePMTUDPolicyStayIndependent(t *testing.T) {
	cases := []struct {
		name             string
		options          option.Hysteria2OutboundOptions
		endpoints        map[string]adapter.Endpoint
		wantCeiling      int
		wantDisablePMTUD bool
		why              string
	}{
		{
			name: "a direct dial, nothing set",
			// The compatibility promise: no detour, no policy, so nothing changes and quic-go keeps
			// its own defaults for both fields.
			why: "an unknown path with no policy must leave both fields at quic-go's defaults",
		},
		{
			name: "a direct dial where the operator turned PMTUD off",
			// THE DETECTOR for this half of the round. Under the old design this combination WAS the
			// ceiling signal, and it was also swallowed: the operator asked for PMTUD off and got it
			// back on, while their configured size was read as a proven capacity.
			options: option.Hysteria2OutboundOptions{
				QUICOptions: option.QUICOptions{DisablePathMTUDiscovery: true, InitialPacketSize: 1232},
			},
			wantDisablePMTUD: true,
			why:              "a policy is not a measurement: it must turn PMTUD off and must NOT invent a ceiling",
		},
		{
			name: "a proven ceiling, no policy",
			options: option.Hysteria2OutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-us"},
			},
			endpoints:        map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}},
			wantCeiling:      1232,
			wantDisablePMTUD: true,
			why: "the ceiling is forwarded as a ceiling, and it turns PMTUD off because growth past a " +
				"proven capacity is unsafe (measured 1232 -> 1438 with PMTUD on)",
		},
		{
			name: "both, which is what a proven ceiling's caller sends",
			options: option.Hysteria2OutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-us"},
				QUICOptions:   option.QUICOptions{DisablePathMTUDiscovery: true},
			},
			endpoints:        map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}},
			wantCeiling:      1232,
			wantDisablePMTUD: true,
			why:              "the two reasons coincide here, and neither may cancel or overwrite the other",
		},
	}

	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			quicOptions, err := buildOutboundQUICOptions(capacityContext(testCase.endpoints), nil, testCase.options)
			require.NoError(t, err)
			require.Equal(t, testCase.wantCeiling, quicOptions.InitialPacketSizeCeiling, "%s", testCase.why)
			require.Equal(t, testCase.wantDisablePMTUD, quicOptions.DisablePathMTUDiscovery, "%s", testCase.why)
		})
	}
}

// TestTheSizingReachesQuicConfigThroughThePassThroughLayer closes the last gap between the decision
// above and the library: it feeds the sizing through the SAME call the hysteria2 client uses
// (qtls.ApplyQUICOptions) and reads quic-go's config back.
//
// Without this, the two halves could each be right and still not meet: the outbound could decide
// correctly and the pass-through layer could drop a field, which is exactly the shape of the defect
// being fixed - the ceiling used to be expressed as a side effect of a boolean, and nothing checked
// that the boolean arrived as anything but a boolean.
func TestTheSizingReachesQuicConfigThroughThePassThroughLayer(t *testing.T) {
	cases := []struct {
		name             string
		options          option.Hysteria2OutboundOptions
		endpoints        map[string]adapter.Endpoint
		userDisablePMTUD bool
		hasCeiling       bool
	}{
		{name: "direct, nothing set"},
		{name: "direct, operator policy", options: option.Hysteria2OutboundOptions{
			QUICOptions: option.QUICOptions{DisablePathMTUDiscovery: true},
		}, userDisablePMTUD: true},
		{name: "ceiling", options: option.Hysteria2OutboundOptions{
			DialerOptions: option.DialerOptions{Detour: "masque-us"},
		}, endpoints: map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}}, hasCeiling: true},
		{name: "ceiling and policy", options: option.Hysteria2OutboundOptions{
			DialerOptions: option.DialerOptions{Detour: "masque-us"},
			QUICOptions:   option.QUICOptions{DisablePathMTUDiscovery: true},
		}, endpoints: map[string]adapter.Endpoint{"masque-us": &fixedMTUEndpoint{mtu: 1280}}, userDisablePMTUD: true, hasCeiling: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			quicOptions, err := buildOutboundQUICOptions(capacityContext(testCase.endpoints), nil, testCase.options)
			require.NoError(t, err)
			wantDisablePMTUD := testCase.userDisablePMTUD || testCase.hasCeiling
			require.Equal(t, wantDisablePMTUD, quicOptions.DisablePathMTUDiscovery)

			// The same call the hysteria2 client makes: a Config plus the options, applied.
			config := &quic.Config{}
			qtls.ApplyQUICOptions(config, quicOptions)

			require.Equal(t, quicOptions.InitialPacketSizeCeiling, int(config.InitialPacketSizeCeiling),
				"the ceiling the outbound decided must be the ceiling quic-go receives")
			require.Equal(t, wantDisablePMTUD, config.DisablePathMTUDiscovery,
				"and the PMTUD policy it decided must be the policy quic-go receives")
			if testCase.hasCeiling {
				require.Equal(t, 1232, int(config.InitialPacketSizeCeiling))
			}
		})
	}
}
