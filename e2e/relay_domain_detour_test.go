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
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// Independent review regression for the one acceptance clause no existing candidate test covered with a
// real detour: a SOCKS5 server announces a DOMAIN relay (BND.ADDR) and the downstream SOCKS outbound
// reaches the relay through a real Selector detour. The relay name must be resolved by the detour's
// dialer layer (a hosts policy here), not treated as the configured server's IP, and UDP must flow.

type domainRelaySocksExit struct {
	tcpListener net.Listener
	udpSocket   *net.UDPConn
	relayDomain string

	access    sync.Mutex
	datagrams []rawWireDatagram
}

func newDomainRelaySocksExit(t *testing.T, relayDomain string) *domainRelaySocksExit {
	t.Helper()
	tcpListener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	udpSocket, err := net.ListenUDP("udp4", &net.UDPAddr{IP: net.IPv4(127, 0, 0, 1)})
	require.NoError(t, err)
	relay := &domainRelaySocksExit{tcpListener: tcpListener, udpSocket: udpSocket, relayDomain: relayDomain}
	go relay.serveTCP()
	go relay.serveUDP()
	t.Cleanup(func() {
		_ = tcpListener.Close()
		_ = udpSocket.Close()
	})
	return relay
}

func (r *domainRelaySocksExit) port() uint16 {
	return uint16(r.tcpListener.Addr().(*net.TCPAddr).Port)
}

func (r *domainRelaySocksExit) snapshot() []rawWireDatagram {
	r.access.Lock()
	defer r.access.Unlock()
	return append([]rawWireDatagram(nil), r.datagrams...)
}

func (r *domainRelaySocksExit) waitForDatagram(t *testing.T) rawWireDatagram {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		datagrams := r.snapshot()
		if len(datagrams) >= 1 {
			return datagrams[0]
		}
		if time.Now().After(deadline) {
			t.Fatal("the domain relay never received a datagram through the detour")
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func (r *domainRelaySocksExit) serveTCP() {
	for {
		conn, err := r.tcpListener.Accept()
		if err != nil {
			return
		}
		go r.handleTCP(conn)
	}
}

func (r *domainRelaySocksExit) handleTCP(conn net.Conn) {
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
	if _, err := readSocksTarget(conn, atyp); err != nil {
		return
	}
	if command != 0x03 {
		_, _ = conn.Write([]byte{0x05, 0x07, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
		return
	}
	relayPort := uint16(r.udpSocket.LocalAddr().(*net.UDPAddr).Port)
	reply := []byte{0x05, 0x00, 0x00, 0x03, byte(len(r.relayDomain))}
	reply = append(reply, r.relayDomain...)
	reply = binary.BigEndian.AppendUint16(reply, relayPort)
	if _, err := conn.Write(reply); err != nil {
		return
	}
	_, _ = io.Copy(io.Discard, conn)
}

func (r *domainRelaySocksExit) serveUDP() {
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
		record := rawWireDatagram{
			protocol: "socks-udp",
			atyp:     atyp,
			host:     host,
			port:     port,
			payload:  append([]byte(nil), payload...),
		}
		r.access.Lock()
		r.datagrams = append(r.datagrams, record)
		r.access.Unlock()
		reply := encodeRawSocksUDP(atyp, host, port, payload)
		_, _ = r.udpSocket.WriteToUDP(reply, from)
	}
}

const domainRelayDetourDeviceConfig = `{
  "log": {"level": "%s"},
  "dns": {
    "servers": [
      {"tag": "static", "type": "hosts",
       "predefined": {"owned-e2e.test": "127.0.0.1", "relay.local.test": "127.0.0.1"}}
    ]
  },
  "inbounds": [
    {"type": "socks", "tag": "device-in", "listen": "127.0.0.1", "listen_port": %d, "udp_timeout": "30s"}
  ],
  "outbounds": [
    {"type": "direct", "tag": "via-direct", "domain_resolver": "static"},
    {"type": "selector", "tag": "via", "outbounds": ["via-direct"]},
    {"type": "socks", "tag": "exit", "server": "127.0.0.1", "server_port": %d, "version": "5",
     "domain_resolver": "static", "destination_dns_ownership": true, "detour": "via"}
  ],
  "route": {"final": "exit"}
}`

func TestRelayDomainBNDThroughRealDetourGroup(t *testing.T) {
	relay := newDomainRelaySocksExit(t, "relay.local.test")
	devicePort := freePort(t)
	device := startChain(t, fmt.Sprintf(domainRelayDetourDeviceConfig, chainLogLevel, devicePort, int(relay.port())))
	require.NotNil(t, device)

	target := M.ParseSocksaddrHostPort("owned-e2e.test", 5353)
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
	inbound.enqueue(target, []byte("relay-domain-probe"))
	go device.router().RoutePacketConnectionEx(context.Background(), inbound, metadata, func(err error) {
		select {
		case closed <- err:
		default:
		}
	})

	got := relay.waitForDatagram(t)
	require.Equal(t, "socks-udp", got.protocol)
	require.Equal(t, byte(0x01), got.atyp, "ownership must still put the resolved destination address on the wire")
	require.Equal(t, "127.0.0.1", got.host)
	require.Equal(t, uint16(5353), got.port)
	require.Equal(t, "relay-domain-probe", string(got.payload))

	select {
	case written := <-inbound.written:
		require.Equal(t, "relay-domain-probe", string(written.payload))
		require.Equal(t, "owned-e2e.test:5353", written.destination.String())
	case <-time.After(10 * time.Second):
		t.Fatal("no reply came back from the relay reached through its server-announced DOMAIN address")
	}

	_ = inbound.Close()
	select {
	case <-closed:
	case <-time.After(10 * time.Second):
		t.Fatal("the routed packet flow did not close")
	}
}
