package route

import (
	"context"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type guardMultiFakeIPStore struct {
	mu      sync.Mutex
	mapping map[netip.Addr]string
}

func (s *guardMultiFakeIPStore) Start() error { return nil }
func (s *guardMultiFakeIPStore) Close() error { return nil }
func (s *guardMultiFakeIPStore) Contains(address netip.Addr) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, loaded := s.mapping[address]
	return loaded
}
func (s *guardMultiFakeIPStore) Create(string, bool) (netip.Addr, error) {
	return netip.Addr{}, nil
}
func (s *guardMultiFakeIPStore) Lookup(address netip.Addr) (string, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	domain, loaded := s.mapping[address]
	return domain, loaded
}
func (s *guardMultiFakeIPStore) RetiredAddresses() []adapter.FakeIPIssuanceInterval { return nil }
func (s *guardMultiFakeIPStore) Reset() error                                       { return nil }

func guardStartFakeIPGuardRoute(
	t *testing.T, dns *guardMutableDNS, store adapter.FakeIPStore, outbound adapter.Outbound,
	initialDestination M.Socksaddr,
) (*guardFakeIPClientConn, chan error) {
	t.Helper()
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
		Destination:             initialDestination,
		UoTDatagramDestinations: true,
	}
	routeDone := make(chan error, 1)
	go func() {
		routeDone <- router.routePacketConnection(context.Background(), client, metadata, nil)
	}()
	return client, routeDone
}

func (c *guardFakeIPClientConn) exchange(t *testing.T, destination M.Socksaddr, payload string) guardFakeIPClientReply {
	t.Helper()
	c.uploads <- destination
	c.payloads <- []byte(payload)
	select {
	case reply := <-c.replies:
		return reply
	case <-time.After(5 * time.Second):
		t.Fatalf("no reply to %v payload %q", destination, payload)
		return guardFakeIPClientReply{}
	}
}

func guardStopFakeIPGuardRoute(t *testing.T, client *guardFakeIPClientConn, done <-chan error) {
	t.Helper()
	_ = client.Close()
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("FakeIP route did not stop")
	}
}

func TestFakeIPReturnMappingFakeIPAndDirectIPSameAddressDifferentPorts(t *testing.T) {
	fakeIP := netip.MustParseAddr("198.18.0.7")
	const domain = "mixed-port.example"
	serverA := guardStartUDPEchoServer(t)
	serverB := guardStartUDPEchoServer(t)
	portA, portB := uint16(serverA.Port), uint16(serverB.Port)
	require.NotEqual(t, portA, portB)
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{domain: {netip.MustParseAddr("127.0.0.1")}}}
	store := &guardMultiFakeIPStore{mapping: map[netip.Addr]string{fakeIP: domain}}
	outbound := &guardEchoUDPOutbound{tag: "direct"}
	client, done := guardStartFakeIPGuardRoute(t, dns, store, outbound, M.SocksaddrFrom(fakeIP, portA))
	defer guardStopFakeIPGuardRoute(t, client, done)

	reply := client.exchange(t, M.SocksaddrFrom(fakeIP, portA), "via-fake")
	require.Equal(t, []byte("echo:via-fake"), reply.payload)
	require.Equal(t, M.SocksaddrFrom(fakeIP, portA), reply.destination)

	direct := M.SocksaddrFrom(netip.MustParseAddr("127.0.0.1"), portB)
	reply = client.exchange(t, direct, "via-direct")
	require.Equal(t, []byte("echo:via-direct"), reply.payload)
	require.Equal(t, direct, reply.destination)

	// The earlier FakeIP endpoint shares the IP but not the port with the
	// direct request; its reply attribution must survive that direct request.
	reply = client.exchange(t, M.SocksaddrFrom(fakeIP, portA), "via-fake-again")
	require.Equal(t, []byte("echo:via-fake-again"), reply.payload)
	require.Equal(t, M.SocksaddrFrom(fakeIP, portA), reply.destination)
}

func TestFakeIPReturnMappingTwoFakeIPsInterleaved(t *testing.T) {
	fakeA := netip.MustParseAddr("198.18.0.8")
	fakeB := netip.MustParseAddr("198.18.0.9")
	const domainA, domainB = "interleave-a.example", "interleave-b.example"
	serverA := guardStartUDPEchoServer(t)
	serverB := guardStartUDPEchoServer(t)
	portA, portB := uint16(serverA.Port), uint16(serverB.Port)
	require.NotEqual(t, portA, portB)
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		domainA: {netip.MustParseAddr("127.0.0.1")},
		domainB: {netip.MustParseAddr("127.0.0.1")},
	}}
	store := &guardMultiFakeIPStore{mapping: map[netip.Addr]string{
		fakeA: domainA,
		fakeB: domainB,
	}}
	outbound := &guardEchoUDPOutbound{tag: "direct"}
	client, done := guardStartFakeIPGuardRoute(t, dns, store, outbound, M.SocksaddrFrom(fakeA, portA))
	defer guardStopFakeIPGuardRoute(t, client, done)

	exchange := func(fakeIP netip.Addr, port uint16, payload string) {
		t.Helper()
		reply := client.exchange(t, M.SocksaddrFrom(fakeIP, port), payload)
		require.Equal(t, []byte("echo:"+payload), reply.payload)
		require.Equal(t, M.SocksaddrFrom(fakeIP, port), reply.destination)
	}
	exchange(fakeA, portA, "a1")
	exchange(fakeB, portB, "b1")
	exchange(fakeA, portA, "a2")
	exchange(fakeB, portB, "b2")
}

func TestFakeIPReturnMappingSameRemoteEndpointAliasConflictIsRejected(t *testing.T) {
	fakeA := netip.MustParseAddr("198.18.0.10")
	fakeB := netip.MustParseAddr("198.18.0.11")
	const domainA, domainB = "alias-a.example", "alias-b.example"
	server := guardStartUDPEchoServer(t)
	port := uint16(server.Port)
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		domainA: {netip.MustParseAddr("127.0.0.1")},
		domainB: {netip.MustParseAddr("127.0.0.1")},
	}}
	store := &guardMultiFakeIPStore{mapping: map[netip.Addr]string{fakeA: domainA, fakeB: domainB}}
	outbound := &guardEchoUDPOutbound{tag: "direct"}
	client, done := guardStartFakeIPGuardRoute(t, dns, store, outbound, M.SocksaddrFrom(fakeA, port))

	reply := client.exchange(t, M.SocksaddrFrom(fakeA, port), "first")
	require.Equal(t, M.SocksaddrFrom(fakeA, port), reply.destination)

	// fakeA and fakeB both resolve to the exact same remote endpoint. The
	// second upload has a different original identity for an endpoint already
	// owned by fakeA, so it must be explicitly rejected rather than overwrite
	// the attribution and misroute subsequent replies.
	client.uploads <- M.SocksaddrFrom(fakeB, port)
	client.payloads <- []byte("second-conflict")
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(5 * time.Second):
		t.Fatal("conflicting alias upload was not rejected")
	}
	select {
	case reply = <-client.replies:
		t.Fatalf("conflicting alias received a reply: %#v", reply)
	default:
	}
	_ = client.Close()
}

var _ adapter.FakeIPStore = (*guardMultiFakeIPStore)(nil)
