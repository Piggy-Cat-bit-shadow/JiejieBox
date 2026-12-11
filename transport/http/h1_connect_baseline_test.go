package http

// H1 baseline for the HTTP CONNECT entry, against a REAL Go HTTP/2 server.
//
// Two earlier attempts used a hand-written frame peer; both stalled (x/net's client rejects HEADERS
// that arrive before the peer's SETTINGS, and hand-rolling the rest of the handshake is not worth a
// fixture). This one drives the production tunnel construction - pipe-backed CONNECT request,
// `clientStreamConn`, `newClientTunnelConn` - over a real TLS HTTP/2 server, which is also what the
// GOAWAY half needs: `Shutdown` sends a genuine GOAWAY, and rebinding the same address lets the
// "new tunnel goes elsewhere" half be asserted.

import (
	"context"
	"crypto/tls"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/pipe"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// errTunnelStatus reports a CONNECT the peer refused with a non-200 status.
type errTunnelStatus int

func (e errTunnelStatus) Error() string {
	return "tunnel refused with status " + http.StatusText(int(e))
}

func h2ServerWithCertificate(t *testing.T, handler http.Handler) (*httptest.Server, string) {
	t.Helper()
	server := httptest.NewUnstartedServer(handler)
	server.EnableHTTP2 = true
	server.StartTLS()
	t.Cleanup(server.Close)
	return server, server.Listener.Addr().String()
}

func h2ClientConnTo(t *testing.T, address string) *http2ClientConn {
	t.Helper()
	conn, err := tls.Dial("tcp", address, &tls.Config{
		InsecureSkipVerify: true,
		NextProtos:         []string{http2.NextProtoTLS},
	})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	clientConn, err := newHTTP2ClientConn(&http2.Transport{}, conn)
	require.NoError(t, err)
	return clientConn
}

// dialProductionTunnel opens one tunnel exactly as `roundTripHTTP2` does: a pipe-backed request body
// and the tunnel conn that closes without waiting for a silent peer.
func dialProductionTunnel(t *testing.T, clientConn *http2ClientConn, destination string) (net.Conn, error) {
	t.Helper()
	pipeReader, pipeWriter := pipe.Pipe()
	request := &http.Request{
		Method: http.MethodConnect,
		URL:    &url.URL{Host: destination},
		Host:   destination,
		Header: make(http.Header),
		Body:   pipeReader,
	}
	streamCtx, cancel := context.WithCancel(context.Background())
	response, err := clientConn.roundTrip(request.WithContext(streamCtx))
	if err != nil {
		cancel()
		_ = pipeWriter.Close()
		return nil, err
	}
	if response.StatusCode != http.StatusOK {
		_ = response.Body.Close()
		cancel()
		_ = pipeWriter.Close()
		return nil, errTunnelStatus(response.StatusCode)
	}
	streamConn := &clientStreamConn{reader: response.Body, writer: pipeWriter, cancel: cancel}
	return newClientTunnelConn(streamConn), nil
}

func TestTheH2ConnectTwoTunnelsShareOneConnectionAndSurviveAClose(t *testing.T) {
	var served atomic.Int32
	release := make(chan struct{})
	certificateServer, address := h2ServerWithCertificate(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		if request.Method != http.MethodConnect {
			writer.WriteHeader(http.StatusMethodNotAllowed)
			return
		}
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		switch served.Add(1) {
		case 1:
			_, _ = writer.Write([]byte("one"))
			writer.(http.Flusher).Flush()
			<-release
		default:
			_, _ = writer.Write([]byte("two"))
			writer.(http.Flusher).Flush()
		}
	}))
	_ = certificateServer
	clientConn := h2ClientConnTo(t, address)

	first, err := dialProductionTunnel(t, clientConn, "10.0.0.1:443")
	require.NoError(t, err)
	second, err := dialProductionTunnel(t, clientConn, "10.0.0.2:443")
	require.NoError(t, err)

	buffer := make([]byte, 3)
	_, readErr := io.ReadFull(first, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "one", string(buffer))

	require.NoError(t, first.Close())
	_, readErr = io.ReadFull(second, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "two", string(buffer),
		"closing one tunnel must not disturb the tunnel sharing its connection")
	close(release)
	_ = second.Close()
}

func TestTheH2ConnectGoAwayDrainsTheTunnelAndRefusesANewOne(t *testing.T) {
	release := make(chan struct{})
	server, address := h2ServerWithCertificate(t, http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.WriteHeader(http.StatusOK)
		writer.(http.Flusher).Flush()
		_, _ = writer.Write([]byte("old"))
		writer.(http.Flusher).Flush()
		<-release
		_, _ = writer.Write([]byte("end"))
		writer.(http.Flusher).Flush()
	}))
	clientConn := h2ClientConnTo(t, address)

	tunnel, err := dialProductionTunnel(t, clientConn, "10.0.0.3:443")
	require.NoError(t, err)

	buffer := make([]byte, 3)
	_, readErr := io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr)
	require.Equal(t, "old", string(buffer), "the tunnel must be open before the GOAWAY")

	shutdownCtx, cancelShutdown := context.WithTimeout(context.Background(), 25*time.Second)
	defer cancelShutdown()
	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- server.Config.Shutdown(shutdownCtx) }()
	time.Sleep(300 * time.Millisecond)
	close(release)

	_, readErr = io.ReadFull(tunnel, buffer)
	require.NoError(t, readErr, "a tunnel the peer accepted must drain after the GOAWAY")
	require.Equal(t, "end", string(buffer))
	_ = tunnel.Close()
	select {
	case <-shutdownDone:
	case <-time.After(30 * time.Second):
		t.Fatal("the server never finished shutting down")
	}

	require.False(t, clientConn.reserveNewRequest(),
		"a connection that received a GOAWAY must never be lent to a new tunnel")
}
