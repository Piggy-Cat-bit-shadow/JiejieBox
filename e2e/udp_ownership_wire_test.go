package e2e

import (
	"context"
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/uot"

	"github.com/stretchr/testify/require"
)

// Wire observation for CH-DNS-01/02 at the real Box level.
//
// A raw SOCKS5 exit is deliberately NOT a Box: it records the destination in the SOCKS5 UDP request
// header (or the UoT frame) BEFORE anything could resolve the name, then echoes the payload back
// with the source address it received. The ingress is a synthetic packet connection routed directly
// through the device Box's router with metadata.UoTDatagramDestinations unset - the per-datagram
// packet-destination guard only exists for ingress protocols that declare it, and would otherwise
// resolve the name before the outbound ever saw it. That makes the wire form observed here the
// outbound's own decision.

type rawWireDatagram struct {
	protocol           string
	requestDestination string
	requestIsConnect   bool
	atyp               byte
	host               string
	port               uint16
	payload            []byte
}

type rawSocksUDPExit struct {
	tcpListener net.Listener
	udpSocket   *net.UDPConn

	access    sync.Mutex
	datagrams []rawWireDatagram
}

func newRawSocksUDPExit(t *testing.T) *rawSocksUDPExit {
	t.Helper()
	tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	udpSocket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	relay := &rawSocksUDPExit{tcpListener: tcpListener, udpSocket: udpSocket}
	go relay.serveTCP()
	go relay.serveUDP()
	t.Cleanup(func() {
		_ = tcpListener.Close()
		_ = udpSocket.Close()
	})
	return relay
}

func (r *rawSocksUDPExit) port() uint16 {
	return uint16(r.tcpListener.Addr().(*net.TCPAddr).Port)
}

func (r *rawSocksUDPExit) record(datagram rawWireDatagram) {
	r.access.Lock()
	r.datagrams = append(r.datagrams, datagram)
	r.access.Unlock()
}

func (r *rawSocksUDPExit) snapshot() []rawWireDatagram {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]rawWireDatagram(nil), r.datagrams...)
}

func (r *rawSocksUDPExit) count() int {
	r.access.Lock()
	defer r.access.Unlock()
	return len(r.datagrams)
}

func (r *rawSocksUDPExit) waitForDatagrams(t *testing.T, count int, timeout time.Duration) []rawWireDatagram {
	t.Helper()
	deadline := time.Now().Add(timeout)
	for {
		datagrams := r.snapshot()
		if len(datagrams) >= count {
			return datagrams
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out after %s waiting for %d wire datagram(s), saw %d: %+v", timeout, count, len(datagrams), datagrams)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (r *rawSocksUDPExit) serveTCP() {
	for {
		conn, err := r.tcpListener.Accept()
		if err != nil {
			return
		}
		go r.handleTCP(conn)
	}
}

func (r *rawSocksUDPExit) handleTCP(conn net.Conn) {
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(30 * time.Second))

	header := make([]byte, 2)
	if _, err := io.ReadFull(conn, header); err != nil || header[0] != 0x05 {
		return
	}
	if _, err := io.ReadFull(conn, make([]byte, int(header[1]))); err != nil {
		return
	}
	if _, err := conn.Write([]byte{0x05, 0x00}); err != nil {
		return
	}
	requestHeader := make([]byte, 4)
	if _, err := io.ReadFull(conn, requestHeader); err != nil {
		return
	}
	command, atyp := requestHeader[1], requestHeader[3]
	target, err := readSocksTarget(conn, atyp)
	if err != nil {
		return
	}
	switch command {
	case 0x03:
		// UDP ASSOCIATE: reply with the real relay endpoint.
		relayPort := uint16(r.udpSocket.LocalAddr().(*net.UDPAddr).Port)
		reply := []byte{0x05, 0x00, 0x00, 0x01, 127, 0, 0, 1}
		reply = binary.BigEndian.AppendUint16(reply, relayPort)
		if _, err = conn.Write(reply); err != nil {
			return
		}
		_, _ = io.Copy(io.Discard, conn)
	case 0x01:
		if target.isDomain && (target.domain == uot.MagicAddress || target.domain == uot.LegacyMagicAddress) {
			// UoT: the SOCKS CONNECT is only the carrier; the real request header follows.
			if _, err = conn.Write([]byte{0x05, 0x00, 0x00, 0x01, 0, 0, 0, 0, 0, 0}); err != nil {
				return
			}
			r.handleUoT(conn)
			return
		}
		_, _ = conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	default:
		_, _ = conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	}
}

func (r *rawSocksUDPExit) handleUoT(conn net.Conn) {
	request, err := uot.ReadRequest(conn)
	if err != nil {
		return
	}
	serverConn := uot.NewConn(conn, *request)
	buffer := make([]byte, 65535)
	for {
		n, addr, err := serverConn.ReadFrom(buffer)
		if err != nil {
			return
		}
		destination := M.SocksaddrFromNet(addr)
		r.record(rawWireDatagram{
			protocol:           "uot",
			requestDestination: request.Destination.String(),
			requestIsConnect:   request.IsConnect,
			atyp:               wireAddressType(destination),
			host:               destination.AddrString(),
			port:               destination.Port,
			payload:            append([]byte(nil), buffer[:n]...),
		})
		if _, err = serverConn.WriteTo(buffer[:n], destination.NetAddr()); err != nil {
			return
		}
	}
}

func (r *rawSocksUDPExit) serveUDP() {
	buffer := make([]byte, 65535)
	for {
		n, from, err := r.udpSocket.ReadFromUDP(buffer)
		if err != nil {
			return
		}
		atyp, host, port, payload, err := decodeRawSocksUDP(buffer[:n])
		if err != nil {
			continue
		}
		r.record(rawWireDatagram{
			protocol: "socks-udp",
			atyp:     atyp,
			host:     host,
			port:     port,
			payload:  append([]byte(nil), payload...),
		})
		reply := encodeRawSocksUDP(atyp, host, port, payload)
		_, _ = r.udpSocket.WriteToUDP(reply, from)
	}
}

func wireAddressType(destination M.Socksaddr) byte {
	if destination.IsDomain() {
		return 0x03
	}
	if destination.Addr.Is4() {
		return 0x01
	}
	return 0x04
}

func decodeRawSocksUDP(raw []byte) (atyp byte, host string, port uint16, payload []byte, err error) {
	if len(raw) < 4 {
		return 0, "", 0, nil, fmt.Errorf("short SOCKS5 UDP datagram %d", len(raw))
	}
	atyp = raw[3]
	offset := 4
	switch atyp {
	case 0x01:
		if len(raw) < offset+4+2 {
			return 0, "", 0, nil, io.ErrUnexpectedEOF
		}
		host = netip.AddrFrom4([4]byte(raw[offset : offset+4])).String()
		offset += 4
	case 0x04:
		if len(raw) < offset+16+2 {
			return 0, "", 0, nil, io.ErrUnexpectedEOF
		}
		host = netip.AddrFrom16([16]byte(raw[offset : offset+16])).String()
		offset += 16
	case 0x03:
		if len(raw) < offset+1 {
			return 0, "", 0, nil, io.ErrUnexpectedEOF
		}
		length := int(raw[offset])
		offset++
		if len(raw) < offset+length+2 {
			return 0, "", 0, nil, io.ErrUnexpectedEOF
		}
		host = string(raw[offset : offset+length])
		offset += length
	default:
		return 0, "", 0, nil, fmt.Errorf("unsupported SOCKS5 UDP address type %d", atyp)
	}
	port = binary.BigEndian.Uint16(raw[offset : offset+2])
	offset += 2
	return atyp, host, port, raw[offset:], nil
}

func encodeRawSocksUDP(atyp byte, host string, port uint16, payload []byte) []byte {
	reply := []byte{0x00, 0x00, 0x00}
	switch atyp {
	case 0x01, 0x04:
		address := netip.MustParseAddr(host)
		reply = append(reply, atyp)
		reply = append(reply, address.AsSlice()...)
	case 0x03:
		reply = append(reply, 0x03, byte(len(host)))
		reply = append(reply, host...)
	}
	reply = binary.BigEndian.AppendUint16(reply, port)
	return append(reply, payload...)
}

// syntheticPacketConn is the ingress packet connection: it returns the destination the test puts
// on each datagram (a domain, or a literal) and records what the router writes back. It does not
// declare UoTDatagramDestinations, so the route does not run the per-datagram guard that would
// resolve a domain before the outbound sees it.
type syntheticPacketConn struct {
	incoming chan *N.PacketBuffer
	written  chan syntheticWritten
	closed   chan struct{}
	once     sync.Once
}

type syntheticWritten struct {
	destination M.Socksaddr
	payload     []byte
}

func newSyntheticPacketConn() *syntheticPacketConn {
	return &syntheticPacketConn{
		incoming: make(chan *N.PacketBuffer, 16),
		written:  make(chan syntheticWritten, 16),
		closed:   make(chan struct{}),
	}
}

func (c *syntheticPacketConn) enqueue(destination M.Socksaddr, payload []byte) {
	buffer := buf.NewSize(len(payload))
	_, _ = buffer.Write(payload)
	c.incoming <- &N.PacketBuffer{Buffer: buffer, Destination: destination}
}

func (c *syntheticPacketConn) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	select {
	case <-c.closed:
		return M.Socksaddr{}, io.EOF
	case packet := <-c.incoming:
		_, err := buffer.Write(packet.Buffer.Bytes())
		destination := packet.Destination
		packet.Buffer.Release()
		N.PutPacketBuffer(packet)
		if err != nil {
			return M.Socksaddr{}, err
		}
		return destination, nil
	}
}

func (c *syntheticPacketConn) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	payload := append([]byte(nil), buffer.Bytes()...)
	buffer.Release()
	select {
	case c.written <- syntheticWritten{destination: destination, payload: payload}:
	default:
	}
	return nil
}

func (c *syntheticPacketConn) Close() error {
	c.once.Do(func() { close(c.closed) })
	return nil
}

func (c *syntheticPacketConn) LocalAddr() net.Addr {
	return &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1), Port: 40000}
}

func (c *syntheticPacketConn) SetDeadline(time.Time) error      { return nil }
func (c *syntheticPacketConn) SetReadDeadline(time.Time) error  { return nil }
func (c *syntheticPacketConn) SetWriteDeadline(time.Time) error { return nil }

var _ N.PacketConn = (*syntheticPacketConn)(nil)

// wireObservationCase drives one datagram through a freshly started device Box and asserts the
// raw relay saw the expected form before any DNS, and that the router got a reply with the
// expected address semantics.
func wireObservationCase(t *testing.T, relay *rawSocksUDPExit, ownership bool, uotOptions string, target M.Socksaddr, wantProtocol string, wantATYP byte, wantHost string, wantRequestDestination string, wantReplyDestination string) {
	t.Helper()
	devicePort := freePort(t)
	device := startChain(t, fmt.Sprintf(udpOwnershipDeviceConfig, chainLogLevel, devicePort, int(relay.port()), ownership, uotOptions))
	require.NotNil(t, device)

	base := relay.count()
	inbound := newSyntheticPacketConn()
	closed := make(chan error, 2)
	metadata := adapter.InboundContext{
		Network:           N.NetworkUDP,
		Inbound:           "synthetic-in",
		InboundType:       "synthetic",
		Source:            M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 50000),
		Destination:       target,
		OriginDestination: target,
	}
	inbound.enqueue(target, []byte("wire-probe"))
	go device.router().RoutePacketConnectionEx(context.Background(), inbound, metadata, func(err error) {
		select {
		case closed <- err:
		default:
		}
	})

	datagrams := relay.waitForDatagrams(t, base+1, 10*time.Second)
	got := datagrams[base]
	require.Equal(t, wantProtocol, got.protocol)
	require.Equal(t, wantATYP, got.atyp, "raw relay saw the wrong address type: %+v", got)
	require.Equal(t, wantHost, got.host, "raw relay saw the wrong host: %+v", got)
	require.Equal(t, target.Port, got.port)
	require.Equal(t, "wire-probe", string(got.payload))
	if wantProtocol == "uot" {
		require.False(t, got.requestIsConnect, "the non-connect UoT session must stay non-connect")
		require.Equal(t, wantRequestDestination, got.requestDestination,
			"the UoT request header must name the same owned destination")
	}

	select {
	case written := <-inbound.written:
		require.Equal(t, "wire-probe", string(written.payload))
		require.Equal(t, wantReplyDestination, written.destination.String(),
			"the reply destination returned to the ingress has the wrong address semantics")
	case <-time.After(10 * time.Second):
		t.Fatal("the router never wrote the echoed datagram back to the ingress")
	}

	_ = inbound.Close()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the routed packet flow did not close")
	}
}

func TestUDPOwnershipNativeWireBeforeAnyExitDNS(t *testing.T) {
	relay := newRawSocksUDPExit(t)
	domainTarget := M.ParseSocksaddrHostPort("owned-e2e.test", 5353)
	literalTarget := M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 5353)

	for _, testCase := range []struct {
		name                 string
		ownership            bool
		target               M.Socksaddr
		wantATYP             byte
		wantHost             string
		wantReplyDestination string
	}{
		{"ownership_on_domain", true, domainTarget, 0x01, "127.0.0.1", "owned-e2e.test:5353"},
		{"ownership_off_domain", false, domainTarget, 0x03, "owned-e2e.test", "owned-e2e.test:5353"},
		{"ownership_on_literal_ip", true, literalTarget, 0x01, "127.0.0.1", "127.0.0.1:5353"},
		{"ownership_off_literal_ip", false, literalTarget, 0x01, "127.0.0.1", "127.0.0.1:5353"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			wireObservationCase(t, relay, testCase.ownership, "", testCase.target,
				"socks-udp", testCase.wantATYP, testCase.wantHost, "", testCase.wantReplyDestination)
		})
	}
}

func TestUoTOwnershipWireBeforeAnyExitDNS(t *testing.T) {
	relay := newRawSocksUDPExit(t)
	domainTarget := M.ParseSocksaddrHostPort("owned-e2e.test", 5353)
	literalTarget := M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), 5353)
	const uotOptions = `, "udp_over_tcp": {"enabled": true, "version": 2}`

	for _, testCase := range []struct {
		name                   string
		ownership              bool
		target                 M.Socksaddr
		wantATYP               byte
		wantHost               string
		wantRequestDestination string
		wantReplyDestination   string
	}{
		{"ownership_on_domain", true, domainTarget, 0x01, "127.0.0.1", "127.0.0.1:5353", "owned-e2e.test:5353"},
		{"ownership_off_domain", false, domainTarget, 0x03, "owned-e2e.test", "owned-e2e.test:5353", "owned-e2e.test:5353"},
		{"ownership_on_literal_ip", true, literalTarget, 0x01, "127.0.0.1", "127.0.0.1:5353", "127.0.0.1:5353"},
		{"ownership_off_literal_ip", false, literalTarget, 0x01, "127.0.0.1", "127.0.0.1:5353", "127.0.0.1:5353"},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			wireObservationCase(t, relay, testCase.ownership, uotOptions, testCase.target,
				"uot", testCase.wantATYP, testCase.wantHost, testCase.wantRequestDestination, testCase.wantReplyDestination)
		})
	}
}
