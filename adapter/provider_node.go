package adapter

// Diagnostics for a reference to a PROVIDER-published node.
//
// # The shape and the ordering fact
//
// A provider publishes its nodes under "<provider>/<node>" (adapter/provider/adapter.go builds the tag
// with F.ToString(a.providerTag, "/", opt.Tag)). Whether that tag resolves at a given moment depends
// on WHEN the provider publishes, and the Box runs the consumers first:
//
//	box.go startComponents(StartStateStart): "outbound", "dns-transport", ... then "provider"
//
//	inline provider   publishes in its constructor (provider/local: NewProviderInline -> UpdateNodes),
//	                  so its nodes exist before any start stage runs
//	local / remote    publish from the provider's own Start, i.e. AFTER the outbound graph and the DNS
//	                  transports have already asked
//
// A configuration that references a provider node directly - a DNS transport detour, or an outbound
// that lists the node as a dependency - therefore fails with "not found" at a point where the tag is
// spelled perfectly and the provider is declared a few lines below. The old message stopped there, so
// the reader went looking for a typo in the tag instead of at the publication order, which is the only
// thing that explains it.
//
// The helpers below are the shared wording for those two call sites (common/dialer's detour message
// and adapter/outbound's dependency lint). They are pure functions: they read the tag's shape, not the
// provider registry, because the registry is not reachable from either call site and because the tag
// shape is what the user wrote.

import "strings"

// ProviderNodeTagShape splits a tag that has the shape a provider-published node has.
//
// It is deliberately SHAPE-only: "<provider>/<node>" with both halves non-empty. A caller must not
// present the answer as "this provider exists", only as "this tag has the shape a provider node has".
func ProviderNodeTagShape(tag string) (providerTag string, nodeTag string, ok bool) {
	providerTag, nodeTag, found := strings.Cut(tag, "/")
	if !found || providerTag == "" || nodeTag == "" {
		return "", "", false
	}
	return providerTag, nodeTag, true
}

// ProviderNodeReferenceHint is the explanatory tail for a "not found" diagnostic. It is empty for a
// tag that does not have the provider-node shape, so an ordinary misspelling keeps the short message
// it always had.
func ProviderNodeReferenceHint(tag string) string {
	providerTag, nodeTag, ok := ProviderNodeTagShape(tag)
	if !ok {
		return ""
	}
	return " (the tag has the <provider>/<node> shape: node " + nodeTag + " is published by provider " +
		providerTag + ". An inline provider publishes at construction; a local or remote provider " +
		"publishes only from its own Start, which runs AFTER the DNS transports and the outbound graph, " +
		"so a direct reference to such a node cannot resolve at this point. Reference it through a " +
		"selector or group fed by that provider, or use a static outbound)"
}

// ProviderNodeEmptyDirectHint is the same idea for the OTHER refusal a provider node can produce: the
// node WAS published, and it is a plain `direct` outbound, so making it a detour of the ambient path
// is the same as configuring no detour at all.
//
// The two refusals need different tails: the publication-order hint above would be false here (the
// node resolved), and this hint would be false there (there is nothing to inspect). It is empty for a
// tag without the provider shape, so the historical short message stays byte-identical.
func ProviderNodeEmptyDirectHint(tag string) string {
	providerTag, nodeTag, ok := ProviderNodeTagShape(tag)
	if !ok {
		return ""
	}
	return " (provider " + providerTag + " published node " + nodeTag + " as a plain direct outbound, " +
		"which is the ambient path itself: a detour to it would not change where the query goes. Give " +
		"the node its own bind/interface options, or reference a real proxy outbound)"
}
