package route

// F-2: a dial candidate produced by a `resolve` action is a NETWORK OPERATION waiting to happen, and
// the route policy has to judge it before it does.
//
// # The defect
//
// A resolve action publishes metadata.DestinationAddresses, and routeConnection / the packet path
// hand that list straight to the dialer, which tries the candidates in order. Nothing between the
// publication and the dial asked whether the policy allows THIS process to reach those addresses.
// A flow that was authorised as a NAME could therefore dial an address that a rule rejects - the
// review's "a rejected address is still dialled" - and the list can contain addresses the flow's own
// outbound would never have been given: the rules that route that ADDRESS elsewhere were simply not
// consulted.
//
// # What this file does
//
// For every candidate it asks the production rule walk the same question the flow itself answered -
// "what would the policy do with a flow to this address?" - and keeps the candidate only when the
// answer sends it through the outbound this flow already selected. Everything else is dropped
// BEFORE the dialer sees it, so a refused candidate costs zero dials and zero bytes.
//
// # Why the decision is not a boolean
//
// route/packet_destination_guard.go already has checkPacketDestination, and it is not reusable here:
// it answers true for ANY *rule.RuleActionRoute, so it cannot tell "this address is routed the way
// this flow is" from "this address is routed somewhere else". The question here is exactly that
// difference, so the walk has to report the ACTION, not a yes/no. That is also why this file does
// not call it and why the guard's contract is untouched.
//
// # What it deliberately does not do
//
// It does not re-run actions: a resolve action on a candidate would recurse into DNS, and a sniff
// action has no stream here. Only rules that DECIDE a flow are read, and the ones that merely
// continue the walk are stepped over exactly as matchRule steps over them.
//
// It does not touch metadata.MatchAddresses. A `match_only` resolve publishes there, and those
// addresses are matching evidence with no dial behind them - the option's whole point.

import (
	"context"
	"net/netip"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	R "github.com/sagernet/sing-box/route/rule"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
)

// errDialCandidateRefused is the fail-closed error: every candidate the flow was given is refused by
// the policy, so there is no address this process may dial for it.
var errDialCandidateRefused = E.New("every resolved dial candidate is refused by the route policy")

var _ adapter.DialCandidateAdmitter = (*Router)(nil)

// AdmitDialCandidates exposes the existing mandatory policy admission to a failover owner that
// resolves an actual leaf per attempt. The caller passes a per-attempt metadata copy.
func (r *Router) AdmitDialCandidates(ctx context.Context, metadata *adapter.InboundContext, flowOutbound string) error {
	return r.admitDialCandidates(ctx, metadata, flowOutbound)
}

// admitDialCandidates removes the candidates the policy does not allow this flow to dial, and fails
// closed when that leaves nothing.
//
// flowOutbound is the outbound tag this flow has already selected. It is a parameter rather than a
// field read so this decision cannot be made against a metadata copy that has not been selected yet
// (the caller sets metadata.RouteOutbound immediately before calling this).
//
// The caller must not dial when this returns an error. An empty candidate list is NOT a safe
// outcome: the dialer treats an empty list as "use destination.Addr", which for a domain target is
// invalid and would fall through to a resolver - a dial the policy never saw.
func (r *Router) admitDialCandidates(ctx context.Context, metadata *adapter.InboundContext, flowOutbound string) error {
	if len(metadata.DestinationAddresses) == 0 {
		return nil
	}
	permitted := make([]netip.Addr, 0, len(metadata.DestinationAddresses))
	var refused []string
	for _, candidate := range metadata.DestinationAddresses {
		allowed, reason := r.dialCandidatePermitted(metadata, candidate, flowOutbound)
		if allowed {
			permitted = append(permitted, candidate)
			continue
		}
		refused = append(refused, candidate.String()+" ("+reason+")")
	}
	if len(permitted) == 0 {
		// A rejected error, not an ordinary failure: the policy refused this flow, so the caller
		// closes the connection and reports it the way every other rejection is reported. The
		// detail stays in the cause and is reachable through errors.Is / errors.Unwrap.
		return &R.RejectedError{Cause: E.Cause(errDialCandidateRefused,
			"destination ", metadata.Destination, " may not be dialled on outbound ", flowOutbound,
			": ", strings.Join(refused, "; "))}
	}
	if len(refused) > 0 {
		r.logger.DebugContext(ctx, "refused ", len(refused), " of ", len(metadata.DestinationAddresses),
			" dial candidate(s) for ", metadata.Destination, " on outbound ", flowOutbound, ": ",
			strings.Join(refused, "; "))
	}
	metadata.DestinationAddresses = permitted
	return nil
}

// dialCandidatePermitted answers "may THIS flow dial this address?" and names the reason when not.
func (r *Router) dialCandidatePermitted(metadata *adapter.InboundContext, candidate netip.Addr, flowOutbound string) (bool, string) {
	if !candidate.IsValid() {
		return false, "not a usable address"
	}
	candidateMetadata := *metadata
	candidateMetadata.Destination = M.SocksaddrFrom(candidate, metadata.Destination.Port)
	// The caller's own target name need not also be in Domain: an explicit FQDN lives in the
	// DESTINATION, and FakeIP recovery deliberately puts it there and leaves Domain empty. Without
	// this, the candidate would be judged without the name that decided the flow, a domain rule
	// would stop applying to its own candidates, and a legitimate candidate of a name routed to A
	// would be refused because it falls through to the default B.
	if candidateMetadata.Domain == "" && metadata.Destination.IsDomain() {
		candidateMetadata.Domain = metadata.Destination.Fqdn
	}
	// The address family is a property of the CANDIDATE, not of the flow. A dual-stack name whose
	// flow started on IPv4 can legitimately produce IPv6 candidates, and carrying the flow's
	// ip_version over would let an `ip_version: 4` rule decide an IPv6 address.
	if candidate.Is4() || candidate.Is4In6() {
		candidateMetadata.IPVersion = 4
	} else {
		candidateMetadata.IPVersion = 6
	}
	// The candidate list is what is being judged, so it must not be an input to the judgement.
	candidateMetadata.DestinationAddresses = nil
	candidateMetadata.DestinationAddressesRouteOnly = false
	candidateMetadata.MatchAddresses = nil
	candidateMetadata.RouteRule = ""
	candidateMetadata.RouteOutbound = ""
	candidateMetadata.OutboundChain = nil
	// metadata.Domain is deliberately KEPT. It is evidence about the target the caller asked for -
	// not a guess - so a domain rule that decided the flow is allowed to decide the candidate too.
	// The address is added to it, which is what lets an address rule that comes FIRST in the
	// configuration be the one that refuses a candidate of a name routed elsewhere.

	action := r.decidingAction(&candidateMetadata)
	if action == nil {
		defaultTag := ""
		if r.outbound != nil && r.outbound.Default() != nil {
			defaultTag = r.outbound.Default().Tag()
		}
		if defaultTag == flowOutbound {
			return true, ""
		}
		return false, "no rule decides it, so the default outbound applies instead of " + flowOutbound
	}
	switch action := action.(type) {
	case *R.RuleActionRoute:
		if action.Outbound == flowOutbound {
			return true, ""
		}
		return false, "the route policy sends this address to outbound " + action.Outbound
	case *R.RuleActionReject:
		return false, "the route policy refuses this address"
	case *R.RuleActionBypass:
		if action.Outbound == flowOutbound {
			return true, ""
		}
		return false, "the route policy bypasses this address to outbound " + action.Outbound
	case *R.RuleActionHijackDNS:
		// The policy says traffic to this address is a DNS query the router answers itself. Dialling
		// it would be the very connection the rule exists to prevent.
		return false, "the route policy hijacks DNS sent to this address"
	default:
		return false, "unknown route action " + action.Type()
	}
}

// permittingFakeIPCandidates is the FakeIP pre-match forward's share of the same decision.
//
// The TUN pre-match path hands ONE candidate to a FlowOutbound, and that candidate becomes the
// destination of a real flow. It therefore has to pass the same judgement as the two connection
// paths; before it did, an address the policy refuses could still reach a flow through this path.
//
// It returns the candidates that may be used, in order. An empty result means the caller must
// refuse the flow rather than fall back to an unjudged address.
func (r *Router) permittingFakeIPCandidates(metadata *adapter.InboundContext, flowOutbound string) []netip.Addr {
	permitted := make([]netip.Addr, 0, len(metadata.DestinationAddresses))
	for _, candidate := range metadata.DestinationAddresses {
		if allowed, _ := r.dialCandidatePermitted(metadata, candidate, flowOutbound); allowed {
			permitted = append(permitted, candidate)
		}
	}
	return permitted
}

// decidingAction is the matching half of matchRule: the rule that decides a flow, or nil when no rule
// does and the default outbound applies.
//
// It walks the same rules in the same order and steps over the same actions matchRule steps over
// (a bypass with no target keeps matching). It performs no action at all, so it cannot resolve, sniff
// or hijack - those need a stream and a flow, and this question is asked about an address the flow
// has already been authorised for.
func (r *Router) decidingAction(metadata *adapter.InboundContext) adapter.RuleAction {
	for _, rule := range r.rules {
		metadata.ResetRuleCache()
		if !rule.Match(metadata) {
			continue
		}
		// The rule's route options are applied for EVERY matched rule, exactly as matchRule does
		// (route.go:1611), not only for the one that decides. A non-deciding action - a sniff, a
		// bypass with no target, a resolve - can carry override_address / override_port, and the
		// production walk then evaluates the LATER rules against the rewritten destination. Skipping
		// it here made the candidate walk diverge from the flow's own walk, and the divergence was
		// fail-OPEN: a candidate the policy would have rewritten and refused could be kept. Found by
		// the round-10 adversarial pass (D10-70).
		applyActionRouteOptions(metadata, rule.Action())
		switch action := rule.Action().(type) {
		case *R.RuleActionRoute, *R.RuleActionReject, *R.RuleActionHijackDNS:
			return action
		case *R.RuleActionBypass:
			if action.Outbound == "" {
				continue
			}
			return action
		}
	}
	return nil
}
