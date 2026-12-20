package openvpn

// Round22 audit: the OpenVPN server endpoint's ListenPacket dropped the destinationAddress that
// ListenPacketWithDestination returns for a domain. Every other endpoint (the OpenVPN client,
// the SSTP base and the MASQUE/IKEv2 servers) wraps the packet conn in a NATPacketConn mapping
// the resolved address back to the requested domain; this server returned the bare iponly conn.
// A router reading the original domain from the packet's destination therefore saw only the
// resolved IP:port. The fake device and DNS router below return a real loopback-independent
// packet: the assertion is on the destination ReadPacket exposes after the production wrapper.

import (
	"context"
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/transport/device"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type round22OVPNDNSRouter struct {
	adapter.DNSRouter
	address netip.Addr
}

func (r round22OVPNDNSRouter) Lookup(ctx context.Context, domain string, options adapter.DNSQueryOptions) ([]netip.Addr, error) {
	return []netip.Addr{r.address}, nil
}

type round22OVPNDevice struct {
	device.Device
	packetConn net.PacketConn
	dials      []M.Socksaddr
}

func (d *round22OVPNDevice) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	d.dials = append(d.dials, destination)
	return d.packetConn, nil
}

type round22OVPNPacketConn struct {
	source net.Addr
}

func (c *round22OVPNPacketConn) ReadFrom(packet []byte) (int, net.Addr, error) {
	n := copy(packet, []byte("round22-packet"))
	return n, c.source, nil
}
func (c *round22OVPNPacketConn) WriteTo(packet []byte, destination net.Addr) (int, error) {
	return len(packet), nil
}
func (c *round22OVPNPacketConn) Close() error                       { return nil }
func (c *round22OVPNPacketConn) LocalAddr() net.Addr                { return &net.UDPAddr{IP: net.IPv4zero, Port: 0} }
func (c *round22OVPNPacketConn) SetDeadline(t time.Time) error      { return nil }
func (c *round22OVPNPacketConn) SetReadDeadline(t time.Time) error  { return nil }
func (c *round22OVPNPacketConn) SetWriteDeadline(t time.Time) error { return nil }

func TestRound22OpenVPNServerListenPacketRestoresTheDomainDestination(t *testing.T) {
	resolved := netip.MustParseAddr("192.0.2.1")
	underlying := &round22OVPNPacketConn{source: net.UDPAddrFromAddrPort(netip.MustParseAddrPort("192.0.2.1:53"))}
	fakeDevice := &round22OVPNDevice{packetConn: underlying}
	endpoint := &ServerEndpoint{
		endpointBase: endpointBase{
			logger: log.NewNOPFactory().NewLogger("openvpn-round22"),
		},
		dnsRouter: round22OVPNDNSRouter{address: resolved},
		device:    fakeDevice,
	}
	endpoint.started.Store(true)

	destination := M.ParseSocksaddrHostPort("target.example", 53)
	packetConn, err := endpoint.ListenPacket(context.Background(), destination)
	require.NoError(t, err)
	defer packetConn.Close()
	require.Len(t, fakeDevice.dials, 1)
	require.Equal(t, resolved, fakeDevice.dials[0].Addr,
		"the domain is resolved before the device is dialled")

	reader, isPacketConn := packetConn.(N.PacketConn)
	require.True(t, isPacketConn, "an endpoint packet conn must expose N.PacketConn")
	buffer := buf.NewSize(64)
	defer buffer.Release()
	readDestination, err := reader.ReadPacket(buffer)
	require.NoError(t, err)
	require.Equal(t, destination.Fqdn, readDestination.Fqdn,
		"the reply from the resolved address must be reported under the original domain")
	require.Equal(t, destination.Port, readDestination.Port)
}
