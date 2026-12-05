package dns

// O01 — the DNS-rule half of the explanation: which rule decides this query, and which server.
//
// The route side answers the same question for connections (see route.Router.PreviewRoute). This is
// the DNS equivalent, and it is built on the SAME matcher the exchange path uses (matchDNS), so the
// preview cannot drift into a second implementation of the rule walk.
//
// What it deliberately does not do: no query is sent, no cache is read or written, no rule action's
// side effects run, and the per-query metadata is a fresh copy - the real request's metadata is
// never touched. The only reads are the rule list and the transport registry.

import (
	"context"
	"net/netip"
	"time"

	"github.com/sagernet/sing-box/adapter"
	R "github.com/sagernet/sing-box/route/rule"
	M "github.com/sagernet/sing/common/metadata"

	mDNS "github.com/miekg/dns"
)

// PreviewQuery is the query a preview explains.
type PreviewQuery struct {
	// Name is the question name, with or without a trailing dot.
	Name  string
	QType uint16
	// Source is the client address when the caller knows it.
	Source netip.AddrPort
	// ClientSubnet and DNSSEC are the EDNS facts a rule may match on.
	ClientSubnet netip.Prefix
	DNSSEC       bool
	// AllowFakeIP mirrors the exchange path's flag: the main exchange allows a fakeip rule, the
	// single-record lookup path does not. A preview that guessed would disagree with production.
	AllowFakeIP bool
	// ProcessPaths and PackageNames are the process facts the CALLER can state.
	//
	// A preview must not run a /proc walk - that is the exchange's job, and doing it here would
	// both make a read-only explanation expensive and let it observe a process table the real
	// query never sees. A caller that already knows the process (an operator tool, a test, a
	// management API replaying a connection's facts) supplies it; otherwise a rule that reads one
	// is reported as Unknown with that dependency instead of being silently skipped.
	ProcessPaths []string
	PackageNames []string
}

// PreviewResult is the read-only answer.
type PreviewResult struct {
	// Matched reports that a rule decided the query. False means the default transport answers.
	Matched    bool
	RuleIndex  int
	Rule       string
	ActionType string
	// Server is the transport tag that would answer: the rule's server, or the default server when
	// no rule matched.
	Server string
	// ServerType is that transport's type (a fakeip rule is visible as such).
	ServerType string
	// Evaluated is how many rules the walk considered. It is the consumer-cost fact and needs no
	// I/O measurement: the walk is bounded by the rule list.
	Evaluated int
	// Unknown reports that the walk stopped at a rule whose verdict depends on a fact the caller
	// did not supply. Matched is false and RuleIndex/Rule/ActionType name the rule that could not
	// be decided; Server is empty because naming one would be a guess.
	//
	// This is deliberately NOT "no match": reporting the default server when a process-path rule
	// might have answered would make the explanation disagree with the exchange it explains.
	Unknown bool
	// DependsOn names the missing fact ("process_path"), for a caller that wants to say why.
	DependsOn string

	// CacheObserved reports that the cache half of this answer was MEASURED. False means the preview
	// had no live DNS client to ask, so the fields below are "not measured" rather than "a miss" -
	// the same distinction the history keeps between "not enabled" and "a quiet window".
	CacheObserved bool
	// CacheHit reports that the exact DNS cache holds a live answer for the question and server this
	// preview names: an exchange issued now would be served without an upstream query.
	CacheHit bool
	// CacheAge is how long ago that cached answer was stored, derived from the entry's own lifetime
	// (original TTL minus what is left). Zero when CacheHit is false.
	CacheAge time.Duration
	// CacheTTL is the lifetime left on that cached answer. Zero when CacheHit is false.
	CacheTTL time.Duration
	// CacheLastSource is what the live DNS history says answered the most recent REAL query for this
	// exact question ("cache", "upstream", ...), or empty when history is not enabled or holds no
	// record. It is the half that survives an expired entry: once the TTL runs out the cache reports
	// a miss while this still says whether the resolver had answered the question recently.
	CacheLastSource QuerySource
}

// previewModernWalk mirrors the MODERN rule walk's decision points without any of its work.
//
// The modern walk is what production uses unless the configuration selected legacy mode, and its
// rule semantics are not the legacy matcher's: `evaluate` launches a real query, `respond` answers
// from a response another rule produced, and `match_response` conditions read that response. Those
// decisions cannot be made from the caller's facts, so the preview reports the dependency instead
// of walking past them to a default server - the reviewed failure was a preview saying
// "Server=final, Unknown=false" for a configuration whose real exchange returned the evaluate
// rule's answer.
func (r *Router) previewModernWalk(ctx context.Context, rules []adapter.DNSRule, allowFakeIP bool, isAddressQuery bool, options adapter.DNSQueryOptions) (adapter.DNSTransport, adapter.DNSRule, int, string, adapter.DNSQueryOptions) {
	metadata := adapter.ContextFrom(ctx)
	if metadata == nil {
		return nil, nil, -1, "", options
	}
	// effective carries the query options the chosen transport would actually run with: a
	// `route_options` action rewrites client_subnet and friends, and the cache key includes the client
	// subnet. Returning the CALLER's options would let the preview report the cache facts of a key the
	// exchange never uses.
	effective := options
	_ = ctx // the walk performs no I/O
	for index, rule := range rules {
		if rule.WithAddressLimit() && !isAddressQuery {
			continue
		}
		// A rule bound to a response cannot be evaluated without one. The production walk waits for
		// that response; a preview has none, so whether the rule would match is unknown.
		if len(rule.MatchResponseTags()) > 0 || rule.MatchResponseAnonymous() {
			return nil, rule, index, "dns_response", effective
		}
		if need := r.processNeedAt(index); need != dnsNeedNone && !metadataHasProcessNeed(metadata, need) {
			return nil, rule, index, processNeedDependency(need), effective
		}
		metadata.ResetRuleCache()
		metadata.DNSResponse = nil
		metadata.NamedDNSResponses = nil
		metadata.DestinationAddressMatchFromResponse = false
		if !rule.Match(metadata) {
			continue
		}
		switch action := rule.Action().(type) {
		case *R.RuleActionDNSRouteOptions:
			routeOptions := effective
			r.applyDNSRouteOptions(&routeOptions, *action)
			effective = routeOptions
			continue
		case *R.RuleActionDNSRoute:
			routeOptions := effective
			transport, status := r.resolveDNSRoute(action.Server, action.RuleActionDNSRouteOptions, allowFakeIP, &routeOptions)
			switch status {
			case dnsRouteStatusMissing, dnsRouteStatusSkipped:
				continue
			}
			return transport, rule, index, "", routeOptions
		case *R.RuleActionReject, *R.RuleActionPredefined, *R.RuleActionAdblock:
			// A local verdict: decided without any upstream exchange, so the preview can name it.
			return nil, rule, index, "", effective
		case *R.RuleActionEvaluate, *R.RuleActionRespond:
			// Reached only when the rule matched; both need a real response to continue.
			return nil, rule, index, "dns_response", effective
		}
	}
	return r.transport.Default(), nil, -1, "", effective
}

// PreviewLookup explains which rule decides the query and which server would answer it.
func (r *Router) PreviewLookup(ctx context.Context, query PreviewQuery) PreviewResult {
	result := PreviewResult{RuleIndex: -1}
	if r == nil {
		return result
	}
	r.rulesAccess.RLock()
	rules := r.rules
	r.rulesAccess.RUnlock()
	if len(rules) == 0 {
		transport := r.transport.Default()
		if transport != nil {
			result.Server = transport.Tag()
			result.ServerType = transport.Type()
		}
		r.attachPreviewCacheFacts(&result, query, transport, adapter.DNSQueryOptions{})
		return result
	}

	// The same metadata preparation the exchange path performs, on a COPY of the caller's context.
	// ExtendContext is what keeps the real request's metadata out of this evaluation.
	previewContext, metadata := adapter.ExtendContext(ctx)
	metadata.Destination = M.Socksaddr{}
	metadata.QueryType = query.QType
	switch query.QType {
	case mDNS.TypeA:
		metadata.IPVersion = 4
	case mDNS.TypeAAAA:
		metadata.IPVersion = 6
	}
	metadata.Domain = FqdnToDomain(query.Name)
	metadata.QueryClientSubnet = query.ClientSubnet
	metadata.QueryDNSSEC = query.DNSSEC
	metadata.DestinationAddressMatchFromResponse = false
	if query.Source.IsValid() {
		metadata.Source = M.SocksaddrFrom(query.Source.Addr(), query.Source.Port())
	}
	// The process facts are the caller's own statement. They are copied onto the private metadata
	// only; the preview never runs a /proc walk to obtain them (that is the exchange's job, and it
	// would make a read-only explanation both expensive and dependent on a process table the real
	// query may never consult).
	if len(query.ProcessPaths) > 0 || len(query.PackageNames) > 0 {
		metadata.ProcessInfo = &adapter.ConnectionOwner{
			ProcessPaths: query.ProcessPaths,
			PackageNames: query.PackageNames,
		}
	}

	options := adapter.DNSQueryOptions{}
	isAddress := query.QType == mDNS.TypeA || query.QType == mDNS.TypeAAAA || query.QType == mDNS.TypeHTTPS
	r.rulesAccess.RLock()
	legacyMode := r.legacyDNSMode
	r.rulesAccess.RUnlock()
	var (
		transport adapter.DNSTransport
		rule      adapter.DNSRule
		index     int
		dependsOn string
		// effectiveOptions is what the selected transport would run with, which is what the cache key
		// is built from.
		effectiveOptions = options
	)
	if legacyMode {
		transport, rule, index, dependsOn = r.matchDNS(previewContext, rules, query.AllowFakeIP, -1, isAddress, &options, false)
	} else {
		transport, rule, index, dependsOn, effectiveOptions = r.previewModernWalk(previewContext, rules, query.AllowFakeIP, isAddress, options)
	}
	if dependsOn != "" {
		// The walk reached a rule it cannot decide from the stated facts. Reporting the default
		// server here would be a guess that disagrees with the exchange this explains, so the
		// dependency is reported instead.
		result.Unknown = true
		result.DependsOn = dependsOn
		result.RuleIndex = index
		if rule != nil {
			result.Rule = rule.String()
			result.ActionType = rule.Action().Type()
		}
		result.Evaluated = index + 1
		// No transport was chosen, so no cache entry can be named; the history half is still
		// answerable and is what tells a caller whether the question was recently resolved.
		r.attachPreviewCacheFacts(&result, query, nil, effectiveOptions)
		return result
	}
	result.Evaluated = len(rules)
	if index >= 0 && rule != nil {
		result.Matched = true
		result.RuleIndex = index
		result.Rule = rule.String()
		result.ActionType = rule.Action().Type()
	}
	if transport != nil {
		result.Server = transport.Tag()
		result.ServerType = transport.Type()
	}
	r.attachPreviewCacheFacts(&result, query, transport, effectiveOptions)
	return result
}

// attachPreviewCacheFacts is the cache/history half of the explanation: what the resolver ALREADY
// knows about this question, as opposed to which rule would decide it.
//
// # Why both halves are reported
//
// They answer different questions and one outlives the other. The cache probe says whether an exchange
// issued NOW would go upstream (and how old the stored answer is); the history says what actually
// answered the most recent real query. After an entry expires the first says "miss" while the second
// still says "this name was answered from cache four minutes ago", and a diagnostic that only reported
// the cache would describe a quiet resolver that has in fact been serving the name.
//
// # Why the caller's options are passed in
//
// The cache key includes the client subnet. A `route_options` action rewrites it for the selected
// transport, so the CALLER's options are not necessarily the ones the exchange would use; the walk
// returns the effective copy and this function keys with it.
func (r *Router) attachPreviewCacheFacts(result *PreviewResult, query PreviewQuery, transport adapter.DNSTransport, options adapter.DNSQueryOptions) {
	name := FqdnToDomain(query.Name)
	if history := r.DNSHistory(); history != nil {
		event, found := history.LatestMatching(func(event QueryEvent) bool {
			return event.QType == query.QType && FqdnToDomain(event.Name) == name
		})
		if found {
			result.CacheLastSource = event.Source
		}
	}
	if r.concreteClient == nil || transport == nil {
		// Either there is no DNS client to ask (a router built without one) or no server was named, so
		// nothing about the cache is measurable. CacheObserved stays false: "not measured", not "miss".
		return
	}
	// The cache key is the LITERAL question name, and the product's own callers write it in both
	// forms: a rule-resolved lookup passes the domain, a proxied query forwards the FQDN it received.
	// Both are asked for, because inventing a normalisation here would answer a question the exchange
	// never asks.
	for _, candidate := range []string{name, mDNS.Fqdn(name)} {
		question := mDNS.Question{Name: candidate, Qtype: query.QType, Qclass: mDNS.ClassINET}
		hit, age, ttl, observed := r.concreteClient.PreviewCacheFacts(transport, question, options)
		if !observed {
			return
		}
		result.CacheObserved = true
		if hit {
			result.CacheHit = true
			result.CacheAge = age
			result.CacheTTL = ttl
			return
		}
	}
}
