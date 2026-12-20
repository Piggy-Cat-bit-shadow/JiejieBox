package route

import (
	"context"
	"net/netip"
	"sync"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// A rule matching one DNS candidate (203.0.113.10) precedes a reject rule
// matching another candidate (198.51.100.7). The guard's aggregate rule walk
// selects the route rule because any candidate matches it, but the first
// returned candidate is the rejected one. Per-candidate admission must drop
// that address (or deny the datagram).
func TestR33GuardFirstCandidateMustBeIndividuallyPermitted(t *testing.T) {
	ctx := context.Background()
	dns := &guardMutableDNS{answers: map[string][]netip.Addr{
		"multi.example": {
			netip.MustParseAddr("198.51.100.7"),
			netip.MustParseAddr("203.0.113.10"),
		},
	}}
	routeAction := option.RuleAction{Action: C.RuleActionTypeRoute, RouteOptions: option.RouteActionOptions{Outbound: "direct"}}
	direct := &open26Outbound{tag: "direct"}
	router := &Router{
		ctx:    ctx,
		logger: log.NewNOPFactory().Logger(),
		dns:    dns,
		rules: []adapter.Rule{
			guardCIDRRule(t, "203.0.113.0/24", routeAction),
			guardRejectCIDR(t, "198.51.100.0/24"),
		},
		ruleNeedsPaths: []bool{false, false},
		outbound: &stubOutboundManager{
			byTag: map[string]adapter.Outbound{"direct": direct},
			def:   direct,
		},
	}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	guard.bindSessionOutbound(direct, []adapter.Outbound{direct})
	domain := M.Socksaddr{Fqdn: "multi.example", Port: 443}
	authorized, permitted := guard.authorize(domain)
	t.Logf("permitted=%v authorized=%v err=%v", permitted, authorized, guard.rejectErr)
	if permitted {
		require.NotEqual(t, netip.MustParseAddr("198.51.100.7"), authorized.Addr,
			"authorized destination is the candidate the reject rule rejects")
	}
	require.False(t, permitted, "the guard must not authorise/pin a candidate that its own reject rule rejects")
}

type r33BumpPolicyDNS struct {
	adapter.DNSRouter
	mu     sync.Mutex
	policy uint64
}

func (d *r33BumpPolicyDNS) Lookup(context.Context, string, adapter.DNSQueryOptions) ([]netip.Addr, error) {
	d.mu.Lock()
	d.policy++
	d.mu.Unlock()
	return []netip.Addr{netip.MustParseAddr("203.0.113.10")}, nil
}
func (d *r33BumpPolicyDNS) LookupReverseMapping(netip.Addr) (string, bool) { return "", false }
func (d *r33BumpPolicyDNS) DNSGeneration() uint64                          { return 0 }
func (d *r33BumpPolicyDNS) DNSPolicyGeneration() uint64 {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.policy
}

// The policy generation moves during BOTH allowed evaluations. The contract is
// retry once, then fail closed; the code instead returns the second assessment
// after the loop ends because stamp was updated to the final generation.
func TestR33GuardGenerationChangeInBothAttemptsFailsClosed(t *testing.T) {
	ctx := context.Background()
	dns := &r33BumpPolicyDNS{}
	router := &Router{
		ctx:    ctx,
		logger: log.NewNOPFactory().Logger(),
		dns:    dns,
	}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	domain := M.Socksaddr{Fqdn: "moving-policy.example", Port: 443}
	permitted := guard.permits(domain)
	t.Logf("permitted=%v policy=%d err=%v", permitted, dns.DNSPolicyGeneration(), guard.rejectErr)
	require.False(t, permitted, "a generation that changes during both evaluations must be refused, not accepted with the second answer")
}

type r33SequenceDNS struct {
	adapter.DNSRouter
	mu      sync.Mutex
	answers []netip.Addr
	next    int
}

func (d *r33SequenceDNS) Lookup(context.Context, string, adapter.DNSQueryOptions) ([]netip.Addr, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.next >= len(d.answers) {
		return nil, nil
	}
	answer := d.answers[d.next]
	d.next++
	return []netip.Addr{answer}, nil
}
func (d *r33SequenceDNS) LookupReverseMapping(netip.Addr) (string, bool) { return "", false }
func (d *r33SequenceDNS) DNSGeneration() uint64                          { return 0 }
func (d *r33SequenceDNS) DNSPolicyGeneration() uint64                    { return 0 }

type r33FqdnRule struct {
	fqdn   string
	action adapter.RuleAction
}

func (r *r33FqdnRule) Match(metadata *adapter.InboundContext) bool {
	return metadata.Destination.Fqdn == r.fqdn
}
func (r *r33FqdnRule) String() string             { return "r33-fqdn-" + r.fqdn }
func (r *r33FqdnRule) Type() string               { return "r33-fqdn" }
func (r *r33FqdnRule) Action() adapter.RuleAction { return r.action }
func (r *r33FqdnRule) Start() error               { return nil }
func (r *r33FqdnRule) Close() error               { return nil }

// A dial-candidate resolve followed by a match_only resolve leaves both lists:
// DestinationAddresses is the actual dial input (203.0.113.10); MatchAddresses
// is explicitly "for matching only" and must never be pinned as the sent
// destination. evaluateWithEvidence prefers MatchAddresses, so the outbound is
// sent to 198.51.100.7 instead of the dial candidate.
func TestR33GuardDoesNotDialMatchOnlyAddress(t *testing.T) {
	ctx := context.Background()
	dns := &r33SequenceDNS{answers: []netip.Addr{
		netip.MustParseAddr("203.0.113.10"),
		netip.MustParseAddr("198.51.100.7"),
	}}
	router := &Router{
		ctx:    ctx,
		logger: log.NewNOPFactory().Logger(),
		dns:    dns,
		rules: []adapter.Rule{
			&r33FqdnRule{fqdn: "matchonly.example", action: &R.RuleActionResolve{}},
			&r33FqdnRule{fqdn: "matchonly.example", action: &R.RuleActionResolve{MatchOnly: true}},
		},
		ruleNeedsPaths: []bool{false, false},
	}
	guard := newPacketDestinationGuard(ctx, router, nil, adapter.InboundContext{Network: N.NetworkUDP}, nil)
	domain := M.Socksaddr{Fqdn: "matchonly.example", Port: 443}
	authorized, permitted := guard.authorize(domain)
	t.Logf("permitted=%v authorized=%v err=%v", permitted, authorized, guard.rejectErr)
	require.True(t, permitted)
	require.Equal(t, netip.MustParseAddr("203.0.113.10"), authorized.Addr,
		"guard must dial DestinationAddresses, not the match_only evidence address")
}
