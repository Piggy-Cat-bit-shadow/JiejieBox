package route

// The flow's own idle timeout must be enforced by the route, not delegated to the packet
// connection it happens to be wrapped around.
//
// # The defect these tests pin
//
// A UDP flow has no close signal, so what releases its traffic-table entry is the flow's
// udp_timeout. `NewPacketConnection` used to hand that timeout to `canceler.NewPacketConn`, which
// first asks the connection whether it implements canceler.PacketConn (Timeout/SetTimeout) and
// returns the connection UNCHANGED when `SetTimeout` accepts. The TUN stack's UDP NAT connection
// implements exactly that, and its SetTimeout only re-arms a cache lifetime inside the stack - it
// does not close an idle session. Measured on a real device (e2e
// TestTunRealDeviceNarrowMTUSniffedUDPDetour): the tracker metadata carried UDPTimeout=2s, and the
// flow was still charged to the traffic table 20s later; only stopping the inbound released it.
//
// # Why a fake that lies
//
// The regression is about TRUSTING the connection's advertised timeout, so the double has to
// advertise one and never enforce it: exactly the shape the TUN NAT connection presents. A double
// that closed itself would make the old code pass and prove nothing.

import (
	"context"
	"io"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// idleProbePacketConn presents what the TUN stack's UDP NAT connection presents to the route: a
// timeout facility it accepts and never enforces, and reads that block until the connection is
// closed.
type idleProbePacketConn struct {
	access  sync.Mutex
	timeout time.Duration
	closed  chan struct{}
	once    sync.Once
	written atomic.Int64
}

func newIdleProbePacketConn() *idleProbePacketConn {
	return &idleProbePacketConn{
		timeout: 5 * time.Minute,
		closed:  make(chan struct{}),
	}
}

func (c *idleProbePacketConn) ReadPacket(*buf.Buffer) (M.Socksaddr, error) {
	<-c.closed
	return M.Socksaddr{}, io.ErrClosedPipe
}

func (c *idleProbePacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	buffer.Release()
	c.written.Add(1)
	return nil
}

func (c *idleProbePacketConn) ReadFrom(p []byte) (int, net.Addr, error) {
	<-c.closed
	return 0, nil, io.ErrClosedPipe
}

func (c *idleProbePacketConn) WriteTo(p []byte, addr net.Addr) (int, error) {
	return len(p), nil
}

func (c *idleProbePacketConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *idleProbePacketConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4(198, 19, 0, 2), Port: 40000}
}

func (c *idleProbePacketConn) RemoteAddr() net.Addr { return &net.UDPAddr{} }

func (c *idleProbePacketConn) SetDeadline(time.Time) error      { return nil }
func (c *idleProbePacketConn) SetReadDeadline(time.Time) error  { return nil }
func (c *idleProbePacketConn) SetWriteDeadline(time.Time) error { return nil }

// The advertisement that must NOT be trusted: accepted, and never enforced by this connection.
func (c *idleProbePacketConn) Timeout() time.Duration {
	c.access.Lock()
	defer c.access.Unlock()
	return c.timeout
}

func (c *idleProbePacketConn) SetTimeout(timeout time.Duration) bool {
	c.access.Lock()
	defer c.access.Unlock()
	c.timeout = timeout
	return true
}

// idleProbeDialer is the outbound side: a real loopback socket, so the download copy is a real
// read that only traffic can satisfy.
type idleProbeDialer struct {
	created chan *net.UDPConn
}

func (d *idleProbeDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}

func (d *idleProbeDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	conn, err := net.ListenPacket("udp4", "127.0.0.1:0")
	if err != nil {
		return nil, err
	}
	if d.created != nil {
		d.created <- conn.(*net.UDPConn)
	}
	return conn, nil
}

// idleProbeFlow builds the real tracker around the fake connection and hands it to the real
// connection manager, which is the production chain: tracker -> NewPacketConnection.
func idleProbeFlow(t *testing.T, timeout time.Duration, dialer N.Dialer) (*idleProbePacketConn, *trafficcontrol.Manager) {
	t.Helper()
	traffic := trafficcontrol.NewManager()
	manager := NewConnectionManager(log.NewNOPFactory().Logger())
	t.Cleanup(func() { _ = manager.Close() })

	clientConn := newIdleProbePacketConn()
	t.Cleanup(func() { _ = clientConn.Close() })
	metadata := adapter.InboundContext{
		Network:       N.NetworkUDP,
		Source:        M.SocksaddrFrom(netip.MustParseAddr("198.19.0.2"), 40000),
		Destination:   M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 53),
		UDPTimeout:    timeout,
		OutboundChain: tunProbeOutboundChain,
	}
	tracked := traffic.RoutedPacketConnection(context.Background(), clientConn, metadata, nil, tunProbeOutboundChain[0])
	manager.NewPacketConnection(context.Background(), dialer, tracked, metadata, nil)
	require.Equal(t, 1, traffic.ConnectionsLen(),
		"the flow must be charged to the traffic table while it is open")
	return clientConn, traffic
}

// TestAnIdleUDPFlowIsReleasedByItsRouteTimeout is the regression: with no datagram at all, the
// flow must be gone once its udp_timeout has passed.
func TestAnIdleUDPFlowIsReleasedByItsRouteTimeout(t *testing.T) {
	timeout := 200 * time.Millisecond
	_, traffic := idleProbeFlow(t, timeout, &idleProbeDialer{})

	require.Eventually(t, func() bool { return traffic.ConnectionsLen() == 0 }, 3*time.Second, 10*time.Millisecond,
		"a UDP flow idle for longer than its route udp_timeout must be released; the connection's own "+
			"(never enforced) timeout must not be trusted in its place")
}

// TestAnActiveUDPFlowIsNotClosedByItsRouteTimeout is the other half: the timeout is an IDLE
// timeout, so datagrams crossing the flow must keep it open. Without this, "close after the
// timeout regardless of traffic" would pass the regression above.
func TestAnActiveUDPFlowIsNotClosedByItsRouteTimeout(t *testing.T) {
	timeout := 300 * time.Millisecond
	created := make(chan *net.UDPConn, 1)
	_, traffic := idleProbeFlow(t, timeout, &idleProbeDialer{created: created})

	var remote *net.UDPConn
	select {
	case remote = <-created:
	case <-time.After(5 * time.Second):
		t.Fatal("the outbound packet connection was never created")
	}
	t.Cleanup(func() { _ = remote.Close() })

	sender, err := net.ListenPacket("udp4", "127.0.0.1:0")
	require.NoError(t, err)
	t.Cleanup(func() { _ = sender.Close() })
	stopSending := make(chan struct{})
	sendingDone := make(chan struct{})
	go func() {
		defer close(sendingDone)
		ticker := time.NewTicker(timeout / 6)
		defer ticker.Stop()
		for {
			select {
			case <-stopSending:
				return
			case <-ticker.C:
				_, _ = sender.WriteTo([]byte("probe"), remote.LocalAddr())
			}
		}
	}()

	require.Never(t, func() bool { return traffic.ConnectionsLen() == 0 }, 3*timeout, 20*time.Millisecond,
		"a UDP flow carrying datagrams must not be closed by its idle timeout")
	close(stopSending)
	<-sendingDone
	require.Eventually(t, func() bool { return traffic.ConnectionsLen() == 0 }, 3*time.Second, 10*time.Millisecond,
		"after the datagrams stop, the same udp_timeout must release the flow")
}
