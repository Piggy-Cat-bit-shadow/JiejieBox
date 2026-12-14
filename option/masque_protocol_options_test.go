package option_test

import (
	"context"
	stdjson "encoding/json"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/common/json/badoption"

	"github.com/stretchr/testify/require"
)

// TestMASQUEClientProtocolOptionsRoundTrip pins the JSON names and value shapes of the
// options that select the CONNECT protocol, the HTTP/2 CONNECT form, whether DATAGRAM
// capsules carry a Context ID, and the static local addresses. All four are configuration
// surface, so a decoder accepting one spelling and an encoder writing another (or losing
// an explicit false) would silently change the tunnel's wire format on the next write.
func TestMASQUEClientProtocolOptionsRoundTrip(t *testing.T) {
	t.Parallel()

	includeContextID := false
	original := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{
			Server:     "masque.example.com",
			ServerPort: 443,
		},
		Protocol:                "example-ip",
		Path:                    "/vpn",
		Version:                 2,
		DisableVersionFallback:  true,
		HTTP2ConnectMode:        "plain",
		CapsuleIncludeContextID: &includeContextID,
		Address: badoption.Listable[netip.Prefix]{
			netip.MustParsePrefix("10.8.0.2/32"),
			netip.MustParsePrefix("2001:db8::2/128"),
		},
		AdvertiseRoutes: []netip.Prefix{netip.MustParsePrefix("10.9.0.0/24")},
	}

	content, err := singjson.MarshalContext(context.Background(), original)
	require.NoError(t, err)

	var document map[string]any
	require.NoError(t, stdjson.Unmarshal(content, &document))
	require.Equal(t, "example-ip", document["protocol"])
	require.Equal(t, "plain", document["http2_connect_mode"])
	require.Contains(t, document, "capsule_include_context_id",
		"an explicit false must be written, or the server-facing default would differ after a rewrite")
	require.Equal(t, false, document["capsule_include_context_id"])
	require.Contains(t, document, "address")

	var decoded option.MASQUEClientEndpointOptions
	require.NoError(t, singjson.UnmarshalContext(context.Background(), content, &decoded))
	require.Equal(t, original.Protocol, decoded.Protocol)
	require.Equal(t, original.Path, decoded.Path)
	require.Equal(t, original.HTTP2ConnectMode, decoded.HTTP2ConnectMode)
	require.NotNil(t, decoded.CapsuleIncludeContextID)
	require.False(t, *decoded.CapsuleIncludeContextID)
	require.Equal(t, original.Address, decoded.Address)
	require.Equal(t, original.AdvertiseRoutes, decoded.AdvertiseRoutes)

	// An omitted pointer means "enabled" and must stay distinguishable from an explicit
	// false. Both spellings therefore have to survive a round trip.
	var defaulted option.MASQUEClientEndpointOptions
	require.NoError(t, singjson.UnmarshalContext(context.Background(),
		[]byte(`{"server":"masque.example.com","server_port":443}`), &defaulted))
	require.Nil(t, defaulted.CapsuleIncludeContextID)
	require.Empty(t, defaulted.Protocol)
	require.Empty(t, defaulted.HTTP2ConnectMode)
	require.Empty(t, defaulted.Address)

	includeContextID = true
	enabled := option.MASQUEClientEndpointOptions{
		CapsuleIncludeContextID: &includeContextID,
		HTTP2ConnectMode:        "extended",
		Address:                 badoption.Listable[netip.Prefix]{netip.MustParsePrefix("10.8.0.2/32")},
	}
	content, err = singjson.MarshalContext(context.Background(), enabled)
	require.NoError(t, err)
	var enabledDecoded option.MASQUEClientEndpointOptions
	require.NoError(t, singjson.UnmarshalContext(context.Background(), content, &enabledDecoded))
	require.NotNil(t, enabledDecoded.CapsuleIncludeContextID)
	require.True(t, *enabledDecoded.CapsuleIncludeContextID)
	require.Equal(t, "extended", enabledDecoded.HTTP2ConnectMode)
	require.Equal(t, enabled.Address, enabledDecoded.Address)
}
