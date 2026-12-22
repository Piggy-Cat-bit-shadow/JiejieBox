package e2e

import (
	"encoding/binary"
	"fmt"
	"io"
	"net"
	"net/netip"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// The real-Box companion to protocol/socks' packet-ownership tests.
//
//	client --SOCKS5 UDP, domain--> device Box --SOCKS5 UDP, ADDRESS--> exit Box --direct--> UDP echo
//
// The device's SOCKS outbound declares destination_dns_ownership with a hosts resolver. The exit is
// a real second Box whose flow tracker observes the destination of the packet connection it was
// handed: it must be the resolved address, not the user's name.
//
// A SOCKS-inbound packet session runs the route-level per-datagram guard, which authorises the name
// to a concrete literal before the outbound sees the write. The guard also remembers the
// app-facing original destination, and route's upload decorator forwards that provenance to the
// outbound (adapter.PacketOriginalDestinationWriter). The authorised IP stays the wire target,
// while a single-domain flow keeps its domain reply attribution. Only a literal the CLIENT itself
// sends to that endpoint conflicts with the name and falls back to the numeric source (see
// TestUDPOwnershipMixedDomainAndLiteralThroughTheGuard below).

const udpOwnershipExitConfig = `{
  "log": {"level": "%s"},
  "dns": {
    "servers": [
      {"tag": "static", "type": "hosts",
       "predefined": {"owned-e2e.test": "127.0.0.1", "fip-udp.test": "127.0.0.1"}}
    ],
    "final": "static"
  },
  "inbounds": [
    {"type": "socks", "tag": "exit-in", "listen": "127.0.0.1", "listen_port": %d, "udp_timeout": "30s"}
  ],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`

const udpOwnershipDeviceConfig = `{
  "log": {"level": "%s"},
  "dns": {
    "servers": [
      {"tag": "static", "type": "hosts", "predefined": {"owned-e2e.test": "127.0.0.1"}}
    ]
  },
  "inbounds": [
    {"type": "socks", "tag": "device-in", "listen": "127.0.0.1", "listen_port": %d, "udp_timeout": "30s"}
  ],
  "outbounds": [
    {"type": "socks", "tag": "exit", "server": "127.0.0.1", "server_port": %d, "version": "5",
     "domain_resolver": "static", "destination_dns_ownership": %t%s}
  ],
  "route": {"final": "exit"}
}`

const udpOwnershipFakeIPDeviceConfig = `{
  "log": {"level": "%s"},
  "dns": {
    "servers": [
      {"tag": "fake", "type": "fakeip", "inet4_range": "198.18.0.0/15"},
      {"tag": "static", "type": "hosts", "predefined": {"fip-udp.test": "127.0.0.1"}}
    ],
    "rules": [{"domain": ["fip-udp.test"], "server": "fake"}],
    "final": "static",
    "reverse_mapping": true
  },
  "inbounds": [
    {"type": "socks", "tag": "device-in", "listen": "127.0.0.1", "listen_port": %d, "udp_timeout": "30s"}
  ],
  "outbounds": [
    {"type": "socks", "tag": "exit", "server": "127.0.0.1", "server_port": %d, "version": "5",
     "domain_resolver": "static", "destination_dns_ownership": true}
  ],
  "route": {"final": "exit"}
}`

type ownedSocksUDPConn struct {
	conn        net.Conn
	destination M.Socksaddr
}

func dialSocksUDPTo(t *testing.T, proxyAddress string, destination M.Socksaddr) *ownedSocksUDPConn {
	t.Helper()
	control := dialSocks5Command(t, proxyAddress, 0x03)
	require.NotNil(t, control)
	t.Cleanup(func() { _ = control.Close() })
	relay := control.RemoteAddr().String()
	if control.relayAddress.IsValid() {
		relay = netip.AddrPortFrom(control.relayAddress.Addr().Unmap(), control.relayAddress.Port()).String()
	}
	conn, err := net.Dial("udp", relay)
	require.NoError(t, err)
	t.Cleanup(func() { _ = conn.Close() })
	return &ownedSocksUDPConn{conn: conn, destination: destination}
}

func dialDomainSocksUDP(t *testing.T, proxyAddress, host string, port uint16) *ownedSocksUDPConn {
	t.Helper()
	return dialSocksUDPTo(t, proxyAddress, M.ParseSocksaddrHostPort(host, port))
}

func (c *ownedSocksUDPConn) Write(payload []byte) (int, error) {
	header := []byte{0x00, 0x00, 0x00}
	destination := c.destination
	if destination.IsDomain() {
		header = append(header, 0x03, byte(len(destination.Fqdn)))
		header = append(header, destination.Fqdn...)
	} else if destination.Addr.Is4() {
		header = append(header, 0x01)
		header = append(header, destination.Addr.AsSlice()...)
	} else {
		header = append(header, 0x04)
		header = append(header, destination.Addr.AsSlice()...)
	}
	header = binary.BigEndian.AppendUint16(header, destination.Port)
	_, err := c.conn.Write(append(header, payload...))
	if err != nil {
		return 0, err
	}
	return len(payload), nil
}

// writeTo frames one datagram for a specific destination on the same association.
func (c *ownedSocksUDPConn) writeTo(destination M.Socksaddr, payload []byte) (int, error) {
	c.destination = destination
	return c.Write(payload)
}

func (c *ownedSocksUDPConn) Read() (payload []byte, atyp byte, host string, port uint16, err error) {
	framed := make([]byte, 65535)
	n, err := c.conn.Read(framed)
	if err != nil {
		return nil, 0, "", 0, err
	}
	if n < 4 {
		return nil, 0, "", 0, fmt.Errorf("short SOCKS5 UDP reply: %d bytes", n)
	}
	if framed[2] != 0 {
		return nil, 0, "", 0, fmt.Errorf("unexpected SOCKS5 UDP fragment %d", framed[2])
	}
	atyp = framed[3]
	offset := 4
	switch atyp {
	case 0x01:
		if n < offset+4+2 {
			return nil, 0, "", 0, io.ErrUnexpectedEOF
		}
		host = netip.AddrFrom4([4]byte(framed[offset : offset+4])).String()
		offset += 4
	case 0x04:
		if n < offset+16+2 {
			return nil, 0, "", 0, io.ErrUnexpectedEOF
		}
		host = netip.AddrFrom16([16]byte(framed[offset : offset+16])).String()
		offset += 16
	case 0x03:
		if n < offset+1 {
			return nil, 0, "", 0, io.ErrUnexpectedEOF
		}
		length := int(framed[offset])
		offset++
		if n < offset+length+2 {
			return nil, 0, "", 0, io.ErrUnexpectedEOF
		}
		host = string(framed[offset : offset+length])
		offset += length
	default:
		return nil, 0, "", 0, fmt.Errorf("unsupported SOCKS5 UDP address type %d", atyp)
	}
	port = binary.BigEndian.Uint16(framed[offset : offset+2])
	offset += 2
	return append([]byte(nil), framed[offset:n]...), atyp, host, port, nil
}

func TestUDPDestinationDNSOwnershipReachesTheExitAsAnAddress(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	exitPort := freePort(t)
	devicePort := freePort(t)
	exit := startChain(t, fmt.Sprintf(udpOwnershipExitConfig, chainLogLevel, exitPort))
	device := startChain(t, fmt.Sprintf(udpOwnershipDeviceConfig, chainLogLevel, devicePort, exitPort, true, ""))

	client := dialDomainSocksUDP(t, fmt.Sprintf("127.0.0.1:%d", devicePort), "owned-e2e.test", echoPort)
	require.NoError(t, client.conn.SetDeadline(time.Now().Add(15*time.Second)))
	payload := []byte("owned-udp-e2e")
	_, err := client.Write(payload)
	require.NoError(t, err)

	got, atyp, host, port, err := client.Read()
	require.NoError(t, err, "the UDP datagram through the ownership chain must return")
	require.Equal(t, payload, got)
	require.Equal(t, "owned-e2e.test", host,
		"the guard-authorised literal carries the original-domain provenance; the reply must be the name (atyp=%d)", atyp)
	require.EqualValues(t, echoPort, port)

	flows := exit.tracker.waitForFlows(t, 1, 10*time.Second)
	var exitDestinations []string
	for _, flow := range flows {
		exitDestinations = append(exitDestinations, flow.Destination)
	}
	require.Contains(t, exitDestinations, fmt.Sprintf("127.0.0.1:%d", echoPort),
		"the exit peer must be asked for the resolved ADDRESS, not the user's name: %v", exitDestinations)
	require.NotContains(t, fmt.Sprintf("%v", exitDestinations), "owned-e2e.test",
		"the user's NAME must not cross the exit boundary: %v", exitDestinations)

	// The device flow metadata keeps the name: ownership changes the wire target, not the identity
	// the route decision was made for.
	deviceFlows := device.tracker.waitForFlows(t, 1, 10*time.Second)
	require.NotEmpty(t, deviceFlows)
	require.Equal(t, fmt.Sprintf("owned-e2e.test:%d", echoPort), deviceFlows[0].Destination)
}

// Same stand with the device's SOCKS outbound in UoT v2 non-connect mode: the exit must still be
// asked for the resolved address in EVERY tunnelled frame, while the guard provenance keeps the
// single-domain reply attributed to the name.
func TestUoTDestinationDNSOwnershipReachesTheExitAsAnAddress(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	exitPort := freePort(t)
	devicePort := freePort(t)
	exit := startChain(t, fmt.Sprintf(udpOwnershipExitConfig, chainLogLevel, exitPort))
	uotOptions := `, "udp_over_tcp": {"enabled": true, "version": 2}`
	device := startChain(t, fmt.Sprintf(udpOwnershipDeviceConfig, chainLogLevel, devicePort, exitPort, true, uotOptions))

	client := dialDomainSocksUDP(t, fmt.Sprintf("127.0.0.1:%d", devicePort), "owned-e2e.test", echoPort)
	require.NoError(t, client.conn.SetDeadline(time.Now().Add(15*time.Second)))
	payload := []byte("owned-uot-e2e")
	_, err := client.Write(payload)
	require.NoError(t, err)

	got, _, host, port, err := client.Read()
	require.NoError(t, err, "the UoT datagram through the ownership chain must return")
	require.Equal(t, payload, got)
	require.Equal(t, "owned-e2e.test", host)
	require.EqualValues(t, echoPort, port)

	flows := exit.tracker.waitForFlows(t, 1, 10*time.Second)
	var exitDestinations []string
	for _, flow := range flows {
		exitDestinations = append(exitDestinations, flow.Destination)
	}
	require.Contains(t, exitDestinations, fmt.Sprintf("127.0.0.1:%d", echoPort),
		"the UoT frames must name the resolved ADDRESS: %v", exitDestinations)
	require.NotContains(t, fmt.Sprintf("%v", exitDestinations), "owned-e2e.test")

	deviceFlows := device.tracker.waitForFlows(t, 1, 10*time.Second)
	require.NotEmpty(t, deviceFlows)
	require.Equal(t, fmt.Sprintf("owned-e2e.test:%d", echoPort), deviceFlows[0].Destination)
}

// TestUDPOwnershipMixedDomainAndLiteralThroughTheGuard contrasts the two owners on the real Box:
// the guard's own literalization of a domain keeps the name (previous two tests), but a literal
// the CLIENT actually sends to the same endpoint conflicts with it and replies numerically.
func TestUDPOwnershipMixedDomainAndLiteralThroughTheGuard(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	domain := M.ParseSocksaddrHostPort("owned-e2e.test", echoPort)
	literal := M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), echoPort)

	for _, testCase := range []struct {
		name  string
		extra string
	}{
		{"native", ""},
		{"uot", `, "udp_over_tcp": {"enabled": true, "version": 2}`},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			exitPort := freePort(t)
			devicePort := freePort(t)
			_ = startChain(t, fmt.Sprintf(udpOwnershipExitConfig, chainLogLevel, exitPort))
			_ = startChain(t, fmt.Sprintf(udpOwnershipDeviceConfig, chainLogLevel, devicePort, exitPort, true, testCase.extra))
			client := dialSocksUDPTo(t, fmt.Sprintf("127.0.0.1:%d", devicePort), domain)
			require.NoError(t, client.conn.SetDeadline(time.Now().Add(15*time.Second)))

			_, err := client.Write([]byte("via-domain"))
			require.NoError(t, err)
			got, _, host, _, err := client.Read()
			require.NoError(t, err)
			require.Equal(t, "via-domain", string(got))
			require.Equal(t, "owned-e2e.test", host,
				"a single domain through the guard is not a literal-owner conflict")

			_, err = client.writeTo(literal, []byte("via-literal"))
			require.NoError(t, err)
			got, _, host, _, err = client.Read()
			require.NoError(t, err)
			require.Equal(t, "via-literal", string(got))
			require.Equal(t, "127.0.0.1", host,
				"a literal the client itself sent to the same endpoint conflicts with the domain attribution")
		})
	}
}

// FakeIP + ownership on a packet flow: the app addresses the synthetic placeholder; the router
// recovers the name; the SOCKS outbound resolves that name through its own policy and sends the
// real address; the reply must reach the app addressed from the placeholder it used.
func TestFakeIPUDPDestinationOwnershipRoundTrip(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	exitPort := freePort(t)
	devicePort := freePort(t)
	exit := startChain(t, fmt.Sprintf(udpOwnershipExitConfig, chainLogLevel, exitPort))
	device := startChain(t, fmt.Sprintf(udpOwnershipFakeIPDeviceConfig, chainLogLevel, devicePort, exitPort))

	fakeIP := fipAsk(t, device, "fip-udp.test", 1)
	require.True(t, netip.MustParsePrefix("198.18.0.0/15").Contains(fakeIP),
		"the fakeip server must hand out an address inside its own range, got %s", fakeIP)

	client := dialSocksUDPTo(t, fmt.Sprintf("127.0.0.1:%d", devicePort), M.SocksaddrFrom(fakeIP, echoPort))
	require.NoError(t, client.conn.SetDeadline(time.Now().Add(15*time.Second)))
	payload := []byte("owned-fakeip-e2e")
	_, err := client.Write(payload)
	require.NoError(t, err)

	got, _, host, port, err := client.Read()
	require.NoError(t, err, "the FakeIP UDP datagram through the ownership chain must return")
	require.Equal(t, payload, got)
	require.Equal(t, fakeIP.String(), host,
		"the reply must be presented from the placeholder the application used")
	require.EqualValues(t, echoPort, port)

	flows := exit.tracker.waitForFlows(t, 1, 10*time.Second)
	var exitDestinations []string
	for _, flow := range flows {
		exitDestinations = append(exitDestinations, flow.Destination)
	}
	require.Contains(t, exitDestinations, fmt.Sprintf("127.0.0.1:%d", echoPort),
		"the exit must receive the real address the local policy chose: %v", exitDestinations)
	require.NotContains(t, fmt.Sprintf("%v", exitDestinations), "fip-udp.test")
	require.NotContains(t, fmt.Sprintf("%v", exitDestinations), fakeIP.String())

	deviceFlows := device.tracker.waitForFlows(t, 1, 10*time.Second)
	var fakeIPFlow *flowRecord
	for index := range deviceFlows {
		if deviceFlows[index].FakeIP {
			fakeIPFlow = &deviceFlows[index]
			break
		}
	}
	require.NotNil(t, fakeIPFlow, "the device must record this as a FakeIP flow: %s", formatFlows(deviceFlows))
	require.Equal(t, fmt.Sprintf("fip-udp.test:%d", echoPort), fakeIPFlow.Destination)
	require.Equal(t, fmt.Sprintf("%s:%d", fakeIP, echoPort), fakeIPFlow.OriginDestination)
}

// The control: with destination_dns_ownership OFF the same configuration must still work.
//
// (This is a round-trip control, not a wire-form assertion. A SOCKS-inbound packet session has the
// route-level per-datagram guard, which resolves a domain destination before the outbound sees it;
// the direct wire-form controls are the protocol/socks tests that call the outbound itself.)
func TestWithoutOwnershipUDPDomainStillRoundTrips(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	exitPort := freePort(t)
	devicePort := freePort(t)
	_ = startChain(t, fmt.Sprintf(udpOwnershipExitConfig, chainLogLevel, exitPort))
	_ = startChain(t, fmt.Sprintf(udpOwnershipDeviceConfig, chainLogLevel, devicePort, exitPort, false, ""))

	client := dialDomainSocksUDP(t, fmt.Sprintf("127.0.0.1:%d", devicePort), "owned-e2e.test", echoPort)
	require.NoError(t, client.conn.SetDeadline(time.Now().Add(15*time.Second)))
	payload := []byte("not-owned-e2e")
	_, err := client.Write(payload)
	require.NoError(t, err)

	got, _, _, port, err := client.Read()
	require.NoError(t, err, "the un-owned UDP chain must still complete")
	require.Equal(t, payload, got)
	require.EqualValues(t, echoPort, port)
}
