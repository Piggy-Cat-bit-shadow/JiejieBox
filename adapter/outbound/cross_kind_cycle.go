package outbound

import (
	"slices"
	"strings"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
)

// Cross-kind dependency validation: DNS transport <-> outbound.
//
// # The gap this closes
//
// Each manager validates the graph it can see, and neither sees the edge that closes this cycle:
//
//	dns/udp[remote]  --detour---------->  outbound/socks[proxy]
//	outbound/socks[proxy]  --domain_resolver-->  dns/udp[remote]
//
// dns/transport_adapter.go deliberately routes `detour` into References() and only
// `domain_resolver` into Dependencies(), so dns/transport_manager.go's sort - which reads
// Dependencies() - is blind to the detour edge. adapter/outbound/manager.go's sort only ever walks
// outbound tags, so an outbound's `domain_resolver` (which names a DNS TRANSPORT, not an outbound)
// is not an edge it can follow either. A configuration with those two edges therefore starts
// successfully and fails on the first dial.
//
// # What the failure actually is
//
// Measured through the real load path (box.New/Start, then a dial through the outbound): the
// configuration is constructible and starts, and the first dial never completes. The dial chain is
//
//	outbound.DialContext
//	  -> resolve the server name through dns/udp[remote]
//	    -> the transport dials its server through its detour, outbound/socks[proxy]
//	      -> resolve the server name through dns/udp[remote]   (the same transport)
//
// which blocks on the DNS transport's own connection-pool slot (or the HTTP/2 client's connection
// pool for a DoH transport) held by the outer exchange. It is a hang rather than a stack overflow
// only because those pools serialise the re-entry; remove that serialisation and the same graph is
// unbounded literal recursion, which is a fatal stack exhaustion no recover() can contain. Either
// way there is no startup error and no runtime guard that can make the configuration meaningful, so
// the cycle has to be refused before any traffic exists.
//
// # Why the graph is built here and not per dial
//
// A per-dial hop counter would put a cost on every connection to describe a configuration error
// that is already fully known at start. This runs once, on the object graph the dial path will
// actually use, next to the outbound sort that already exists for the outbound-only case. It is
// started by dns/transport_manager.go because the DNS transport manager is the only component that
// holds both sides: its transports and the outbound manager.
//
// # Why the resolver edge is exact enough
//
// The outbound side of the edge is declared by the outbound's own Adapter, from the same
// DialerOptions its ResolveDialer is built from (see Adapter.DomainResolverReference). It is the
// same edge route/reference.go already walks when it decides which DNS transports are referenced,
// so the two views cannot disagree about what an outbound depends on.
//
// The walk treats a non-empty `domain_resolver` as a dependency unconditionally, exactly as the
// DNS transport manager already treats a DNS transport's `domain_resolver` when it sorts its own
// graph (TransportAdapter.Dependencies). That is the established rule in this tree: the declared
// resolver is an edge, whether or not every path of the outbound ends up consulting it. It is
// conservative in one direction - a proxying outbound whose server is an IP literal makes no local
// lookup, so naming a resolver on it is a declaration the configuration cannot use, and refusing it
// is reporting a configuration error rather than rejecting a legal graph. The other direction -
// letting an unbounded recursion into the dial path because the edge might be unused - is not a
// trade worth making.

// crossKindNodeKind distinguishes the two namespaces in the combined graph.
type crossKindNodeKind uint8

const (
	crossKindDNS crossKindNodeKind = iota
	crossKindOutbound
)

// crossKindNode identifies one node in the combined graph.
//
// The kind is part of the identity rather than implied by the tag because the two namespaces are
// genuinely separate: an outbound and a DNS transport may share a tag, and merging them would let a
// legal configuration look like a cycle (or hide one).
type crossKindNode struct {
	kind crossKindNodeKind
	tag  string
}

func (n crossKindNode) String() string {
	if n.kind == crossKindDNS {
		return "dns/" + n.tag
	}
	return "outbound/" + n.tag
}

// ValidateCrossKindCycles refuses a cycle in the union of the DNS-transport and outbound graphs.
//
// It is called once at StartStateStart, before any transport is started, with the transports the
// DNS transport manager is about to start.
func (m *Manager) ValidateCrossKindCycles(transports []adapter.DNSTransport) error {
	// The node table is built from the SAME lookup the runtime uses, not from a second one.
	//
	// # Why this is not a map populated in two passes
	//
	// It used to write `outbounds[tag] = outbound` for every outbound and then
	// `outbounds[endpoint.Tag()] = endpoint` for every endpoint, so a shared tag made the ENDPOINT
	// win. The runtime does the opposite: `Manager.Outbound(tag)` answers from the outbound namespace
	// first and falls back to the endpoint namespace. Two different resolution rules for one tag is
	// how a graph ends up describing a graph the process does not execute.
	//
	// The collision itself is now refused before this runs - `option/options.go` at decode,
	// `box.New`, and `lintOutbounds` all fire earlier, and MEASURED, a config carrying both a
	// collision and a dangling DNS detour reports only the collision. So this cannot be observed
	// through `box.New` + `Start`; it is reachable for an embedder driving this manager directly,
	// and for that caller the ordering rule has to be right rather than merely latent.
	//
	// `Outbound` is the canonical two-step lookup, so asking it per tag makes the table
	// outbound-first by construction instead of by convention.
	var (
		outbounds map[string]adapter.Outbound
		endpoints []adapter.Endpoint
	)
	if m != nil {
		m.access.RLock()
		tags := make([]string, 0, len(m.outbounds))
		for _, outbound := range m.outbounds {
			tags = append(tags, outbound.Tag())
		}
		m.access.RUnlock()
		outbounds = make(map[string]adapter.Outbound, len(tags)+4)
		for _, tag := range tags {
			if resolved, loaded := m.Outbound(tag); loaded {
				outbounds[tag] = resolved
			}
		}
		if m.endpoint != nil {
			endpoints = m.endpoint.Endpoints()
			// An endpoint is reachable under its tag only when the outbound namespace does not
			// already answer for it - the same rule `Outbound` applies.
			for _, endpoint := range endpoints {
				if _, shadowed := outbounds[endpoint.Tag()]; !shadowed {
					outbounds[endpoint.Tag()] = endpoint
				}
			}
		}
	}
	transportsByTag := make(map[string]adapter.DNSTransport, len(transports))
	for _, transport := range transports {
		transportsByTag[transport.Tag()] = transport
	}
	// Record the DNS half of the graph BEFORE the early return: a provider that publishes a node
	// after this call still has to be validated against these transports. Without the record a
	// late node can close dns -> outbound -> dns and no later check can see the DNS end of it.
	if m != nil {
		stored := make([]adapter.DNSTransport, len(transports))
		copy(stored, transports)
		m.access.Lock()
		m.dnsTransports = stored
		m.access.Unlock()
	}
	if len(transportsByTag) == 0 {
		return nil
	}
	graph := &crossKindGraph{
		outbounds:            outbounds,
		transports:           transportsByTag,
		defaultResolver:      m.defaultDomainResolverRef(),
		readsDefaultResolver: m.readsDefaultResolverRef(),
	}
	return graph.validate()
}

// defaultDomainResolverRef reports the tag `route.default_domain_resolver` names, when the Box
// installed one.
//
// It is a function rather than a bool because the graph needs the TAG: the edge is from an object
// that declares no resolver of its own to the transport the network default names. Reported by the
// audit and MEASURED: a configuration that closes a cycle only through the default resolver was
// ACCEPTED while the runtime closes the loop.
func (m *Manager) defaultDomainResolverRef() func() string {
	if m == nil {
		return nil
	}
	m.access.RLock()
	defer m.access.RUnlock()
	return m.defaultDomainResolver
}

// readsDefaultResolverRef reports, per tag, whether that object would consult the network-wide
// default resolver.
//
// # Why this is a question about the OBJECT and not about the configuration
//
// The default is read by the ResolveDialer, and `common/dialer.NewWithOptions` builds one only when
// the object has a name to resolve (`RemoteIsDomain`). The DNS transports publish that fact on the
// options they were constructed with, so it is asked through the adapter rather than guessed from
// the tag.
func (m *Manager) readsDefaultResolverRef() func(tag string) bool {
	if m == nil {
		return nil
	}
	return func(tag string) bool {
		resolved, loaded := m.Outbound(tag)
		if !loaded {
			return false
		}
		provider, isProvider := resolved.(interface{ ResolvesDomainServer() bool })
		if !isProvider {
			// An object that does not publish the fact is not charged the edge. That is the
			// conservative direction for a check whose job is to REFUSE: charging an object that may
			// never read the default is the false deny this condition exists to prevent.
			return false
		}
		return provider.ResolvesDomainServer()
	}
}

type crossKindGraph struct {
	outbounds  map[string]adapter.Outbound
	transports map[string]adapter.DNSTransport
	// defaultResolver reports the tag `route.default_domain_resolver` names, or "" when none is
	// configured. It is the network-wide fallback every object that declares no resolver of its own
	// resolves through, so it is an edge from that object to that transport.
	defaultResolver func() string
	// readsDefaultResolver reports whether this tag would actually consult the network-wide default.
	// An object whose server is a literal builds no ResolveDialer and therefore never reads it.
	readsDefaultResolver func(tag string) bool
	// memberOverrides carries the membership a group is ABOUT to publish. A validation that runs
	// before the publication must describe the prospective graph, or the closing edge is invisible:
	// that is exactly the provider-node cycle this file and graph.go exist to refuse.
	memberOverrides map[string][]string
}

// known reports whether the edge target exists. A missing tag is not this check's business: the
// per-kind sorts report it as "dependency not found", and doing it here too would replace a
// precise message with a confusing one.
func (g *crossKindGraph) known(node crossKindNode) bool {
	if node.kind == crossKindDNS {
		_, loaded := g.transports[node.tag]
		return loaded
	}
	_, loaded := g.outbounds[node.tag]
	return loaded
}

// edges returns the outgoing edges of one node, in both directions of the cross-kind boundary.
func (g *crossKindGraph) edges(node crossKindNode) []crossKindNode {
	switch node.kind {
	case crossKindDNS:
		transport := g.transports[node.tag]
		dependencies := transport.Dependencies()
		edges := make([]crossKindNode, 0, len(dependencies)+1)
		// A DNS transport's own dependencies are other DNS transports (domain_resolver). They are
		// included so a cycle that runs through a chain of resolvers is caught as one cycle rather
		// than as several disconnected legal edges.
		for _, dependency := range dependencies {
			edges = append(edges, crossKindNode{kind: crossKindDNS, tag: dependency})
		}
		// The detour is an OUTBOUND, which is the edge no manager's sort reads.
		outboundReferences, dnsReferences := adapter.ReferencesOf(transport)
		for _, reference := range outboundReferences {
			edges = append(edges, crossKindNode{kind: crossKindOutbound, tag: reference})
		}
		for _, reference := range dnsReferences {
			edges = append(edges, crossKindNode{kind: crossKindDNS, tag: reference})
		}
		return edges
	default:
		outbound := g.outbounds[node.tag]
		dependencies := outbound.Dependencies()
		edges := make([]crossKindNode, 0, len(dependencies)+2)
		// An outbound's dependencies are outbound tags: a detour, or the members of a group. A
		// nested selector is exactly this edge, which is why a cycle through one is found here.
		for _, dependency := range dependencies {
			edges = append(edges, crossKindNode{kind: crossKindOutbound, tag: dependency})
		}
		// The PUBLISHED half of a group's edges. `Dependencies()` is only the tags the group
		// declared in its options; a selector fed by an outbound provider lists the provider's
		// nodes in All() without declaring them, and a provider node detouring back into that
		// selector closes a cycle the declared edge set cannot show.
		//
		// An override REPLACES All() and References(): it is the membership the group is about to
		// publish, together with the selection that goes with it, so the old selection is not an
		// edge of the graph that commit will create.
		if override, overridden := g.memberOverrides[node.tag]; overridden {
			for _, member := range override {
				edges = append(edges, crossKindNode{kind: crossKindOutbound, tag: member})
			}
		} else if group, isGroup := outbound.(adapter.OutboundGroup); isGroup {
			for _, member := range group.All() {
				edges = append(edges, crossKindNode{kind: crossKindOutbound, tag: member})
			}
			outboundReferences, dnsReferences := adapter.ReferencesOf(outbound)
			for _, reference := range outboundReferences {
				edges = append(edges, crossKindNode{kind: crossKindOutbound, tag: reference})
			}
			for _, reference := range dnsReferences {
				edges = append(edges, crossKindNode{kind: crossKindDNS, tag: reference})
			}
		}
		// The object's OWN resolver, read from the ADAPTER it is.
		//
		// # Why there is exactly one derivation
		//
		// Both `adapter/outbound.Adapter` and `adapter/endpoint.Adapter` publish
		// `DomainResolverReference`, captured from the real `DialerOptions` at construction. So the
		// graph reads one interface, on the object the runtime and the graph both walk, and there is
		// no second way to obtain the fact.
		//
		// An earlier version read the endpoint half through a SEPARATE accessor reached only after
		// this same assertion had already failed - which meant it re-asserted the identical interface
		// on the identical value and could never return anything but "". That path is gone with the
		// adapter publication that made it unnecessary.
		resolverTag := ""
		if resolver, isResolver := outbound.(interface{ DomainResolverReference() string }); isResolver {
			resolverTag = resolver.DomainResolverReference()
		}
		if resolverTag != "" {
			edges = append(edges, crossKindNode{kind: crossKindDNS, tag: resolverTag})
		} else if g.defaultResolver != nil {
			// # The network-wide fallback, and the condition that makes it an edge
			//
			// `route.default_domain_resolver` is consulted by the ResolveDialer, and the
			// ResolveDialer is built only when the object actually has a name to resolve -
			// `common/dialer.NewWithOptions` constructs it behind `RemoteIsDomain`
			// (dialer.go:65, :77, :159-165). An object whose server is a literal never builds one, so
			// it never reads the default, and an edge here would report a loop the runtime does not
			// close.
			//
			// MEASURED: charging it unconditionally REFUSED a configuration in which nothing resolves
			// a name at all - a DNS server with an IP-literal address whose detour is a SOCKS5
			// outbound with an IP-literal server. `ServerIsDomain()` is false for both
			// (protocol/socks/outbound.go:130, dns/transport_dialer.go:23), SOCKS5 v5 forwards the
			// target NAME rather than resolving it (protocol/socks/outbound.go:160-161, :359), and the
			// same JSON minus the one `default_domain_resolver` line started. That is a false deny of
			// exactly the class this line of work exists to remove.
			//
			// So the edge is added only for a node that really would read the default, which the
			// provider reports by name - a function rather than a bool so the answer stays live.
			if fallback := g.defaultResolver(); fallback != "" && g.readsDefaultResolver != nil && g.readsDefaultResolver(node.tag) {
				edges = append(edges, crossKindNode{kind: crossKindDNS, tag: fallback})
			}
		}
		return edges
	}
}

const (
	crossKindUnvisited uint8 = iota
	crossKindVisiting
	crossKindVisited
)

// validate walks the combined graph depth-first and reports the first back edge it finds.
//
// The walk is recursive like the two per-kind sorts it complements, and like them it terminates at
// the first cycle, so its depth is bounded by the number of nodes rather than by anything the
// configuration can make unbounded. The visiting state is what distinguishes a back edge (a cycle)
// from the diamond that is legal: two paths reaching the same node.
func (g *crossKindGraph) validate() error {
	state := make(map[crossKindNode]uint8, len(g.outbounds)+len(g.transports))
	var path []crossKindNode
	var visit func(node crossKindNode) error
	visit = func(node crossKindNode) error {
		switch state[node] {
		case crossKindVisited:
			return nil
		case crossKindVisiting:
			// Report the cycle from the node it closes on, so the message names exactly the loop
			// rather than everything walked before it.
			start := 0
			for index, element := range path {
				if element == node {
					start = index
					break
				}
			}
			names := make([]string, 0, len(path)-start+1)
			for _, element := range path[start:] {
				names = append(names, element.String())
			}
			names = append(names, node.String())
			return E.New("circular dependency between DNS server and outbound: ", strings.Join(names, " -> "))
		}
		state[node] = crossKindVisiting
		path = append(path, node)
		for _, next := range g.edges(node) {
			if !g.known(next) {
				continue
			}
			if err := visit(next); err != nil {
				return err
			}
		}
		path = path[:len(path)-1]
		state[node] = crossKindVisited
		return nil
	}
	// Sorted starts, so the reported path is reproducible: map iteration order would make the same
	// configuration name a different entry point on each run, which turns a startup error into
	// something a bug report cannot quote.
	transportTags := make([]string, 0, len(g.transports))
	for tag := range g.transports {
		transportTags = append(transportTags, tag)
	}
	slices.Sort(transportTags)
	for _, tag := range transportTags {
		if err := visit(crossKindNode{kind: crossKindDNS, tag: tag}); err != nil {
			return err
		}
	}
	outboundTags := make([]string, 0, len(g.outbounds))
	for tag := range g.outbounds {
		outboundTags = append(outboundTags, tag)
	}
	slices.Sort(outboundTags)
	for _, tag := range outboundTags {
		if err := visit(crossKindNode{kind: crossKindOutbound, tag: tag}); err != nil {
			return err
		}
	}
	return nil
}
