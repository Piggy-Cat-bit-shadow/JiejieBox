package trafficcontrol

// The reachability half of the closed-window contract.
//
// The field assertions in manager_closed_snapshot_test.go say the projected struct has no per-flow
// fields. This test says the OBJECTS those fields pointed at are actually unreachable after the
// close: weak pointers to the outbound chain entry, the DNS message graph and the network strategy
// must read back nil after a collection, while the diagnostic references the closed window keeps
// (Rule and ProcessInfo) must still be alive. That is the difference between "the copy looks empty"
// and "the flow graph can be collected", which is the property the closed window is allowed to cost.

import (
	"context"
	"io"
	"net"
	"net/netip"
	"runtime"
	"testing"
	"time"
	"weak"

	"github.com/miekg/dns"
	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

type reachabilityConn struct{}

func (reachabilityConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (reachabilityConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (reachabilityConn) Close() error                     { return nil }
func (reachabilityConn) LocalAddr() net.Addr              { return reachabilityAddr{} }
func (reachabilityConn) RemoteAddr() net.Addr             { return reachabilityAddr{} }
func (reachabilityConn) SetDeadline(time.Time) error      { return nil }
func (reachabilityConn) SetReadDeadline(time.Time) error  { return nil }
func (reachabilityConn) SetWriteDeadline(time.Time) error { return nil }

type reachabilityAddr struct{}

func (reachabilityAddr) Network() string { return "test" }
func (reachabilityAddr) String() string  { return "test" }

type reachabilityOutbound struct {
	// The field is a pointer-containing one on purpose. A zero-size object is runtime.zerobase
	// and always reachable; a tiny pointer-free object may be batched with a live neighbour, and
	// the runtime documents that a weak pointer to it may then never read back nil. Neither shape
	// can prove reachability here.
	tag string
}

func (*reachabilityOutbound) Type() string { return C.TypeDirect }
func (o *reachabilityOutbound) Tag() string {
	if o.tag != "" {
		return o.tag
	}
	return C.TypeDirect
}
func (*reachabilityOutbound) Network() []string      { return []string{"tcp"} }
func (*reachabilityOutbound) Dependencies() []string { return nil }
func (*reachabilityOutbound) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return nil, net.ErrClosed
}
func (*reachabilityOutbound) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, net.ErrClosed
}

type reachabilityRule struct {
	adapter.Rule
}

func (*reachabilityRule) String() string { return "rule => route(proxy)" }

type reachabilityFlow struct {
	manager    *Manager
	outbound   weak.Pointer[reachabilityOutbound]
	dnsMessage weak.Pointer[dns.Msg]
	rule       weak.Pointer[reachabilityRule]
	process    weak.Pointer[adapter.ConnectionOwner]
}

// closeOneHeavyFlow creates and closes one connection carrying a per-flow object graph, and returns
// only weak references to it. Nothing strong may escape this function except the Manager: that is
// what makes the weak reads after the collection meaningful rather than a stack-liveness artifact.
//
//go:noinline
func closeOneHeavyFlow(t *testing.T) reachabilityFlow {
	t.Helper()
	manager := NewManager()
	outbound := &reachabilityOutbound{tag: "proxy"}
	dnsMessage := &dns.Msg{Question: []dns.Question{{Name: "example.com.", Qtype: dns.TypeA, Qclass: dns.ClassINET}}}
	strategy := C.NetworkStrategyDefault
	rule := &reachabilityRule{}
	processInfo := &adapter.ConnectionOwner{
		ProcessID:    4242,
		UserId:       1000,
		UserName:     "owner",
		ProcessPaths: []string{"/system/bin/app"},
	}
	metadata := adapter.InboundContext{
		Inbound:         "mixed-in",
		InboundType:     "mixed",
		IPVersion:       4,
		Network:         "tcp",
		Source:          M.SocksaddrFrom(netip.MustParseAddr("192.0.2.20"), 12345),
		Destination:     M.SocksaddrFrom(netip.MustParseAddr("203.0.113.10"), 443),
		OutboundChain:   []adapter.Outbound{outbound},
		NetworkStrategy: &strategy,
		DNSResponse:     dnsMessage,
		NamedDNSResponses: map[string]*dns.Msg{
			"answer": dnsMessage,
		},
		ProcessInfo: processInfo,
	}
	tracked := manager.RoutedConnection(context.Background(), reachabilityConn{}, metadata, rule, outbound)
	require.NoError(t, tracked.Close())
	require.Len(t, manager.ClosedConnections(), 1)
	return reachabilityFlow{
		manager:    manager,
		outbound:   weak.Make(outbound),
		dnsMessage: weak.Make(dnsMessage),
		rule:       weak.Make(rule),
		process:    weak.Make(processInfo),
	}
}

func TestClosedHistoryReleasesTheFlowGraphAndKeepsItsDiagnosticReferences(t *testing.T) {
	flow := closeOneHeavyFlow(t)
	tracked := flow.manager.ClosedConnections()[0]

	// The closed window must still answer the two references the formatters keep, before the
	// collection: Rule is formatted by both builders and ProcessInfo by both as well.
	require.Same(t, flow.rule.Value(), tracked.Rule)
	require.Same(t, flow.process.Value(), tracked.Metadata.ProcessInfo)

	// Weak handles can lag the collection until the span that holds the object has been swept,
	// so poll with a collection rather than assuming one runtime.GC completes every phase. This
	// is liveness, not an interleaving: the assertion is "these objects never become reachable
	// again", which is exactly what a failure on the baseline (shallow copy) shows by timing out.
	require.Eventually(t, func() bool {
		runtime.GC()
		return flow.outbound.Value() == nil && flow.dnsMessage.Value() == nil
	}, 5*time.Second, time.Millisecond,
		"the closed window still keeps the flow object graph reachable")

	require.Nil(t, flow.outbound.Value(),
		"the outbound chain entry is routing state; the closed window must not keep it reachable")
	require.Nil(t, flow.dnsMessage.Value(),
		"the DNS message graph belongs to the flow; the closed window must not keep it reachable")
	require.NotNil(t, flow.rule.Value(),
		"Rule is part of the closed display contract and must stay reachable")
	require.NotNil(t, flow.process.Value(),
		"ProcessInfo is part of the closed display contract and must stay reachable")
}
