//go:build with_quic

package masque

// M05, MASQUE's half: the outer QUIC connection of a MASQUE tunnel must read the Box's receive-window
// policy.
//
// The chain is protocol/masque -> transport/http.ClientOptions -> the HTTP/3 client -> quic.Config,
// and this test drives the REAL constructor with the policy in its construction context and reads
// the config the client will dial with. MASQUE is the protocol the policy matters most for here: its
// outer connection is a long-lived tunnel whose inner streams can stop reading while the peer keeps
// filling the connection window.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/common/quicpolicy"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// buildDirectEndpointWithContext is the direct-dial fixture (no detour, so the path-capacity code
// does not run) with a caller-supplied construction context.
func buildDirectEndpointWithContext(t *testing.T, ctx context.Context) *ClientEndpoint {
	t.Helper()
	endpointOptions := option.MASQUEClientEndpointOptions{
		ServerOptions: option.ServerOptions{
			Server:     "masque.example",
			ServerPort: 443,
		},
		DialerOptions: option.DialerOptions{
			AbstractDialerOptions: option.AbstractDialerOptions{
				DomainResolver: &option.DomainResolveOptions{Server: "dns-bootstrap"},
			},
		},
		Version: 3,
		Path:    "/",
	}
	tlsOptions := newBootstrapTLSOptions()
	endpointOptions.TLS = &tlsOptions

	instance, err := NewClientEndpoint(ctx, nil, log.NewNOPFactory().Logger(), "masque-receive-windows", endpointOptions)
	require.NoError(t, err)
	endpoint, isClient := instance.(*ClientEndpoint)
	require.True(t, isClient, "the constructor must return a client endpoint, got %T", instance)
	return endpoint
}

// TestTheMasqueOuterConnectionReadsTheBoxReceiveWindowPolicy is the M05 regression for MASQUE.
func TestTheMasqueOuterConnectionReadsTheBoxReceiveWindowPolicy(t *testing.T) {
	windows := quicpolicy.DefaultNetworkExtensionReceiveWindows()
	ctx := quicpolicy.NewContext(newTestRegistryContext(nil), windows)

	endpoint := buildDirectEndpointWithContext(t, ctx)

	config, isHTTP3 := endpoint.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3, "a version-3 endpoint must have built an HTTP/3 client")

	require.Equal(t, windows.InitialStream, config.InitialStreamReceiveWindow,
		"without this, a MASQUE tunnel on an iOS Network Extension advertises the library's 8 MiB "+
			"stream window while every stream it carries is part of the same 50 MiB footprint")
	require.Equal(t, windows.MaxStream, config.MaxStreamReceiveWindow)
	require.Equal(t, windows.InitialConnection, config.InitialConnectionReceiveWindow,
		"the connection window is the one a peer can fill while no inner stream is reading")
	require.Equal(t, windows.MaxConnection, config.MaxConnectionReceiveWindow)
}

// TestTheMasqueOuterConnectionKeepsTheLibraryWindowsWithNoPolicy is the compatibility half: a Box
// with no platform budget (every desktop, CLI and server build) must keep exactly the windows it
// had.
func TestTheMasqueOuterConnectionKeepsTheLibraryWindowsWithNoPolicy(t *testing.T) {
	endpoint := buildDirectEndpointWithContext(t, newTestRegistryContext(nil))

	config, isHTTP3 := endpoint.httpClient.HTTP3QUICConfig()
	require.True(t, isHTTP3)
	require.Zero(t, config.InitialStreamReceiveWindow,
		"a zero field is how the pinned library's own default applies; writing a kernel default "+
			"here would silently replace the pin's window policy for every MASQUE tunnel")
	require.Zero(t, config.MaxStreamReceiveWindow)
	require.Zero(t, config.InitialConnectionReceiveWindow)
	require.Zero(t, config.MaxConnectionReceiveWindow)
}
