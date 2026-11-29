package http

// D-line evaluation harness (LX defect ledger, family 1: permanent hang / leak).
//
// Source of the defect class: Leadaxe/sing-box-lx SPEC 161
// (HTTP_CONNECT_OUTAGE_LEAK), issue #74. The upstream fix landed in the pinned sing
// fork as commit 963f5b53e ("protocol: Add handshake timeout to SOCKS and HTTP
// clients"): the client gains `HandshakeTimeout` and, when it is > 0, arms a
// context.AfterFunc that closes the socket and lets ReadResponse return.
//
// The capability is opt-in. LX wires it in ITS OWN protocol/http/outbound.go
// (`HandshakeTimeout: C.TCPTimeout`). This tree's outbound constructs the client
// without the field, so the capability is present and unreachable from the product
// path. This test pins the observable contract:
//
//	a CONNECT dial against a peer that accepted TCP and then went silent must
//	return (with an error) instead of blocking until the caller gives up.
//
// It is deliberately written against the public NewOutbound + DialContext pair, so
// it exercises the same constructor the product uses.

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// silentTCPServer accepts connections and then does nothing at all: it never reads,
// never writes and never closes. A proxy in this state is exactly SPEC 161's
// "accepted TCP and CONNECT and went silent".
func silentTCPServer(t *testing.T) net.Listener {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	accepted := make(chan net.Conn, 8)
	go func() {
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				close(accepted)
				return
			}
			accepted <- conn
		}
	}()
	t.Cleanup(func() {
		_ = listener.Close()
		for conn := range accepted {
			_ = conn.Close()
		}
	})
	return listener
}

func TestDEvalHTTPConnectToASilentProxyMustReturn(t *testing.T) {
	listener := silentTCPServer(t)
	address := listener.Addr().(*net.TCPAddr)

	instance, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().Logger(), "d-eval-http",
		option.HTTPOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     address.IP.String(),
				ServerPort: uint16(address.Port),
			},
		})
	require.NoError(t, err, "the outbound under test must be constructible from product options")

	// No deadline on the caller's context: this is what the product's dial path looks
	// like (a connection context, not a request context). The CONNECT budget has to
	// come from the outbound itself.
	dialDone := make(chan error, 1)
	go func() {
		conn, dialErr := instance.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
		if conn != nil {
			_ = conn.Close()
		}
		dialDone <- dialErr
	}()

	// The production budget the donor and the pinned sing fork both use is
	// C.TCPTimeout = 15 s from TCP-established. The observation window is wider than
	// that so that "returned within the documented budget" and "blocked" are two
	// distinct, observable outcomes and not an artefact of the test's own deadline.
	select {
	case dialErr := <-dialDone:
		require.Error(t, dialErr,
			"a silent proxy must produce an error, not a usable connection")
	case <-time.After(20 * time.Second):
		t.Fatal("the CONNECT dial to a silent proxy is still blocked after 20s (budget is 15s): " +
			"our transport/http connect() arms no handshake budget of its own (SPEC 161 regression)")
	}
}
