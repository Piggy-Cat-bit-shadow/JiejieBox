package route

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type guardMutableDNS struct {
	adapter.DNSRouter
	mu          sync.Mutex
	answers     map[string][]netip.Addr
	lookupErr   error
	environment uint64
	policy      uint64
}

func (d *guardMutableDNS) Lookup(_ context.Context, domain string, _ adapter.DNSQueryOptions) ([]netip.Addr, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.lookupErr != nil {
		return nil, d.lookupErr
	}
	return append([]netip.Addr(nil), d.answers[domain]...), nil
}

func (d *guardMutableDNS) LookupReverseMapping(netip.Addr) (string, bool) { return "", false }

func (d *guardMutableDNS) DNSGeneration() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.environment
}

func (d *guardMutableDNS) DNSPolicyGeneration() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.policy
}

func (d *guardMutableDNS) setAnswer(domain string, addresses ...string) {
	d.mu.Lock()
	defer d.mu.Unlock()
	values := make([]netip.Addr, 0, len(addresses))
	for _, address := range addresses {
		values = append(values, netip.MustParseAddr(address))
	}
	d.answers[domain] = values
}

func (d *guardMutableDNS) bumpPolicy() {
	d.mu.Lock()
	d.policy++
	d.mu.Unlock()
}

func (d *guardMutableDNS) setError(err error) {
	d.mu.Lock()
	d.lookupErr = err
	d.mu.Unlock()
}

type guardReviewPacket struct {
	destination M.Socksaddr
	payload     string
}

type guardReviewSource struct {
	packets []guardReviewPacket
	index   int
}

var errGuardReviewExhausted = errors.New("guard review source exhausted")

func (s *guardReviewSource) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	if s.index >= len(s.packets) {
		return M.Socksaddr{}, errGuardReviewExhausted
	}
	packet := s.packets[s.index]
	s.index++
	_, _ = buffer.WriteString(packet.payload)
	return packet.destination, nil
}

func (s *guardReviewSource) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	buffer.Release()
	return nil
}

func (s *guardReviewSource) Close() error                     { return nil }
func (s *guardReviewSource) LocalAddr() net.Addr              { return &net.UDPAddr{} }
func (s *guardReviewSource) SetDeadline(time.Time) error      { return nil }
func (s *guardReviewSource) SetReadDeadline(time.Time) error  { return nil }
func (s *guardReviewSource) SetWriteDeadline(time.Time) error { return nil }

func guardCIDRRule(t *testing.T, prefix string, action option.RuleAction) adapter.Rule {
	t.Helper()
	value := badoption.Prefixable(netip.MustParsePrefix(prefix))
	rule, err := R.NewDefaultRule(context.Background(), log.NewNOPFactory().Logger(), option.DefaultRule{
		RawDefaultRule: option.RawDefaultRule{IPCIDR: []*badoption.Prefixable{&value}},
		RuleAction:     action,
	})
	require.NoError(t, err)
	return rule
}

func guardRejectCIDR(t *testing.T, prefix string) adapter.Rule {
	return guardCIDRRule(t, prefix, option.RuleAction{Action: C.RuleActionTypeReject})
}

func guardSetRules(router *Router, rules ...adapter.Rule) {
	router.rules = rules
	router.ruleNeedsPaths = make([]bool, len(rules))
}

type guardDomainRule struct {
	domain string
	action adapter.RuleAction
}

func (r *guardDomainRule) Match(metadata *adapter.InboundContext) bool {
	return metadata.Domain == r.domain
}
func (r *guardDomainRule) String() string             { return "guard-domain-" + r.domain }
func (r *guardDomainRule) Type() string               { return "guard-domain" }
func (r *guardDomainRule) Action() adapter.RuleAction { return r.action }
func (r *guardDomainRule) Start() error               { return nil }
func (r *guardDomainRule) Close() error               { return nil }

func TestPacketDestinationGuardSniffsCurrentDatagramInsteadOfSkippingSniffRule(t *testing.T) {
	ctx := context.Background()
	sniffRule := &fixedRule{action: &R.RuleActionSniff{
		SnifferNames: []string{"guard-sniff"},
		PacketSniffers: []sniff.PacketSniffer{
			func(_ context.Context, metadata *adapter.InboundContext, _ []byte) error {
				metadata.Domain = "sniffed.example"
				metadata.Protocol = "guard-sniff"
				return nil
			},
		},
	}}
	router := &Router{
		ctx:    ctx,
		logger: log.NewNOPFactory().Logger(),
		rules: []adapter.Rule{
			sniffRule,
			&guardDomainRule{domain: "sniffed.example", action: &R.RuleActionReject{}},
		},
		ruleNeedsPaths: []bool{false, false},
	}
	source := &guardReviewSource{packets: []guardReviewPacket{
		{destination: M.ParseSocksaddr("203.0.113.10:80"), payload: "sniffable"},
	}}
	guard := newPacketDestinationGuard(ctx, router, source, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	_, err := guard.ReadPacket(buf.NewSize(64))
	require.ErrorIs(t, err, errGuardReviewExhausted,
		"a guard must run the matched sniff action on this datagram, not continue on empty sniff metadata")
}

// The reviewer's DNS counterexample: a rule decision resolves a public address
// for the first datagram; a later resolution for the same name returns a
// rejected private address. The outbound must receive the concrete authorised
// address, never the name it could resolve differently, and a policy
// generation change must make the next decision see the new answer.
func TestPacketDestinationGuardBindsDomainDecisionToConcreteAddress(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"rebind.example": {netip.MustParseAddr("203.0.113.10")},
	}}
	router := &Router{
		ctx:    ctx,
		logger: log.NewNOPFactory().Logger(),
		dns:    dns,
		rules: []adapter.Rule{
			guardRejectCIDR(t, "198.51.100.0/24"),
		},
		ruleNeedsPaths: make([]bool, 1),
	}
	domain := M.Socksaddr{Fqdn: "rebind.example", Port: 443}
	source := &guardReviewSource{packets: []guardReviewPacket{
		{destination: domain, payload: "first"},
		{destination: domain, payload: "cached"},
		{destination: domain, payload: "after-policy-change"},
	}}
	guard := newPacketDestinationGuard(ctx, router, source, adapter.InboundContext{
		Network:     N.NetworkUDP,
		Destination: M.ParseSocksaddr("203.0.113.1:53"),
	}, nil)

	first, err := guard.ReadPacket(buf.NewSize(64))
	require.NoError(t, err)
	require.True(t, first.IsIP(), "the outbound must not receive a re-resolvable name")
	require.Equal(t, netip.MustParseAddr("203.0.113.10"), first.Addr)

	// A resolver answer changed while the decision is still cached: the
	// concrete pinned address is still what will be sent, never the new one.
	dns.setAnswer("rebind.example", "198.51.100.7")
	cached, err := guard.ReadPacket(buf.NewSize(64))
	require.NoError(t, err)
	require.Equal(t, first, cached)

	// ClearCache/mode-switch advances the DNS policy generation. The guard
	// must drop the decision and reject the now-private answer.
	dns.bumpPolicy()
	_, err = guard.ReadPacket(buf.NewSize(64))
	require.ErrorIs(t, err, errGuardReviewExhausted)
	require.Error(t, guard.rejectErr)
}

func TestPacketDestinationGuardTransientResolverErrorRecovers(t *testing.T) {
	ctx := context.Background()
	resolverErr := errors.New("temporary resolver failure")
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"transient.example": {netip.MustParseAddr("203.0.113.10")},
	}, lookupErr: resolverErr}
	router := &Router{ctx: ctx, logger: log.NewNOPFactory().Logger(), dns: dns}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	destination := M.Socksaddr{Fqdn: "transient.example", Port: 443}

	require.False(t, guard.permits(destination))
	require.ErrorIs(t, guard.rejectErr, resolverErr)
	require.Zero(t, packetGuardMapEntries(guard), "a transient resolver error must not be memoised")

	dns.setError(nil)
	require.True(t, guard.permits(destination), "the guard must recover after the resolver returns")
}

func TestPacketDestinationGuardAdmitsFirstWhenEveryCandidateIsAllowed(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"all-allowed.example": {
			netip.MustParseAddr("203.0.113.10"),
			netip.MustParseAddr("203.0.113.11"),
		},
	}}
	router := &Router{ctx: ctx, logger: log.NewNOPFactory().Logger(), dns: dns}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	authorized, permitted := guard.authorize(M.Socksaddr{Fqdn: "all-allowed.example", Port: 443})
	require.True(t, permitted)
	require.Equal(t, netip.MustParseAddr("203.0.113.10"), authorized.Addr)
}

func TestPacketDestinationGuardRuleChangeConverges(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"policy.example": {netip.MustParseAddr("203.0.113.20")},
	}}
	router := &Router{ctx: ctx, logger: log.NewNOPFactory().Logger(), dns: dns}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	destination := M.Socksaddr{Fqdn: "policy.example", Port: 443}

	require.True(t, guard.permits(destination))

	// Publishing a new rule object/slice invalidates the prior permit even
	// without a manager callback or DNS generation bump.
	guardSetRules(router, guardRejectCIDR(t, "203.0.113.0/24"))
	require.False(t, guard.permits(destination), "a previously allowed decision must not survive a rule change")

	// Removing the rule must converge back without restarting the session.
	guardSetRules(router)
	require.True(t, guard.permits(destination))
}
