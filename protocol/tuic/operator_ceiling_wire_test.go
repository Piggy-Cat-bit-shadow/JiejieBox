package tuic

import (
	"runtime"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

// tuicTestClientConfig builds the same base quic.Config as the pinned
// sing-quic TUIC client (tuic/client.go), then applies the QUICOptions the
// production builder returns through the same qtls.ApplyQUICOptions call.
func tuicTestClientConfig(t *testing.T, quicOptions qtls.QUICOptions) *quic.Config {
	t.Helper()
	config := &quic.Config{
		DisablePathMTUDiscovery: !(runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "android" || runtime.GOOS == "darwin"),
		EnableDatagrams:         true,
		MaxIncomingUniStreams:   1 << 60,
	}
	qtls.ApplyQUICOptions(config, quicOptions)
	require.False(t, config.ChromeParrot, "the TUIC client never sets ChromeParrot")
	return config
}

// Direct TUIC used to lose the operator's initial_packet_size_ceiling entirely:
// only the detour-derived ceiling was forwarded. These rows exercise the real
// builder -> qtls.ApplyQUICOptions -> quic-go loopback first datagram path.
func TestTUICOperatorCeilingReachesTheWire(t *testing.T) {
	endpoints := map[string]adapter.Endpoint{
		"masque-us":   &fixedMTUEndpoint{mtu: 1280},
		"masque-1500": &fixedMTUEndpoint{mtu: 1500},
	}
	cases := []struct {
		name        string
		options     option.TUICOutboundOptions
		wantInitial int
		wantCeiling int
		wantSize    int
	}{
		{
			name:     "direct default keeps library default with no ceiling",
			wantSize: 1280,
		},
		{
			name: "direct operator ceiling supplies preference",
			options: option.TUICOutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "direct operator ceiling keeps lower preference",
			options: option.TUICOutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSize: 1200, InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1200,
			wantCeiling: 1232,
			wantSize:    1200,
		},
		{
			name: "direct operator ceiling clamps higher preference",
			options: option.TUICOutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "direct operator ceiling keeps higher explicit ceiling",
			options: option.TUICOutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSize: 1232, InitialPacketSizeCeiling: 1300},
			},
			wantInitial: 1232,
			wantCeiling: 1300,
			wantSize:    1232,
		},
		{
			name: "detour ceiling reaches the wire",
			options: option.TUICOutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-us"},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "detour 1500 plus stricter operator ceiling 1232",
			options: option.TUICOutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-1500"},
				QUICOptions:   option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "detour 1280 plus higher operator ceiling 1300 keeps detour 1232",
			options: option.TUICOutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-us"},
				QUICOptions:   option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1300},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			quicOptions, err := buildOutboundQUICOptions(capacityContext(endpoints), nil, testCase.options)
			require.NoError(t, err)
			require.Equal(t, testCase.wantInitial, quicOptions.InitialPacketSize)
			require.Equal(t, testCase.wantCeiling, quicOptions.InitialPacketSizeCeiling)

			config := tuicTestClientConfig(t, quicOptions)
			require.EqualValues(t, testCase.wantInitial, config.InitialPacketSize)
			require.EqualValues(t, testCase.wantCeiling, config.InitialPacketSizeCeiling)

			measured := measureTUICConfigFirstDatagram(t, config)
			require.Equal(t, testCase.wantSize, measured,
				"first datagram from the production QUICOptions -> Apply -> quic-go wire path")
		})
	}
}
