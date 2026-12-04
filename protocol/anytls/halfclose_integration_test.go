package anytls

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// startRespondAfterEOF serves one TCP connection and writes nothing until the peer has
// shut its writing direction down. That is the shape a request/response exchange has
// when the client half-closes after sending the request: the response can only arrive if
// the FIN stops at the request direction instead of tearing the whole proxy stream down.
func startRespondAfterEOF(t *testing.T, response []byte) string {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = listener.Close() })
	go func() {
		conn, acceptErr := listener.Accept()
		if acceptErr != nil {
			return
		}
		defer conn.Close()
		_, _ = io.ReadAll(conn)
		_, _ = conn.Write(response)
	}()
	return listener.Addr().String()
}

// TestOutboundHalfCloseKeepsResponsePathOpen exercises the production dependency and the
// exact expression route/conn.go uses to decide whether the upload copy may half-close
// instead of closing the whole stream. The red form of this test (the old pin) has no
// CloseWrite at all, so the assertion fails and the consumer is forced back to the full
// close that truncates the response.
func TestOutboundHalfCloseKeepsResponsePathOpen(t *testing.T) {
	response := []byte("response written only after the request FIN")
	target := startRespondAfterEOF(t, response)
	port := startCarrierServer(t, &carrierHandler{target: target})
	outbound := newCarrierOutbound(t, port)

	ctx, cancel := context.WithTimeout(context.Background(), carrierSettle)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, conn.SetDeadline(time.Now().Add(carrierSettle)))

	_, err = conn.Write([]byte("request"))
	require.NoError(t, err)

	// Exactly what route/conn.go:1249-1252 does to the outbound writer.
	destinationWriter, _ := N.UnwrapCountWriter(conn, nil)
	duplexDestination, isDuplex := N.UnwrapWriter(destinationWriter).(N.WriteCloser)
	require.True(t, isDuplex,
		"the production outbound no longer hands route/conn.go a half-close-capable writer; "+
			"the upload direction would close the whole stream and truncate the response")

	require.NoError(t, duplexDestination.CloseWrite())

	got := make([]byte, len(response))
	_, err = io.ReadFull(conn, got)
	require.NoError(t, err, "the response direction was truncated by the half-close")
	require.Equal(t, response, got)
}
