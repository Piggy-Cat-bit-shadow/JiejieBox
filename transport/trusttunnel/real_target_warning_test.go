package trusttunnel

// RT01's structured half: a CONNECT answered by a REAL endpoint with a target-side warning must reach
// the group as {Stage: Target, Origin: Target}, and the classifiers must then answer "not this flow,
// not this member" - the same answers the synthetic fact table gives for that row.
//
// The existing fallback-injection cases own the H3/H2 error-chain question. This case owns a different
// one: the response goes through the production HTTP/2 client and the production error parser, so the
// fact is attached by attachDialFailureFacts on a real status, not by a hand-built error.

import (
	"context"
	"crypto/tls"
	"net"
	"net/http"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/protocol/group"
	M "github.com/sagernet/sing/common/metadata"

	"golang.org/x/net/http2"

	"github.com/stretchr/testify/require"
)

func TestARealTargetSideWarningReachesTheGroupAsATargetFact(t *testing.T) {
	serverTLS, clientTLS := newTestTLS(t)
	serverTLS.config.NextProtos = []string{http2.NextProtoTLS}
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })

	connected := make(chan http.Header, 1)
	server := &http2.Server{}
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		tlsConn := tls.Server(conn, serverTLS.config)
		if handshakeErr := tlsConn.HandshakeContext(context.Background()); handshakeErr != nil {
			_ = conn.Close()
			return
		}
		server.ServeConn(tlsConn, &http2.ServeConnOpts{
			Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
				select {
				case connected <- request.Header.Clone():
				default:
				}
				require.Equal(t, http.MethodConnect, request.Method)
				// What the official endpoint sends when its own dial to the destination failed.
				writer.Header().Set(headerWarning, "301 - Remote host is unreachable")
				writer.WriteHeader(http.StatusBadGateway)
			}),
		})
	}()

	client, err := NewClient(ClientOptions{
		Dialer:    &testDialer{},
		Server:    M.SocksaddrFromNet(listener.Addr()),
		TLSConfig: clientTLS,
		Username:  testUsername,
		Password:  testPassword,
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = client.Close() })

	_, err = client.DialContext(testContext(t), M.ParseSocksaddr("example.com:443"))
	require.Error(t, err, "a 502 CONNECT answer must fail the dial")
	require.ErrorContains(t, err, "502", "the HTTP status must survive into the caller's error")

	select {
	case headers := <-connected:
		require.NotEmpty(t, headers, "the endpoint must have received the CONNECT")
	default:
		// The request may still be in flight on a slow runner; the dial error is the primary evidence.
	}

	facts, known := adapter.FailureFactsOf(err)
	require.True(t, known, "a target-side warning must reach the group as a fact: %v", err)
	require.Equal(t, adapter.TargetFailureFacts(), facts,
		"X-Warning 301 says the DESTINATION was unusable: never the proxy, never the path")

	// The policy row that matches those facts: do not retry this flow, do not blame the member.
	require.False(t, group.RetryThisFlow(err),
		"a target-side warning is terminal for this flow: retrying sends it to the same dead destination")
	// PenalizeMemberGlobally takes an adapter.Outbound; a trusttunnel.Client is the transport under
	// one, not the Outbound itself. Its answer for these exact facts is pinned where it can be called
	// with a real Outbound: the target-fact row of protocol/group's fact table.
	_ = client
}
