package socks

// D-line evaluation harness (LX defect ledger, family 1: permanent hang / leak).
//
// Same defect class as protocol/http: Leadaxe/sing-box-lx SPEC 161 (extension
// section "handshakes of other proxy nodes"), issue #74. The pinned sing fork's
// `socks.Client` gained `SetHandshakeTimeout` in 963f5b53e; LX's own
// protocol/socks/outbound.go calls `client.SetHandshakeTimeout(C.TCPTimeout)`.
// This tree never calls it.
//
// Observable contract: a SOCKS5 dial to a server that accepted TCP and then went
// silent (the "kill -STOP" shape) must return with an error instead of blocking
// until the connection is closed somewhere else.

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

func silentSOCKSListener(t *testing.T) net.Listener {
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

func TestDEvalSOCKSHandshakeToASilentServerMustReturn(t *testing.T) {
	listener := silentSOCKSListener(t)
	address := listener.Addr().(*net.TCPAddr)

	instance, err := NewOutbound(context.Background(), nil, log.NewNOPFactory().Logger(), "d-eval-socks",
		option.SOCKSOutboundOptions{
			ServerOptions: option.ServerOptions{
				Server:     address.IP.String(),
				ServerPort: uint16(address.Port),
			},
			Version: "5",
		})
	require.NoError(t, err, "the outbound under test must be constructible from product options")

	dialDone := make(chan error, 1)
	go func() {
		conn, dialErr := instance.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
		if conn != nil {
			_ = conn.Close()
		}
		dialDone <- dialErr
	}()

	// C.TCPTimeout = 15 s is the production budget in both the donor and the pinned sing
	// fork; the window is wider so "returned" and "blocked" are distinguishable.
	select {
	case dialErr := <-dialDone:
		require.Error(t, dialErr,
			"a silent SOCKS server must produce an error, not a usable connection")
	case <-time.After(20 * time.Second):
		t.Fatal("the SOCKS5 handshake against a silent server is still blocked after 20s (budget is 15s): " +
			"our socks outbound never calls the SetHandshakeTimeout the pinned sing fork already provides (SPEC 161 regression)")
	}
}
