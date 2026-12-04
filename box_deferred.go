// The deferred-construction seam, installed for the node kinds that can honour it.
//
// # Why this is on and not behind a switch
//
// A configuration that names ten thousand nodes and dials three pays for all ten thousand at Start.
// The deferred seam makes a node cost its shared rebuild record and a small descriptor until
// something asks for it, and the reclaim policy in adapter/outbound/reclaim.go bounds how many
// expansions may exist at once (64 by default), so a full url-test round cannot leave the whole
// library expanded. That combination is the feature: the seam without the reclaim policy, or the
// policy without the seam, is not something an operator should have to assemble.
//
// # Why only some nodes
//
// The seam is installed unconditionally, but the constructor it installs admits a node only when a
// protocol proves that its option SHAPE can be rebuilt from a static record without moving an error
// stage and without a construction-time resource. Today that is Trojan (the existing Lazy recipe),
// SOCKS and plain/standard-TLS HTTP. Everything else returns "not mine" and takes the eager path
// unchanged, including its error stage.
package box

import (
	"context"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/outbound/catalog"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/protocol/http"
	"github.com/sagernet/sing-box/protocol/trojan"
)

// withDeferredOutbounds installs the deferred-construction seam on this box's outbound manager.
//
// The store is the Box's shared record space: static nodes (owner "") and provider nodes (owner =
// provider tag) both use it, but a record is keyed by owner, so the two can never share mutable
// ownership. The manager owns the budget and the reclaim sweep; this function only says which
// constructor the manager may consult.
func withDeferredOutbounds(manager *outbound.Manager, store *catalog.Store) {
	catalogConstructor := catalog.NewConstructor(store,
		http.CatalogProtocol(),
	)
	// Trojan keeps its existing Lazy recipe: the measured B->C increment for a unique-node
	// Trojan corpus is negative, so it is not admitted to the record store; the existing Lazy
	// constructor stays installed as the fallback and the two paths cannot both claim a node.
	trojanConstructor := trojan.DeferredConstructor()
	manager.SetDeferredOutboundConstructor(func(ctx context.Context, router adapter.Router, logger log.ContextLogger, tag string, outboundType string, options any, owner string) (adapter.Outbound, bool, error) {
		object, handled, err := catalogConstructor.Deferred(ctx, router, logger, tag, outboundType, options, owner)
		if handled || err != nil {
			return object, handled, err
		}
		return trojanConstructor(ctx, router, logger, tag, outboundType, options, owner)
	})
	// The production budget, installed explicitly rather than inherited from the seam's default:
	// it is DefaultDeferredReclaimPolicy plus the per-unit heavy cap, which is the only direction in
	// which the per-unit machinery becomes reachable in a shipped Box. See
	// ProductionDeferredReclaimPolicy for why the cap is not in the library default.
	manager.SetDeferredReclaimPolicy(outbound.ProductionDeferredReclaimPolicy())
}

// SetDeferredReclaimPolicy replaces this Box's deferred-expansion residency budget.
//
// It is the production setting entry point for MaxExpandedPerUnit. Installing the deferred seam
// already arms DefaultDeferredReclaimPolicy (which carries the heavy-unit cap), so a Box does not
// have to call this to get a per-unit budget; it exists for an embedder or a product that measured
// its own numbers, or that wants to disable the per-unit cap by setting the map to nil.
//
// It must be called after the Box is built and before traffic: the policy is read by each sweep, so
// a later change takes effect on the next trigger, exactly like Manager.SetDeferredReclaimPolicy.
func (s *Box) SetDeferredReclaimPolicy(policy outbound.DeferredReclaimPolicy) {
	if s == nil || s.outbound == nil {
		return
	}
	s.outbound.SetDeferredReclaimPolicy(policy)
}

// DeferredExpansionCount reports how many deferred nodes of this box are expanded right now.
//
// It exists because the number is the difference between the feature working and the feature
// costing more than it saves: a configuration whose every node is expanded after a url-test round is
// the +42% case the prototype measured, and a count that stays under the budget is the bounded case.
// A diagnostic or a test asks this instead of inferring it from a heap profile.
func (s *Box) DeferredExpansionCount() int {
	if s == nil || s.outbound == nil {
		return 0
	}
	return s.outbound.DeferredExpansionCount()
}

// requestDeferredReclaimAfterIdleWalk asks the budget for one sweep when the existing idle walk runs.
//
// # Why the Box asks, and not only the deferred nodes
//
// The policy documents the walk as its first trigger: "a deferred node reports that walk to its
// owner". Only LazyOutbound can report it (NotifyIdleWalk), because a deferred OUTBOUND is the object
// that method belongs to. The sweep's namespace is wider than that on purpose - it merges the
// endpoint manager, so a Heavy WireGuard device is a residency candidate - and an endpoint has no
// such reporter: it is built by the endpoint manager, not by the deferred seam, so nothing forwards
// the walk for it.
//
// The consequence was measurable: a configuration made only of endpoints (the common phone's one
// WireGuard endpoint) never requested a sweep at all. The per-unit Heavy cap existed, the sweep
// would have enforced it, and no trigger ever asked - the device stayed resident until the process
// died. Asking once per walk closes that without inventing a sampler or a timer: the request carries
// the same ReclaimCauseIdleWalk the deferred nodes already send, RequestDeferredReclaim debounces it
// with the policy's own MinInterval, and one sweep covers every object in the namespace (which is
// also cheaper than the N requests a walk over N deferred nodes currently produces).
func (s *Box) requestDeferredReclaimAfterIdleWalk() {
	if s == nil || s.outbound == nil || s.ctx == nil {
		return
	}
	s.outbound.RequestDeferredReclaim(s.ctx, outbound.ReclaimCauseIdleWalk)
}

// CatalogStats reports the Box's shared record space. It is a diagnostic for the same reason as
// DeferredExpansionCount: the record bytes and reference count are part of the net cost, not a
// detail to be inferred from a heap profile.
func (s *Box) CatalogStats() catalog.Stats {
	if s == nil {
		return catalog.Stats{}
	}
	return s.catalogStore.Stats()
}
