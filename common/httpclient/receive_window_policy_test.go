//go:build with_quic

package httpclient

// M05: the Box's QUIC receive-window policy must reach the HTTP/3 transport this package builds.
//
// # The gap
//
// box_quicwindow.go installs the policy into the construction context, and hysteria2 was the only
// consumer that read it. The http outbound, DoH-over-H3 and every common/httpclient user kept the
// library defaults (8 MiB stream / 20 MiB connection), so on the one platform with an enforced
// footprint the policy bounded one protocol and left the rest at full size. This file pins the
// consumer: the config is built by NewQUICConfigWithWindows, and NewTransport must pass the policy
// it read from its context into it.

import (
	"context"
	"testing"

	"github.com/sagernet/quic-go"
	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/byteformats"
	"github.com/sagernet/sing/common/logger"

	"github.com/stretchr/testify/require"
)

func memoryBytesPtr(t *testing.T, literal string) *byteformats.MemoryBytes {
	t.Helper()
	var memory byteformats.MemoryBytes
	require.NoError(t, memory.UnmarshalJSON([]byte(literal)))
	return &memory
}

// TestNewQUICConfigWithWindowsWritesBothHalves is the value-level contract: a policy with all four
// numbers set writes all four fields.
func TestNewQUICConfigWithWindowsWritesBothHalves(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	config := NewQUICConfigWithWindows(option.QUICOptions{}, windows, true)

	require.Equal(t, windows.InitialStream, config.InitialStreamReceiveWindow,
		"the advertised stream grant is the flow-control credit the peer may fill, which is the "+
			"number the footprint budget is about")
	require.Equal(t, windows.MaxStream, config.MaxStreamReceiveWindow,
		"the stream ceiling is local auto-tuning and must be the policy's too")
	require.Equal(t, windows.InitialConnection, config.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxConnection, config.MaxConnectionReceiveWindow)

	// And a caller with no policy keeps the library defaults (zero, filled by quic-go).
	unset := NewQUICConfigWithWindows(option.QUICOptions{}, quicpolicy.ReceiveWindows{}, false)
	require.Zero(t, unset.InitialStreamReceiveWindow)
	require.Zero(t, unset.MaxStreamReceiveWindow)
	require.Zero(t, unset.InitialConnectionReceiveWindow)
	require.Zero(t, unset.MaxConnectionReceiveWindow)
}

// TestTheOperatorLegacyWindowWinsAtItsOwnLevel keeps the documented precedence: an explicit
// stream_receive_window / connection_receive_window is the operator's configuration for that level,
// and the policy must not reinterpret it. The OTHER level still gets the policy.
func TestTheOperatorLegacyWindowWinsAtItsOwnLevel(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	config := NewQUICConfigWithWindows(option.QUICOptions{HTTP2Options: option.HTTP2Options{
		StreamReceiveWindow: memoryBytesPtr(t, "4194304"),
	}}, windows, true)

	require.EqualValues(t, 4<<20, config.InitialStreamReceiveWindow,
		"an explicit operator window stays the advertised one")
	require.EqualValues(t, 4<<20, config.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, config.InitialConnectionReceiveWindow,
		"the level the operator said nothing about still receives the policy")
	require.Equal(t, windows.MaxConnection, config.MaxConnectionReceiveWindow)
}

// TestTheProductionTransportReadsThePolicyFromTheContext is the wiring half: NewTransport resolves
// the policy from the construction context and the HTTP/3 round tripper it builds carries it.
func TestTheProductionTransportReadsThePolicyFromTheContext(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(context.Background(), windows)
	options := option.HTTPClientOptions{Version: 3}
	options.OutboundTLSOptionsContainer.TLS = &option.OutboundTLSOptions{
		Enabled:    true,
		ServerName: "127.0.0.1",
		Insecure:   true,
	}
	transport, err := NewTransport(ctx, logger.NOP(), "", options)
	require.NoError(t, err)
	t.Cleanup(func() { _ = transport.close() })

	epoch := transport.epoch.Load()
	require.NotNil(t, epoch, "the constructor must have built one transport eagerly")
	var quicConfig = h3ConfigOf(t, epoch.transport)

	require.Equal(t, windows.InitialStream, quicConfig.InitialStreamReceiveWindow,
		"the policy the Box installed in the context must reach the quic.Config the transport "+
			"dials with; a transport built from options alone keeps the library defaults")
	require.Equal(t, windows.MaxStream, quicConfig.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, quicConfig.InitialConnectionReceiveWindow)
	require.Equal(t, windows.MaxConnection, quicConfig.MaxConnectionReceiveWindow)
}

// h3ConfigOf extracts the QUIC config from whichever H3 transport the factory built.
func h3ConfigOf(t *testing.T, transport innerTransport) *quic.Config {
	t.Helper()
	switch h3 := transport.(type) {
	case *http3Transport:
		return h3.h3Transport.QUICConfig
	case *http3FallbackTransport:
		return h3.h3Transport.QUICConfig
	default:
		t.Fatalf("the transport is not an HTTP/3 transport: %T", transport)
		return nil
	}
}
