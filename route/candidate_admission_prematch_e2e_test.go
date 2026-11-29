package route

// F-2, end to end: the FakeIP pre-match forward judges its candidate through the REAL entry.
//
// # Why the helper-level tests were not enough
//
// route/candidate_admission_evidence_test.go proves the judgement itself: with the RULE's tag the
// permitted candidate survives, with the LEAF's tag every candidate is refused. It calls
// permittingFakeIPCandidates directly, so it cannot notice a defect in the path that decides WHICH tag
// to hand it. The forward lives inside preMatchFlowWithTruth, reached only from Router.PreMatch, and
// the tag it passes is chosen there - `outboundTag` for the rule's answer versus `outbound.Tag()` for
// the leaf the group selected. A regression in that one expression leaves both tag-level facts true
// and turns every working FakeIP flow routed to a GROUP into PreMatchReject.
//
// These tests therefore enter where the kernel verdict enters - Router.PreMatch, the same function
// adapter.JudgeFlow calls - with a fake TUN flow whose destination is a real FakeIP address that a
// real store maps back to the target name. Nothing is pre-arranged about the candidate list: it is
// published by the production `resolve` action (f2ResolveRule + f2Resolver), and the outbound is a
// production-shaped group (`vpn`) whose selected member (`wg`) is a FlowOutbound with a DIFFERENT tag,
// which is the configuration the leaf-tag mistake breaks.
//
// # What each case asserts
//
//   - mixed candidates [refused, permitted]: PreMatch returns PreMatchFlow and result.Destination is
//     the PERMITTED candidate (not the refused one, not the FakeIP placeholder), on both TCP and UDP;
//   - all candidates refused [refused]: PreMatch returns PreMatchReject and carries no destination,
//     because falling back to an unjudged address is exactly what F-2 forbids.
//
// # The negative control
//
// Changing route.go's `permittingFakeIPCandidates(metadata, outboundTag)` back to
// `permittingFakeIPCandidates(metadata, outbound.Tag())` must turn the mixed case red (the rule
// answers `vpn`, the leaf answers `wg`, so every candidate is refused and the flow becomes
// PreMatchReject). That was run and recorded; the all-refused case stays green under the mutation,
// which is why the mixed case carries the differential.

import (
	"context"
	"io"
	"net/netip"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	tun "github.com/sagernet/sing-tun"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const (
	// f2e2eGroupTag is the tag the RULES name and the tag the candidate judge is given.
	f2e2eGroupTag = "vpn"
	// f2e2eLeafTag is the tag of the member the group selects. It is deliberately different: a judge
	// called with this tag cannot equal the rule's `route(vpn)` answer.
	f2e2eLeafTag = "wg"
	// f2e2eFakeIP is the placeholder the client dialled; the store below maps it to f2TargetName.
	f2e2eFakeIP = "198.18.0.7"
)

// f2e2eFakeIPStore is the minimum adapter.FakeIPStore a TUN pre-match needs: one address that maps to
// one name. It embeds nothing, so a missing method is a compile error rather than a nil panic.
type f2e2eFakeIPStore struct {
	address netip.Addr
	domain  string
}

func (s *f2e2eFakeIPStore) Start() error { return nil }
func (s *f2e2eFakeIPStore) Close() error { return nil }

func (s *f2e2eFakeIPStore) Contains(address netip.Addr) bool {
	return address == s.address
}

func (s *f2e2eFakeIPStore) Create(string, bool) (netip.Addr, error) {
	return s.address, nil
}

func (s *f2e2eFakeIPStore) Lookup(address netip.Addr) (string, bool) {
	if address == s.address {
		return s.domain, true
	}
	return "", false
}

func (s *f2e2eFakeIPStore) RetiredAddresses() []adapter.FakeIPIssuanceInterval { return nil }
func (s *f2e2eFakeIPStore) Reset() error                                       { return nil }

// f2e2eFakeIPTransport is the transport whose store answers the placeholder. The embedded DNSTransport
// is never called: prepareMatchMetadata only asks FakeIP()/Store()/Contains()/Lookup().
type f2e2eFakeIPTransport struct {
	adapter.DNSTransport
	store adapter.FakeIPStore
}

func (t *f2e2eFakeIPTransport) Store() adapter.FakeIPStore { return t.store }

// f2e2eDNSTransportManager publishes that transport as the configuration's FakeIP. Every other method
// is the nil embedded interface; only FakeIP() is reachable from this path.
type f2e2eDNSTransportManager struct {
	adapter.DNSTransportManager
	fakeIP adapter.FakeIPTransport
}

func (m *f2e2eDNSTransportManager) FakeIP() adapter.FakeIPTransport { return m.fakeIP }

// f2e2eFlowOutbound is a production-shaped FlowOutbound leaf: it implements tun.Port (a flow-capable
// outbound does) and accepts every network, so the FakeIP forward can commit the flow to it.
type f2e2eFlowOutbound struct {
	adapter.Outbound
	tag string
}

func (o *f2e2eFlowOutbound) Type() string      { return C.TypeSelector }
func (o *f2e2eFlowOutbound) Tag() string       { return o.tag }
func (o *f2e2eFlowOutbound) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (o *f2e2eFlowOutbound) PreMatchFlow(string, netip.Addr) adapter.PreMatchAction {
	return adapter.PreMatchFlow
}

func (o *f2e2eFlowOutbound) PortAddresses() (netip.Addr, netip.Addr) {
	return netip.MustParseAddr("10.0.0.1"), netip.MustParseAddr("10.0.0.2")
}
func (o *f2e2eFlowOutbound) PortMTU() uint32                          { return 1500 }
func (o *f2e2eFlowOutbound) AttachReturn(returnPath tun.Return) error { return nil }
func (o *f2e2eFlowOutbound) DetachReturn(returnPath tun.Return) error { return nil }
func (o *f2e2eFlowOutbound) WritePackets(packets [][]byte) error      { return nil }

var (
	_ adapter.FlowOutbound = (*f2e2eFlowOutbound)(nil)
	_ tun.Port             = (*f2e2eFlowOutbound)(nil)
)

// f2e2eGroup is the production shape the leaf-tag mistake breaks: the rules name the GROUP, the chain
// resolves through Selected() to a member with a different tag.
type f2e2eGroup struct {
	adapter.Outbound
	tag  string
	leaf adapter.Outbound
}

func (g *f2e2eGroup) Type() string      { return C.TypeSelector }
func (g *f2e2eGroup) Tag() string       { return g.tag }
func (g *f2e2eGroup) Network() []string { return []string{N.NetworkTCP, N.NetworkUDP} }

func (g *f2e2eGroup) Selected(string) adapter.Outbound { return g.leaf }
func (g *f2e2eGroup) All() []string                    { return []string{g.leaf.Tag()} }
func (g *f2e2eGroup) AttachConnection(io.Closer) func() {
	return func() {}
}

var _ adapter.OutboundGroup = (*f2e2eGroup)(nil)

// f2e2ePreMatch runs the production PreMatch entry for one FakeIP flow whose `resolve` action answers
// with candidates. It returns the verdict, the resolver (so the caller can prove the resolve action
// really ran) and the leaf the group selected.
func f2e2ePreMatch(t *testing.T, network string, candidates []netip.Addr) (adapter.PreMatchResult, *f2Resolver, *f2e2eFlowOutbound) {
	t.Helper()
	require.NotEqual(t, f2e2eGroupTag, f2e2eLeafTag,
		"the whole differential is that the rule's tag and the leaf's tag differ")

	resolver := &f2Resolver{addresses: candidates}
	leaf := &f2e2eFlowOutbound{tag: f2e2eLeafTag}
	group := &f2e2eGroup{tag: f2e2eGroupTag, leaf: leaf}
	store := &f2e2eFakeIPStore{address: netip.MustParseAddr(f2e2eFakeIP), domain: f2TargetName}
	router := &Router{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		dns:    resolver,
		dnsTransport: &f2e2eDNSTransportManager{
			fakeIP: &f2e2eFakeIPTransport{store: store},
		},
		// The address rule that cannot match a domain destination, then the resolve action that
		// publishes the candidates, then the rule that routes the NAME to the group.
		rules:          []adapter.Rule{f2RejectAddresses(t), f2ResolveRule(t, false), f2RouteRule(t, f2e2eGroupTag)},
		ruleNeedsPaths: make([]bool, 3),
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{f2e2eGroupTag: group, f2e2eLeafTag: leaf},
			def:   leaf,
		},
	}

	// Exactly what the kernel hands adapter.JudgeFlow for a TUN flow: the placeholder address, the
	// client's tuple, and no name - the FakeIP store is what recovers the name.
	metadata := adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     network,
		Source:      M.SocksaddrFrom(netip.MustParseAddr("192.168.1.2"), 40000),
		Destination: M.SocksaddrFrom(netip.MustParseAddr(f2e2eFakeIP), 443),
	}
	return router.PreMatch(metadata, nil), resolver, leaf
}

// TestF2PreMatchFakeIPForwardKeepsOnlyThePermittedCandidate is the mixed-candidate half: the refused
// address must be dropped and the permitted one must be the address the flow is committed to. It is
// also the leaf-tag differential - with `outbound.Tag()` instead of the rule tag, the rule answer
// (`vpn`) never equals the leaf tag (`wg`), every candidate is refused, and this case becomes
// PreMatchReject.
func TestF2PreMatchFakeIPForwardKeepsOnlyThePermittedCandidate(t *testing.T) {
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		t.Run(network, func(t *testing.T) {
			result, resolver, leaf := f2e2ePreMatch(t, network, []netip.Addr{
				netip.MustParseAddr(f2Rejected),
				netip.MustParseAddr(f2Permitted),
			})

			require.Equal(t, adapter.PreMatchFlow, result.Action,
				"one candidate is permitted, so the forward must commit the flow to the group's leaf")
			require.Same(t, adapter.Outbound(leaf), result.Outbound,
				"the committed outbound is the member the group selected, not the group itself")
			require.Equal(t, 1, resolver.calls,
				"the candidate list really came from the production resolve action")

			require.True(t, result.Destination.IsValid(),
				"a committed FakeIP flow must name the address it will dial")
			require.Equal(t, netip.MustParseAddr(f2Permitted), result.Destination.Addr(),
				"the address the flow is committed to must be the one the policy permits")
			require.NotEqual(t, netip.MustParseAddr(f2Rejected), result.Destination.Addr(),
				"the refused address must not reach the flow through the pre-match forward")
			require.NotEqual(t, netip.MustParseAddr(f2e2eFakeIP), result.Destination.Addr(),
				"the FakeIP placeholder is not a dialable address and must have been replaced")
			require.Equal(t, uint16(443), result.Destination.Port(),
				"the client's port must survive the candidate selection")
		})
	}
}

// TestF2PreMatchFakeIPForwardRejectsWhenEveryCandidateIsRefused is the fail-closed half: the forward
// has nothing left to commit, so the flow is refused here rather than falling back to an address no
// rule judged.
func TestF2PreMatchFakeIPForwardRejectsWhenEveryCandidateIsRefused(t *testing.T) {
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		t.Run(network, func(t *testing.T) {
			result, resolver, _ := f2e2ePreMatch(t, network, []netip.Addr{netip.MustParseAddr(f2Rejected)})

			require.Equal(t, adapter.PreMatchReject, result.Action,
				"every candidate is refused, so the flow must be refused instead of dialling one")
			require.False(t, result.Destination.IsValid(),
				"a rejected flow must not carry a destination: that address would be dialled unjudged")
			require.Nil(t, result.Outbound,
				"a rejected flow must not commit to an outbound")
			require.Equal(t, 1, resolver.calls,
				"the refusal is the judgement of a real resolved candidate, not of an empty list")
		})
	}
}

// f2e2ePreMatchDefault is the same fixture with NO outbound rule: the rules walk ends with nothing
// deciding, so preMatchFlow receives the empty tag and takes the default-outbound path. That path is
// where the round-3 review found its regression: the empty tag was passed to the candidate judge, so
// a candidate whose own walk also ends at the default outbound (tag `wg`) was compared against ""
// and refused - every FakeIP flow on the default outbound became PreMatchReject.
func f2e2ePreMatchDefault(t *testing.T, network string, candidates []netip.Addr) (adapter.PreMatchResult, *f2Resolver, *f2e2eFlowOutbound) {
	t.Helper()
	resolver := &f2Resolver{addresses: candidates}
	leaf := &f2e2eFlowOutbound{tag: f2e2eLeafTag}
	store := &f2e2eFakeIPStore{address: netip.MustParseAddr(f2e2eFakeIP), domain: f2TargetName}
	router := &Router{
		ctx:    context.Background(),
		logger: log.NewNOPFactory().Logger(),
		dns:    resolver,
		dnsTransport: &f2e2eDNSTransportManager{
			fakeIP: &f2e2eFakeIPTransport{store: store},
		},
		// No outbound rule at all: the reject-then-resolve rules cannot decide the flow, so the
		// default outbound carries it.
		rules:          []adapter.Rule{f2RejectAddresses(t), f2ResolveRule(t, false)},
		ruleNeedsPaths: make([]bool, 2),
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{f2e2eLeafTag: leaf},
			def:   leaf,
		},
	}
	metadata := adapter.InboundContext{
		Inbound:     "tun-in",
		InboundType: C.TypeTun,
		Network:     network,
		Source:      M.SocksaddrFrom(netip.MustParseAddr("192.168.1.2"), 40000),
		Destination: M.SocksaddrFrom(netip.MustParseAddr(f2e2eFakeIP), 443),
	}
	return router.PreMatch(metadata, nil), resolver, leaf
}

// TestF2PreMatchDefaultOutboundKeepsOnlyThePermittedCandidate is the round-3 regression, mixed half.
func TestF2PreMatchDefaultOutboundKeepsOnlyThePermittedCandidate(t *testing.T) {
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		t.Run(network, func(t *testing.T) {
			result, resolver, leaf := f2e2ePreMatchDefault(t, network, []netip.Addr{
				netip.MustParseAddr(f2Rejected),
				netip.MustParseAddr(f2Permitted),
			})
			require.Equal(t, 1, resolver.calls, "the resolve action must have run")
			require.Equal(t, adapter.PreMatchFlow, result.Action,
				"a FakeIP flow on the DEFAULT outbound must still be committed to its flow outbound: "+
					"judging its candidate against the empty tag refuses every address")
			require.Equal(t, f2e2eLeafTag, result.Outbound.Tag(),
				"and the flow is committed to the default outbound it selected")
			require.Equal(t, netip.MustParseAddr(f2Permitted), result.Destination.Addr(),
				"the permitted candidate is the one and only destination")
			require.Equal(t, uint16(443), result.Destination.Port())
			require.NotEqual(t, netip.MustParseAddr(f2Rejected), result.Destination.Addr(),
				"the refused address must not be forwarded")
			_ = leaf
		})
	}
}

// TestF2PreMatchDefaultOutboundRejectsWhenEveryCandidateIsRefused is the fail-closed half: the fix
// must not turn the default path into a blanket permit.
func TestF2PreMatchDefaultOutboundRejectsWhenEveryCandidateIsRefused(t *testing.T) {
	for _, network := range []string{N.NetworkTCP, N.NetworkUDP} {
		t.Run(network, func(t *testing.T) {
			result, _, _ := f2e2ePreMatchDefault(t, network, []netip.Addr{netip.MustParseAddr(f2Rejected)})
			require.Equal(t, adapter.PreMatchReject, result.Action,
				"with nothing left to forward the flow must be refused, not committed to an "+
					"unjudged address")
			require.False(t, result.Destination.IsValid(), "and no destination may be handed on")
		})
	}
}
