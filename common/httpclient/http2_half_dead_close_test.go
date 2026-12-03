package httpclient

// The HTTP/2 transport's release of a HALF-DEAD connection (audit G8 / P1-L04).
//
// # What was missing
//
// common/httpclient had Scope-level evidence (Close is called, the inner transport is retired) but
// nothing at the component level: nobody had shown that Close actually releases the TCP connection
// when the peer has stopped reading and writing without closing - the shape a killed process or a
// wedged middlebox leaves. The budget is the audit's: a release inside ~250 ms.
//
// # Why this is asserted at the socket, not at the transport
//
// `http2.Transport.CloseIdleConnections` returning is not the property. The property is that the
// SOCKET is closed: a pool that keeps the connection because the peer never answered GOAWAY would
// still return from the call. The dialer below therefore records the raw connection it handed to
// the TLS layer and the moment that connection was closed, and the server keeps its side open but
// stops reading, which is what makes the peer half-dead rather than merely idle.
//
// The server deliberately does NOT send a Close/GOAWAY/RST: the connection is only released if the
// CLIENT releases it.

import (
	"context"
	stdTLS "crypto/tls"
	"io"
	"net"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
	"golang.org/x/net/http2"
)

// halfDeadConn lets the test stop the server's side of the connection without closing it: after
// dead is set, Read parks instead of consuming frames, so the peer neither answers nor hangs up.
type halfDeadConn struct {
	net.Conn
	dead     chan struct{}
	deadOnce sync.Once
}

func newHalfDeadConn(conn net.Conn) *halfDeadConn {
	return &halfDeadConn{Conn: conn, dead: make(chan struct{})}
}

func (c *halfDeadConn) die() {
	c.deadOnce.Do(func() { close(c.dead) })
}

func (c *halfDeadConn) Read(p []byte) (int, error) {
	select {
	case <-c.dead:
		// Half-dead: the socket stays open and nothing is read. The only way out of this state is
		// the local close, which is exactly what the test measures.
		select {}
	default:
	}
	return c.Conn.Read(p)
}

// recordingDialer hands out connections to the test listener and records when each raw connection
// was closed, which is the moment the transport released it.
type recordingDialer struct {
	address string
	access  sync.Mutex
	conns   []*recordingConn
	closed  chan time.Time
}

type recordingConn struct {
	net.Conn
	once     sync.Once
	recorded chan<- time.Time
}

func (c *recordingConn) Close() error {
	c.once.Do(func() {
		c.recorded <- time.Now()
	})
	return c.Conn.Close()
}

func (d *recordingDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	var dialer net.Dialer
	conn, err := dialer.DialContext(ctx, "tcp", d.address)
	if err != nil {
		return nil, err
	}
	recorded := &recordingConn{Conn: conn, recorded: d.closed}
	d.access.Lock()
	d.conns = append(d.conns, recorded)
	d.access.Unlock()
	return recorded, nil
}

func (d *recordingDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, nil
}

func (d *recordingDialer) connectionCount() int {
	d.access.Lock()
	defer d.access.Unlock()
	return len(d.conns)
}

// startHalfDeadHTTP2Server starts a real HTTP/2 server that answers one request and then stops
// reading the connection from the test's signal. The returned function kills the connection's read
// side; the connection itself is left open.
func startHalfDeadHTTP2Server(t *testing.T) (address string, kill func(), stop func()) {
	t.Helper()
	keyPEM, certPEM, err := tls.GenerateCertificate(nil, nil, time.Now, "example.test", time.Now().Add(time.Hour))
	require.NoError(t, err)
	certificate, err := stdTLS.X509KeyPair(certPEM, keyPEM)
	require.NoError(t, err)
	listener, err := stdTLS.Listen("tcp", "127.0.0.1:0", &stdTLS.Config{
		Certificates: []stdTLS.Certificate{certificate},
		NextProtos:   []string{http2.NextProtoTLS},
	})
	require.NoError(t, err)

	conns := make(chan *halfDeadConn, 8)
	serverDone := make(chan struct{})
	var server http2.Server
	go func() {
		defer close(serverDone)
		for {
			conn, acceptErr := listener.Accept()
			if acceptErr != nil {
				return
			}
			current := newHalfDeadConn(conn)
			conns <- current
			go func() {
				server.ServeConn(current, &http2.ServeConnOpts{
					Handler: http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
						writer.Header().Set("Content-Type", "text/plain")
						_, _ = writer.Write([]byte("ok"))
					}),
				})
			}()
		}
	}()
	var killOnce sync.Once
	var current *halfDeadConn
	kill = func() {
		killOnce.Do(func() {
			select {
			case connection := <-conns:
				current = connection
				current.die()
			case <-time.After(5 * time.Second):
				t.Error("the client never connected to the half-dead server")
			}
		})
	}
	stop = func() {
		if current != nil {
			_ = current.Conn.Close()
		}
		_ = listener.Close()
		<-serverDone
	}
	return listener.Addr().String(), kill, stop
}

// TestClosingTheHTTP2TransportReleasesAHalfDeadConnection is the G8 acceptance.
func TestClosingTheHTTP2TransportReleasesAHalfDeadConnection(t *testing.T) {
	address, killServer, stopServer := startHalfDeadHTTP2Server(t)
	defer stopServer()

	clientTLS, err := tls.NewSTDClient(t.Context(), log.NewNOPFactory().Logger(), "example.test",
		option.OutboundTLSOptions{Enabled: true, ServerName: "example.test", Insecure: true})
	require.NoError(t, err)
	dialer := &recordingDialer{address: address, closed: make(chan time.Time, 8)}
	transport, err := newHTTP2Transport(dialer, clientTLS, option.HTTP2Options{})
	require.NoError(t, err)

	request, err := http.NewRequestWithContext(t.Context(), http.MethodGet, "https://example.test/", nil)
	require.NoError(t, err)
	response, err := transport.RoundTrip(request)
	require.NoError(t, err)
	_, err = io.Copy(io.Discard, response.Body)
	require.NoError(t, err)
	require.NoError(t, response.Body.Close())
	require.Equal(t, 1, dialer.connectionCount(), "the fixture must have pooled exactly one connection")

	// The peer stops answering and never closes its side; the pooled connection is now half-dead.
	killServer()
	time.Sleep(50 * time.Millisecond)

	closedAt := make(chan time.Time, 1)
	go func() {
		select {
		case moment := <-dialer.closed:
			closedAt <- moment
		case <-time.After(5 * time.Second):
		}
	}()

	startedAt := time.Now()
	require.NoError(t, transport.Close())
	closeElapsed := time.Since(startedAt)
	require.LessOrEqual(t, closeElapsed, 250*time.Millisecond,
		"Close against a half-dead HTTP/2 peer took %s, beyond the 250ms release budget", closeElapsed)

	select {
	case moment := <-closedAt:
		releasedAfter := moment.Sub(startedAt)
		require.LessOrEqual(t, releasedAfter, 250*time.Millisecond,
			"the pooled connection was released %s after Close, beyond the 250ms release budget", releasedAfter)
		t.Logf("Close returned in %s; the socket was closed %s after it started", closeElapsed, releasedAfter)
	case <-time.After(time.Second):
		t.Fatal("Close returned but the HTTP/2 connection was never closed: the pool kept a dead peer's socket")
	}
}
