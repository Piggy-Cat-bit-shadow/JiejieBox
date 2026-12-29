package adapter

import (
	"context"
	"net/netip"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/common/observable"
)

// Note: for proxy protocols, outbound creates early connections by default.

type Outbound interface {
	Type() string
	Tag() string
	Network() []string
	Dependencies() []string
	N.Dialer
}

type OutboundWithPreferredRoutes interface {
	Outbound
	PreferredDomain(metadata *InboundContext, domain string) bool
	PreferredAddress(metadata *InboundContext, address netip.Addr) bool
}

type OutboundWithMultiplex interface {
	Outbound
	MultiplexEnabled() bool
}

// IPOnlyOutbound reports whether this outbound must receive an IP address, rather than a domain,
// for this flow. Route-only resolution uses it to decide whether resolved candidates are dialing
// evidence or were published solely for route matching.
type IPOnlyOutbound interface {
	Outbound
	IPOnly(metadata *InboundContext) bool
}

// OutboundRequiresIP reports whether this final outbound must receive IP addresses rather than a
// domain for this flow. A FlowOutbound owns the whole flow and therefore takes precedence over the
// per-network IPOnly capability.
func OutboundRequiresIP(outbound Outbound, metadata *InboundContext) bool {
	switch outbound := outbound.(type) {
	case FlowOutbound:
		return true
	case IPOnlyOutbound:
		return outbound.IPOnly(metadata)
	default:
		return false
	}
}

// ConnectionCopyTuner is an OPTIONAL capability an outbound may implement to tune
// how the route layer copies bytes for connections through it.
//
// It exists for a CHAINED hop: when the final outbound is itself a proxy, the
// connection carries an extra segment, and waiting for the framework's default byte
// threshold before growing the copy buffer delays the point at which the larger
// buffer starts paying off.
//
// It is deliberately a capability rather than a check on a tag or a username. A tag
// is configuration, so keying on one would make behaviour depend on what an operator
// happened to name an outbound; keying on the capability means only an outbound that
// explicitly opted in is affected, and every other outbound - including every other
// SOCKS outbound - keeps the default.
//
// Implementations report the setting the operator chose. Returning false means "use
// the framework default", never "use zero".
type ConnectionCopyTuner interface {
	Outbound
	EarlyConnectionBufferGrowth() bool
}

// CopyBufferGrowthTuner is an OPTIONAL capability a WRITER may implement to request
// that the copy feeding it grows its buffer early.
//
// # Why this lives on the writer rather than on the connection
//
// The route layer copies in two directions, and each direction calls
// bufio.CopyWithIncreateBuffer(destination, source, increaseBufferAfter, ...). The
// reason to grow early is a property of the DESTINATION writer: a writer with a large
// MTU or a padding geometry only benefits from a bigger buffer when the buffer matches
// that geometry.
//
// The threshold used to be derived from the connection's inbound type and then applied
// to BOTH directions. For Native Naive that was wrong in one of them: the padded writer
// is on the download side (target -> client), so Naive's own tuning correctly applied
// there. On the upload side (client -> target) the destination is an ordinary TCP or
// SOCKS writer with no such geometry, yet it received the Naive threshold too and grew
// early with nothing to gain.
//
// Implementing this interface lets a writer opt IN for exactly the copy that feeds it.
// A writer that does not implement it - every ordinary net.Conn, every SOCKS conn -
// keeps bufio.DefaultIncreaseBufferAfter, which is upstream behaviour.
//
// Returning false means "use the framework default", never "use zero".
type CopyBufferGrowthTuner interface {
	EarlyCopyBufferGrowth() bool
}

type FlowOutbound interface {
	Outbound
	tun.Port
	PreMatchFlow(network string, destination netip.Addr) PreMatchAction
}

// BypassableOutbound reports whether this outbound may be skipped entirely for a connection to a
// literal destination, letting the platform's own direct path carry the traffic.
//
// # What it answers, and what it does not
//
// It answers ONE question: "is this outbound, for THIS network and THIS literal destination,
// equivalent to connecting directly?" The destination is part of the answer because a dial option
// only disqualifies a flow if the userspace path would actually apply it to that flow - a domain
// resolver is not a reason to refuse a literal destination, and tcp_fast_open is not a reason to
// refuse a UDP flow.
//
// It knows nothing about the request it is serving, and it must not guess: an outbound cannot see
// FakeIP state, sniffed domains, destination rewrites, trackers or how it was selected.
//
// Whether a particular connection may take the fast path is therefore decided by the router,
// which does have that context. The split matters because the dangerous mistakes are all
// request-level, not outbound-level - an outbound that tried to decide alone would have to
// assume, and assuming is how a FakeIP address reaches the real network.
//
// # Who implements it
//
// Only an outbound whose behaviour is provably identical to a plain OS connect for the
// destination in question. A proxy, a group, an endpoint with its own socket handling, or a
// direct outbound configured with bind addresses, routing marks, TFO/MPTCP, network strategy or
// any other dial semantic must NOT implement it: bypassing those would silently discard
// configuration the user asked for.
type BypassableOutbound interface {
	Outbound
	// CanBypass reports whether a connection over this network to this literal destination may
	// bypass the userspace data path.
	//
	// A false result is always safe and always available. Implementations must return false
	// whenever they cannot prove equivalence.
	CanBypass(network string, destination netip.Addr) bool
}

// DestinationDNSOwner is an OPTIONAL capability an outbound implements when it can resolve the
// DESTINATION's domain itself, before writing the request to its peer - which is what
// option.DialerOptions.DestinationDNSOwnership declares.
//
// # Why the capability exists separately from the option
//
// The option is an operator's declaration; the capability is what the object can actually do. A
// configuration can set the flag on an outbound type that never reads it, and the result is the
// exact failure the flag exists to prevent - the domain travels to the peer anyway, silently -
// with nothing anywhere reporting the divergence. The start-time dry run in common/physicalpath
// compares the two and refuses the configuration when they disagree, and it can only do that if
// the object has a way to say yes.
//
// # Why it is not inferred from the type name
//
// A type-name list would have to be maintained next to the implementations it describes, and the
// two would drift: a new outbound that resolves the destination would be reported as incapable, or
// one that stopped resolving would keep being trusted. Implementing the interface is a statement
// by the code that does the work.
type DestinationDNSOwner interface {
	Outbound
	// DestinationDNSOwnership reports whether this outbound resolves a destination domain itself
	// and sends the resulting address to its peer.
	DestinationDNSOwnership() bool
}

// LocalDestinationDialer is an OPTIONAL capability for an outbound that reaches the destination
// ITSELF rather than handing the request to a peer.
//
// # Why this is a separate capability from DestinationDNSOwner
//
// `DestinationDNSOwner` answers a question about the WIRE: "does my peer receive an address instead
// of a domain". That question has no answer for a local dialer, because there is no peer and no
// request - the domain is resolved by the operating system as part of connecting. Reporting it there
// would be a claim about a wire that does not exist.
//
// The distinction matters because `destination_dns_ownership` is documented as a promise about what
// a DOWNSTREAM PROXY receives (option.DialerOptions), and its failure mode - the domain travelling
// to the peer - cannot occur when there is no peer. MEASURED, before this capability existed:
// `{"type": "direct", "destination_dns_ownership": true}` was REFUSED with "the destination domain
// would be sent to the peer", which describes an event that cannot happen. The same refusal hit the
// endpoints whose dial is local (a WireGuard or Tailscale tunnel resolves the destination on this
// device and encapsulates the packet).
//
// # Why it is not inferred from the type name
//
// Same reason as its sibling: a type-name list drifts from the implementations it describes.
// Implementing the interface is a statement by the code that does the work, and the dry run asks
// for it before it asks for the wire capability.
type LocalDestinationDialer interface {
	Outbound
	// DialsDestinationLocally reports that this outbound establishes the connection to the
	// destination on this device, so a destination domain never reaches a peer as a name.
	DialsDestinationLocally() bool
}

type OutboundRegistry interface {
	option.OutboundOptionsRegistry
	CreateOutbound(ctx context.Context, router Router, logger log.ContextLogger, tag string, outboundType string, options any) (Outbound, error)
}

type OutboundManager interface {
	Lifecycle
	Outbounds() []Outbound
	Outbound(tag string) (Outbound, bool)
	Default() Outbound
	Create(ctx context.Context, router Router, logger log.ContextLogger, tag string, outboundType string, options any) error
}

// HeavyExpansionBuildAdmission is the OPTIONAL capability an outbound manager provides so a heavy
// endpoint's first build or rebuild is admitted against the SAME per-unit residency inventory the
// C-06 sweep enforces. It is separate from OutboundManager so existing implementations and test
// doubles do not grow a method. The returned release is idempotent and must be called exactly once
// when the admitted build publishes, fails, is cancelled or is closed.
type HeavyExpansionBuildAdmission interface {
	AcquireHeavyExpansionBuild(ctx context.Context) (release func(), err error)
}

// DynamicOutboundManager is the half of the outbound namespace a component needs to change it
// while the Box is running.
//
// # Why it is a separate interface
//
// The static manager is the configuration's namespace: Create refuses a duplicate, and nothing is
// ever removed because the configuration does not change. A provider owns a DISJOINT part of the
// same namespace (its tags are prefixed with the provider's), and it must be able to replace a node
// whose definition changed and remove one the subscription dropped. Making those two verbs part of
// OutboundManager would publish them to every caller that only ever reads the configuration, and
// every test double of the interface would have to grow methods it does not implement.
//
// Replace is prepare-then-swap: the replacement is constructed and started BEFORE the old object is
// unlinked, so a constructor failure leaves the working node in place. Remove refuses while a
// remaining outbound still declares the tag as a dependency, so a provider update cannot leave a
// dangling reference behind.
type DynamicOutboundManager interface {
	OutboundManager
	Replace(ctx context.Context, router Router, logger log.ContextLogger, tag string, outboundType string, options any) error
	Remove(tag string) error
}

// OwnedDynamicOutboundManager is the OPTIONAL half of the dynamic namespace used by an owner-managed
// publisher such as an outbound provider.
//
// # The ownership rule it exposes
//
// A plain Replace closes the object it replaced at the swap. That is wrong for an owner whose
// subscribers (groups) learn about the replacement later, in a separate callback round: a new dial
// between the two can still obtain the previous object from the group, and closing it first hands
// that dial a closed object. MEASURED: every dial in that window failed with net.ErrClosed.
//
// So an owner-managed replacement parks the previous object as RETIRED instead of closing it.
// CompletePublication(owner, tags) is the barrier that ends the wait: the owner calls it only after
// every subscribed group was notified and every callback succeeded. At that point the retired object
// is closed unless an exact-object lease is still held: an in-flight hand-off, or a DetourDialer that
// actually resolved this generation and cached the object. Naming a tag in Dependencies() or
// References() does not by itself acquire such a lease and does not retain later retired generations.
//
// A failed publication calls nothing: the retired object keeps serving the previous selection, which
// is the documented "a failed update keeps the old state" contract. The next successful round
// completes both that round's tags and any still-pending ones.
type OwnedDynamicOutboundManager interface {
	DynamicOutboundManager
	// ReplaceOwned is Replace with an owner label. owner must be non-empty.
	ReplaceOwned(ctx context.Context, router Router, logger log.ContextLogger, tag string, outboundType string, options any, owner string) error
	// CompletePublication ends the retirement wait for tags published by owner.
	CompletePublication(owner string, tags []string) error
}

// OutboundLeaseManager is the OPTIONAL capability a dynamic outbound manager provides so a caller
// that obtained a member object can hand it off safely across a concurrent publication.
//
// # The gap it closes
//
// The publication barrier proves that every GROUP rebuilt its membership; it does not prove that a
// dial which already read the old selection has finished with that object. MEASURED deterministically:
// a dial was blocked inside the previous member's DialContext, the provider replaced the tag and
// completed the publication round, and the old object was closed under the dial - which then failed
// with net.ErrClosed although a valid replacement was published.
//
// A caller that is about to use an object it obtained (a group dial, the route handing a leaf to the
// connection manager) calls AcquireOutbound and releases it when the hand-off finishes. The check
// that the object is still published or retired and the increment of its user count are ONE
// critical section: a publication that lands after a read-only fast-path peek is re-checked under
// the exclusive lock, so an object closed in that window yields ok=false. ok=false also covers a
// provider tag that was removed (its tag entry is gone from both maps) and an object whose
// retirement already released; the caller must re-read its selection or refuse the flow rather than
// dial a closed object. A PUBLISHED non-provider object returns a no-op release with ok=true. The
// lease is not held by a global lock and never covers the network operation itself; it only prevents
// the publication barrier (or a guarded removal) from closing an object that is still in use.
//
// A long-lived cache is a lease holder too, but it pins the object identity it cached, not the tag's
// later generations. A DetourDialer takes such a lease when it resolves an object and releases it
// through Release when its owning outbound/endpoint/DNS transport is closed or removed (with a
// finalizer only as a last-resort fallback). Tag-level dependency scans are deliberately not used as
// a proxy for this fact: an unresolved detour or a merely declared edge has not cached any object
// and must not keep an unbounded history of retired objects.
type OutboundLeaseManager interface {
	AcquireOutbound(object Outbound) (release func(), ok bool)
}

// OutboundReferenceLeaseManager is the long-lived-cache counterpart of OutboundLeaseManager.
//
// A cache such as DetourDialer pins the IDENTITY of the object it resolved so a publication barrier
// cannot close it. It must not hold the object's ExpansionLease: that is a short hand-off lease
// which deliberately makes an idle lazy runtime unevictable. AcquireOutboundReference therefore
// increments only the manager's identity count. Dial calls still take AcquireOutbound, so their
// in-flight expansion remains protected for the duration of the hand-off.
type OutboundReferenceLeaseManager interface {
	AcquireOutboundReference(object Outbound) (release func(), ok bool)
}

// GroupMembershipPublisher is the OPTIONAL capability a dynamic outbound manager provides so a
// group can publish a new member list through the SAME graph validation as every other mutation.
//
// # Why the manager mediates this instead of the group validating on its own
//
// A group's members are dependency edges of the outbound graph, exactly like a `detour`. A provider
// update that replaces a node and a group update that starts naming it are two halves of ONE graph
// change, and the edge that closes a recursion can be in either half. MEASURED: a selector fed by a
// provider, plus a provider node whose `detour` is that selector, starts successfully today and
// recurses on the first dial - the node is a legal detour target when it is installed, and becomes a
// cycle the moment the selector selects it.
//
// So the group hands the manager the member list it is ABOUT to publish together with the commit
// that publishes it. The manager validates the resulting graph and, only when it is acyclic, runs
// the commit while holding the graph lock. Two groups publishing concurrently therefore cannot each
// validate against the other's stale membership and then both publish - the second one validates
// after the first committed.
//
// A manager that does not implement it (a test double, an embedder with no dynamic namespace) keeps
// the previous behaviour: the group commits unchanged.
type GroupMembershipPublisher interface {
	// UpdateGroupMembership validates the graph as it would be with groupTag's membership replaced
	// by members, and runs commit when the graph is acyclic. It returns the refusal and does NOT
	// run commit otherwise, so the caller keeps its previous members and selection.
	UpdateGroupMembership(groupTag string, members []string, commit func()) error
}

// DynamicOutboundReleaser is the OPTIONAL capability a dynamic outbound manager provides for// TEARDOWN, where the dependent guard must not run.
//
// # Why plain Remove is wrong at close time
//
// A provider is closed BEFORE the outbound manager and its groups: the Box registers component
// cleanups in start order and drains them in reverse, and providers start after the outbound manager.
// A provider's Close unlinks its nodes, but the groups that name them are still registered and still
// list them as members - so a membership-aware Remove refuses every one of them, and a normal
// shutdown reports an error for a configuration that was valid.
//
// Release is the ordering-aware verb for that moment: the whole object graph is being torn down, no
// dial can start, and the provider owns the nodes it is unlinking. It must never be used as a way
// around the guard while traffic can still be routed.
type DynamicOutboundReleaser interface {
	Release(tag string) error
}

// IdleConnectionReleaser is the half of IdleConnectionKeeper that a RETIRE walk actually needs:
// drop the resources nobody is using.
//
// # Why the two halves are separate types
//
// IdleConnectionKeeper bundles two questions and the reference manager asks them in two different
// places: the eligibility pass asks "may this owner keep idle connections while nothing references
// it" (SetKeepIdleConnections), and the retire walks - DEEP_IDLE, memory pressure, teardown and the
// reuse boundary - ask "drop what nobody is using" (CloseIdleConnections). A walk that asserts the
// BUNDLED interface is asking for a capability it never calls, and it silently excludes any owner
// that can only answer the second question.
//
// That is not hypothetical, it is the bug this interface exists to fix. `common/httpclient.Manager`
// owns the fourth set of reusable resources in the core - the pools behind provider refresh, remote
// rule sets, the dashboard and the API - and it implements CloseIdleConnections and not
// SetKeepIdleConnections. The reference manager's walk asserted IdleConnectionKeeper, so the
// assertion failed at run time, on every boundary, with no compile error and no test failure: the
// boundary retired every pool except those, which is exactly the gap the walk was extended to close.
// See docs/fork/post-wake-reuse.md's residual risk 4.
//
// The contract a releaser must satisfy is the same one, and it is checked by review rather than by
// the type system: CloseIdleConnections may only close a resource with no active user traffic, and
// it must never dial. A releaser that can terminate a stream carrying traffic does not belong in the
// walks, which is why the on-demand tunnels deliberately implement SetKeepIdleConnections (a
// suspend/resume of the tunnel itself, a much larger action) and not this.
type IdleConnectionReleaser interface {
	CloseIdleConnections()
}

// IdleConnectionKeeper is a reusable owner that participates in the idle policy fully: it can be
// told whether to keep idle connections AND it can drop the ones nobody is using.
//
// The eligibility pass requires this whole interface, because a keeper's answer to "should this
// owner be holding an idle connection at all" is what gates the release. The retire walks require
// only IdleConnectionReleaser; embedding it here keeps every existing implementer valid.
type IdleConnectionKeeper interface {
	IdleConnectionReleaser
	SetKeepIdleConnections(keep bool)
}

// ReuseSuspect is implemented by a reusable pool that can refuse NEW work on the resources it holds
// now while the work already on them finishes.
//
// # Why this is not a method on IdleConnectionKeeper
//
// The two answer different questions, and the difference is real rather than a matter of taste, so a
// pool is allowed to implement either without the other:
//
//   - CloseIdleConnections is the TRIM action: drop what nobody is using. It must not be able to
//     make the next demand dial a different connection, or a memory pass becomes a reconnect
//     trigger, which is the shape the lifecycle model forbids.
//   - RetireSuspect is the REUSE BOUNDARY action. A resource that predates the last sleep is no
//     longer trusted, so new work must not be multiplexed onto it - and work already on it must not
//     be disturbed either, because the boundary exists to stop new stalls, not to break running
//     transfers.
//
// For an ordinary HTTP pool the two coincide, and its CloseIdleConnections is already the boundary
// action. The case that separates them is a MULTIPLEXED session with a stream still open on it. The
// pool cannot close that session - the stream would lose its transport - and it must not keep handing
// it new streams, because an open stream is not proof that the path survived the sleep: a stream can
// be open and silent across one (a paused response body, a UDP-over-TCP session between packets), so
// the session is unverified whatever its stream count says. Draining is the only action that is
// neither of those two wrong things. See transport/v2rayxhttp for the implementation.
//
// A pool that does not implement this is not thereby broken: the reference manager's boundary walk
// falls back to CloseIdleConnections for it, which is what every pool did before this interface
// existed.
type ReuseSuspect interface {
	// RetireSuspect refuses new work on every resource the pool holds at the call, and closes the
	// ones that are carrying nothing. A resource still carrying work keeps it and is torn down when
	// that work finishes. It must not dial and must not terminate work in progress.
	RetireSuspect()
}

// OutboundGraphPublisher is the OPTIONAL capability a dynamic outbound manager provides so a
// consumer that derives a projection of the outbound graph is told when that graph changed,
// instead of only when a group's SELECTION moved.
//
// # Why a selection change is not the same event
//
// The reference manager's eligibility pass - which outbound may keep idle connections - reads the
// whole published graph: every outbound tag, each object's References()/Dependencies(), and each
// group's published membership. Today the only runtime notifications it can subscribe to are the
// URLTest history and the clash mode, and a group reports to history only when the member it
// SELECTS changed. A provider that replaces a node under the SAME tag, or a membership that grows
// without moving the selection, therefore changes the eligibility pass's entire input while
// producing no event at all. MEASURED consequence: a node that just became referenced kept the
// "unreferenced" verdict and kept closing its idle connections, and a node that stopped being
// referenced kept them, until some unrelated history round happened to fire.
//
// # What the event means, precisely
//
// One emission means "a node replacement, a removal or a group membership publication was
// COMMITTED". A consumer must re-read the published table and must not patch a cached view: one
// emission is one consistent snapshot, not necessarily the end of a multi-node provider round - a
// round that replaces ten nodes emits ten times, and the last emission describes the final graph.
// A publication that was REFUSED (a cycle, a duplicate tag, a failed replace) emits nothing,
// because nothing changed.
//
// The subscriber is owned by the caller: the manager never closes it, and a closed subscriber
// simply stops receiving.
type OutboundGraphPublisher interface {
	AddGraphUpdateHook(hook *observable.Subscriber[struct{}])
}

type Referrer interface {
	References() []string
}

// SplitReferrer is the newer reference contract used by the VPN DNS transports: it keeps outbound
// references separate from DNS-transport references. It cannot share the Referrer method name
// because both return values differ; callers use ReferencesOf to accept either published form.
type SplitReferrer interface {
	References() (outbounds []string, dnsServers []string)
}

// ReferencesOf extracts both reference queues from either published Referrer shape. A legacy
// single-valued Referrer has no DNS-transport references by construction.
func ReferencesOf(value any) (outbounds []string, dnsServers []string) {
	if split, ok := value.(SplitReferrer); ok {
		return split.References()
	}
	if referrer, ok := value.(Referrer); ok {
		return referrer.References(), nil
	}
	return nil, nil
}
