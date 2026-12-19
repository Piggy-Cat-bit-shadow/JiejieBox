package hysteria2

import (
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"
	"github.com/sagernet/sing-quic/hysteria"

	"github.com/stretchr/testify/require"
)

// hysteria2TestClientConfig builds the same base quic.Config as the pinned
// sing-quic hysteria2 client (hysteria2/client.go), then applies the real
// QUICOptions produced by this outbound's builder through the same
// qtls.ApplyQUICOptions call the client makes.
func hysteria2TestClientConfig(t *testing.T, chromeParrot bool, quicOptions qtls.QUICOptions) *quic.Config {
	t.Helper()
	config := &quic.Config{
		DisablePathMTUDiscovery:        !(runtime.GOOS == "windows" || runtime.GOOS == "linux" || runtime.GOOS == "android" || runtime.GOOS == "darwin"),
		EnableDatagrams:                true,
		InitialStreamReceiveWindow:     hysteria.DefaultStreamReceiveWindow,
		MaxStreamReceiveWindow:         hysteria.DefaultStreamReceiveWindow,
		InitialConnectionReceiveWindow: hysteria.DefaultConnReceiveWindow,
		MaxConnectionReceiveWindow:     hysteria.DefaultConnReceiveWindow,
		MaxIdleTimeout:                 hysteria.DefaultMaxIdleTimeout,
		KeepAlivePeriod:                hysteria.DefaultKeepAlivePeriod,
		ChromeParrot:                   chromeParrot,
		HandshakeIdleTimeout:           500 * time.Millisecond,
	}
	qtls.ApplyQUICOptions(config, quicOptions)
	return config
}

// The direct path is where the operator ceiling used to be dropped: the
// outbound forwarded only the detour-derived ceiling, which is zero when there
// is no detour. These rows drive the production builder, then the real
// ApplyQUICOptions pass, then a loopback UDP first datagram. With ChromeParrot
// on (hysteria2's default), the fingerprint would otherwise pin 1250.
func TestHysteria2OperatorCeilingReachesTheWire(t *testing.T) {
	endpoints := map[string]adapter.Endpoint{
		"masque-us":   &fixedMTUEndpoint{mtu: 1280},
		"masque-1500": &fixedMTUEndpoint{mtu: 1500},
	}
	cases := []struct {
		name         string
		options      option.Hysteria2OutboundOptions
		chromeParrot bool
		wantInitial  int
		wantCeiling  int
		wantSize     int
	}{
		{
			name:         "direct default keeps ChromeParrot 1250 with no ceiling",
			chromeParrot: true,
			wantSize:     chromeParrotInitialPacketSize,
		},
		{
			name: "direct operator ceiling 1232 beats ChromeParrot 1250",
			options: option.Hysteria2OutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSizeCeiling: 1232},
			},
			chromeParrot: true,
			wantInitial:  1232,
			wantCeiling:  1232,
			wantSize:     1232,
		},
		{
			name: "direct operator ceiling 1232 with ChromeParrot off",
			options: option.Hysteria2OutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "direct lower preference stays below the operator ceiling",
			options: option.Hysteria2OutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSize: 1200, InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1200,
			wantCeiling: 1232,
			wantSize:    1200,
		},
		{
			name: "direct higher preference is clamped to operator ceiling",
			options: option.Hysteria2OutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "direct ChromeParrot 1250 below a higher operator ceiling stays 1250",
			options: option.Hysteria2OutboundOptions{
				QUICOptions: option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1300},
			},
			chromeParrot: true,
			wantInitial:  1300,
			wantCeiling:  1300,
			wantSize:     1250,
		},
		{
			name: "detour ceiling 1232 reaches the wire",
			options: option.Hysteria2OutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-us"},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "detour 1500 plus stricter operator ceiling 1232",
			options: option.Hysteria2OutboundOptions{
				DialerOptions: option.DialerOptions{Detour: "masque-1500"},
				QUICOptions:   option.QUICOptions{InitialPacketSize: 1400, InitialPacketSizeCeiling: 1232},
			},
			wantInitial: 1232,
			wantCeiling: 1232,
			wantSize:    1232,
		},
		{
			name: "detour 1280 plus higher operator ceiling 1300 keeps detour 1232",
			options: option.Hysteria2OutboundOptions{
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

			config := hysteria2TestClientConfig(t, testCase.chromeParrot, quicOptions)
			require.EqualValues(t, testCase.wantInitial, config.InitialPacketSize)
			require.EqualValues(t, testCase.wantCeiling, config.InitialPacketSizeCeiling)

			observation := measureFirstDatagram(t, measureRequest{
				chromeParrot:                testCase.chromeParrot,
				configuredInitialPacketSize: testCase.options.InitialPacketSize,
				hardCeiling:                 testCase.wantCeiling,
				disablePMTUD:                testCase.options.DisablePathMTUDiscovery,
				quicConfig:                  config,
			})
			require.Equal(t, testCase.wantSize, observation.size,
				"first datagram from the production QUICOptions -> Apply -> quic-go wire path")
		})
	}
}
