package tls

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// r22BlockedConn is a net.Conn that records any attempt to enter a TLS handshake.
// Every I/O method fails immediately, so the only way the handshake can "finish" is
// by returning that sentinel error; no goroutine or deadline is involved.
type r22BlockedConn struct {
	reads  atomic.Int64
	writes atomic.Int64
}

var errR22BlockedConnIO = errors.New("r22: handshake I/O reached a refused connection")

func (c *r22BlockedConn) Read([]byte) (int, error)         { c.reads.Add(1); return 0, errR22BlockedConnIO }
func (c *r22BlockedConn) Write([]byte) (int, error)        { c.writes.Add(1); return 0, errR22BlockedConnIO }
func (c *r22BlockedConn) Close() error                     { return nil }
func (c *r22BlockedConn) LocalAddr() net.Addr              { return fakeR22Addr("local") }
func (c *r22BlockedConn) RemoteAddr() net.Addr             { return fakeR22Addr("remote") }
func (c *r22BlockedConn) SetDeadline(time.Time) error      { return nil }
func (c *r22BlockedConn) SetReadDeadline(time.Time) error  { return nil }
func (c *r22BlockedConn) SetWriteDeadline(time.Time) error { return nil }

type fakeR22Addr string

func (a fakeR22Addr) Network() string { return "tcp" }
func (a fakeR22Addr) String() string  { return string(a) }

func r22SaturatedGuard(t *testing.T) (context.Context, *resourceguard.Permit) {
	t.Helper()
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1,
		Queue: 0,
		Wait:  100 * time.Millisecond,
	}, nil)
	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	return resourceguard.NewContext(context.Background(), guard), held
}

func r22ClientConfig(t *testing.T) Config {
	t.Helper()
	config, err := NewClient(
		context.Background(),
		log.NewNOPFactory().NewLogger("r22-admission"),
		"example.test:443",
		option.OutboundTLSOptions{Enabled: true, Insecure: true},
	)
	require.NoError(t, err)
	return config
}

// TestAuditClientHandshakeUsesProcessAdmission covers the direct handshake seam used by
// ShadowTLS and other protocols that already own a raw dialer instead of wrapping it in
// tls.NewDialer. handshakeWithAdmissionFor existed only in defaultDialer.DialTLSContext;
// a direct tls.ClientHandshake call reached crypto/tls even while the process budget was
// saturated. The handshake is the expensive creation (key exchange, per-connection
// buffers/goroutines), so a refused creation must not consume any bytes on the socket.
func TestAuditClientHandshakeUsesProcessAdmission(t *testing.T) {
	guardCtx, held := r22SaturatedGuard(t)
	defer held.Release()

	conn := &r22BlockedConn{}
	_, err := ClientHandshake(guardCtx, conn, r22ClientConfig(t))
	require.ErrorIs(t, err, resourceguard.ErrQueueFull,
		"a direct TLS handshake ran while the process admission budget was saturated")
	require.Zero(t, conn.reads.Load(), "a refused handshake must not read from the socket")
	require.Zero(t, conn.writes.Load(), "a refused handshake must not write to the socket")
}

// TestAuditClientHandshakeWithRetryAdmitsBeforeDial covers the seam common/httpclient's
// HTTP/1.1 and HTTP/2 transports call. Its own H3 admission test records the invariant:
// "HTTP/1.1 and HTTP/2 connections from this package are charged through common/tls" —
// but ClientHandshakeWithRetry only called handshakeWithECHRetry, which dials and then
// invokes ClientHandshake directly, so those two transports (providers, rule-set downloads,
// dashboard updates) never consulted the budget at all. Admission belongs before the dial:
// a saturated gate must not even open the TCP socket.
func TestAuditClientHandshakeWithRetryAdmitsBeforeDial(t *testing.T) {
	guardCtx, held := r22SaturatedGuard(t)
	defer held.Release()

	var dials atomic.Int64
	_, err := ClientHandshakeWithRetry(guardCtx, r22ClientConfig(t), func(context.Context) (net.Conn, error) {
		dials.Add(1)
		return &r22BlockedConn{}, nil
	})
	require.ErrorIs(t, err, resourceguard.ErrQueueFull,
		"ClientHandshakeWithRetry dialed while the process admission budget was saturated")
	require.Zero(t, dials.Load(), "the TCP dial ran before admission was acquired")
}
