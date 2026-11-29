package route

// Round-07 review P1-3, last clause: the two REAL packet dial consumers must each be observed.
//
// The connection manager reaches the network through two different calls - `DialParallelNetwork` for
// a connected packet session and `ListenSerialNetworkPacket` for the listening one - and both consume
// metadata.DestinationAddresses. A test that stops at a PacketConnectionHandler never executes either
// of them, so it cannot show what they were handed. This file drives the production consumer
// (ConnectionManager.NewPacketConnection) with a dialer that records the candidate list at each call
// site.

import (
	"context"
	"errors"
	"net"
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

// f2PacketDialer is the outbound AND the dialer the connection manager talks to. It records what
// each consumer was given and refuses to create anything, so no traffic leaves the process.
type f2PacketDialer struct {
	adapter.Outbound
	tag string

	mu        sync.Mutex
	connected [][]netip.Addr
	listened  [][]netip.Addr
}

func (d *f2PacketDialer) Type() string      { return "f2-packet-dial" }
func (d *f2PacketDialer) Tag() string       { return d.tag }
func (d *f2PacketDialer) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (d *f2PacketDialer) record(target *[][]netip.Addr, addresses []netip.Addr) {
	d.mu.Lock()
	defer d.mu.Unlock()
	*target = append(*target, append([]netip.Addr(nil), addresses...))
}

func (d *f2PacketDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, errors.New("f2 fixture does not dial")
}

func (d *f2PacketDialer) DialParallelNetwork(_ context.Context, _ string, _ M.Socksaddr, addresses []netip.Addr,
	_ *C.NetworkStrategy, _ []C.InterfaceType, _ []C.InterfaceType, _ time.Duration) (net.Conn, error) {
	d.record(&d.connected, addresses)
	return nil, errors.New("f2 fixture: connected packet dial refused")
}

func (d *f2PacketDialer) ListenSerialNetworkPacket(_ context.Context, _ M.Socksaddr, addresses []netip.Addr,
	_ *C.NetworkStrategy, _ []C.InterfaceType, _ []C.InterfaceType, _ time.Duration) (net.PacketConn, netip.Addr, error) {
	d.record(&d.listened, addresses)
	return nil, netip.Addr{}, errors.New("f2 fixture: packet listen refused")
}

func (d *f2PacketDialer) connectedCalls() [][]netip.Addr {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([][]netip.Addr(nil), d.connected...)
}

func (d *f2PacketDialer) listenedCalls() [][]netip.Addr {
	d.mu.Lock()
	defer d.mu.Unlock()
	return append([][]netip.Addr(nil), d.listened...)
}

// TestF2BothPacketDialConsumersSeeOnlyThePermittedCandidate is the consumer-level acceptance.
func TestF2BothPacketDialConsumersSeeOnlyThePermittedCandidate(t *testing.T) {
	permitted := netip.MustParseAddr(f2Permitted)
	resolver := &f2Resolver{addresses: []netip.Addr{netip.MustParseAddr(f2Rejected), permitted}}
	dialer := &f2PacketDialer{tag: "proxy"}
	router := &Router{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		dns:            resolver,
		dnsTransport:   &d06NoFakeIP{},
		rules:          []adapter.Rule{f2RejectAddresses(t), f2ResolveRule(t, false), f2RouteRule(t, "proxy")},
		ruleNeedsPaths: make([]bool, 3),
		outbound:       &stubOutboundManager{byTag: map[string]adapter.Outbound{"proxy": dialer}, def: dialer},
		connection:     NewConnectionManager(log.NewNOPFactory().Logger()),
	}

	// The connected arm: a packet session that declares a fixed destination.
	connected := f2Metadata(N.NetworkUDP)
	connected.InboundType = C.TypeTun
	connected.UDPConnect = true
	_ = router.routePacketConnection(context.Background(), &guardScriptedSource{}, connected, func(error) {})
	connectedCalls := dialer.connectedCalls()
	require.Len(t, connectedCalls, 1, "the connected arm must reach DialParallelNetwork exactly once")
	require.Equal(t, []netip.Addr{permitted}, connectedCalls[0],
		"the connected dial must be handed ONLY the permitted candidate")
	require.Empty(t, dialer.listenedCalls(), "and it must not have used the listening arm")

	// The listening arm: ordinary proxied UDP.
	listening := f2Metadata(N.NetworkUDP)
	listening.InboundType = C.TypeTun
	listening.UDPConnect = false
	_ = router.routePacketConnection(context.Background(), &guardScriptedSource{}, listening, func(error) {})
	listenedCalls := dialer.listenedCalls()
	require.Len(t, listenedCalls, 1, "the listening arm must reach ListenSerialNetworkPacket exactly once")
	require.Equal(t, []netip.Addr{permitted}, listenedCalls[0],
		"the packet listen must be handed ONLY the permitted candidate")
	require.Len(t, dialer.connectedCalls(), 1, "and it must not have added a connected dial")
}
