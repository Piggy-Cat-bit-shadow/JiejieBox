package route

import (
	"container/list"
	"context"
	"errors"
	"net/netip"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/sniff"
	C "github.com/sagernet/sing-box/constant"
	R "github.com/sagernet/sing-box/route/rule"
	"github.com/sagernet/sing/common/buf"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

const (
	// packetDestinationGuardCacheCapacity bounds BOTH decisions together. A
	// single long-lived UDP association can offer an unbounded stream of
	// distinct destinations (addresses, ports, names); retaining one entry per
	// attempt would make its memory a function of how many destinations a peer
	// tried, not how many it is using.
	packetDestinationGuardCacheCapacity = 512
	// A decision is an observation about DNS and policy, not a permanent fact.
	// Generations below invalidate eagerly when observable; this ceiling also
	// covers resolver TTL changes and rule objects mutated without a callback.
	packetDestinationGuardCacheTTL = time.Second
)

// packetDestinationGuard enforces the route policy against the destination of
// EVERY datagram, not just the destination the packet session was created with.
//
// Why this exists: a UDP-over-TCP (UoT) session is authorised once, from the
// address in its request header. In the non-connect forms of UoT v1 and v2 that
// header address is only a session identifier - each datagram then carries its
// own destination. A session approved for one address could therefore send
// datagrams to a completely different one, including loopback and private
// addresses, without ever being re-checked. The same is true of any packet
// protocol that multiplexes more than one destination over a single session.
//
// The guard runs the route decision for each datagram and only hands a
// destination to the outbound when that decision selects the SAME outbound
// chain as the session. This is deliberately a fixed-outbound support boundary:
// a packet session cannot switch its already-created outbound on a later
// datagram, so a destination whose rules select a different outbound is refused
// rather than silently sent through the session's old path. The destination
// returned to the outbound is the concrete authorised address; for a domain
// target this is one of the addresses the rule walk considered, so an outbound
// cannot re-resolve the name to a different address after authorisation.
//
// The guard never inspects replies and never passes a read fast path around
// itself: it embeds only the narrow N.PacketConn interface. Memoised decisions
// are bounded and stamped with the rule, DNS-environment and DNS-policy
// generations; transient resolver failures are never memoised.
type packetDestinationGuard struct {
	N.PacketConn

	router   *Router
	ctx      context.Context
	metadata adapter.InboundContext

	// The session decision. A later datagram may only use a destination whose
	// own rule walk selects this same outbound chain.
	sessionOutboundTag  string
	sessionChainTags    []string
	sessionChainObjects []adapter.Outbound

	// Bounded LRU of definite permit/reject decisions for the original
	// datagram destination. The value's destination is the concrete address
	// actually returned to the outbound (never a re-resolvable name).
	cache      map[string]*list.Element
	cacheOrder list.List
	now        func() time.Time

	onReject  func(M.Socksaddr, error)
	rejectErr error

	// lastFakeIPOrigin is the original FakeIP placeholder behind the datagram
	// most recently authorised by ReadPacket, when prepareMatchMetadata mapped
	// that placeholder to a domain and the guard pinned a concrete address.
	// The outer FakeIP reply NAT asks for it so that a reply from the pinned
	// address is mapped back to the placeholder the app actually addressed.
	lastFakeIPOrigin netip.Addr
	// lastReadOriginalDestination is the app-facing destination of the most
	// recent successful ReadPacket, before the guard translated it (for
	// example FakeIP A -> pinned concrete X, or a literal IP unchanged). The
	// outer FakeIP NAT builds its per-endpoint return attribution from this
	// exact original request identity.
	lastReadOriginalDestination M.Socksaddr
}

type packetDestinationGuardStamp struct {
	ruleStamp           uint64
	dnsGeneration       uint64
	dnsPolicyGeneration uint64
	outboundStamp       uint64
}

type packetDestinationGuardEntry struct {
	key          string
	permitted    bool
	destination  M.Socksaddr
	reason       string
	expiresAt    time.Time
	stamp        packetDestinationGuardStamp
	fakeIPOrigin netip.Addr
}

type packetDestinationGuardAssessment struct {
	permitted   bool
	destination M.Socksaddr
	err         error
	// cacheable is false for payload-dependent (sniffed) decisions and for
	// transient failures. A denied or allowed rule decision is cacheable.
	cacheable bool
	// fakeIPOrigin is non-zero only for an authorised datagram whose original
	// destination was a FakeIP placeholder mapped to a domain.
	fakeIPOrigin netip.Addr
}

func newPacketDestinationGuard(
	ctx context.Context, router *Router, conn N.PacketConn,
	metadata adapter.InboundContext, onReject func(M.Socksaddr, error),
) *packetDestinationGuard {
	return &packetDestinationGuard{
		PacketConn: conn,
		router:     router,
		ctx:        ctx,
		metadata:   metadata,
		cache:      make(map[string]*list.Element),
		onReject:   onReject,
	}
}

// bindSessionOutbound records the actual session decision. The route layer calls
// this before handing the guarded connection to the outbound.
func (g *packetDestinationGuard) bindSessionOutbound(selected adapter.Outbound, chain []adapter.Outbound) {
	if selected != nil {
		g.sessionOutboundTag = selected.Tag()
	}
	if len(chain) > 0 {
		g.sessionChainTags = make([]string, len(chain))
		g.sessionChainObjects = append([]adapter.Outbound(nil), chain...)
		for index, outbound := range chain {
			g.sessionChainTags[index] = outbound.Tag()
		}
	}
}

// cacheKey identifies a destination for memoisation. The port is included
// because rules may match on it, and the address is normalised so that a
// host:port written in different-but-equivalent forms shares one entry.
func cacheKey(destination M.Socksaddr) string {
	if destination.IsDomain() {
		return "d:" + destination.Fqdn + ":" + strconv.Itoa(int(destination.Port))
	}
	address := destination.Addr
	// Unmap so an IPv4-mapped IPv6 address cannot get a distinct decision from
	// the plain IPv4 address it denotes.
	if address.Is4In6() {
		address = address.Unmap()
	}
	return "i:" + address.String() + ":" + strconv.Itoa(int(destination.Port))
}

func (g *packetDestinationGuard) timeNow() time.Time {
	if g.now != nil {
		return g.now()
	}
	return time.Now()
}

func mixPacketGuardStamp(value uint64) uint64 {
	value += 0x9e3779b97f4a7c15
	value = (value ^ (value >> 30)) * 0xbf58476d1ce4e5b9
	value = (value ^ (value >> 27)) * 0x94d049bb133111eb
	return value ^ (value >> 31)
}

type packetGuardRuleStampCache struct {
	epoch        uint64
	slicePointer uintptr
	length       int
	expiresAt    time.Time
	stamp        uint64
	valid        bool
}

func (r *Router) packetGuardRuleSlicePointer() uintptr {
	if len(r.rules) == 0 {
		return 0
	}
	return reflect.ValueOf(r.rules).Pointer()
}

// packetGuardRuleStamp detects explicit invalidations (rule-set callbacks,
// ResetNetwork), a direct replacement of r.rules, and keeps the O(rules)
// fingerprint out of the steady-state per-datagram path. The cached identity is
// the epoch + slice data pointer + length. A 1s expiry gives in-place mutation
// with no callback the same bounded convergence as the decision memo itself.
func (r *Router) packetGuardRuleStamp() uint64 {
	now := time.Now()
	epoch := r.packetGuardEpoch.Load()
	slicePointer := r.packetGuardRuleSlicePointer()
	length := len(r.rules)

	r.packetGuardRuleStampAccess.Lock()
	cached := r.packetGuardRuleStampCache
	if cached.valid && cached.epoch == epoch && cached.slicePointer == slicePointer &&
		cached.length == length && now.Before(cached.expiresAt) {
		r.packetGuardRuleStampAccess.Unlock()
		return cached.stamp
	}
	stamp := mixPacketGuardStamp(epoch)
	stamp = mixPacketGuardStamp(stamp ^ uint64(len(r.rules)))
	for _, rule := range r.rules {
		var rulePointer uint64
		if rule != nil {
			if value := reflect.ValueOf(rule); value.Kind() == reflect.Ptr {
				rulePointer = uint64(value.Pointer())
			}
			if action := rule.Action(); action != nil {
				if value := reflect.ValueOf(action); value.Kind() == reflect.Ptr {
					stamp = mixPacketGuardStamp(stamp ^ uint64(value.Pointer()))
				}
				for _, char := range []byte(action.Type() + "\x00" + action.String()) {
					stamp = mixPacketGuardStamp(stamp ^ uint64(char))
				}
			}
		}
		stamp = mixPacketGuardStamp(stamp ^ rulePointer)
	}
	r.packetGuardRuleStampCache = packetGuardRuleStampCache{
		epoch:        epoch,
		slicePointer: slicePointer,
		length:       length,
		expiresAt:    now.Add(packetDestinationGuardCacheTTL),
		stamp:        stamp,
		valid:        true,
	}
	r.packetGuardRuleStampAccess.Unlock()
	return stamp
}

func (g *packetDestinationGuard) stamp() packetDestinationGuardStamp {
	stamp := packetDestinationGuardStamp{}
	if g.router != nil {
		stamp.ruleStamp = g.router.packetGuardRuleStamp()
		stamp.outboundStamp = g.outboundTopologyStamp()
		if reporter, ok := g.router.dns.(adapter.DNSGenerationReporter); ok {
			stamp.dnsGeneration = reporter.DNSGeneration()
		}
		if reporter, ok := g.router.dns.(adapter.DNSPolicyGenerationReporter); ok {
			stamp.dnsPolicyGeneration = reporter.DNSPolicyGeneration()
		}
	}
	return stamp
}

func packetGuardObjectPointer(value any) uint64 {
	if value == nil {
		return 0
	}
	reflected := reflect.ValueOf(value)
	if reflected.Kind() == reflect.Ptr {
		return uint64(reflected.Pointer())
	}
	return 0
}

// outboundTopologyStamp invalidates a memoised decision when the outbound
// topology behind the session changes while the rule/DNS generations did not.
// Two distinct events matter:
//   - a selector/group moves its selected member: its DialPathRevision advances;
//   - a provider replaces the outbound object behind the same tag, or the
//     default outbound changes: the published object pointer moves.
//
// On invalidation the next datagram performs the real rule/chain comparison
// again. A selector switch to a different member is rejected (the session is
// fixed to its original chain), while a same-tag provider refresh whose chain
// remains valid is re-authorised rather than served from the old stamp.
func (g *packetDestinationGuard) outboundTopologyStamp() uint64 {
	stamp := mixPacketGuardStamp(uint64(len(g.sessionChainObjects)))
	for _, outbound := range g.sessionChainObjects {
		if outbound == nil {
			continue
		}
		stamp = mixPacketGuardStamp(stamp ^ packetGuardObjectPointer(outbound))
		if revisionReporter, isReporter := outbound.(interface{ DialPathRevision() uint64 }); isReporter {
			stamp = mixPacketGuardStamp(stamp ^ revisionReporter.DialPathRevision())
		}
		if g.router != nil && g.router.outbound != nil {
			current, loaded := g.router.outbound.Outbound(outbound.Tag())
			if !loaded {
				stamp = mixPacketGuardStamp(stamp ^ 0xffffffffffffffff)
			} else {
				stamp = mixPacketGuardStamp(stamp ^ packetGuardObjectPointer(current))
			}
		}
	}
	if g.router != nil && g.router.outbound != nil {
		if defaultOutbound := g.router.outbound.Default(); defaultOutbound != nil {
			stamp = mixPacketGuardStamp(stamp ^ packetGuardObjectPointer(defaultOutbound))
		}
	}
	return stamp
}

// A name's decision depends on an exchange that a DNS router without both
// generation reporters cannot stamp. Do not retain a domain verdict there: the
// next datagram must ask the resolver again rather than satisfy the contract
// with a weaker TTL-only cache.
func (g *packetDestinationGuard) cacheableDestination(destination M.Socksaddr) bool {
	if !destination.IsDomain() {
		return true
	}
	if g.router == nil || g.router.dns == nil {
		return false
	}
	_, hasNetworkGeneration := g.router.dns.(adapter.DNSGenerationReporter)
	_, hasPolicyGeneration := g.router.dns.(adapter.DNSPolicyGenerationReporter)
	return hasNetworkGeneration && hasPolicyGeneration
}

func (g *packetDestinationGuard) cacheLookup(key string, now time.Time, stamp packetDestinationGuardStamp) (*packetDestinationGuardEntry, bool) {
	if g.cache == nil {
		return nil, false
	}
	element, loaded := g.cache[key]
	if !loaded {
		return nil, false
	}
	entry := element.Value.(*packetDestinationGuardEntry)
	if now.Before(entry.expiresAt) && entry.stamp == stamp {
		g.cacheOrder.MoveToFront(element)
		return entry, true
	}
	g.cacheOrder.Remove(element)
	delete(g.cache, key)
	return nil, false
}

func (g *packetDestinationGuard) cacheStore(key string, assessment packetDestinationGuardAssessment, now time.Time, stamp packetDestinationGuardStamp) {
	if g.cache == nil {
		g.cache = make(map[string]*list.Element)
	}
	entry := &packetDestinationGuardEntry{
		key:          key,
		permitted:    assessment.permitted,
		destination:  assessment.destination,
		expiresAt:    now.Add(packetDestinationGuardCacheTTL),
		stamp:        stamp,
		fakeIPOrigin: assessment.fakeIPOrigin,
	}
	if assessment.err != nil {
		entry.reason = assessment.err.Error()
	}
	if existing, loaded := g.cache[key]; loaded {
		existing.Value = entry
		g.cacheOrder.MoveToFront(existing)
		return
	}
	element := g.cacheOrder.PushFront(entry)
	g.cache[key] = element
	for g.cacheOrder.Len() > packetDestinationGuardCacheCapacity {
		oldest := g.cacheOrder.Back()
		g.cacheOrder.Remove(oldest)
		delete(g.cache, oldest.Value.(*packetDestinationGuardEntry).key)
	}
}

// permits reports whether a datagram to destination may be handed on. ReadPacket
// additionally returns the concrete destination the assessment authorised.
func (g *packetDestinationGuard) permits(destination M.Socksaddr, payload ...[]byte) bool {
	_, permitted := g.authorize(destination, payload...)
	return permitted
}

// LastReadFakeIPOrigin reports the placeholder address behind the most recent
// successful ReadPacket, when that datagram entered through the FakeIP store
// and was authorised as a domain with a concrete pinned address. The outer
// FakeIP reply NAT uses this to keep the app-visible source address equal to
// the placeholder the app sent to.
func (g *packetDestinationGuard) LastReadFakeIPOrigin() (netip.Addr, bool) {
	if g.lastFakeIPOrigin.IsValid() {
		return g.lastFakeIPOrigin, true
	}
	return netip.Addr{}, false
}

// LastReadOriginalDestination reports the destination the application actually
// addressed for the most recent successful ReadPacket. The FakeIP NAT uses the
// pair (actual authorised endpoint returned by ReadPacket, this original) to
// attribute replies per endpoint instead of guessing from the session origin.
func (g *packetDestinationGuard) LastReadOriginalDestination() (M.Socksaddr, bool) {
	if g.lastReadOriginalDestination.IsValid() {
		return g.lastReadOriginalDestination, true
	}
	return M.Socksaddr{}, false
}

func (g *packetDestinationGuard) authorize(destination M.Socksaddr, payload ...[]byte) (M.Socksaddr, bool) {
	g.rejectErr = nil
	g.lastFakeIPOrigin = netip.Addr{}
	if g.router == nil {
		g.rejectErr = E.New("packet destination guard has no router")
		return M.Socksaddr{}, false
	}
	if !destination.IsValid() {
		g.rejectErr = E.New("packet destination is not valid")
		return M.Socksaddr{}, false
	}
	now := g.timeNow()
	stamp := g.stamp()
	key := cacheKey(destination)
	if entry, cached := g.cacheLookup(key, now, stamp); cached {
		if entry.permitted {
			g.lastFakeIPOrigin = entry.fakeIPOrigin
			return entry.destination, true
		}
		if entry.reason != "" {
			g.rejectErr = E.New(entry.reason)
		} else {
			g.rejectErr = E.New("destination rejected by route rule: ", destination)
		}
		return M.Socksaddr{}, false
	}

	var payloadBytes []byte
	if len(payload) > 0 {
		payloadBytes = payload[0]
	}
	var assessed packetDestinationGuardAssessment
	stable := false
	for attempt := 0; attempt < 2; attempt++ {
		assessed = g.evaluate(destination, payloadBytes)
		current := g.stamp()
		if current == stamp {
			stable = true
			break
		}
		// A DNS/rule generation moved while this decision was being formed.
		// Never accept this assessment: retry once under the observed
		// generation, and if that evaluation also moves, fall through to the
		// explicit refusal below rather than accepting the second answer.
		stamp = current
	}
	if !stable || g.stamp() != stamp {
		g.rejectErr = E.New("route policy changed while authorising packet destination ", destination)
		return M.Socksaddr{}, false
	}
	cacheable := assessed.cacheable && g.cacheableDestination(destination)
	if assessed.err != nil {
		g.rejectErr = assessed.err
		if cacheable {
			g.cacheStore(key, packetDestinationGuardAssessment{permitted: false, err: assessed.err}, now, stamp)
		}
		return M.Socksaddr{}, false
	}
	if !assessed.permitted {
		if assessed.err != nil {
			g.rejectErr = assessed.err
		} else {
			g.rejectErr = E.New("destination rejected by route rule: ", destination)
		}
		if cacheable {
			g.cacheStore(key, assessed, now, stamp)
		}
		return M.Socksaddr{}, false
	}
	if cacheable {
		g.cacheStore(key, assessed, now, stamp)
	}
	g.lastFakeIPOrigin = assessed.fakeIPOrigin
	return assessed.destination, true
}

// childMetadata starts each datagram decision from the session's stable
// ingress facts (source, user, inbound, process) and clears every field that
// describes the previous target. Reusing a sniff, resolve evidence, FakeIP flag
// or route-rule cache across different destinations would let one target's
// evidence authorise the next.
func (g *packetDestinationGuard) childMetadata(destination M.Socksaddr) adapter.InboundContext {
	child := g.metadata
	child.Destination = destination
	child.DestinationAddresses = nil
	child.MatchAddresses = nil
	child.Domain = ""
	child.Protocol = ""
	child.Client = ""
	child.SniffContext = nil
	child.SnifferNames = nil
	child.SniffError = nil
	child.ReverseMappingDomain = ""
	child.RouteOriginalDestination = M.Socksaddr{}
	child.OriginDestination = M.Socksaddr{}
	child.FakeIP = false
	child.DNSResponse = nil
	child.NamedDNSResponses = nil
	child.DestinationAddressMatchFromResponse = false
	child.GeoIPCode = ""
	child.IPVersion = 0
	child.RouteRule = ""
	child.RouteOutbound = ""
	child.OutboundChain = nil
	return child
}

func (g *packetDestinationGuard) evaluate(destination M.Socksaddr, payload []byte) packetDestinationGuardAssessment {
	return g.evaluateWithEvidence(destination, payload, nil, 0, netip.Addr{})
}

func (g *packetDestinationGuard) evaluateWithEvidence(
	destination M.Socksaddr, payload []byte, initialAddresses []netip.Addr, depth int, fakeIPOrigin netip.Addr,
) packetDestinationGuardAssessment {
	child := g.childMetadata(destination)
	if len(initialAddresses) > 0 {
		child.DestinationAddresses = append([]netip.Addr(nil), initialAddresses...)
	}
	if err := g.router.prepareMatchMetadata(g.ctx, &child); err != nil {
		return packetDestinationGuardAssessment{err: err}
	}
	if child.FakeIP && child.OriginDestination.Addr.IsValid() {
		fakeIPOrigin = child.OriginDestination.Addr.Unmap()
	}
	selectedRule, sniffed, err := g.router.walkPacketDestinationRules(g.ctx, &child, payload)
	if err != nil {
		return packetDestinationGuardAssessment{err: err}
	}
	assessment := packetDestinationGuardAssessment{cacheable: !sniffed, fakeIPOrigin: fakeIPOrigin}
	if err = g.checkSelectedOutbound(&child, selectedRule); err != nil {
		assessment.err = err
		return assessment
	}
	finalDestination := child.Destination
	if !finalDestination.IsValid() {
		assessment.err = E.New("route decision produced an invalid packet destination")
		return assessment
	}
	if finalDestination.IsIP() {
		assessment.permitted = true
		assessment.destination = finalDestination
		return assessment
	}
	// MatchAddresses is match_only evidence: it may decide the rule walk above
	// (domain/IP conditions consult it), but it is NOT a dial input and must
	// never become the packet destination handed to the outbound. Only the
	// actual dial-candidate list is eligible here. If no dial resolve action
	// produced one, the default DNS path below supplies candidates and is then
	// re-judged with the same per-candidate admission.
	candidates := child.DestinationAddresses
	if len(candidates) > 0 {
		permittedCandidates := make([]netip.Addr, 0, len(candidates))
		refused := make([]string, 0)
		for _, candidate := range candidates {
			if allowed, reason := g.dialCandidatePermitted(&child, candidate, finalDestination); allowed {
				permittedCandidates = append(permittedCandidates, candidate)
			} else {
				refused = append(refused, candidate.String()+" ("+reason+")")
			}
		}
		// The aggregate walk matches a candidate condition if ANY candidate
		// matches. That is not admission of each address. Treat a candidate set
		// with any refused member as one decision: a mixed permit/reject set is
		// not silently narrowed to a later address the resolver did not put
		// first. This is deliberately stricter than the stream candidate
		// filter (fail closed on an ambiguous aggregate), and every candidate
		// must pass its own rule/outbound-chain decision.
		if len(refused) > 0 || len(permittedCandidates) == 0 {
			assessment.err = E.New("resolved destination ", finalDestination.Fqdn,
				" has dial candidate(s) refused by route policy: ", strings.Join(refused, "; "))
			return assessment
		}
		assessment.permitted = true
		assessment.destination = M.SocksaddrFrom(permittedCandidates[0].Unmap(), finalDestination.Port)
		return assessment
	}
	// The rule walk reached an outbound decision for a domain without an
	// explicit resolve action. Resolve it using the router's default DNS, then
	// make a fresh decision with that address evidence so IP rules are checked
	// against the address we are about to return. One retry is the support
	// boundary: a rewrite that still produces an unresolvable domain is denied.
	if depth >= 1 {
		assessment.err = E.New("cannot bind packet destination address for ", finalDestination.Fqdn)
		assessment.cacheable = false
		return assessment
	}
	if g.router.dns == nil {
		assessment.err = E.New("no DNS router to bind packet destination ", finalDestination.Fqdn)
		assessment.cacheable = false
		return assessment
	}
	addresses, lookupErr := g.router.dns.Lookup(adapter.WithContext(g.ctx, &child), finalDestination.Fqdn, adapter.DNSQueryOptions{})
	if lookupErr != nil {
		assessment.err = E.Cause(lookupErr, "resolve datagram destination ", finalDestination.Fqdn)
		assessment.cacheable = false
		return assessment
	}
	if len(addresses) == 0 {
		assessment.err = E.New("no address resolved for datagram destination ", finalDestination.Fqdn)
		assessment.cacheable = false
		return assessment
	}
	retried := g.evaluateWithEvidence(finalDestination, payload, addresses, depth+1, fakeIPOrigin)
	retried.cacheable = retried.cacheable && assessment.cacheable
	return retried
}

func (g *packetDestinationGuard) checkSelectedOutbound(metadata *adapter.InboundContext, selectedRule adapter.Rule) error {
	var action adapter.RuleAction
	if selectedRule != nil {
		action = selectedRule.Action()
	}
	return g.checkSelectedAction(metadata, action)
}

func (g *packetDestinationGuard) checkSelectedAction(metadata *adapter.InboundContext, action adapter.RuleAction) error {
	if action == nil {
		if g.router.outbound == nil {
			return nil
		}
		selected := g.router.outbound.Default()
		if selected == nil {
			return E.New("no route outbound selected for packet destination ", metadata.Destination)
		}
		return g.compareSessionOutbound(selected, metadata)
	}
	switch action := action.(type) {
	case *R.RuleActionReject:
		return E.New("destination rejected by route rule: ", action.RejectionDetail(N.NetworkUDP))
	case *R.RuleActionHijackDNS:
		return E.New("destination hijacked to DNS by route rule")
	case *R.RuleActionRoute:
		if g.router.outbound == nil {
			return nil
		}
		selected, loaded := g.router.outbound.Outbound(action.Outbound)
		if !loaded {
			return E.New("outbound not found: ", action.Outbound)
		}
		return g.compareSessionOutbound(selected, metadata)
	case *R.RuleActionBypass:
		if action.Outbound == "" {
			if g.router.outbound == nil {
				return nil
			}
			selected := g.router.outbound.Default()
			if selected == nil {
				return E.New("no route outbound selected for packet destination ", metadata.Destination)
			}
			return g.compareSessionOutbound(selected, metadata)
		}
		if g.router.outbound == nil {
			return nil
		}
		selected, loaded := g.router.outbound.Outbound(action.Outbound)
		if !loaded {
			return E.New("outbound not found: ", action.Outbound)
		}
		return g.compareSessionOutbound(selected, metadata)
	default:
		return nil
	}
}

// dialCandidatePermitted is the per-address half of the packet guard's
// admission. A domain resolved to several addresses is not authorised by an
// aggregate rule walk that merely found SOME matching candidate: every address
// the outbound might be handed must answer the route question for itself.
//
// The candidate decision keeps the target-name evidence (metadata.Domain and,
// for an FQDN Destination, the name itself) so a domain rule that decided the
// flow still applies to its candidate. Candidate lists are cleared before the
// walk: the candidate set is the thing being judged and must not be an input to
// its own match. IPVersion is the candidate's family, not the flow's original
// family. MatchAddresses is cleared as match_only evidence and is never
// eligible as a dial target.
//
// The production stream helper dialCandidatePermitted supplies the tag-level
// action check; checkSelectedAction then applies the packet guard's stronger
// full outbound-chain comparison against the session's actual chain.
func (g *packetDestinationGuard) dialCandidatePermitted(parent *adapter.InboundContext, candidate netip.Addr, finalDestination M.Socksaddr) (bool, string) {
	if !candidate.IsValid() {
		return false, "not a usable address"
	}
	candidateMetadata := *parent
	candidateMetadata.Destination = M.SocksaddrFrom(candidate, finalDestination.Port)
	if candidateMetadata.Domain == "" && finalDestination.IsDomain() {
		candidateMetadata.Domain = finalDestination.Fqdn
	}
	if candidate.Is4() || candidate.Is4In6() {
		candidateMetadata.IPVersion = 4
	} else {
		candidateMetadata.IPVersion = 6
	}
	candidateMetadata.DestinationAddresses = nil
	candidateMetadata.MatchAddresses = nil
	candidateMetadata.RouteRule = ""
	candidateMetadata.RouteOutbound = ""
	candidateMetadata.OutboundChain = nil
	if allowed, reason := g.router.dialCandidatePermitted(&candidateMetadata, candidate, g.sessionOutboundTag); !allowed {
		return false, reason
	}
	chainMetadata := candidateMetadata
	action := g.router.decidingAction(&chainMetadata)
	if err := g.checkSelectedAction(&chainMetadata, action); err != nil {
		return false, err.Error()
	}
	return true, ""
}

func (g *packetDestinationGuard) compareSessionOutbound(selected adapter.Outbound, metadata *adapter.InboundContext) error {
	if g.sessionOutboundTag == "" {
		// The legacy unit-level guard has no session topology to compare.
		return nil
	}
	if selected == nil {
		return E.New("no outbound selected for packet destination ", metadata.Destination)
	}
	if selected.Tag() != g.sessionOutboundTag {
		return E.New("packet destination ", metadata.Destination,
			" requires outbound ", selected.Tag(), " but the session is fixed to ", g.sessionOutboundTag)
	}
	if len(g.sessionChainTags) == 0 {
		return nil
	}
	chain, err := resolveOutbound(selected, metadata, N.NetworkUDP, false)
	if err != nil {
		return E.Cause(err, "resolve packet destination outbound")
	}
	if len(chain) != len(g.sessionChainTags) {
		return E.New("packet destination ", metadata.Destination,
			" resolves to a different outbound chain than the session")
	}
	if len(g.sessionChainObjects) != len(chain) {
		return E.New("packet destination ", metadata.Destination,
			" has no recorded outbound generation identity for the session chain")
	}
	for index, outbound := range chain {
		if outbound.Tag() != g.sessionChainTags[index] {
			return E.New("packet destination ", metadata.Destination,
				" resolves to a different outbound chain member than the session")
		}
		// A live packet session is pinned to the outbound GENERATION that
		// created its handler, not just to tag strings. A provider may publish
		// a new object under the same tag; that object is a different
		// generation and cannot serve this session. Refusing it keeps a new
		// per-datagram destination from expanding the authority of the old
		// already-established outbound. New sessions resolve and use the new
		// generation; an existing session does not silently retarget.
		if g.sessionChainObjects[index] != outbound {
			return E.New("packet destination ", metadata.Destination,
				" resolves to outbound ", outbound.Tag(), " generation ",
				packetGuardObjectPointer(outbound), " but the session is fixed to generation ",
				packetGuardObjectPointer(g.sessionChainObjects[index]))
		}
	}
	return nil
}

// walkPacketDestinationRules mirrors the decisive part of matchRule on a
// private metadata copy. It reuses the same route-option rewrite, resolve
// action, input sniffing API, process-path completion and action ordering. It
// deliberately does not read extra datagrams for a sniff that asks for more
// data: the guard has only the datagram it is deciding, so that state is
// refused rather than consuming later packets out of band.
func (r *Router) walkPacketDestinationRules(ctx context.Context, metadata *adapter.InboundContext, payload []byte) (adapter.Rule, bool, error) {
	pathsCompleted := r.needProcessPaths
	sniffed := false
	for index, rule := range r.rules {
		metadata.ResetRuleCache()
		if !pathsCompleted && index < len(r.ruleNeedsPaths) && r.ruleNeedsPaths[index] {
			r.ensureProcessPaths(ctx, metadata)
			pathsCompleted = true
		}
		if !rule.Match(metadata) {
			continue
		}
		applyActionRouteOptions(metadata, rule.Action())
		switch action := rule.Action().(type) {
		case *R.RuleActionSniff:
			sniffed = true
			if err := r.guardSniffPacket(ctx, metadata, action, payload); err != nil {
				return nil, true, err
			}
		case *R.RuleActionResolve:
			if err := r.actionResolve(ctx, metadata, action); err != nil {
				return nil, sniffed, err
			}
		}
		actionType := rule.Action().Type()
		if actionType == C.RuleActionTypeRoute ||
			actionType == C.RuleActionTypeReject ||
			actionType == C.RuleActionTypeHijackDNS {
			return rule, sniffed, nil
		}
		if bypassAction, isBypass := rule.Action().(*R.RuleActionBypass); isBypass && bypassAction.Outbound != "" {
			return rule, sniffed, nil
		}
	}
	return nil, sniffed, nil
}

func (r *Router) guardSniffPacket(ctx context.Context, metadata *adapter.InboundContext, action *R.RuleActionSniff, payload []byte) error {
	if sniff.Skip(metadata) || metadata.Protocol != "" {
		return nil
	}
	if len(action.PacketSniffers) == 0 && len(action.StreamSniffers) > 0 {
		return nil
	}
	if slices.Equal(metadata.SnifferNames, action.SnifferNames) && metadata.SniffError != nil && !errors.Is(metadata.SniffError, sniff.ErrNeedMoreData) {
		return nil
	}
	packetSniffers := action.PacketSniffers
	if len(packetSniffers) == 0 {
		packetSniffers = defaultPacketSniffers
	}
	err := sniff.PeekPacket(ctx, metadata, payload, packetSniffers...)
	metadata.SnifferNames = action.SnifferNames
	metadata.SniffError = err
	if err == nil {
		//goland:noinspection GoDeprecation
		if action.OverrideDestination {
			applySniffOverride(metadata)
		}
		return nil
	}
	if errors.Is(err, sniff.ErrNeedMoreData) {
		return E.New("packet destination guard cannot sniff a fragmented datagram without consuming later datagrams")
	}
	return nil
}

// ReadPacket decodes the next datagram and enforces the policy against ITS
// destination before the datagram is handed on. For a domain destination the
// returned destination is the concrete address whose rules were evaluated, so
// the outbound cannot re-resolve it to a different address after authorisation.
//
// The read side is the correct enforcement point and the write side is not.
// A rejected datagram is consumed and skipped here, so no later stage of the
// copy machinery can deliver it, including the batch-writer fast paths that do
// not necessarily funnel through WritePacket.
func (g *packetDestinationGuard) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	for {
		destination, err := g.PacketConn.ReadPacket(buffer)
		if err != nil {
			return destination, err
		}
		authorizedDestination, permitted := g.authorize(destination, buffer.Bytes())
		if permitted {
			g.lastReadOriginalDestination = destination
			return authorizedDestination, nil
		}
		// The datagram is dropped: reset the buffer so the next read starts
		// clean, report it, and continue with the following datagram.
		// The reason distinguishes "the rules refused this" from "this could not be judged",
		// which are different investigations. Before it was passed through, a resolver failure
		// on a domain destination was reported as a rule rejection, and the reader would go
		// looking at rules that had never been consulted.
		buffer.Reset()
		if g.onReject != nil {
			g.onReject(destination, g.rejectErr)
		}
	}
}

// WritePacket forwards replies. It is deliberately NOT the enforcement point:
// it is kept so the guard remains a complete PacketConn, but the decision has
// already been made on the read side by the time a reply is written.
func (g *packetDestinationGuard) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	return g.PacketConn.WritePacket(buffer, destination)
}

// Upstream exposes the wrapped connection so callers that need the concrete
// transport (for example to install a NAT mapping) can still reach it.
func (g *packetDestinationGuard) Upstream() any {
	return g.PacketConn
}

// checkPacketDestination is a policy-only helper retained for callers/tests
// that judge a standalone metadata record. The packet guard itself uses
// walkPacketDestinationRules plus checkSelectedOutbound so it can compare the
// result with the session's actual outbound and bind the dial address.
func (r *Router) checkPacketDestination(ctx context.Context, metadata *adapter.InboundContext) (bool, error) {
	if metadata.Destination.IsDomain() && len(metadata.DestinationAddresses) == 0 && len(metadata.MatchAddresses) == 0 && r.dns != nil {
		addresses, err := r.dns.Lookup(adapter.WithContext(ctx, metadata), metadata.Destination.Fqdn, adapter.DNSQueryOptions{})
		if err != nil {
			return false, E.Cause(err, "resolve datagram destination ", metadata.Destination.Fqdn)
		}
		if len(addresses) == 0 {
			return false, E.New("no address resolved for datagram destination ", metadata.Destination.Fqdn)
		}
		withEvidence := *metadata
		withEvidence.DestinationAddresses = addresses
		metadata = &withEvidence
	}
	selectedRule, _, err := r.walkPacketDestinationRules(ctx, metadata, nil)
	if err != nil {
		return false, err
	}
	if selectedRule == nil {
		return true, nil
	}
	switch selectedRule.Action().(type) {
	case *R.RuleActionReject, *R.RuleActionHijackDNS:
		return false, nil
	default:
		return true, nil
	}
}

var _ N.PacketConn = (*packetDestinationGuard)(nil)
