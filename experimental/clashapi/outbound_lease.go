package clashapi

import (
	"github.com/sagernet/sing-box/adapter"
)

// acquireProbeLease pins the object a delay probe is about to dial through.
//
// # Why the probes need this at all
//
// A group's own DialContext takes the manager's hand-off lease (protocol/group/selector.go), but the
// Clash delay endpoints do not go through a group's dial: they resolve a leaf (or re-read a group's
// members) and hand that OBJECT straight to urltest.Measure, which calls DialContext on it. Nothing in
// that path holds the lease. A provider update that replaces the tag can therefore retire and close
// the object between the read and the dial, and the probe then dials an already closed node and
// reports 503 although a valid replacement is published. The evidence classifiers keep that from being
// mistaken for an unhealthy node, but dialling a closed object is still wrong.
//
// adapter.OutboundLeaseManager is the mechanism the router and the selector use for exactly this
// window: it keeps a replaced object open until the release, and answers ok=false when the object was
// already retired, so the caller must not dial it. A manager without the capability (test doubles,
// embedders with no dynamic namespace) answers with a no-op, the same contract route/route.go relies
// on.
func (s *Server) acquireProbeLease(object adapter.Outbound) (func(), bool) {
	if object == nil || s.outbound == nil {
		return func() {}, true
	}
	if manager, isManager := s.outbound.(adapter.OutboundLeaseManager); isManager {
		return manager.AcquireOutbound(object)
	}
	return func() {}, true
}

// leaseProbeTarget leases the object a delay probe resolved, re-reading the TAG once when the lease is
// refused.
//
// A refusal means the object was replaced and retired between the read and the lease. The tag still
// routes, so it is re-read and the live replacement is leased instead - the same recovery
// route/route.go performs for the connection hand-off. ok=false means the tag no longer resolves to an
// object this probe may dial, and the caller must leave it unmeasured rather than dial a closed node.
func (s *Server) leaseProbeTarget(object adapter.Outbound) (adapter.Outbound, func(), bool) {
	release, leased := s.acquireProbeLease(object)
	if leased {
		return object, release, true
	}
	replacement, found := s.lookupProbeTarget(object.Tag())
	if !found {
		return nil, nil, false
	}
	release, leased = s.acquireProbeLease(replacement)
	if !leased {
		return nil, nil, false
	}
	return replacement, release, true
}

// lookupProbeTarget resolves a tag the way the delay endpoints' routing does: outbounds first, then
// endpoints. It exists so a replacement is found in the same namespace the request resolved from.
func (s *Server) lookupProbeTarget(tag string) (adapter.Outbound, bool) {
	if s.outbound != nil {
		if object, loaded := s.outbound.Outbound(tag); loaded && object != nil {
			return object, true
		}
	}
	if s.endpoint != nil {
		if endpoint, loaded := s.endpoint.Get(tag); loaded && endpoint != nil {
			return endpoint, true
		}
	}
	return nil, false
}
