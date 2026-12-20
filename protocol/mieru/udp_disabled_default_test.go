package mieru

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

func TestUDPTransportRequiresExplicitInsecureOptIn(t *testing.T) {
	for _, transport := range []string{"udp", "both", "UDP", "BOTH"} {
		outbound := validOutboundOptions()
		outbound.AllowInsecureLegacyUDP = false
		outbound.Transport = transport
		_, err := buildClientConfig(outbound, nil, nil, nil)
		require.Error(t, err, "outbound transport %q", transport)
		require.True(t, strings.Contains(err.Error(), "allow_insecure_legacy_udp"), "error = %v", err)

		inbound := validInboundOptions()
		inbound.AllowInsecureLegacyUDP = false
		inbound.Transport = transport
		_, err = buildServerConfig(inbound)
		require.Error(t, err, "inbound transport %q", transport)
		require.True(t, strings.Contains(err.Error(), "allow_insecure_legacy_udp"), "error = %v", err)
	}
}

func TestUDPTransportExplicitInsecureOptInRestoresConfig(t *testing.T) {
	outbound := validOutboundOptions()
	outbound.Transport = "udp"
	// validOutboundOptions opts in for existing compatibility tests; clear it
	// first so this test exercises the explicit switch rather than the helper.
	outbound.AllowInsecureLegacyUDP = false
	_, err := buildClientConfig(outbound, nil, nil, nil)
	require.Error(t, err)
	outbound.AllowInsecureLegacyUDP = true
	clientConfig, err := buildClientConfig(outbound, nil, nil, nil)
	require.NoError(t, err)
	require.True(t, clientConfig.AllowInsecureLegacyPacketNonce)

	inbound := validInboundOptions()
	inbound.Transport = "udp"
	inbound.AllowInsecureLegacyUDP = false
	_, err = buildServerConfig(inbound)
	require.Error(t, err)
	require.Contains(t, err.Error(), "allow_insecure_legacy_udp")
	inbound.AllowInsecureLegacyUDP = true
	serverConfig, err := buildServerConfig(inbound)
	require.NoError(t, err)
	require.True(t, serverConfig.AllowInsecureLegacyPacketNonce)
}

func TestFallbackUDPRejectedUnlessExplicitlyOptedIn(t *testing.T) {
	primary := validOutboundOptions()
	primary.AllowInsecureLegacyUDP = false
	primary.Transport = "tcp"
	primary.Fallback = &option.MieruFallbackOptions{Enabled: true, Transport: "udp"}
	_, err := NewOutbound(context.Background(), nil, nopLogger(), "mieru-out", primary)
	require.Error(t, err)
	require.Contains(t, err.Error(), "allow_insecure_legacy_udp")

	primary.Fallback.Transport = "tcp"
	primary.Transport = "udp"
	_, err = NewOutbound(context.Background(), nil, nopLogger(), "mieru-out", primary)
	require.Error(t, err)
	require.Contains(t, err.Error(), "allow_insecure_legacy_udp")
}

func TestInboundUDPRejectedBeforeListenerCreation(t *testing.T) {
	inbound := validInboundOptions()
	inbound.AllowInsecureLegacyUDP = false
	inbound.Transport = "udp"
	_, err := NewInbound(context.Background(), nil, nopLogger(), "mieru-in", inbound)
	require.Error(t, err)
	require.Contains(t, err.Error(), "allow_insecure_legacy_udp")
}

func TestLegacyUDPOptionRequiresExplicitJSONOptIn(t *testing.T) {
	var outbound option.MieruOutboundOptions
	require.NoError(t, json.Unmarshal([]byte(`{"server":"127.0.0.1","server_port":8000,"username":"alice","password":"pw","transport":"udp"}`), &outbound))
	require.False(t, outbound.AllowInsecureLegacyUDP)
	_, err := NewOutbound(context.Background(), nil, nopLogger(), "mieru-out", outbound)
	require.Error(t, err)
	require.Contains(t, err.Error(), "allow_insecure_legacy_udp")

	var inbound option.MieruInboundOptions
	require.NoError(t, json.Unmarshal([]byte(`{"listen_port":8000,"users":[{"name":"alice","password":"pw"}],"transport":"udp"}`), &inbound))
	require.False(t, inbound.AllowInsecureLegacyUDP)
	_, err = NewInbound(context.Background(), nil, nopLogger(), "mieru-in", inbound)
	require.Error(t, err)
	require.Contains(t, err.Error(), "allow_insecure_legacy_udp")

	require.NoError(t, json.Unmarshal([]byte(`{"server":"127.0.0.1","server_port":8000,"username":"alice","password":"pw","transport":"udp","allow_insecure_legacy_udp":true}`), &outbound))
	require.True(t, outbound.AllowInsecureLegacyUDP)
}
