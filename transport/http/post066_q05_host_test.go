//go:build with_quic

package http

import (
	"context"
	"io"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// JJB-POST066-20261221 Q-05 host-level negative control for the JiejieBox kernel's
// real HTTP/3 tunnel consumer (transport/http http3StreamConn -> http3.RequestStream).
//
// Production crash path:
//
//	http3StreamConn.Read -> RequestStream.Read -> http3.(*Stream).Read
//	    -> maybeReplaceError -> panic at http3/error.go:61
//
// This test drives the real consumer over a real loopback QUIC/HTTP3 server and
// reproduces the scenario in which a response stream reaches EOF, the tunnel is
// then closed (Close -> CancelRead) and a further Read arrives. On the old kernel
// pin (quic-go f3bd87da) the further Read panics in maybeReplaceError; on the fixed
// pin it must return an error without panicking.
func TestPost066Q05H3TunnelCompleteThenCloseThenReadDoesNotPanic(t *testing.T) {
	t.Parallel()

	server := startEchoTunnelServer(t, nil)
	client := dialerForTunnel(t, server.address)

	tunnel, err := client.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("target.example:443"))
	require.NoError(t, err, "the real H3 CONNECT tunnel must be established")
	defer client.Close()

	// Move real payload through the tunnel so the stream is live.
	require.NoError(t, tunnel.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, err = tunnel.Write([]byte("hello"))
	require.NoError(t, err)
	payload := make([]byte, len("hello"))
	_, err = io.ReadFull(tunnel, payload)
	require.NoError(t, err)
	require.Equal(t, "hello", string(payload))

	// Half-close the client's write side. The echo server sees EOF on the request
	// body and returns, which FINs the response stream.
	halfCloser, ok := tunnel.(interface{ CloseWrite() error })
	require.True(t, ok, "http3StreamConn must support CloseWrite")
	require.NoError(t, halfCloser.CloseWrite())

	// Read the response side to a clean EOF.
	require.NoError(t, tunnel.SetReadDeadline(time.Now().Add(5*time.Second)))
	_, err = io.ReadAll(tunnel)
	require.NoError(t, err, "the response stream must end with an orderly EOF")

	// Production cleanup after a completed tunnel: http3StreamConn.Close calls
	// CancelRead(0) and then closes the write side (see client_h3.go Close).
	require.NoError(t, tunnel.Close())

	// A further Read is allowed to report EOF or a closed error, but it must not
	// panic and must not report (0, nil).
	require.NoError(t, tunnel.SetReadDeadline(time.Now().Add(2*time.Second)))
	n, err := tunnel.Read(make([]byte, 1))
	t.Logf("Read after complete response + Close: n=%d err=%v (%T)", n, err, err)
	if err == nil {
		t.Fatalf("Read after EOF + Close returned n=%d err=nil, want a non-nil error", n)
	}
}
