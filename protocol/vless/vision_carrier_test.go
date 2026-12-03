package vless

// Vision cannot run on a carrier that is not a TLS connection, and that must be refused while the
// configuration is built rather than on the first dial.
//
// # Why construction is the right layer
//
// `flow: xtls-rprx-vision` is not a wire-format flag. sing-vmess's Vision wraps the connection it
// is given and type-asserts the TLS carrier (vless.NewVisionConn); with no TLS, or with a V2Ray
// transport stream, that assertion fails on the first connection. Before this test the product
// accepted both configurations at construction (`sing-box check` exited 0, the P2-D probe
// PD-09), so the failure surfaced as an opaque first-connection error instead of a configuration
// error.
//
// # What is deliberately still accepted
//
// flow=vision + TLS + no transport is the real path and is asserted as a positive control. An
// unknown flow is still refused by the pinned vless client with its own message; this check only
// owns the carrier requirement.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-vmess/vless"

	"github.com/stretchr/testify/require"
)

func visionOutboundOptions() option.VLESSOutboundOptions {
	return option.VLESSOutboundOptions{
		ServerOptions: option.ServerOptions{
			Server:     "127.0.0.1",
			ServerPort: 443,
		},
		UUID: "a3482e88-686a-4a58-9376-8adb0e7f38a9",
		Flow: vless.FlowVision,
	}
}

func TestVisionWithoutTLSIsRefusedAtConstruction(t *testing.T) {
	t.Parallel()

	_, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-plain", visionOutboundOptions())
	require.Error(t, err, "vision without TLS can never carry a connection and must not construct")
	require.Contains(t, err.Error(), "`flow`", "the error must name the field; got: "+err.Error())
	require.Contains(t, err.Error(), "requires `tls`",
		"the error must name the missing carrier; got: "+err.Error())
}

func TestVisionWithDisabledTLSIsRefusedAtConstruction(t *testing.T) {
	t.Parallel()

	options := visionOutboundOptions()
	options.TLS = &option.OutboundTLSOptions{Enabled: false}
	_, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-disabled-tls", options)
	require.Error(t, err, "an explicit tls block with enabled:false is still plain TCP")
	require.Contains(t, err.Error(), "`flow`")
	require.Contains(t, err.Error(), "requires `tls`")
}

func TestVisionOverATransportIsRefusedAtConstruction(t *testing.T) {
	t.Parallel()

	options := visionOutboundOptions()
	options.TLS = &option.OutboundTLSOptions{Enabled: true, Insecure: true}
	options.Transport = &option.V2RayTransportOptions{Type: "ws"}
	_, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-ws", options)
	require.Error(t, err, "a V2Ray transport stream is not the TLS connection Vision needs")
	require.Contains(t, err.Error(), "`flow`")
	require.Contains(t, err.Error(), "transport.type",
		"the error must name the conflicting field; got: "+err.Error())
}

func TestVisionWithTLSAndNoTransportConstructs(t *testing.T) {
	t.Parallel()

	options := visionOutboundOptions()
	options.TLS = &option.OutboundTLSOptions{Enabled: true, Insecure: true}
	created, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().NewLogger("vless"),
		"vision-tls", options)
	require.NoError(t, err, "Vision over TLS without a transport is the supported carrier")
	outbound, isOutbound := created.(*Outbound)
	require.True(t, isOutbound)
	require.NotNil(t, outbound.tlsConfig)
	require.Nil(t, outbound.transport)
}
