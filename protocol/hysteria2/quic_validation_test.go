package hysteria2

import (
	"context"
	"encoding/json"
	"net"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	qtls "github.com/sagernet/sing-quic"

	"github.com/stretchr/testify/require"
)

type hysteria2QUICBoundCase struct {
	name      string
	literal   string
	wantField string
}

func hysteria2UnrepresentableQUICBounds() []hysteria2QUICBoundCase {
	return []hysteria2QUICBoundCase{
		{"ceiling wraps to zero", `{"initial_packet_size_ceiling": 65536}`, "initial_packet_size_ceiling"},
		{"ceiling below QUIC minimum", `{"initial_packet_size_ceiling": 1199}`, "initial_packet_size_ceiling"},
		{"negative ceiling is not ignored", `{"initial_packet_size_ceiling": -1}`, "initial_packet_size_ceiling"},
		{"initial wraps to zero", `{"initial_packet_size": 65536}`, "initial_packet_size"},
		{"initial below QUIC minimum", `{"initial_packet_size": 1199}`, "initial_packet_size"},
		{"negative initial is not ignored", `{"initial_packet_size": -1}`, "initial_packet_size"},
		{"negative idle timeout", `{"idle_timeout": "-1s"}`, "idle_timeout"},
		{"negative keep-alive", `{"keep_alive_period": "-1s"}`, "keep_alive_period"},
		{"negative stream limit", `{"max_concurrent_streams": -1}`, "max_concurrent_streams"},
		{"receive window that would be clamped", `{"stream_receive_window": "3G"}`, "stream_receive_window"},
	}
}

func decodeHysteria2OutboundOptions(t *testing.T, literal string) option.Hysteria2OutboundOptions {
	t.Helper()
	var options option.Hysteria2OutboundOptions
	require.NoError(t, json.Unmarshal([]byte(literal), &options))
	return options
}

func decodeHysteria2InboundOptions(t *testing.T, literal string) option.Hysteria2InboundOptions {
	t.Helper()
	var options option.Hysteria2InboundOptions
	require.NoError(t, json.Unmarshal([]byte(literal), &options))
	return options
}

func TestHysteria2OutboundRejectsUnrepresentableQUICBounds(t *testing.T) {
	for _, testCase := range hysteria2UnrepresentableQUICBounds() {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := buildOutboundQUICOptions(context.Background(), nil,
				decodeHysteria2OutboundOptions(t, testCase.literal))
			require.Error(t, err)
			require.Contains(t, err.Error(), testCase.wantField)
		})
	}
}

func TestHysteria2InboundRejectsUnrepresentableQUICBounds(t *testing.T) {
	for _, testCase := range hysteria2UnrepresentableQUICBounds() {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := buildInboundQUICOptions(decodeHysteria2InboundOptions(t, testCase.literal))
			require.Error(t, err)
			require.Contains(t, err.Error(), testCase.wantField)
		})
	}
}

func TestHysteria2ConstructorsAcceptRepresentableQUICBounds(t *testing.T) {
	literal := `{
		"initial_packet_size": 1400,
		"initial_packet_size_ceiling": 1452,
		"stream_receive_window": "1M",
		"connection_receive_window": "2M",
		"max_concurrent_streams": 256,
		"idle_timeout": "30s",
		"keep_alive_period": "10s"
	}`
	outboundOptions := decodeHysteria2OutboundOptions(t, literal)
	outboundQUICOptions, err := buildOutboundQUICOptions(context.Background(), nil, outboundOptions)
	require.NoError(t, err)
	require.Equal(t, 1400, outboundQUICOptions.InitialPacketSize)
	require.Equal(t, 1452, outboundQUICOptions.InitialPacketSizeCeiling)
	require.EqualValues(t, 1024*1024, outboundQUICOptions.StreamReceiveWindow)
	require.EqualValues(t, 2*1024*1024, outboundQUICOptions.ConnectionReceiveWindow)
	require.Equal(t, 256, outboundQUICOptions.MaxConcurrentStreams)

	inboundOptions := decodeHysteria2InboundOptions(t, literal)
	inboundQUICOptions, err := buildInboundQUICOptions(inboundOptions)
	require.NoError(t, err)
	require.Equal(t, 1400, inboundQUICOptions.InitialPacketSize)
	require.Equal(t, 1452, inboundQUICOptions.InitialPacketSizeCeiling)
	require.EqualValues(t, 1024*1024, inboundQUICOptions.StreamReceiveWindow)
	require.Equal(t, 256, inboundQUICOptions.MaxConcurrentStreams)
}

func TestHysteria2ConstructorsAcceptExactPacketSizeBoundaries(t *testing.T) {
	for _, size := range []int{0, 1200, 65535} {
		options := option.QUICOptions{InitialPacketSize: size, InitialPacketSizeCeiling: size}
		outboundQUICOptions, err := buildOutboundQUICOptions(context.Background(), nil,
			option.Hysteria2OutboundOptions{QUICOptions: options})
		require.NoError(t, err, "outbound size %d", size)
		require.Equal(t, size, outboundQUICOptions.InitialPacketSize)
		require.Equal(t, size, outboundQUICOptions.InitialPacketSizeCeiling)

		inboundQUICOptions, err := buildInboundQUICOptions(option.Hysteria2InboundOptions{QUICOptions: options})
		require.NoError(t, err, "inbound size %d", size)
		require.Equal(t, size, inboundQUICOptions.InitialPacketSize)
		require.Equal(t, size, inboundQUICOptions.InitialPacketSizeCeiling)
	}
}

// The production NewOutbound entry point must reject the same unrepresentable
// values: validating only the named builder would not prove that the outbound
// calls it before creating a client.
func TestHysteria2NewOutboundRejectsInvalidQUICOptions(t *testing.T) {
	cases := []struct {
		name      string
		options   option.QUICOptions
		wantField string
	}{
		{"initial wraps at 65536", option.QUICOptions{InitialPacketSize: 65536}, "initial_packet_size"},
		{"ceiling below QUIC minimum", option.QUICOptions{InitialPacketSizeCeiling: 1199}, "initial_packet_size_ceiling"},
		{"ceiling wraps at 65536", option.QUICOptions{InitialPacketSizeCeiling: 65536}, "initial_packet_size_ceiling"},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			_, err := NewOutbound(context.Background(), nil,
				log.NewNOPFactory().NewLogger("hysteria2-quic-validation"),
				"hysteria2-quic-validation", option.Hysteria2OutboundOptions{
					ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
					Password:      "password",
					QUICOptions:   testCase.options,
					OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
						TLS: &option.OutboundTLSOptions{
							Enabled:    true,
							ServerName: "localhost",
							Insecure:   true,
						},
					},
				})
			require.Error(t, err)
			require.Contains(t, err.Error(), testCase.wantField)
		})
	}
}

func TestHysteria2NewOutboundAcceptsBoundaryQUICOptions(t *testing.T) {
	created, err := NewOutbound(context.Background(), nil,
		log.NewNOPFactory().NewLogger("hysteria2-quic-validation"),
		"hysteria2-quic-validation", option.Hysteria2OutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: 443},
			Password:      "password",
			QUICOptions: option.QUICOptions{
				InitialPacketSize:        1200,
				InitialPacketSizeCeiling: 1200,
			},
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{
					Enabled:    true,
					ServerName: "localhost",
					Insecure:   true,
				},
			},
		})
	require.NoError(t, err)
	outbound, ok := created.(*Outbound)
	require.True(t, ok)
	t.Cleanup(func() { _ = outbound.client.CloseWithError(net.ErrClosed) })
}

func TestHysteria2OutboundSizingMergesOperatorCeilingAndDetour(t *testing.T) {
	endpoints := map[string]adapter.Endpoint{
		"masque-us":   &fixedMTUEndpoint{mtu: 1280},
		"masque-1500": &fixedMTUEndpoint{mtu: 1500},
	}
	cases := []struct {
		name         string
		detour       string
		initial      int
		ceiling      int
		disablePMTUD bool
		wantInitial  int
		wantCeiling  int
		wantPMTUD    bool
	}{
		{name: "direct zero keeps library defaults", wantInitial: 0, wantCeiling: 0},
		{name: "direct preference only", initial: 1400, wantInitial: 1400},
		{name: "direct operator ceiling supplies preference", ceiling: 1232, wantInitial: 1232, wantCeiling: 1232},
		{name: "direct operator ceiling keeps lower preference", initial: 1200, ceiling: 1232, wantInitial: 1200, wantCeiling: 1232},
		{name: "direct operator ceiling clamps higher preference", initial: 1400, ceiling: 1232, wantInitial: 1232, wantCeiling: 1232},
		{name: "direct operator ceiling keeps higher explicit ceiling", initial: 1232, ceiling: 1300, wantInitial: 1232, wantCeiling: 1300},
		{name: "direct PMTUD policy is kept without a ceiling", initial: 1400, disablePMTUD: true, wantInitial: 1400, wantPMTUD: true},
		{name: "direct operator ceiling and PMTUD policy coexist", initial: 1400, ceiling: 1232, disablePMTUD: true, wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
		{name: "detour ceiling supplies preference", detour: "masque-us", wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
		{name: "detour ceiling clamps preference", detour: "masque-us", initial: 1400, wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
		{name: "detour keeps a lower preference", detour: "masque-1500", initial: 1200, wantInitial: 1200, wantCeiling: 1452, wantPMTUD: true},
		{name: "operator ceiling is stricter than detour", detour: "masque-1500", initial: 1400, ceiling: 1232, wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
		{name: "detour ceiling is stricter than operator", detour: "masque-us", initial: 1400, ceiling: 1300, wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
		{name: "operator ceiling never relaxes detour", detour: "masque-us", ceiling: 1400, wantInitial: 1232, wantCeiling: 1232, wantPMTUD: true},
		{name: "operator ceiling and preference with user PMTUD policy", detour: "masque-1500", initial: 1452, ceiling: 1300, disablePMTUD: true, wantInitial: 1300, wantCeiling: 1300, wantPMTUD: true},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			options := option.Hysteria2OutboundOptions{
				DialerOptions: option.DialerOptions{Detour: testCase.detour},
				QUICOptions: option.QUICOptions{
					InitialPacketSize:        testCase.initial,
					InitialPacketSizeCeiling: testCase.ceiling,
					DisablePathMTUDiscovery:  testCase.disablePMTUD,
				},
			}
			quicOptions, err := buildOutboundQUICOptions(capacityContext(endpoints), nil, options)
			require.NoError(t, err)
			require.Equal(t, testCase.wantInitial, quicOptions.InitialPacketSize)
			require.Equal(t, testCase.wantCeiling, quicOptions.InitialPacketSizeCeiling)
			require.Equal(t, testCase.wantPMTUD, quicOptions.DisablePathMTUDiscovery)

			config := &quic.Config{}
			qtls.ApplyQUICOptions(config, quicOptions)
			require.EqualValues(t, testCase.wantInitial, config.InitialPacketSize)
			require.EqualValues(t, testCase.wantCeiling, config.InitialPacketSizeCeiling)
			require.Equal(t, testCase.wantPMTUD, config.DisablePathMTUDiscovery)
		})
	}
}

func TestHysteria2OutboundRejectsTinyProvenPathEvenWithOperatorCeiling(t *testing.T) {
	_, err := buildOutboundQUICOptions(capacityContext(map[string]adapter.Endpoint{
		"tiny": &fixedMTUEndpoint{mtu: 1240},
	}), nil, option.Hysteria2OutboundOptions{
		DialerOptions: option.DialerOptions{Detour: "tiny"},
		QUICOptions:   option.QUICOptions{InitialPacketSizeCeiling: 1232},
	})
	require.Error(t, err)
	require.Contains(t, err.Error(), "lower tunnel")
	require.Contains(t, err.Error(), "1192")
}
