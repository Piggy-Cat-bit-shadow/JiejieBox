package route

import (
	"context"
	"encoding/binary"
	"io"
	"net"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	socksProtocol "github.com/sagernet/sing-box/protocol/socks"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// guardForwardOutbound is a real UDP sender: every datagram the guarded route
// hands it is written to a real loopback UDP receiver. It is intentionally not
// a recording-only test double, so the receiver's counter proves whether a
// datagram crossed the policy boundary.
type guardForwardOutbound struct {
	adapter.Outbound
	tag           string
	resolveDomain func(string) netip.Addr
}

func (o *guardForwardOutbound) Tag() string       { return o.tag }
func (o *guardForwardOutbound) Type() string      { return "guard-forward" }
func (o *guardForwardOutbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *guardForwardOutbound) NewPacketConnection(_ context.Context, conn N.PacketConn, _ adapter.InboundContext, onClose N.CloseHandlerFunc) {
	for {
		packet := buf.NewSize(2048)
		destination, err := conn.ReadPacket(packet)
		if err != nil {
			packet.Release()
			break
		}
		if destination.IsDomain() && o.resolveDomain != nil {
			resolved := o.resolveDomain(destination.Fqdn)
			if resolved.IsValid() {
				destination = M.SocksaddrFrom(resolved, destination.Port)
			}
		}
		if destination.IsIP() {
			udp, dialErr := net.DialUDP("udp4", nil, &net.UDPAddr{
				IP:   net.IP(destination.Addr.AsSlice()),
				Port: int(destination.Port),
			})
			if dialErr == nil {
				_, _ = udp.Write(packet.Bytes())
				_ = udp.Close()
			}
		}
		packet.Release()
	}
	_ = conn.Close()
	if onClose != nil {
		onClose(nil)
	}
}

type guardPortRuleOptions struct {
	port   uint16
	action option.RuleAction
}

func guardPortRule(t *testing.T, options guardPortRuleOptions) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			Port: badoption.Listable[uint16]{options.port},
		},
		RuleAction: options.action,
	})
	require.NoError(t, err)
	return rule
}

func guardStartUDPReceiver(t *testing.T) (*net.UDPConn, *atomic.Int32) {
	t.Helper()
	return guardStartUDPReceiverOn(t, "127.0.0.1")
}

func guardStartUDPReceiverOn(t *testing.T, address string) (*net.UDPConn, *atomic.Int32) {
	t.Helper()
	return guardStartUDPReceiverOnPort(t, address, 0)
}

func guardStartUDPReceiverOnPort(t *testing.T, address string, port int) (*net.UDPConn, *atomic.Int32) {
	t.Helper()
	conn, count, err := guardTryStartUDPReceiverOnPort(t, address, port)
	require.NoError(t, err)
	return conn, count
}

// guardTryStartUDPReceiverOnPort is the bindable-probe variant used when the
// caller needs to decide whether a second loopback address exists on this host.
func guardTryStartUDPReceiverOnPort(t *testing.T, address string, port int) (*net.UDPConn, *atomic.Int32, error) {
	t.Helper()
	ip := net.ParseIP(address)
	require.NotNil(t, ip)
	conn, err := net.ListenUDP("udp4", &net.UDPAddr{IP: ip, Port: port})
	if err != nil {
		return nil, nil, err
	}
	count := &atomic.Int32{}
	go func() {
		buffer := make([]byte, 2048)
		for {
			n, _, readErr := conn.ReadFromUDP(buffer)
			if readErr != nil {
				return
			}
			if n > 0 {
				count.Add(1)
			}
		}
	}()
	t.Cleanup(func() { _ = conn.Close() })
	return conn, count, nil
}

// guardSOCKS5SendDatagrams completes a real SOCKS5 UDP ASSOCIATE handshake and
// sends datagrams with real SOCKS5 UDP framing through the production inbound.
type guardSOCKS5Datagram struct {
	destination netip.AddrPort
	domain      string
	payload     string
}

func guardSOCKS5SendDatagrams(t *testing.T, inbound adapter.Inbound, datagrams []guardSOCKS5Datagram, between func(index int)) {
	t.Helper()
	tcpListener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer tcpListener.Close()
	clientTCP, err := net.DialTimeout("tcp4", tcpListener.Addr().String(), 3*time.Second)
	require.NoError(t, err)
	defer clientTCP.Close()
	require.NoError(t, clientTCP.SetDeadline(time.Now().Add(5*time.Second)))
	serverTCP, err := tcpListener.Accept()
	require.NoError(t, err)
	serverDone := make(chan struct{})
	go func() {
		defer close(serverDone)
		defer serverTCP.Close()
		inbound.(interface {
			NewConnection(context.Context, net.Conn, adapter.InboundContext, N.CloseHandlerFunc)
		}).NewConnection(context.Background(), serverTCP, adapter.InboundContext{
			Source: M.SocksaddrFromNet(serverTCP.RemoteAddr()).Unwrap(),
		}, nil)
	}()
	_, err = clientTCP.Write([]byte{0x05, 0x01, 0x00})
	require.NoError(t, err)
	greeting := make([]byte, 2)
	_, err = io.ReadFull(clientTCP, greeting)
	require.NoError(t, err)
	require.Equal(t, []byte{0x05, 0x00}, greeting)
	_, err = clientTCP.Write([]byte{0x05, 0x03, 0x00, 0x01, 0, 0, 0, 0, 0, 0})
	require.NoError(t, err)
	reply := make([]byte, 4)
	_, err = io.ReadFull(clientTCP, reply)
	require.NoError(t, err)
	require.Equal(t, []byte{0x05, 0x00, 0x00, 0x01}, reply)
	relayAddress := make([]byte, 6)
	_, err = io.ReadFull(clientTCP, relayAddress)
	require.NoError(t, err)
	relay := &net.UDPAddr{IP: net.IP(relayAddress[:4]), Port: int(binary.BigEndian.Uint16(relayAddress[4:6]))}
	clientUDP, err := net.DialUDP("udp4", nil, relay)
	require.NoError(t, err)
	defer clientUDP.Close()
	for index, datagram := range datagrams {
		packet := make([]byte, 0, 4+4+2+len(datagram.payload))
		if datagram.domain != "" {
			packet = append(packet, 0x00, 0x00, 0x00, 0x03, byte(len(datagram.domain)))
			packet = append(packet, datagram.domain...)
		} else {
			packet = append(packet, 0x00, 0x00, 0x00, 0x01)
			address := datagram.destination.Addr().As4()
			packet = append(packet, address[:]...)
		}
		packet = binary.BigEndian.AppendUint16(packet, datagram.destination.Port())
		packet = append(packet, datagram.payload...)
		_, err = clientUDP.Write(packet)
		require.NoError(t, err)
		time.Sleep(80 * time.Millisecond)
		if between != nil {
			between(index)
		}
	}
	// Closing the TCP control connection closes the SOCKS UDP association; the
	// forwarder's ReadPacket then ends and the handshake goroutine returns.
	time.Sleep(100 * time.Millisecond)
	_ = clientTCP.Close()
	select {
	case <-serverDone:
	case <-time.After(5 * time.Second):
		t.Fatal("the SOCKS5 UDP handler did not end")
	}
}

func TestPacketDestinationGuardRejectsDifferentOutboundWithRealReceiver(t *testing.T) {
	allowedReceiver, allowedCount := guardStartUDPReceiver(t)
	forbiddenReceiver, forbiddenCount := guardStartUDPReceiver(t)
	allowedPort := uint16(allowedReceiver.LocalAddr().(*net.UDPAddr).Port)
	forbiddenPort := uint16(forbiddenReceiver.LocalAddr().(*net.UDPAddr).Port)
	allowed := netip.MustParseAddrPort("127.0.0.1:" + formatPort(allowedPort))
	forbidden := netip.MustParseAddrPort("127.0.0.1:" + formatPort(forbiddenPort))

	direct := &guardForwardOutbound{tag: "direct"}
	restricted := &guardForwardOutbound{tag: "restricted"}
	rule := guardPortRule(t, guardPortRuleOptions{
		port: forbiddenPort,
		action: option.RuleAction{
			Action:       "route",
			RouteOptions: option.RouteActionOptions{Outbound: "restricted"},
		},
	})
	router := &Router{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		dns:            &guardMutableDNS{answers: map[string][]netip.Addr{}},
		dnsTransport:   &d06NoFakeIP{},
		rules:          []adapter.Rule{rule},
		ruleNeedsPaths: []bool{false},
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{"direct": direct, "restricted": restricted},
			def:   direct,
		},
	}
	created, err := socksProtocol.NewInbound(
		context.Background(), router, log.NewNOPFactory().NewLogger("guard-receiver"), "guard-receiver",
		option.SocksInboundOptions{},
	)
	require.NoError(t, err)

	guardSOCKS5SendDatagrams(t, created, []guardSOCKS5Datagram{
		{destination: allowed, payload: "allowed"},
		{destination: forbidden, payload: "forbidden"},
	}, nil)
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, int32(1), allowedCount.Load(), "the allowed datagram must reach its real UDP receiver")
	require.Zero(t, forbiddenCount.Load(),
		"the forbidden-port datagram's rule selects restricted, so it must not be sent through the session's direct outbound")
}

// The DNS counterexample, through the real SOCKS5 ingress and real UDP
// receivers: a datagram to a name is authorised against one address; the
// resolver then changes to an address the reject rule forbids. The guard must
// both pin the address it actually hands downstream and drop the now-forbidden
// name instead of serving a cached approval.
func TestPacketDestinationGuardDNSRebindingWithRealReceiver(t *testing.T) {
	allowedReceiver, allowedCount := guardStartUDPReceiverOn(t, "127.0.0.1")
	allowedPort := uint16(allowedReceiver.LocalAddr().(*net.UDPAddr).Port)
	forbiddenReceiver, forbiddenCount, err := guardTryStartUDPReceiverOnPort(t, "127.0.0.2", int(allowedPort))
	if err != nil {
		// macOS ships only the 127.0.0.1 loopback address by default (127.0.0.2
		// needs an explicit lo0 alias). The forbidden receiver is what makes a
		// guard failure observable, so do not substitute a silently unobservable
		// address; skip only this environment-specific bind precondition.
		t.Skipf("127.0.0.2 is not assignable on this host (%v); the DNS rebinding test requires a second loopback address for the forbidden receiver", err)
	}
	_ = forbiddenReceiver

	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"rebind.example": {netip.MustParseAddr("127.0.0.1")},
	}}
	direct := &guardForwardOutbound{
		tag: "direct",
		resolveDomain: func(domain string) netip.Addr {
			addresses, err := dns.Lookup(context.Background(), domain, adapter.DNSQueryOptions{})
			if err != nil || len(addresses) == 0 {
				return netip.Addr{}
			}
			return addresses[0]
		},
	}
	router := &Router{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		dns:            dns,
		dnsTransport:   &d06NoFakeIP{},
		rules:          []adapter.Rule{guardRejectCIDR(t, "127.0.0.2/32")},
		ruleNeedsPaths: []bool{false},
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{"direct": direct},
			def:   direct,
		},
	}
	created, err := socksProtocol.NewInbound(
		context.Background(), router, log.NewNOPFactory().NewLogger("guard-rebind"), "guard-rebind",
		option.SocksInboundOptions{},
	)
	require.NoError(t, err)

	// The SOCKS UDP address field carries a domain; the port is the allowed
	// receiver's port. The reject rule is keyed on the address the resolver
	// returns, not on the literal destination (which is a name). One SOCKS
	// association stays open across the resolver/policy change, so the third
	// datagram exercises the same guard's cached decision.
	allowed := netip.MustParseAddrPort("127.0.0.1:" + formatPort(allowedPort))
	guardSOCKS5SendDatagrams(t, created, []guardSOCKS5Datagram{
		{destination: allowed, payload: "allowed-first"},
		{domain: "rebind.example", destination: allowed, payload: "domain-before-rebind"},
		{domain: "rebind.example", destination: allowed, payload: "domain-after-rebind"},
	}, func(index int) {
		if index == 1 {
			dns.setAnswer("rebind.example", "127.0.0.2")
			dns.bumpPolicy()
		}
	})
	time.Sleep(100 * time.Millisecond)
	require.Equal(t, int32(2), allowedCount.Load(), "both allowed datagrams must reach their real receiver")
	require.Zero(t, forbiddenCount.Load(),
		"a cached domain approval must not deliver a datagram to the newly forbidden address")
}

// formatPort avoids strconv in the test's netip literal assembly; it is only
// called with a valid uint16 port.
func formatPort(port uint16) string {
	var digits [5]byte
	index := len(digits)
	if port == 0 {
		return "0"
	}
	for port > 0 {
		index--
		digits[index] = byte('0' + port%10)
		port /= 10
	}
	return string(digits[index:])
}
