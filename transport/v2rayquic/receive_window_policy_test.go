//go:build with_quic

package v2rayquic

// M05, the V2Ray QUIC transport's half.
//
// This transport builds its own quic.Config (it does not go through sing-quic's option applier), so
// it was one of the construction points that kept the library's 8 MiB / 20 MiB receive windows while
// hysteria2 honoured the Box's policy. Every stream of a `transport.type=quic` outbound shares this
// one connection, which is exactly the shape a connection-wide footprint budget has to cover.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/common/tls"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func buildPolicyClient(t *testing.T, ctx context.Context) *Client {
	t.Helper()
	logger := log.NewNOPFactory().NewLogger("v2rayquic-receive-windows")
	tlsConfig, err := tls.NewClient(context.Background(), logger, "localhost", option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "localhost",
		Insecure:   true,
	})
	require.NoError(t, err)
	transport, err := NewClient(ctx, unusedDialer{}, M.ParseSocksaddrHostPort("localhost", 443), option.V2RayQUICOptions{}, tlsConfig)
	require.NoError(t, err)
	client, isClient := transport.(*Client)
	require.True(t, isClient, "NewClient must build the package client, got %T", transport)
	t.Cleanup(func() { _ = client.Close() })
	return client
}

// TestTheV2RayQUICTransportReadsTheBoxReceiveWindowPolicy is the M05 regression for this transport.
func TestTheV2RayQUICTransportReadsTheBoxReceiveWindowPolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	client := buildPolicyClient(t, quicpolicy.NewContext(context.Background(), windows))

	require.Equal(t, windows.InitialStream, client.quicConfig.InitialStreamReceiveWindow)
	require.Equal(t, windows.MaxStream, client.quicConfig.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, client.quicConfig.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxConnection, client.quicConfig.MaxConnectionReceiveWindow)
}

// TestTheV2RayQUICTransportKeepsItsOwnPMTUDDefaultWithAPolicy makes sure applying the policy did
// not turn into a second configuration surface: the transport's own platform-dependent PMTUD choice
// stays the one it always made.
func TestTheV2RayQUICTransportKeepsItsOwnPMTUDDefaultWithAPolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	client := buildPolicyClient(t, quicpolicy.NewContext(context.Background(), windows))
	require.Equal(t, !C.IsLinux && !C.IsWindows, client.quicConfig.DisablePathMTUDiscovery,
		"the receive-window policy is about flow-control credit, not about the transport's PMTUD "+
			"policy; this field must keep its previous value")
}

// TestTheV2RayQUICTransportKeepsTheLibraryWindowsWithNoPolicy is the compatibility half.
func TestTheV2RayQUICTransportKeepsTheLibraryWindowsWithNoPolicy(t *testing.T) {
	client := buildPolicyClient(t, context.Background())
	require.Zero(t, client.quicConfig.InitialStreamReceiveWindow)
	require.Zero(t, client.quicConfig.MaxStreamReceiveWindow)
	require.Zero(t, client.quicConfig.InitialConnectionReceiveWindow)
	require.Zero(t, client.quicConfig.MaxConnectionReceiveWindow)
}
