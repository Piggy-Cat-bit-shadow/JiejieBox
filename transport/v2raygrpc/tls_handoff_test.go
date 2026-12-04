package v2raygrpc

// R03: the gRPC transport must obtain its TLS connection from the shared TLS dialer.
//
// # Why the credentials cannot do it themselves
//
// A REALITY verification failure hands the socket to the camouflage exchange: the handshake returns
// an error whose connection is still owned by the fallback, and the shared dialer is the component
// that knows not to close it. gRPC's own credentials path (`ClientHandshake` called by grpc-go with
// the raw TCP connection) bypasses that dialer, so grpc-go closed the socket immediately after the
// handshake error and the camouflage request raced a closed connection.
//
// The wiring is therefore: the ContextDialer is a `tls.NewDialer`, which performs the handshake and
// honours the handoff, and the credentials only REUSE the connection the dialer produced. Both
// halves are asserted here; the handoff itself is covered by
// common/tls/reality_fallback_ownership_test.go.

import (
	"context"
	stdtls "crypto/tls"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/tls"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc/credentials"
)

// countingTLSConfig is a TLS config whose handshake never succeeds, so a test can count WHO
// attempted it. Clone is only called by the credentials path.
type countingTLSConfig struct {
	clones     atomic.Int64
	handshakes atomic.Int64
}

func (c *countingTLSConfig) ServerName() string                { return "" }
func (c *countingTLSConfig) SetServerName(serverName string)   {}
func (c *countingTLSConfig) NextProtos() []string              { return nil }
func (c *countingTLSConfig) SetNextProtos(nextProto []string)  {}
func (c *countingTLSConfig) HandshakeTimeout() time.Duration   { return 0 }
func (c *countingTLSConfig) SetHandshakeTimeout(time.Duration) {}
func (c *countingTLSConfig) STDConfig() (*stdtls.Config, error) {
	return &stdtls.Config{}, nil
}

func (c *countingTLSConfig) Client(conn net.Conn) (tls.Conn, error) {
	return nil, errTestHandshake
}

func (c *countingTLSConfig) Clone() tls.Config {
	c.clones.Add(1)
	return c
}

func (c *countingTLSConfig) ClientHandshake(ctx context.Context, conn net.Conn) (tls.Conn, error) {
	c.handshakes.Add(1)
	return nil, errTestHandshake
}

// stubTLSConn is a connection the dialer has already handshaked, as far as the credentials can
// tell.
type stubTLSConn struct {
	inner net.Conn
	state stdtls.ConnectionState
}

func (c *stubTLSConn) Read(buffer []byte) (int, error)      { return c.inner.Read(buffer) }
func (c *stubTLSConn) Write(buffer []byte) (int, error)     { return c.inner.Write(buffer) }
func (c *stubTLSConn) Close() error                         { return c.inner.Close() }
func (c *stubTLSConn) LocalAddr() net.Addr                  { return c.inner.LocalAddr() }
func (c *stubTLSConn) RemoteAddr() net.Addr                 { return c.inner.RemoteAddr() }
func (c *stubTLSConn) SetDeadline(deadline time.Time) error { return c.inner.SetDeadline(deadline) }
func (c *stubTLSConn) SetReadDeadline(deadline time.Time) error {
	return c.inner.SetReadDeadline(deadline)
}
func (c *stubTLSConn) SetWriteDeadline(deadline time.Time) error {
	return c.inner.SetWriteDeadline(deadline)
}
func (c *stubTLSConn) NetConn() net.Conn                      { return c.inner }
func (c *stubTLSConn) HandshakeContext(context.Context) error { return nil }
func (c *stubTLSConn) ConnectionState() tls.ConnectionState   { return c.state }

// stubDialer hands out one end of an in-memory connection, which is all the shared dialer needs to
// attempt a handshake.
type stubDialer struct{}

func (d *stubDialer) DialContext(ctx context.Context, network string, destination M.Socksaddr) (net.Conn, error) {
	conn, _ := net.Pipe()
	return conn, nil
}

func (d *stubDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

var errTestHandshake = testError("tls handshake rejected by the test")

var (
	_ tls.Config                       = (*countingTLSConfig)(nil)
	_ N.Dialer                         = (*stubDialer)(nil)
	_ credentials.TransportCredentials = (*TLSTransportCredentials)(nil)
)

type testError string

func (e testError) Error() string { return string(e) }

// TestTLSTransportCredentialsReuseTheDialersHandshake is the credentials half: a connection that
// already carries a TLS state must be adopted, not handshaked again.
func TestTLSTransportCredentialsReuseTheDialersHandshake(t *testing.T) {
	t.Parallel()

	config := &countingTLSConfig{}
	inner, innerPeer := net.Pipe()
	t.Cleanup(func() {
		_ = inner.Close()
		_ = innerPeer.Close()
	})
	dialed := &stubTLSConn{
		inner: inner,
		state: stdtls.ConnectionState{Version: stdtls.VersionTLS13, NegotiatedProtocol: "h2", HandshakeComplete: true},
	}

	conn, authInfo, err := NewTLSTransportCredentials(config).ClientHandshake(context.Background(), "example.com:443", dialed)
	require.NoError(t, err)
	require.Same(t, dialed, conn,
		"the credentials must return the connection the shared dialer handshaked")
	require.Zero(t, config.clones.Load(),
		"the credentials cloned and re-handshaked a connection that was already handed to them")
	require.Zero(t, config.handshakes.Load())
	tlsInfo, isTLSInfo := authInfo.(credentials.TLSInfo)
	require.True(t, isTLSInfo)
	require.Equal(t, "h2", tlsInfo.State.NegotiatedProtocol)
}

// TestNewClientDialsThroughTheTLSHandoffDialer is the wiring half: NewClient must build its
// ContextDialer as a `tls.NewDialer`, which is the component that understands the REALITY handoff.
//
// The observable difference is which side consumes the TLS config: the dialer performs the
// handshake on the config it was given, while the credentials path first CLONES the config and
// hands the clone to `tls.ClientHandshake`. A clone therefore means the credentials path ran and
// the handoff was bypassed.
func TestNewClientDialsThroughTheTLSHandoffDialer(t *testing.T) {
	t.Parallel()

	config := &countingTLSConfig{}
	// The transport is created with the context its first connection attempt runs under:
	// grpc.DialContext keeps waiting for a ready connection on it, and this transport never
	// becomes ready because every handshake is rejected.
	connectContext, cancelConnect := context.WithTimeout(context.Background(), time.Second)
	defer cancelConnect()
	transport, err := NewClient(connectContext, &stubDialer{}, M.ParseSocksaddr("example.com:443"), option.V2RayGRPCOptions{
		ServiceName: "GunService",
	}, config)
	require.NoError(t, err)
	t.Cleanup(func() {
		_ = transport.Close()
	})

	dialContext, cancel := context.WithTimeout(context.Background(), 700*time.Millisecond)
	defer cancel()
	_, _ = transport.DialContext(dialContext)

	require.NotZero(t, config.handshakes.Load(),
		"the TLS handshake never ran, so this test cannot tell which side performs it")
	require.Zero(t, config.clones.Load(),
		"the gRPC transport bypassed the TLS dialer and handshaked inside its credentials")
}
