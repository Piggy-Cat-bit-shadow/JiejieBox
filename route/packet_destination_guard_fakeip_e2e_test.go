package route

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// guardFakeIPClientConn is the app-side side of a TUN-shaped packet flow. The
// app writes datagrams addressed to the FakeIP placeholder; replies delivered
// by the outbound through the whole NAT chain are recorded here.
type guardFakeIPClientConn struct {
	uploads  chan M.Socksaddr
	payloads chan []byte
	replies  chan guardFakeIPClientReply
	closed   chan struct{}
	once     sync.Once
}

type guardFakeIPClientReply struct {
	payload     []byte
	destination M.Socksaddr
}

func newGuardFakeIPClientConn() *guardFakeIPClientConn {
	return &guardFakeIPClientConn{
		uploads:  make(chan M.Socksaddr, 4),
		payloads: make(chan []byte, 4),
		replies:  make(chan guardFakeIPClientReply, 4),
		closed:   make(chan struct{}),
	}
}

func (c *guardFakeIPClientConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	select {
	case <-c.closed:
		return M.Socksaddr{}, net.ErrClosed
	case destination := <-c.uploads:
		payload := <-c.payloads
		_, _ = buffer.Write(payload)
		return destination, nil
	}
}

func (c *guardFakeIPClientConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	payload := append([]byte(nil), buffer.Bytes()...)
	buffer.Release()
	select {
	case <-c.closed:
		return net.ErrClosed
	default:
	}
	c.replies <- guardFakeIPClientReply{payload: payload, destination: destination}
	return nil
}

func (c *guardFakeIPClientConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *guardFakeIPClientConn) LocalAddr() net.Addr              { return &net.UDPAddr{} }
func (c *guardFakeIPClientConn) SetDeadline(time.Time) error      { return nil }
func (c *guardFakeIPClientConn) SetReadDeadline(time.Time) error  { return nil }
func (c *guardFakeIPClientConn) SetWriteDeadline(time.Time) error { return nil }

// guardEchoUDPOutbound both reads the packet handed on by the guard and writes
// the real UDP echo reply back through the same guarded/NAT chain, so the
// reply path is exercised rather than a recording-only fake.
type guardEchoUDPOutbound struct {
	adapter.Outbound
	tag        string
	wireTarget *net.UDPAddr
}

func (o *guardEchoUDPOutbound) Tag() string       { return o.tag }
func (o *guardEchoUDPOutbound) Type() string      { return "guard-fakeip-echo" }
func (o *guardEchoUDPOutbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *guardEchoUDPOutbound) NewPacketConnection(_ context.Context, conn N.PacketConn, _ adapter.InboundContext, onClose N.CloseHandlerFunc) {
	defer func() {
		_ = conn.Close()
		if onClose != nil {
			onClose(nil)
		}
	}()
	for {
		packet := buf.NewSize(2048)
		destination, err := conn.ReadPacket(packet)
		if err != nil {
			packet.Release()
			return
		}
		target := o.wireTarget
		if destination.IsIP() {
			target = &net.UDPAddr{
				IP:   net.IP(destination.Addr.AsSlice()),
				Port: int(destination.Port),
			}
		}
		if target == nil {
			packet.Release()
			continue
		}
		socket, dialErr := net.DialUDP("udp4", nil, target)
		if dialErr != nil {
			packet.Release()
			continue
		}
		_ = socket.SetDeadline(time.Now().Add(2 * time.Second))
		_, writeErr := socket.Write(packet.Bytes())
		packet.Release()
		if writeErr != nil {
			_ = socket.Close()
			continue
		}
		reply := make([]byte, 2048)
		n, readErr := socket.Read(reply)
		_ = socket.Close()
		if readErr != nil {
			continue
		}
		replyBuffer := buf.NewSize(n)
		_, _ = replyBuffer.Write(reply[:n])
		// The reply is addressed from the real server address; the FakeIP NAT
		// must map it back to the placeholder the app sent to.
		_ = conn.WritePacket(replyBuffer, destination)
	}
}

func guardStartUDPEchoServer(t *testing.T) *net.UDPAddr {
	t.Helper()
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	go func() {
		buffer := make([]byte, 2048)
		for {
			n, source, readErr := conn.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			_, _ = conn.WriteToUDP(append([]byte("echo:"), buffer[:n]...), source)
		}
	}()
	return conn.LocalAddr().(*net.UDPAddr)
}

func TestPacketDestinationGuardFakeIPReplyNATBidirectional(t *testing.T) {
	const domain = "fakeip-guard.example"
	fakeIP := netip.MustParseAddr("198.18.0.5")
	server := guardStartUDPEchoServer(t)
	serverPort := uint16(server.Port)

	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		domain: {netip.MustParseAddr("127.0.0.1")},
	}}
	store := &f2e2eFakeIPStore{address: fakeIP, domain: domain}
	outbound := &guardEchoUDPOutbound{tag: "direct", wireTarget: server}
	router := &Router{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		dns:    dns,
		dnsTransport: &f2e2eDNSTransportManager{
			fakeIP: &f2e2eFakeIPTransport{store: store},
		},
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{"direct": outbound},
			def:   outbound,
		},
	}
	client := newGuardFakeIPClientConn()
	metadata := adapter.InboundContext{
		Inbound:                 "tun-in",
		InboundType:             C.TypeTun,
		Network:                 N.NetworkUDP,
		Source:                  M.ParseSocksaddr("192.0.2.10:40000"),
		Destination:             M.SocksaddrFrom(fakeIP, serverPort),
		UoTDatagramDestinations: true,
	}
	routeDone := make(chan error, 1)
	go func() {
		routeDone <- router.routePacketConnection(context.Background(), client, metadata, nil)
	}()

	// App -> FakeIP -> guard domain resolution/pinning -> real UDP echo server.
	client.uploads <- M.SocksaddrFrom(fakeIP, serverPort)
	client.payloads <- []byte("ping-fakeip")
	select {
	case reply := <-client.replies:
		require.Equal(t, []byte("echo:ping-fakeip"), reply.payload)
		require.Equal(t, fakeIP, reply.destination.Addr,
			"the reply must be delivered from the FakeIP placeholder, not the pinned concrete address")
		require.Equal(t, serverPort, reply.destination.Port)
	case <-time.After(5 * time.Second):
		t.Fatal("no bidirectional FakeIP reply through the guard")
	}
	_ = client.Close()
	select {
	case err := <-routeDone:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("FakeIP route did not stop after the client closed")
	}
}
