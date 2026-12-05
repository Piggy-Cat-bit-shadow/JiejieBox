package include

import (
	"context"
	"fmt"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	"github.com/sagernet/sing/service"

	mDNS "github.com/miekg/dns"
	"github.com/stretchr/testify/require"
)

// The DNS group, from a JSON configuration document to a live query.
//
// # Why this file exists
//
// dns/transport/group has thorough unit tests, but every one of them builds the transport directly
// (newGroupHarness / NewTransport / a manager over a hand-written registry). What was never
// asserted is the path a user actually configures:
//
//	JSON document -> option.DNSServerOptions -> GroupDNSServerOptions
//	             -> include.DNSTransportRegistry() -> dns.TransportManager.Create/Start
//	             -> one real query answered by a member the group chose
//
// The registration in include/registry.go (dnsgroup.RegisterTransport) and the options factory it
// installs are the two links that a direct construction bypasses, and a registration that drifts
// from the option type is exactly how a documented server type stops being configurable. The ledger
// row g11-dsrt/RT08 is that end-to-end gap.

// countingDNSHandler answers one A query with a fixed address and counts what it was asked.
type countingDNSHandler struct {
	answer netip.Addr

	access   sync.Mutex
	received int
}

func (h *countingDNSHandler) ServeDNS(writer mDNS.ResponseWriter, request *mDNS.Msg) {
	h.access.Lock()
	h.received++
	h.access.Unlock()
	response := new(mDNS.Msg)
	response.SetReply(request)
	if len(request.Question) > 0 {
		response.Answer = append(response.Answer, &mDNS.A{
			Hdr: mDNS.RR_Header{
				Name:   request.Question[0].Name,
				Rrtype: mDNS.TypeA,
				Class:  mDNS.ClassINET,
				Ttl:    60,
			},
			A: net.IP(h.answer.AsSlice()),
		})
	}
	_ = writer.WriteMsg(response)
}

func (h *countingDNSHandler) count() int {
	h.access.Lock()
	defer h.access.Unlock()
	return h.received
}

// newCountingDNSServer serves real UDP DNS on loopback. Faking at the DNS upstream boundary is
// what keeps the rest of the path - the group's selection, the udp transport, the socket - real.
func newCountingDNSServer(t *testing.T, answer string) *countingDNSHandler {
	t.Helper()
	handler := &countingDNSHandler{answer: netip.MustParseAddr(answer)}
	packetConn, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &mDNS.Server{PacketConn: packetConn, Handler: handler}
	go func() {
		_ = server.ActivateAndServe()
	}()
	t.Cleanup(func() {
		_ = server.Shutdown()
	})
	return handler
}

// dnsGroupUpstream is one configured upstream server: a loopback UDP DNS server plus the port the
// configuration must name.
type dnsGroupUpstream struct {
	port    uint16
	handler *countingDNSHandler
}

// TestDNSGroupConfigurationReachesALiveQuery is the whole configured path in one test.
func TestDNSGroupConfigurationReachesALiveQuery(t *testing.T) {
	upstreamA := startDNSGroupUpstream(t, "upstream-a", "192.0.2.10")
	upstreamB := startDNSGroupUpstream(t, "upstream-b", "192.0.2.20")

	// The document is exactly what a user writes: the group names the two servers by tag, mode
	// "stable" keeps one of them, and the group is the final resolver.
	document := fmt.Sprintf(`{
		"dns": {
			"servers": [
				{
					"type": "group",
					"tag": "grouped",
					"servers": ["upstream-a", "upstream-b"],
					"mode": "stable"
				},
				{"type": "udp", "tag": "upstream-a", "server": "127.0.0.1", "server_port": %d},
				{"type": "udp", "tag": "upstream-b", "server": "127.0.0.1", "server_port": %d}
			],
			"final": "grouped"
		}
	}`, upstreamA.port, upstreamB.port)

	ctx := Context(context.Background())
	var options option.Options
	require.NoError(t, json.UnmarshalContext(ctx, []byte(document), &options),
		"the group type must be decodable through the registry the Box installs")
	require.NotNil(t, options.DNS)

	// The first link: the JSON element became the group's own option type, with its fields intact.
	require.Len(t, options.DNS.Servers, 3)
	groupServer := options.DNS.Servers[0]
	require.Equal(t, C.DNSTypeGroup, groupServer.Type)
	require.Equal(t, "grouped", groupServer.Tag)
	groupOptions, isGroupOptions := groupServer.Options.(*option.GroupDNSServerOptions)
	require.True(t, isGroupOptions,
		"the registry must hand the group constructor its own options type, or NewTransport "+
			"would receive something it cannot read")
	require.Equal(t, []string{"upstream-a", "upstream-b"}, []string(groupOptions.Servers))
	require.Equal(t, "stable", groupOptions.Mode)
	require.Equal(t, "grouped", options.DNS.Final)

	// The second link: include's registry can build every server in the document, and the manager
	// starts them in dependency order (the group needs both upstreams first).
	registry := DNSTransportRegistry()
	logger := log.NewNOPFactory().NewLogger("dns-group-config-test")
	manager := dns.NewTransportManager(registry, nil, options.DNS.Final)
	ctx = service.ContextWith[adapter.DNSTransportManager](ctx, manager)
	for _, server := range options.DNS.Servers {
		require.NoError(t, manager.Create(ctx, logger, server.Tag, server.Type, server.Options))
	}
	scope := adapter.NewScope(ctx, logger)
	defer func() { _ = scope.Close() }()
	require.NoError(t, manager.Start(adapter.StartStateInitialize, scope))
	require.NoError(t, manager.Start(adapter.StartStateStart, scope))

	// The configured final server IS the group, not a passthrough to one upstream.
	finalTransport := manager.Default()
	require.NotNil(t, finalTransport)
	require.Equal(t, "grouped", finalTransport.Tag())
	require.Equal(t, C.DNSTypeGroup, finalTransport.Type())

	// Three real queries. The group is stable, so the FIRST query picks a member and every later
	// query must be served by that same member - which is what makes "the group chose" observable
	// rather than assumed. The dial path record is the production diagnostic the daemon consumes.
	queryContext, cancelQuery := context.WithTimeout(ctx, 10*time.Second)
	defer cancelQuery()
	var (
		chosenMember string
		chosenAnswer netip.Addr
	)
	for attempt := 0; attempt < 3; attempt++ {
		path := adapter.NewDialPath()
		response, err := finalTransport.Exchange(adapter.WithDialPath(queryContext, path), dnsGroupQuery())
		require.NoError(t, err, "query %d through the configured group failed", attempt)
		require.NotNil(t, response)
		require.Len(t, response.Answer, 1)
		answerRecord, isA := response.Answer[0].(*mDNS.A)
		require.True(t, isA)
		answerAddress, isAddress := netip.AddrFromSlice(answerRecord.A)
		require.True(t, isAddress)

		result := path.Result()
		require.Equal(t, "grouped", result.TransportGroup,
			"the group must report itself as the transport that ran the exchange")
		require.NotEmpty(t, result.TransportMember,
			"the group must report which member answered; an empty member means the exchange did "+
				"not go through the group's selection")

		if attempt == 0 {
			chosenMember = result.TransportMember
			chosenAnswer = answerAddress
			continue
		}
		require.Equal(t, chosenMember, result.TransportMember,
			"stable mode must keep the member it chose; a changing member means the sticky target "+
				"is not consulted")
		require.Equal(t, chosenAnswer, answerAddress,
			"the answer must be the one the chosen member serves")
	}

	// One upstream exchange per query, all of them to the chosen member. This is the other half of
	// "the group selected": no fan, no duplicate query, and the other member untouched.
	require.Equal(t, 3, upstreamA.handler.count()+upstreamB.handler.count(),
		"three queries must produce exactly three upstream exchanges")
	if chosenMember == "upstream-a" {
		require.Equal(t, 3, upstreamA.handler.count())
		require.Zero(t, upstreamB.handler.count())
	} else {
		require.Equal(t, "upstream-b", chosenMember)
		require.Equal(t, 3, upstreamB.handler.count())
		require.Zero(t, upstreamA.handler.count())
	}
}

// startDNSGroupUpstream creates one loopback UDP DNS server and records the port the configuration
// has to name.
func startDNSGroupUpstream(t *testing.T, tag string, answer string) *dnsGroupUpstream {
	t.Helper()
	handler := &countingDNSHandler{answer: netip.MustParseAddr(answer)}
	listener, err := net.ListenPacket("udp", "127.0.0.1:0")
	require.NoError(t, err)
	server := &mDNS.Server{PacketConn: listener, Handler: handler}
	go func() {
		_ = server.ActivateAndServe()
	}()
	t.Cleanup(func() {
		_ = server.Shutdown()
	})
	address, isUDP := listener.LocalAddr().(*net.UDPAddr)
	require.True(t, isUDP)
	_ = tag
	return &dnsGroupUpstream{
		port:    uint16(address.Port),
		handler: handler,
	}
}

func dnsGroupQuery() *mDNS.Msg {
	query := new(mDNS.Msg)
	query.SetQuestion("example.test.", mDNS.TypeA)
	return query
}
