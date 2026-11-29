package route

// F-2: every address a `resolve` action produces is a network operation waiting to happen, and each
// one is judged - against its own address and against the outbound this flow already selected -
// before the dialer can see it.
//
// # The defect these tests are for
//
// metadata.DestinationAddresses was handed straight to the dialer. A flow authorised as a NAME could
// therefore dial an address a rule rejects, because the address rules were evaluated before the
// candidate list existed: an `ip_cidr` reject cannot match a domain destination, and the resolve
// action that publishes the addresses runs later in the same walk. "The policy refuses this address"
// was simply never asked.
//
// # Why the entry is RouteConnection / RoutePacketConnection
//
// The arbitration is only worth anything if the real routing entry runs it, so these tests enter
// there and read what the outbound was actually handed. The outbound is a CONNECTION HANDLER: it
// takes ownership of the flow instead of dialling, which is a production shape (protocol/direct
// does it for TUN ports) and makes "which addresses reached the dial" directly observable as "which
// metadata the outbound received".
//
// # What each case proves
//
//   - all candidates refused: the flow fails closed, the outbound is never entered and the connection
//     is closed with nothing written - zero dials, zero business bytes;
//   - some refused: the permitted one reaches the outbound, the refused one does not, and the
//     destination the caller asked for is unchanged;
//   - a packet session (connected UDP, the path that consumes the same list) is judged identically;
//   - `match_only` evidence never becomes a dial candidate and never authorises one.

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const (
	f2TargetName = "candidate.example"
	// f2Rejected is inside the reject range below; f2Permitted is not.
	f2Rejected  = "10.9.8.7"
	f2Permitted = "203.0.113.9"
)

// f2Resolver answers the resolve action with a fixed set.
type f2Resolver struct {
	adapter.DNSRouter
	addresses []netip.Addr
	calls     int
}

func (r *f2Resolver) Lookup(context.Context, string, adapter.DNSQueryOptions) ([]netip.Addr, error) {
	r.calls++
	return r.addresses, nil
}

// LookupReverseMapping answers nothing: these fixtures route on the target name and on the candidate
// addresses, never on a reverse-cached name.
func (r *f2Resolver) LookupReverseMapping(netip.Addr) (string, bool) { return "", false }

// f2Outbound takes ownership of a flow and records the metadata it was handed. It never dials, which
// is what makes "was this address offered to the network at all?" a direct observation.
type f2Outbound struct {
	adapter.Outbound
	tag string

	mu       sync.Mutex
	received []adapter.InboundContext
}

func (o *f2Outbound) Type() string      { return "f2-test" }
func (o *f2Outbound) Tag() string       { return o.tag }
func (o *f2Outbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }
func (o *f2Outbound) String() string    { return o.tag }
func (o *f2Outbound) record(m adapter.InboundContext) {
	o.mu.Lock()
	defer o.mu.Unlock()
	o.received = append(o.received, m)
}

func (o *f2Outbound) NewConnection(_ context.Context, conn net.Conn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	o.record(metadata)
	_ = conn.Close()
	N.CloseOnHandshakeFailure(conn, onClose, nil)
}

func (o *f2Outbound) NewPacketConnection(_ context.Context, conn N.PacketConn, metadata adapter.InboundContext, onClose N.CloseHandlerFunc) {
	o.record(metadata)
	_ = conn.Close()
	N.CloseOnHandshakeFailure(conn, onClose, nil)
}

func (o *f2Outbound) receivedCount() int {
	o.mu.Lock()
	defer o.mu.Unlock()
	return len(o.received)
}

func (o *f2Outbound) only(t *testing.T) adapter.InboundContext {
	t.Helper()
	o.mu.Lock()
	defer o.mu.Unlock()
	require.Len(t, o.received, 1, "the outbound must be entered exactly once")
	return o.received[0]
}

// f2CountingConn counts what reached the transport. A refused flow must show zero.
type f2CountingConn struct {
	writes int
	closes int
}

func (c *f2CountingConn) Read([]byte) (int, error)         { return 0, errors.New("not readable") }
func (c *f2CountingConn) Write(p []byte) (int, error)      { c.writes += len(p); return len(p), nil }
func (c *f2CountingConn) Close() error                     { c.closes++; return nil }
func (c *f2CountingConn) LocalAddr() net.Addr              { return f2Addr{} }
func (c *f2CountingConn) RemoteAddr() net.Addr             { return f2Addr{} }
func (c *f2CountingConn) SetDeadline(time.Time) error      { return nil }
func (c *f2CountingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *f2CountingConn) SetWriteDeadline(time.Time) error { return nil }

type f2Addr struct{}

func (f2Addr) Network() string { return "f2" }
func (f2Addr) String() string  { return "f2" }

// f2RejectAddresses is the rule that cannot match a domain destination: it exists to be the reason a
// candidate address must not be dialled, and before F-2 it was simply never consulted for one.
func f2RejectAddresses(t *testing.T) adapter.Rule {
	t.Helper()
	prefix := badoption.Prefixable(netip.MustParsePrefix("10.0.0.0/8"))
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			IPCIDR: []*badoption.Prefixable{&prefix},
		},
		RuleAction: option.RuleAction{
			Action:        "reject",
			RejectOptions: option.RejectActionOptions{Method: "default"},
		},
	})
	require.NoError(t, err)
	return rule
}

// f2ResolveRule publishes the candidate list, exactly as a configuration's resolve action does.
func f2ResolveRule(t *testing.T, matchOnly bool) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			Domain: badoption.Listable[string]{f2TargetName},
		},
		RuleAction: option.RuleAction{
			Action:         "resolve",
			ResolveOptions: option.RouteActionResolve{MatchOnly: matchOnly},
		},
	})
	require.NoError(t, err)
	return rule
}

func f2RouteRule(t *testing.T, outbound string) adapter.Rule {
	t.Helper()
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{
			Domain: badoption.Listable[string]{f2TargetName},
		},
		RuleAction: option.RuleAction{
			Action:       "route",
			RouteOptions: option.RouteActionOptions{Outbound: outbound},
		},
	})
	require.NoError(t, err)
	return rule
}

// f2Router is the real router: the production rule walk, the production resolve action and the
// production connection hand-off, with the outbound replaced by the recording one.
func f2Router(t *testing.T, resolver adapter.DNSRouter, outbound *f2Outbound, rules ...adapter.Rule) *Router {
	t.Helper()
	return &Router{
		ctx:            context.Background(),
		logger:         log.NewNOPFactory().Logger(),
		dns:            resolver,
		dnsTransport:   &d06NoFakeIP{},
		rules:          rules,
		ruleNeedsPaths: make([]bool, len(rules)),
		outbound:       &stubOutboundManager{byTag: map[string]adapter.Outbound{outbound.tag: outbound}, def: outbound},
	}
}

func f2Metadata(network string) adapter.InboundContext {
	return adapter.InboundContext{
		InboundType: "tun",
		Network:     network,
		Source:      M.SocksaddrFrom(netip.MustParseAddr("192.168.1.2"), 40000),
		Destination: M.Socksaddr{Fqdn: f2TargetName, Port: 443},
		Domain:      f2TargetName,
	}
}

// f2RouteConnection runs the production stream entry and returns the result the way a caller learns
// it: RouteConnection reports through onClose, not through its own return value, so a test that only
// read the return value would see nil for every outcome.
func f2RouteConnection(router *Router, conn net.Conn, metadata adapter.InboundContext) error {
	done := make(chan any)
	var captured error
	router.RouteConnectionEx(context.Background(), conn, metadata, func(it error) {
		captured = it
		close(done)
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		return errors.New("the routing entry never reported an outcome")
	}
	return captured
}

// f2RoutePacketConnection is the packet half of the same entry.
func f2RoutePacketConnection(router *Router, conn N.PacketConn, metadata adapter.InboundContext) error {
	done := make(chan any)
	var captured error
	router.RoutePacketConnectionEx(context.Background(), conn, metadata, func(it error) {
		captured = it
		close(done)
	})
	select {
	case <-done:
	case <-time.After(5 * time.Second):
		return errors.New("the packet routing entry never reported an outcome")
	}
	return captured
}

// TestF2EveryCandidateRefusedFailsClosed is the strongest half: the address a rule refuses must not
// be dialled, and when it is the ONLY candidate the flow must fail rather than fall back.
func TestF2EveryCandidateRefusedFailsClosed(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{netip.MustParseAddr(f2Rejected)}}
	outbound := &f2Outbound{tag: "proxy"}
	router := f2Router(t, resolver, outbound,
		f2RejectAddresses(t),
		f2ResolveRule(t, false),
		f2RouteRule(t, "proxy"),
	)

	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, f2Metadata(N.NetworkTCP))

	require.Error(t, roundTripErr, "a flow whose only dial candidate is refused must fail")
	require.ErrorIs(t, roundTripErr, errDialCandidateRefused,
		"and the failure must name the refusal, not a dial timeout")
	require.True(t, R.IsRejected(roundTripErr),
		"it is a policy rejection, so it is reported like every other rejected flow")
	require.Zero(t, outbound.receivedCount(),
		"the outbound must never be entered: a refused address costs zero dials")
	require.Zero(t, conn.writes, "and zero business bytes")
	require.Positive(t, conn.closes, "the caller's connection must be closed, not leaked")
	require.Equal(t, 1, resolver.calls, "the candidate really was produced by the resolve action")
}

// TestF2OnlyThePermittedCandidateReachesTheDial is the discrimination half: the same flow, one
// permitted candidate and one refused. The rule that refuses the address must not decide the flow,
// and the address it refuses must not be offered to the network - while the flow itself still works.
func TestF2OnlyThePermittedCandidateReachesTheDial(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}}
	outbound := &f2Outbound{tag: "proxy"}
	router := f2Router(t, resolver, outbound,
		f2RejectAddresses(t),
		f2ResolveRule(t, false),
		f2RouteRule(t, "proxy"),
	)

	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, f2Metadata(N.NetworkTCP))
	require.NoError(t, roundTripErr, "the flow has one permitted candidate, so it must proceed")

	handed := outbound.only(t)
	require.Equal(t, []netip.Addr{netip.MustParseAddr(f2Permitted)}, handed.DestinationAddresses,
		"only the permitted candidate may reach the dial, and in its published order")
	require.NotContains(t, handed.DestinationAddresses, netip.MustParseAddr(f2Rejected))
	require.Equal(t, M.Socksaddr{Fqdn: f2TargetName, Port: 443}, handed.Destination,
		"the destination the caller asked for must not be rewritten")
	require.Equal(t, "proxy", handed.RouteOutbound)
}

// TestF2PacketSessionIsJudgedTheSameWay covers the packet half. A packet session consumes the same
// candidate list through the same connection manager, so a refusal there must fail closed
// identically - the packet path is not allowed to be the unguarded one.
func TestF2PacketSessionIsJudgedTheSameWay(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{netip.MustParseAddr(f2Rejected)}}
	outbound := &f2Outbound{tag: "proxy"}
	router := f2Router(t, resolver, outbound,
		f2RejectAddresses(t),
		f2ResolveRule(t, false),
		f2RouteRule(t, "proxy"),
	)

	packetConn := &guardScriptedSource{}
	roundTripErr := f2RoutePacketConnection(router, packetConn, f2Metadata(N.NetworkUDP))

	require.Error(t, roundTripErr, "a packet session whose only candidate is refused must fail")
	require.ErrorIs(t, roundTripErr, errDialCandidateRefused)
	require.Zero(t, outbound.receivedCount(),
		"the packet outbound must never be entered: a refused address costs zero dials")
	require.Equal(t, 1, resolver.calls, "the candidate list really was produced")
}

// TestF2APartialPacketRefusalStillServesTheSession is the packet control: the same arbitration must
// leave a permitted candidate alone, or the packet path would break whenever one address of a name
// is in a refused range.
func TestF2APartialPacketRefusalStillServesTheSession(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}}
	outbound := &f2Outbound{tag: "proxy"}
	router := f2Router(t, resolver, outbound,
		f2RejectAddresses(t),
		f2ResolveRule(t, false),
		f2RouteRule(t, "proxy"),
	)

	packetConn := &guardScriptedSource{}
	roundTripErr := f2RoutePacketConnection(router, packetConn, f2Metadata(N.NetworkUDP))
	require.NoError(t, roundTripErr)

	handed := outbound.only(t)
	require.Equal(t, []netip.Addr{netip.MustParseAddr(f2Permitted)}, handed.DestinationAddresses,
		"only the permitted candidate may reach the packet dial")
}

// TestF2MatchOnlyEvidenceIsNeverADialCandidate keeps the option's contract intact across the new
// arbitration: a `match_only` answer decides rules and stays out of the candidate list, so there is
// nothing for this file to judge and the flow keeps dialling what it was given.
func TestF2MatchOnlyEvidenceIsNeverADialCandidate(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{netip.MustParseAddr(f2Rejected)}}
	outbound := &f2Outbound{tag: "proxy"}
	router := f2Router(t, resolver, outbound,
		f2ResolveRule(t, true),
		f2RouteRule(t, "proxy"),
	)

	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, f2Metadata(N.NetworkTCP))
	require.NoError(t, roundTripErr, "match-only evidence must not fail the flow")

	handed := outbound.only(t)
	require.Empty(t, handed.DestinationAddresses,
		"a match_only answer must never become a dial candidate")
	require.Equal(t, []netip.Addr{netip.MustParseAddr(f2Rejected)}, handed.MatchAddresses,
		"and it must still be published as matching evidence")
	require.Equal(t, M.Socksaddr{Fqdn: f2TargetName, Port: 443}, handed.Destination,
		"the name stays the destination, which is the option's whole point")
}

// TestF2ADefaultOutboundFlowKeepsItsCandidates is the positive control that keeps the arbitration
// from being a blanket refusal: when no rule decides the candidate, the default outbound applies -
// and if that is the flow's own outbound, nothing is refused.
func TestF2ADefaultOutboundFlowKeepsItsCandidates(t *testing.T) {
	resolver := &f2Resolver{addresses: []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}}
	outbound := &f2Outbound{tag: "direct"}
	router := f2Router(t, resolver, outbound, f2ResolveRule(t, false))

	conn := &f2CountingConn{}
	roundTripErr := f2RouteConnection(router, conn, f2Metadata(N.NetworkTCP))
	require.NoError(t, roundTripErr, "a flow on the default outbound must pass")

	handed := outbound.only(t)
	require.Equal(t, []netip.Addr{
		netip.MustParseAddr(f2Rejected),
		netip.MustParseAddr(f2Permitted),
	}, handed.DestinationAddresses,
		"with no rule describing either address, both candidates stay: the arbitration may only "+
			"refuse what the policy actually refuses")
}
