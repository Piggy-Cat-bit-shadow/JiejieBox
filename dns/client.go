package dns

import (
	"context"
	"encoding/binary"
	"errors"
	"hash/fnv"
	"net"
	"net/netip"
	"strconv"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/compatible"
	"github.com/sagernet/sing-box/common/interrupt"
	"github.com/sagernet/sing-box/common/power"
	"github.com/sagernet/sing-box/common/resourceguard"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/contrab/freelru"
	"github.com/sagernet/sing/contrab/maphash"
	"github.com/sagernet/sing/service"

	"github.com/miekg/dns"
)

var (
	ErrNoRawSupport           = E.New("no raw query support by current transport")
	ErrNotCached              = E.New("not cached")
	ErrResponseRejected       = E.New("response rejected")
	ErrResponseRejectedCached = E.Extend(ErrResponseRejected, "cached")
)

var _ adapter.DNSClient = (*Client)(nil)

type Client struct {
	ctx     context.Context
	timeout time.Duration
	// eventBus, when set, receives one attributable event per query outcome. Nil means the
	// observation surface is off; the query path then skips event assembly entirely.
	eventBus          *EventBus
	disableCache      bool
	disableExpire     bool
	optimisticTimeout time.Duration
	cacheCapacity     uint32
	clientSubnet      netip.Prefix
	rdrc              adapter.RDRCStore
	initRDRCFunc      func() adapter.RDRCStore
	dnsCache          adapter.DNSCacheStore
	initDNSCacheFunc  func() adapter.DNSCacheStore
	// cacheInitOnce guards the fields above (and the two caches below it): they are published once,
	// by Router.AttachCacheStores at the top of Box.preStart, or by Start, whichever runs first.
	cacheInitOnce sync.Once
	// networkManager is published by Start and read by exchange paths that can already be running.
	//
	// # Why this is an atomic pointer and not a plain field
	//
	// `box.New` builds the DNS router (box.go:647) BEFORE it creates the network manager
	// (box.go:663), so unlike powerGovernor this value genuinely cannot be resolved at construction -
	// it is nil there. Start resolves it, and Start runs inside the Box's scope start while other
	// components are already live: a provider download triggered by the same start sequence resolves
	// its own hostname through this client, which reaches networkTransitionStable() from the dialer's
	// LookupFamilies goroutine. A plain field made that a data race under the Go memory model, and
	// the release gate caught it (race report: read at networkTransitionStable vs the write in
	// Start, upstream: TestProviderDownloadDNSSystemResolverIsAllowed under Kernel release).
	//
	// Atomic keeps the read lock-free, which matters because it is on the `beginExchange` path, and
	// keeps the published value single-assignment: nil means "Start has not run yet", and every
	// reader already treats a nil manager as "no authority, assume stable" rather than a fault.
	networkManager    atomic.Pointer[adapter.NetworkManager]
	networkGeneration func() uint64
	// powerGovernor is the fork's sleep authority, or nil where none is installed.
	//
	// # Why this field exists
	//
	// `backgroundRefreshDNS` is the one worker in this package that makes a network round trip
	// nobody asked for. It is scheduled from a cache HIT, to renew an entry the caller has already
	// been served, so it is speculative by construction - and until this field existed it consulted
	// no power state at all: this package contained no reference to `common/power`, to
	// `sing/service/pause`, or to any `Allow()` predicate. A device that had just gone to sleep
	// would therefore wake the radio to renew a record nobody was resolving, once per stale entry,
	// which is the exact budget the tunnel exists to save.
	//
	// It is a degradation, never a correctness input. The caller's answer has already been
	// delivered and the forward path is untouched, so losing a refresh costs freshness only - the
	// same rule the bounded familyHealth cache established for every other cache in this tree.
	powerGovernor *power.Governor
	// policyGeneration reports the routing-policy epoch; nil means the caller has no policy concept.
	policyGeneration func() uint64
	// policyStoreGuard, when set, is what makes the policy epoch a GUARD rather than a hint.
	//
	// The epoch alone can say "this answer was captured under a policy that no longer holds", but it
	// cannot make that statement and the cache write one step: an invalidation can run to completion in
	// the gap between the check and the store, and the answer is then live under the epoch it was
	// rejected by. The guard supplies the missing mutual exclusion - the commit runs inside
	// StoreUnderPolicy, which the invalidation takes exclusively. See adapter.PolicyStoreGuard for the
	// interleaving this closes.
	//
	// nil means the caller has no policy concept, and the check-then-write behaviour is preserved
	// exactly as it was.
	policyStoreGuard adapter.PolicyStoreGuard
	// environmentPins holds the network environment each transport was LAST reset in.
	//
	// # Why the environment is pinned rather than read live
	//
	// A DNS cache key records which network an answer belongs to, and the transport that carried the
	// query is what actually defines that network. But NetworkManager publishes the new environment
	// BEFORE it resets the DNS router:
	//
	//	updateNetworkEnvironment()   <- the fingerprint becomes B
	//	ResetNetwork()               <- transports are reset here
	//
	// A query issued in between travels over a connection belonging to network A while a live read
	// of NetworkEnvironment() already reports B, so its answer was stamped B and served to every
	// later query on the new network for the rest of its TTL. The answer described A; the stamp said
	// B; and because the stamp matched, nothing downstream could tell.
	//
	// Pinning the environment to the transport makes the stamp mean "the network this transport
	// serves". Router.ResetNetwork refreshes the pin when it resets the transports, which is exactly
	// the moment a transport stops belonging to the old network.
	environmentPins compatible.Map[string, uint64]
	logger          logger.ContextLogger
	cache           *freelru.Cache[dnsCacheKey, *dns.Msg]
	// cacheIndex is the insertion-order index of the keys currently present in cache. It exists
	// because freelru's Keys() purges every expired entry first, which is exactly what an
	// optimistic deployment must not do to a still-servable stale entry. The index is kept in
	// step by the store path and by the single OnEvict callback (which is the one release path
	// every removal goes through), and is read only by the pressure trim and the optimistic
	// dead-entry sweep. See cache_shrink.go.
	cacheIndex *cacheKeyIndex[dnsCacheKey]
	// cacheSequence is a client-wide insertion counter shared by both caches, so an eviction
	// pass can order candidates from the exact and negative caches by age together.
	cacheSequence atomic.Uint64
	// QNAME-wide negative verdicts for NXDOMAIN, keyed without Qtype. See
	// client_negative.go: one name costs one upstream query, not one per record type.
	nxdomainCache      *freelru.Cache[nxdomainCacheKey, *nxdomainCacheEntry]
	nxdomainCacheIndex *cacheKeyIndex[nxdomainCacheKey]
	cacheLock          compatible.Map[dnsExchangeKey, chan struct{}]
	backgroundRefresh  compatible.Map[dnsCacheKey, struct{}]
	// cacheBytes is the configured byte budget for the two in-memory caches, or 0 to
	// derive it from the entry capacity. See cache_budget.go.
	cacheBytes int
	// cacheBudget is the byte ledger SHARED by the exact cache and the name-level
	// negative cache, so the two of them together cannot retain more than one budget.
	// It is created by whichever cache initialises first and is never re-created: a
	// second budget would start at zero while the first still holds charges.
	cacheBudget *cacheByteBudget
	// cacheBudgetAccess serialises one store protocol - reserve the new charge, remove
	// the entry being replaced, add the new one - and the purge. It is required because
	// freelru does NOT report a same-key overwrite to OnEvict, so the charge of the
	// replaced entry has to be returned by an explicit Remove, and two concurrent stores
	// of one key must not both believe they removed the previous entry.
	cacheBudgetAccess sync.Mutex
	// storePreCommitHook is the test seam described on ClientOptions.TestStorePreCommitHook. Nil in
	// production.
	storePreCommitHook func()
}

type ClientOptions struct {
	Context           context.Context
	Timeout           time.Duration
	DisableCache      bool
	DisableExpire     bool
	OptimisticTimeout time.Duration
	CacheCapacity     uint32
	// CacheBytes bounds the bytes the in-memory caches retain. Zero derives it from
	// CacheCapacity (cacheBytesPerEntry, clamped to [minimumCacheBytes,
	// maximumCacheBytes]); a non-zero value is used as given. The entry-count limit is
	// always applied as well - this is a second bound, not a replacement.
	CacheBytes   int
	ClientSubnet netip.Prefix
	// EventBus, when set, receives one attributable event per query outcome.
	EventBus *EventBus
	RDRC     func() adapter.RDRCStore
	DNSCache func() adapter.DNSCacheStore
	Logger   logger.ContextLogger
	// NetworkGeneration reports the current network generation.
	//
	// # Why a generation is needed on top of the environment fingerprint
	//
	// The fingerprint namespaces the cache by WHICH network an answer belongs to. It cannot express
	// "same network identity, different epoch": a reset that leaves the fingerprint unchanged - the
	// same SSID reconnected, the same interface re-addressed to the same values - produces an
	// identical fingerprint, so a response issued before the reset and captured after it looks like
	// it belongs. Comparing only fingerprints therefore accepts it.
	//
	// This is the OWNERSHIP guard for an in-flight response: it says whether the answer still belongs
	// to the network its request was issued on. It is deliberately separate from the fingerprint,
	// which is a NAMESPACE, and it is never part of a persistent key - a process-local counter would
	// make persisted entries meaningless to the next process.
	//
	// nil means the caller has no generation concept, and only the fingerprint applies.
	NetworkGeneration func() uint64
	// PolicyGeneration reports the current routing-policy epoch.
	//
	// # Why the network generation is not enough
	//
	// A `clash_mode` DNS rule (option/rule_dns.go:164) routes the same question to a DIFFERENT DNS
	// server depending on the active Clash mode, and `clashmode.Manager.SetMode` invalidates the cache
	// for exactly that reason. None of the other guards can see it:
	//
	//   - the environment fingerprint is a property of the network and the transports, and a mode
	//     switch changes neither;
	//   - the transport tag in the cache key is the same when both modes route to the same server,
	//     which is the common shape;
	//   - the network generation does not move, because no network changed.
	//
	// So a query issued under mode A whose answer arrives after the switch to mode B was stored under
	// a key mode B also reads, and mode B served the old mode's answer - measured, not reasoned, in
	// TestAnInFlightAnswerFromTheOldModeIsNotServedUnderTheNewMode.
	//
	// This is the OWNERSHIP guard for a policy change: it says whether the answer still belongs to the
	// policy its request was issued under. Like the network generation it is deliberately NOT part of
	// the persistent key - a process-local counter would make persisted entries meaningless to the next
	// process - so it rejects the STORE rather than renaming the entry.
	//
	// nil means the caller has no policy-epoch concept, and the previous behaviour applies.
	PolicyGeneration func() uint64
	// PolicyStoreGuard makes the policy epoch a commit guard rather than a pre-write check.
	//
	// When it is set, every policy-guarded cache commit runs inside StoreUnderPolicy, so an
	// invalidation - ClearCache, and with it the epoch advance and the purge - cannot interleave between
	// the epoch check and the write. nil preserves the check-then-write behaviour.
	PolicyStoreGuard adapter.PolicyStoreGuard
	// TestStorePreCommitHook, when set, runs at exactly one seam: after a response has passed every
	// ownership and policy guard, immediately BEFORE the cache write.
	//
	// It exists because that gap is the defect. A commit is a check and then a write, and an
	// invalidation that lands between them is what the guard exists to exclude - so a test has to be able
	// to hold the gap open and run a real ClearCache inside it. A seam placed before the check would
	// exercise the guards, which are not in question; a seam placed after the write would be too late to
	// change anything. It must be nil outside tests, and the production path costs one nil comparison
	// per cache commit.
	TestStorePreCommitHook func()
}

func NewClient(options ClientOptions) *Client {
	cacheCapacity := max(options.CacheCapacity, defaultCacheEntries)
	client := &Client{
		ctx:                options.Context,
		timeout:            options.Timeout,
		disableCache:       options.DisableCache,
		disableExpire:      options.DisableExpire,
		optimisticTimeout:  options.OptimisticTimeout,
		cacheCapacity:      cacheCapacity,
		cacheBytes:         options.CacheBytes,
		clientSubnet:       options.ClientSubnet,
		eventBus:           options.EventBus,
		initRDRCFunc:       options.RDRC,
		initDNSCacheFunc:   options.DNSCache,
		logger:             options.Logger,
		networkGeneration:  options.NetworkGeneration,
		policyGeneration:   options.PolicyGeneration,
		policyStoreGuard:   options.PolicyStoreGuard,
		storePreCommitHook: options.TestStorePreCommitHook,
		// Resolved HERE, at construction, and never written again.
		//
		// # Why this is not read in Start, the way NetworkManager is
		//
		// `Start` runs after the client has been handed to the router, so a field assigned there is
		// written to an object other goroutines can already reach - the refresh goroutine reads it,
		// and the ordering argument would be "Start happens to run before any query". That is true
		// today: `initializeMemoryCache` writes `c.cache` in the same function and the read path
		// would nil-panic without it, so the client already requires Start-before-query. But that is
		// a TEMPORAL argument for a value that can be made STRUCTURAL. Read once here, the field is
		// immutable for the object's whole life and the reader needs no ordering argument at all.
		//
		// The dependency this creates is real and worth naming: `box.New` registers the governor
		// (box.go:346) before it builds the DNS router (box.go:569). Moving either would silently
		// turn the gate into a no-op, which is why
		// TestTheClientResolvesTheGovernorAtConstruction asserts the field rather than trusting that
		// nobody reorders the constructor.
		powerGovernor: service.FromContext[*power.Governor](options.Context),
	}
	if client.timeout == 0 {
		client.timeout = C.DNSTimeout
	}
	if !client.disableCache && client.initDNSCacheFunc == nil {
		client.initializeMemoryCache()
	}
	return client
}

type dnsCacheKey struct {
	dns.Question
	transportTag string
	clientSubnet netip.Prefix
	environment  uint64
}

type dnsExchangeKey struct {
	dnsCacheKey
	timeout time.Duration
}

// rdrcNamespace is the persistent namespace an RDRC verdict belongs to.
//
// # Why a verdict needs a network namespace
//
// RDRC records "this network answers this name this way". Its persistent key was
// (transportName, qName, qType) - no environment and no generation - and Router.ResetNetwork does not
// clear it, so a verdict learned on one network stayed visible on every later network that used the
// same transport tag. With the default 7-day timeout that is not a brief window: a rejection learned
// on network A would suppress DNS on network B entirely, and B would never be queried.
//
// The environment fingerprint is the right key rather than a process-local generation, because the
// generation restarts at zero with the process while the fingerprint is derived from the network
// itself - and because the DNS persistent cache already namespaces on exactly this value.
//
// Namespacing closes the TOCTOU structurally: an operation that resolves A and deposits after B has
// committed can still write, but it writes the A namespace, which no B lookup ever reads. That is why
// this is a key change rather than a ClearRDRC() call on reset - clearing loses the race against an
// already-authorised write, while a namespace cannot.
func rdrcNamespace(transportTag string, environment uint64) string {
	if environment == 0 {
		// A transport with no environment fingerprint keeps the historical key. Synthesising a
		// namespace here would invent a distinction the manager never published.
		return transportTag
	}
	return transportTag + "\x01" + strconv.FormatUint(environment, 36)
}

func (k dnsCacheKey) persistentName() string {
	name := k.transportTag
	if k.clientSubnet.IsValid() {
		name += "\x00" + k.clientSubnet.String()
	}
	if k.environment != 0 {
		name += "\x01" + strconv.FormatUint(k.environment, 36)
	}
	return name
}

func (c *Client) newCacheKey(transport adapter.DNSTransport, question dns.Question, message *dns.Msg, options adapter.DNSQueryOptions) dnsCacheKey {
	var clientSubnet netip.Prefix
	if !options.RemoveClientSubnet {
		clientSubnet = options.ClientSubnet
		if !clientSubnet.IsValid() {
			clientSubnet = c.clientSubnet
		}
		if !clientSubnet.IsValid() {
			clientSubnet = clientSubnetFromMessage(message)
		}
	}
	return dnsCacheKey{
		Question:     question,
		transportTag: transport.Tag(),
		clientSubnet: clientSubnet,
		environment:  c.environmentHash(transport),
	}
}

// captureGeneration records the network generation a query is being issued on.
//
// It is called where the cache key is built - before the round trip - so the value describes the
// network the question was asked on rather than the one that happens to be current when the answer
// arrives. Reading it at store time would compare the current value against itself and therefore
// never reject anything.
func (c *Client) captureGeneration(operation *exchangeOperation) {
	if c.networkGeneration != nil {
		generation := c.networkGeneration()
		operation.generation = generation
		operation.hasGenerationGuard = true
		operation.sourceGeneration = generation
		operation.hasSource = true
	}
	// The policy epoch is captured in the same place and for the same reason: at the moment the
	// question is asked, so it describes the policy the question was asked under rather than the one
	// current when the answer arrives.
	if c.policyGeneration != nil {
		operation.policyGeneration = c.policyGeneration()
		operation.hasPolicyGuard = true
	}
}

// captureSource records the environment this operation asks its question under, without enabling the
// generation GUARD.
//
// The two are deliberately separate. The guard is a caching and delivery decision: it lets the client
// refuse to STORE an answer produced across an environment change. The source is an attribution fact:
// it says which environment the answer belongs to, and the dialer uses it only to order candidates.
// Conflating them made the source depend on whether caching was allowed - a DisableCache exchange
// reported unknown even though its environment was perfectly knowable (C3).
func (c *Client) captureSource(operation *exchangeOperation) {
	if c.networkGeneration == nil {
		return
	}
	operation.sourceGeneration = c.networkGeneration()
	operation.hasSource = true
}

// policyStillCurrent reports whether a captured policy epoch still describes the live routing policy.
//
// This is what stops a `clash_mode` switch from being undone by an answer that was already in flight:
// the switch bumps the epoch, and an answer captured under the previous one may be delivered to the
// caller that asked for it but may not be RECORDED, because the server that produced it is the one the
// switch moved away from.
//
// A caller with no policy concept is always current, so this degrades to the previous behaviour.
func (c *Client) policyStillCurrent(operation *exchangeOperation) bool {
	if !operation.hasPolicyGuard || c.policyGeneration == nil {
		return true
	}
	return operation.policyGeneration == c.policyGeneration()
}

// generationStillCurrent reports whether a captured generation still describes the live network.
//
// A caller with no generation concept is always current, so this degrades to fingerprint-only
// behaviour rather than rejecting everything.
func (c *Client) generationStillCurrent(operation *exchangeOperation) bool {
	if !c.networkTransitionStable() {
		// A transition is pending: the network this answer describes is not settled.
		//
		// The generation check below cannot catch this. It compares the DNS generation, which
		// Router.ResetNetwork advances - and that has not run yet. Neither can the environment pin:
		// the pin is refreshed by the same reset, so it still names the network being left and
		// matches the key exactly.
		//
		// The consequence of accepting here is not a stale answer but a MISLABELLED one. A query
		// issued during the transition captures the transition's own epoch, so nothing else rejects
		// it; its transport may already have re-dialled on the new network, so the answer describes
		// the NEW network; and both guards agree it belongs to the OLD one. The entry is then served
		// to every later query on the old namespace for the rest of its TTL.
		//
		// Refusing the cache write is the smallest behaviour change that closes it: the answer is
		// still returned to the caller that asked, and only its storage is declined. The query is
		// not failed, because the exchange itself was legitimate.
		return false
	}
	if !operation.hasGenerationGuard || c.networkGeneration == nil {
		return true
	}
	return operation.generation == c.networkGeneration()
}

// responseAcceptable reports whether a completed exchange may be delivered as a stable-network result.
//
// # What this deliberately does NOT reject
//
// A query that STARTED in a settled state and whose answer arrives after the network moved is still
// delivered. That is the fork's existing contract, asserted by cross_generation_answer_contract_test.go:
// a DNS answer is a dated observation about a name, the generation guard keeps it out of the cache, and
// cancelling every in-flight resolution on a transient interface event would turn a wifi blip into a
// failed lookup. Rejecting it would be a behaviour change beyond this task's scope.
//
// # What it rejects
//
// A query that STARTED while a transition was pending. There is no settled network it can be an
// observation of: its key names the network being left, its transport may already serve the new one,
// and a later commit does not repair either fact - the commit advances neither the generation nor the
// pin. Delivering it would present an unresolved-network result as a stable answer about the current
// network, which nothing downstream can detect.
func (c *Client) responseDeliverable(operation *exchangeOperation) bool {
	return !operation.hasOwnershipGuard || operation.startedStable
}

// stateMutationAllowed reports whether a completed exchange may MODIFY network state.
//
// # Why this is separate from responseDeliverable
//
// The product contract allows a dated observation to be delivered: a query that started in a settled
// state and whose answer arrives after the network moved is still returned, because a DNS answer is a
// statement about a name at a moment, the generation guard keeps it out of the cache, and cancelling
// every in-flight resolution on a transient interface event would turn a wifi blip into a failed
// lookup. That is deliberate.
//
// It says nothing about whether that answer may be RECORDED as describing the current network. The
// two questions have different answers, and conflating them is how a dated answer from the network
// being left ends up renewing a cache entry, an NXDOMAIN verdict, an RDRC verdict or a refresh
// deposit for the network that has replaced it.
//
// Delivering needs only "started settled". Mutating needs that AND that the network it was measured
// on is still the network that holds: the generation must be current and the transition must have
// settled.
func (c *Client) stateMutationAllowed(operation *exchangeOperation) bool {
	if !c.responseDeliverable(operation) {
		return false
	}
	// A policy change since the question was asked retires the answer's right to be recorded, for the
	// same reason a network change does: it describes a routing decision that no longer holds.
	if !c.policyStillCurrent(operation) {
		return false
	}
	if operation.hasOwnershipGuard && !c.networkTransitionStable() {
		return false
	}
	return c.generationStillCurrent(operation)
}

// networkTransitionStable reports whether the network is settled, from the manager when it can say.
//
// A manager without the capability is one where the distinction does not arise, so the check
// degrades to "settled" and the previous behaviour is preserved exactly.
// errNetworkTransitioning reports that the query could not be answered as a stable result because
// the network was mid-transition. It is transient: the caller retries and the next attempt, taken in
// a settled state, succeeds normally.
var errNetworkTransitioning = E.New("network is transitioning")

// networkTransitionStable reports whether the network is settled.
//
// # Why the plain read is sufficient here
//
// beginTransition publishes instability BEFORE it publishes the new token, so a reader that does not
// take the manager's ownership lock can only observe:
//
//	old token + settled      the claim has not started
//	old token + unsettled    the claim is in progress
//	new token + unsettled    the claim is complete
//
// The combination that would matter - a new token with the network still reported settled - is never
// observable. Reading the settled flag alone is therefore safe, and it avoids putting a manager lock
// on the DNS hot path where every query would serialise behind every transition.
//
// # Why the snapshotter is the fallback rather than "settled"
//
// `NetworkTransitionState` and `NetworkFamilyCapabilitySnapshotter` are independent interfaces: the
// family snapshotter embeds `NetworkTransitionSnapshotter`, NOT the settled-state getter. So a manager
// may report the settled state through the snapshot (as the dialer reads it, with one lock) and not
// through the getter this function asked for - and answering "settled" for it was a silent claim that a
// transition could never be in progress. The dialer would then believe a fact the DNS cache disbelieved,
// on the same manager, about the same instant.
//
// The order is cheapest-source-first: the lock-free getter when it exists (the production manager, and
// the reason this function is not simply a snapshot read), and the snapshot's lock only for a manager
// that cannot answer the cheap way.
func (c *Client) networkTransitionStable() bool {
	manager := c.resolvedNetworkManager()
	if manager == nil {
		return true
	}
	if state, isState := manager.(adapter.NetworkTransitionState); isState {
		return state.NetworkTransitionStable()
	}
	if snapshotter, isSnapshotter := manager.(adapter.NetworkTransitionSnapshotter); isSnapshotter {
		_, stable := snapshotter.NetworkTransitionSnapshot()
		return stable
	}
	return true
}

// resolvedNetworkManager is the manager Start published, or nil before it runs.
//
// Every reader goes through here so the field itself is never touched directly: the atomic load is
// the whole ordering argument, and a direct read would silently reintroduce the race this exists to
// remove.
func (c *Client) resolvedNetworkManager() adapter.NetworkManager {
	published := c.networkManager.Load()
	if published == nil {
		return nil
	}
	return *published
}

// publishNetworkManager assigns the single value Start resolves, and is the only writer.
func (c *Client) publishNetworkManager(manager adapter.NetworkManager) {
	if manager == nil {
		c.networkManager.Store(nil)
		return
	}
	c.networkManager.Store(&manager)
}

// finishCacheKey decides whether a response may be stored, and under which environment.
//
// # Why an unknown captured environment is not "adopt the current one"
//
// A query records its environment when it is SENT. If nothing is known yet the value is 0, and the
// response is stored later - after a network change, possibly. The previous rule accepted any key
// whose captured value was 0 and rewrote it with the CURRENT environment:
//
//	if environment == key.environment || key.environment == 0 {
//
// That relabels an answer produced elsewhere with the identity of the network that is current now,
// so a query on the new network is answered from a cache entry that was never true there. It is the
// same class of defect the reverse-mapping path guards against with a generation check.
//
// An unknown environment therefore means "cannot be attributed", and the response is not stored.
// The cost is one uncached answer while the environment is still unknown, which is the safe
// direction: a cache MISS costs a lookup, a wrong HIT returns an answer about a different network.
func (c *Client) finishCacheKey(transport adapter.DNSTransport, key dnsCacheKey) (dnsCacheKey, bool) {
	environment := c.environmentHash(transport)
	if environment != key.environment {
		// The environment the query was issued under is not the one that holds now.
		//
		// # The two shapes this covers
		//
		//	key == 0, environment != 0   the environment became KNOWN after the query was sent
		//	key != 0, environment != key the network changed while the query was in flight
		//
		// Both are the same mistake: storing the answer would attribute it to an environment it was
		// not measured on. The first is the relabelling defect - a zero captured value overwritten
		// with whatever number is current - and it is why this comparison is on the VALUE rather
		// than on `key == 0`.
		//
		// # Why a zero fingerprint is not automatically "unknown"
		//
		// A transport on a platform reporting NetworkEnvironment() == 0 has 0 as its real and
		// permanent identity for as long as that holds - an offline device, or one with no
		// default interface. Refusing it
		// disabled caching for the whole process lifetime - every query went upstream - which is a
		// silent behaviour change rather than a safety property. When the captured value and the
		// current value are both zero they ARE the same environment, so the answer is correctly
		// attributed and belongs in the cache.
		//
		// Residual hole, stated rather than implied: an environment that goes 0 -> B -> 0 would let
		// a response issued at the first 0 be stored at the second. NetworkEnvironment does not
		// return to "unknown" once it has reported a value within a process lifetime, so this needs
		// a generation counter to close properly; the environment fingerprint is not one.
		return key, false
	}
	return key, true
}

// transportEnvironment returns the network environment the given transport belongs to.
//
// The first observation pins it, and Router.ResetNetwork refreshes the pin when it resets the
// transports. Until then the pinned value is used, so a query cannot be stamped with a network its
// transport does not serve - see the environmentPins field for the ordering this exists to close.
func (c *Client) transportEnvironment(transport adapter.DNSTransport) uint64 {
	var current uint64
	if manager := c.resolvedNetworkManager(); manager != nil {
		current = manager.NetworkEnvironment()
	}
	pinned, loaded := c.environmentPins.Load(transport.Tag())
	if loaded {
		return pinned
	}
	// LoadOrStore, so two concurrent first observations cannot pin different values.
	actual, _ := c.environmentPins.LoadOrStore(transport.Tag(), current)
	return actual
}

// refreshTransportEnvironments re-pins every transport to the environment that is current now.
//
// Called from the network reset, which is the moment a transport stops belonging to the previous
// network. Everything observed afterwards is stamped with the new environment, and everything
// observed before it keeps the environment its transport actually served.
func (c *Client) refreshTransportEnvironments() {
	for _, transport := range c.knownTransports() {
		var current uint64
		if manager := c.resolvedNetworkManager(); manager != nil {
			current = manager.NetworkEnvironment()
		}
		c.environmentPins.Store(transport, current)
	}
}

// knownTransports lists the transport tags this client has observed.
func (c *Client) knownTransports() []string {
	var tags []string
	c.environmentPins.Range(func(tag string, _ uint64) bool {
		tags = append(tags, tag)
		return true
	})
	return tags
}

// environmentHash is the cache namespace of one transport: the network it serves, plus the
// environment list it publishes when it has one.
//
// # Why EVERY transport is namespaced by the network, not only the local ones
//
// The local, mDNS and DHCP transports publish an environment list (resolver addresses, search
// domains), so they were the only ones the fingerprint used to cover. Every other transport -
// UDP, TCP, TLS, HTTPS, QUIC, H3, and the platform transports - returned 0 here, and 0 is not a
// namespace: the exact cache entry, the NXDOMAIN verdict, the RDRC key and the persistent key
// were then the same on every network, so an answer, a negative verdict or a rejection learned
// on one network was served on the next one.
//
// A remote transport's answers are not network-independent either. Its socket is dialled
// through the device's current network, and split-horizon, captive-portal and per-carrier
// answers are exactly the case the boundary machinery exists for. The manager already
// recomputes the network environment on every real transition, and ResetNetwork already
// re-pins every transport to the new value; this is what makes those two facts visible to the
// cache.
//
// The value used is the PINNED environment, not the manager's current one, so a query cannot be
// stamped with a network its transport does not serve yet - the pin only moves when the
// transports are reset, which is the same boundary.
func (c *Client) environmentHash(transport adapter.DNSTransport) uint64 {
	networkEnvironment := c.transportEnvironment(transport)
	environmentTransport, withEnvironment := transport.(adapter.DNSTransportWithEnvironment)
	if !withEnvironment {
		// No list of its own: the network the socket is dialled through IS its environment.
		return networkEnvironment
	}
	environment := environmentTransport.Environment()
	if len(environment) == 0 {
		return networkEnvironment
	}
	digest := fnv.New64a()
	for _, entry := range environment {
		digest.Write([]byte(entry))
		digest.Write([]byte{0})
	}
	var hashBytes [8]byte
	binary.BigEndian.PutUint64(hashBytes[:], networkEnvironment)
	digest.Write(hashBytes[:])
	return digest.Sum64()
}

func (c *Client) Start() {
	c.publishNetworkManager(service.FromContext[adapter.NetworkManager](c.ctx))
	// `powerGovernor` is deliberately NOT resolved here: it is read by the background refresh
	// goroutine, so it is assigned once in NewClient, before the client is shared. See that
	// assignment for the full reason.
	c.initializeCaches()
}

// initializeCaches builds and publishes the cache backends the lookup path uses.
//
// It runs at most once and is called from two places: Box.preStart (Router.AttachCacheStores, after
// box.New has registered the cache-file service and before any component starts) and Start. The
// cache-file factory resolves its service from the context, and box.New registers that service AFTER
// NewRouter, so the stores cannot be built at construction. Attaching them in box.New itself would
// also price their allocation in the construct stage, which the memory gate measures as
// base-construct-delta. Publishing them in Start alone was a
// data race: the provider component starts BEFORE the dns-router in Box.startComponents, and its
// download resolves its own hostname through this client - the lookup reached loadResponse while
// Start was still assigning these fields (CI race report: read at loadResponse vs the write at
// Start, on 8d93dc21a).
func (c *Client) initializeCaches() {
	c.cacheInitOnce.Do(func() {
		if c.initRDRCFunc != nil {
			c.rdrc = c.initRDRCFunc()
		}
		if c.initDNSCacheFunc != nil {
			c.dnsCache = c.initDNSCacheFunc()
		}
		if c.dnsCache == nil {
			c.initializeMemoryCache()
		}
		// The name-wide negative cache is a bounded in-memory HOT cache and is independent of
		// whichever exact backend is configured. Initialising it from initializeMemoryCache
		// meant a deployment with a persistent exact cache never got one at all: every
		// NXDOMAIN would be recorded only under its own QTYPE and the name would cost one
		// upstream query per record type, which is the whole thing this cache exists to avoid.
		c.initializeNXDomainCache()
	})
}

// backgroundRefreshSuppressed reports whether the sleep authority forbids a speculative cache
// renewal right now.
//
// # Why this is not `!governor.Active()` and not `!Allow().NetworkProbe`
//
// Both one-liners are wrong, in opposite directions, and the reason is worth recording because each
// looks obviously correct:
//
//   - `Allow().NetworkProbe` is TRUE in `StateQuiescent`, and `recomputeLocked` puts the governor
//     there for the WHOLE of a sleep (`devicePaused || networkPaused`). A NetworkProbe gate would
//     therefore permit the refresh in exactly the state it is meant to prevent.
//   - `Active()` is false in `StateWaking` too, which is the band just after a wake in which the
//     governor releases one category at a time. A refresh withheld for that whole band would stay
//     withheld while every other subsystem is being let go - and DNS renewal is the cheapest
//     category and the one everything else resolves through.
//
// So the state decides the hard refusals, and inside the waking band the governor's own stagger
// decides, which is what its comment asks of a caller: "a caller asking 'may I run' gets the answer
// for its own category, and no subsystem has to own a stagger of its own."
//
// A nil governor means no power concept was installed - the CLI, every non-Apple caller, every
// fixture - and the previous behaviour is preserved exactly.
func (c *Client) backgroundRefreshSuppressed() bool {
	// Memory pressure first: this refresh renews an entry the caller was already served, so under
	// Critical it is exactly the speculative work that must not compete with the flows being kept.
	// Armed still refreshes (see resourceguard.BackgroundAllowed for why the line is Critical), and a
	// process without a guard is unaffected.
	if !resourceguard.BackgroundAllowed(c.ctx) {
		return true
	}
	governor := c.powerGovernor
	return governor != nil && !governor.SpeculativeNetworkProbeAllowed()
}

func (c *Client) initializeMemoryCache() {
	// Publication and the report's read of the same fields share cacheBudgetAccess. The Power
	// Report auxiliary sampler starts before Box.Start (and therefore before preStart's
	// AttachCacheStores/Client.Start); without this lock MemoryCacheStats reads c.cache while
	// this function writes it. The lock is the one the store/trim/stat protocols already use,
	// so a report read still sees a consistent ledger and never causes initialization itself.
	c.cacheBudgetAccess.Lock()
	defer c.cacheBudgetAccess.Unlock()
	if c.disableCache || c.cache != nil {
		return
	}
	c.initializeCacheBudget()
	c.cacheIndex = newCacheKeyIndex[dnsCacheKey]()
	c.cache = common.Must1(freelru.New[dnsCacheKey, *dns.Msg](c.cacheCapacity, maphash.NewHasher[dnsCacheKey]().Hash32, true))
	// The one release path for the exact cache's charges: freelru calls this for
	// eviction, explicit removal, Purge and PurgeExpired. A same-key overwrite is NOT
	// reported here, which is why storeCache removes the previous entry first.
	c.cache.SetOnEvict(func(key dnsCacheKey, message *dns.Msg) {
		c.cacheIndex.remove(key)
		c.cacheBudget.Release(estimateDNSResponseBytes(message))
	})
}

// initializeCacheBudget creates the byte ledger the two in-memory caches share. It is
// called by whichever cache initialises first and keeps the existing ledger: replacing it
// would zero the charges the other cache still holds.
func (c *Client) initializeCacheBudget() {
	if c.cacheBudget != nil {
		return
	}
	limit := c.cacheBytes
	if limit <= 0 {
		limit = cacheByteLimitForCapacity(c.cacheCapacity)
	}
	c.cacheBudget = newCacheByteBudget(limit)
}

func extractNegativeTTL(response *dns.Msg) (uint32, bool) {
	for _, record := range response.Ns {
		if soa, isSOA := record.(*dns.SOA); isSOA {
			soaTTL := soa.Header().Ttl
			soaMinimum := soa.Minttl
			if soaTTL < soaMinimum {
				return soaTTL, true
			}
			return soaMinimum, true
		}
	}
	return 0, false
}

// computeTimeToLive returns the single lifetime this client may cache a whole message under: the
// MINIMUM TTL over every record that has one, with zero as a real value.
//
// Zero is not "unset". RFC 2181 §8 makes a zero TTL mean "do not cache this record", and the
// previous running minimum treated the first zero it met as an unassigned accumulator
// (`timeToLive == 0` in the loop condition), so a message carrying [0, 60] returned 60. The
// positive number then reached three consumers and each inherited the error: the exact cache stored
// a non-cacheable answer for a minute, normalizeTTL rewrote the caller's zero-TTL record to 60, and
// the reverse mapping recorded an address-to-name lifetime the zone had explicitly refused. A
// message with any zero-TTL record is therefore non-cacheable as a whole, which is the only
// conclusion a message-granular cache is entitled to draw.
//
// A negative answer has no TTL worth taking from its (empty) answer section, so it uses the SOA
// value: RFC 2308's min(SOA TTL, SOA MINIMUM), which is likewise allowed to be zero.
func computeTimeToLive(response *dns.Msg) uint32 {
	if len(response.Answer) == 0 {
		if soaTTL, hasSOA := extractNegativeTTL(response); hasSOA {
			return soaTTL
		}
	}
	var timeToLive uint32
	assigned := false
	for _, recordList := range [][]dns.RR{response.Answer, response.Ns, response.Extra} {
		for _, record := range recordList {
			if record.Header().Rrtype == dns.TypeOPT {
				continue
			}
			ttl := record.Header().Ttl
			if !assigned || ttl < timeToLive {
				timeToLive = ttl
				assigned = true
			}
		}
	}
	return timeToLive
}

func normalizeTTL(response *dns.Msg, timeToLive uint32) {
	for _, recordList := range [][]dns.RR{response.Answer, response.Ns, response.Extra} {
		for _, record := range recordList {
			if record.Header().Rrtype == dns.TypeOPT {
				continue
			}
			record.Header().Ttl = timeToLive
		}
	}
}

type exchangeStatus int

const (
	exchangeReady exchangeStatus = iota
	exchangeDone
	exchangeWait
)

type exchangeOperation struct {
	ctx             context.Context
	message         *dns.Msg
	question        dns.Question
	messageId       uint16
	options         adapter.DNSQueryOptions
	responseChecker func(response *dns.Msg) bool
	disableCache    bool
	cacheKey        dnsCacheKey
	releaseCond     func()
	// generation is the network generation this query was issued on. Captured when the operation is
	// built, which is BEFORE the round trip, and compared before anything is stored.
	generation uint64
	// sourceGeneration is the environment this operation asked its question under. It is captured for
	// EVERY exchange, not only for cached ones: whether a cache may be read or written is a policy
	// about storage, not a fact about the environment the question was asked on, and an answer whose
	// source is knowable must not become unknown because caching was disabled (C3).
	sourceGeneration uint64
	hasSource        bool
	// policyGeneration is the routing-policy epoch this query was issued under, captured at the same
	// moment and for the same reason. A `clash_mode` switch bumps the epoch, so an answer that was in
	// flight across it is delivered but not recorded.
	policyGeneration uint64
	// startedStable is the network's settled state when the query was issued. A query that began
	// during a transition is not a stable-network result, however the network looks when it finishes.
	startedStable      bool
	hasOwnershipGuard  bool
	hasGenerationGuard bool
	hasPolicyGuard     bool
}

func (o *exchangeOperation) release() {
	if o.releaseCond != nil {
		o.releaseCond()
		o.releaseCond = nil
	}
}

func (c *Client) beginExchange(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool, allowWait bool) (*exchangeOperation, *dns.Msg, exchangeStatus, QuerySource, bool, error) {
	err := ctx.Err()
	if err != nil {
		return nil, nil, exchangeDone, QuerySourceBlocked, false, err
	}
	if len(message.Question) == 0 {
		if c.logger != nil {
			c.logger.WarnContext(ctx, "bad question size: ", len(message.Question))
		}
		return nil, FixedResponseStatus(message, dns.RcodeFormatError), exchangeDone, QuerySourceLocal, false, nil
	}
	question := message.Question[0]
	if question.Qtype == dns.TypeA && options.Strategy == C.DomainStrategyIPv6Only || question.Qtype == dns.TypeAAAA && options.Strategy == C.DomainStrategyIPv4Only {
		if c.logger != nil {
			c.logger.DebugContext(ctx, "strategy rejected")
		}
		return nil, FixedResponseStatus(message, dns.RcodeSuccess), exchangeDone, QuerySourceLocal, false, nil
	}
	isSimpleRequest := len(message.Question) == 1 &&
		len(message.Ns) == 0 &&
		(len(message.Extra) == 0 || len(message.Extra) == 1 &&
			message.Extra[0].Header().Rrtype == dns.TypeOPT &&
			message.Extra[0].Header().Class > 0 &&
			message.Extra[0].Header().Ttl == 0 &&
			common.All(message.Extra[0].(*dns.OPT).Option, func(it dns.EDNS0) bool {
				return it.Option() == dns.EDNS0SUBNET
			}))
	message = c.prepareExchangeMessage(message, options)
	disableCache := !isSimpleRequest || c.disableCache || options.DisableCache
	operation := &exchangeOperation{
		message:         message,
		question:        question,
		messageId:       message.Id,
		options:         options,
		responseChecker: responseChecker,
		disableCache:    disableCache,
	}
	// Record the ownership state the query STARTED in, and refuse the whole operation if it started
	// while a transition was pending.
	//
	// # Why the start state must be remembered
	//
	// A commit does not advance the DNS generation and does not change the environment pin - it only
	// settles the state. So a query issued DURING a transition, checked only at finish time, finds a
	// settled network and is accepted, even though the answer it carries was produced while the
	// transports were unresolved and its key names the network being left.
	//
	// # Why the cache is refused rather than waited for
	//
	// A DNS query can be issued from inside a reset callback or an interface callback. Waiting for
	// the transition to settle would block that path behind the very reset it is running inside, so
	// the operation fails fast with a transient error instead.
	operation.startedStable = c.networkTransitionStable()
	operation.hasOwnershipGuard = true
	if !operation.startedStable {
		// Returned before any cache read: the exact, NXDOMAIN and optimistic paths are all
		// downstream of here.
		return nil, nil, exchangeDone, QuerySourceBlocked, false, errNetworkTransitioning
	}
	if !disableCache {
		// The key is fixed first and the stamp is read immediately after it, BEFORE the entry is
		// selected (C2). Reading it after the selection - and in particular after the response
		// checker - let a generation advanced between selection and return relabel an answer that
		// belonged to the environment the key was built under. Keeping the pair adjacent is what
		// "the stamp travels with the key" means: a later advance cannot promote the answer, and an
		// advance during key construction (a transport hook) is still attributed to the question that
		// is actually sent afterwards.
		cacheKey := c.newCacheKey(transport, question, message, options)
		operation.cacheKey = cacheKey
		c.captureGeneration(operation)
		exchangeKey := dnsExchangeKey{dnsCacheKey: cacheKey, timeout: options.Timeout}
		// waitedForShared reports that this caller did NOT ask upstream: it waited for whoever holds
		// the exchange key, so an answer it then finds is that caller's, not its own. That is a
		// different fact from a cache entry that was already there, and a diagnosis that conflates
		// them cannot say how many queries actually left the process.
		waitedForShared := false
		for {
			cond, loaded := c.cacheLock.LoadOrStore(exchangeKey, make(chan struct{}))
			if !loaded {
				operation.releaseCond = func() {
					c.cacheLock.Delete(exchangeKey)
					close(cond)
				}
			}
			response, ttl, isStale := c.loadResponse(cacheKey)
			if response != nil && (!isStale || !options.DisableOptimisticCache) {
				operation.release()
				if isStale {
					c.backgroundRefreshDNS(transport, cacheKey, message.Copy(), options, responseChecker)
				}
				if responseChecker != nil && !responseChecker(response) {
					logRejectedResponse(c.logger, ctx, response)
					return nil, nil, exchangeDone, QuerySourceBlocked, false, ErrResponseRejectedCached
				}
				if isStale {
					logOptimisticResponse(c.logger, ctx, response)
				} else {
					logCachedResponse(c.logger, ctx, response, ttl)
				}
				// The caller's family strategy is applied on the way out, not only on the way
				// in: a hit must look the same as an exchange under the strategy that is in
				// force now, not the one that happened to populate the entry. See
				// cachedResponseForQuery.
				response = cachedResponseForQuery(question, response, options)
				response.Id = message.Id
				cacheSource := QuerySourceCache
				if isStale {
					cacheSource = QuerySourceCacheStale
				}
				return operation, response, exchangeDone, cacheSource, waitedForShared, nil
			}
			// The exact cache missed. Before any upstream work, check whether this NAME
			// is already known not to exist: RFC 2308 makes NXDOMAIN a statement about
			// the name, so one verdict answers every record type and the name costs one
			// query rather than one per type. This sits after the exact lookup so a
			// still-valid positive answer always wins.
			if negative, hit := c.loadNXDomain(cacheKey, question, message.Id); hit {
				operation.release()
				// This is a cache hit even though the entry was written for another QTYPE.
				// It must pass the same response checker as the exact cache: the checker
				// carries the caller's address-limit policy and a rule set can change while
				// the name-wide verdict is still live. A rejected hit is not an eviction;
				// a caller whose checker accepts the verdict still finds it locally.
				if responseChecker != nil && !responseChecker(negative) {
					logRejectedResponse(c.logger, ctx, negative)
					return nil, nil, exchangeDone, QuerySourceBlocked, false, ErrResponseRejectedCached
				}
				logCachedResponse(c.logger, ctx, negative, int(computeTimeToLive(negative)))
				return operation, negative, exchangeDone, QuerySourceCacheNXDomain, waitedForShared, nil
			}
			if !loaded {
				break
			}
			if !allowWait {
				operation.release()
				return operation, nil, exchangeWait, QuerySourceBlocked, false, nil
			}
			select {
			case <-cond:
				waitedForShared = true
			case <-ctx.Done():
				return nil, nil, exchangeDone, QuerySourceBlocked, false, ctx.Err()
			}
			err = ctx.Err()
			if err != nil {
				return nil, nil, exchangeDone, QuerySourceBlocked, false, err
			}
			cacheKey = c.newCacheKey(transport, question, message, options)
			operation.cacheKey = cacheKey
			c.captureGeneration(operation)
			exchangeKey = dnsExchangeKey{dnsCacheKey: cacheKey, timeout: options.Timeout}
		}
	} else {
		// Caching is off, but the question is still asked on SOME environment. Record it so the
		// answer can be attributed; the generation guard, which exists to protect storage, stays off
		// exactly as before.
		c.captureSource(operation)
	}

	contextTransport, transportTagLoaded := adapter.DNSTransportTagFromContext(ctx)
	if transportTagLoaded && transport.Tag() == contextTransport {
		operation.release()
		return nil, nil, exchangeDone, QuerySourceBlocked, false, E.New("DNS query loopback in transport[", contextTransport, "]")
	}
	operation.ctx = adapter.ContextWithDNSTransportTag(interrupt.ContextWithIsExternalConnection(ctx, false), transport.Tag())
	if !disableCache && responseChecker != nil && c.rdrc != nil {
		// The namespace comes from THIS operation's captured environment, not from a fresh read of
		// the current one: an operation that started on A must consult A's namespace even if the
		// manager has since moved to B.
		rejected := c.rdrc.LoadRDRC(rdrcNamespace(transport.Tag(), operation.cacheKey.environment),
			question.Name, question.Qtype)
		if rejected {
			operation.release()
			return nil, nil, exchangeDone, QuerySourceBlocked, false, ErrResponseRejectedCached
		}
	}
	return operation, nil, exchangeReady, QuerySourceUpstream, false, nil
}

func (c *Client) finishExchange(transport adapter.DNSTransport, operation *exchangeOperation, response *dns.Msg) (*dns.Msg, error) {
	ctx := operation.ctx
	question := operation.question
	disableCache := operation.disableCache || (response.Rcode != dns.RcodeSuccess && response.Rcode != dns.RcodeNameError)
	if operation.responseChecker != nil {
		var rejected bool
		if response.Rcode != dns.RcodeSuccess && response.Rcode != dns.RcodeNameError {
			rejected = true
		} else {
			rejected = !operation.responseChecker(response)
		}
		if rejected {
			// An RDRC verdict is a claim about how this network answers this name, so it may only be
			// recorded while the network the query was measured on still holds. The rejection path
			// runs before the delivery and mutation gates below, which is how a stale response used to
			// persist a verdict for the network that replaced it.
			if !disableCache && c.rdrc != nil && c.stateMutationAllowed(operation) {
				// The verdict is written to the namespace of the network it was OBSERVED on. Even if
				// this write lands after a transition has committed, it can only ever be read back by
				// a lookup that belongs to that same network.
				c.rdrc.SaveRDRCAsync(rdrcNamespace(transport.Tag(), operation.cacheKey.environment),
					question.Name, question.Qtype, c.logger)
			}
			logRejectedResponse(c.logger, ctx, response)
			return response, ErrResponseRejected
		}
	}
	// Ownership decides whether this response may be DELIVERED, not only whether it may be stored.
	//
	// The check below previously gated only the cache write, and the function ended with
	// `return response, nil` regardless. So a response produced while the network was unsettled - or
	// produced on a network the operation no longer belongs to - was still handed to the caller as a
	// normal success. The caller has no way to tell: the response is well-formed, its rcode is
	// SUCCESS, and the only thing wrong with it is which network it describes.
	//
	// Two conditions, and both are needed:
	//
	//	startedStable   the query was issued in a settled state, so it can be a stable-network result
	//	stillOwned      the generation, the pin and the settled state all still describe that network
	//
	// A query that began DURING a transition fails the first even if the transition later committed,
	// which is what stops a commit from laundering it. DisableCache is deliberately not consulted:
	// whether a response may be cached and whether it may be trusted are different questions.
	if !c.responseDeliverable(operation) {
		logRejectedResponse(c.logger, ctx, response)
		return nil, errNetworkTransitioning
	}
	// Captured BEFORE applyResponseOptions, which normalises every record TTL to rewrite_ttl.
	// The widening gate must see what the zone asked for, not what the operator rewrote it to;
	// see storeNXDomain. Zero when this is not an NXDOMAIN or it carried no usable SOA.
	authoritativeNegativeTTL := authoritativeNegativeTTLFor(response)
	timeToLive := applyResponseOptions(question, response, operation.options)
	// Storing an exact entry or an NXDOMAIN verdict is a state mutation, so it takes the stricter
	// predicate: a dated answer may be delivered, but it may not be recorded as describing the
	// network that is current now.
	if !disableCache {
		c.commitCacheState(transport, operation, response, timeToLive, authoritativeNegativeTTL)
	}
	// The answer leaves this client filtered for THIS caller's family strategy. It is done after the
	// commit on purpose: the stored entry stays the neutral answer, so a later query under a
	// different strategy is filtered for itself rather than inheriting this caller's policy.
	response = cachedResponseForQuery(question, response, operation.options)
	response.Id = operation.messageId
	requestEDNSOpt := operation.message.IsEdns0()
	responseEDNSOpt := response.IsEdns0()
	if responseEDNSOpt != nil && (requestEDNSOpt == nil || requestEDNSOpt.Version() < responseEDNSOpt.Version()) {
		response.Extra = common.Filter(response.Extra, func(it dns.RR) bool {
			return it.Header().Rrtype != dns.TypeOPT
		})
		if requestEDNSOpt != nil {
			response.SetEdns0(responseEDNSOpt.UDPSize(), responseEDNSOpt.Do())
		}
	}
	logExchangedResponse(c.logger, ctx, response, timeToLive)
	return response, nil
}

// commitCacheState records a completed exchange, with the policy check and the write made one step.
//
// # The ordering this establishes
//
// Without a guard the two are separate statements, and the invalidation can run to completion between
// them:
//
//	passes the epoch check for E                 <- the check
//	ClearCache() runs: E -> E+1, cache purged    <- the gap
//	writes the E answer into the E+1 cache       <- the write
//
// The next query under E+1 then reads an answer produced by the policy the user left, which is exactly
// what the epoch exists to prevent. Re-checking the epoch immediately before the write does not close
// it: the re-check and the write are still two steps away from each other.
//
// With a guard, the check and the write both run inside StoreUnderPolicy, which ClearCache takes
// exclusively for the whole of "advance the epoch and purge". So the commit is either entirely before
// the invalidation - and what it wrote is purged - or entirely after it, in which case its epoch check
// (re-read INSIDE the guard) fails and it writes nothing. There is no third ordering.
//
// # What the guard deliberately does not do
//
// It does not wait for in-flight queries, cancel them, or make ClearCache a barrier they must pass. A
// lock a query path takes must never be one a purge waits on: the commit takes the guard only for the
// duration of a cache insert, and a query that never commits - a cache hit, an error, a disabled cache -
// never takes it at all.
func (c *Client) commitCacheState(transport adapter.DNSTransport, operation *exchangeOperation, response *dns.Msg, timeToLive uint32, authoritativeNegativeTTL uint32) {
	commit := func() {
		if !c.stateMutationAllowed(operation) {
			return
		}
		// The test seam sits at the last point at which a commit is still reversible: the epoch and
		// every other guard have been evaluated, and nothing has been written. A seam any earlier would
		// test the guards rather than the atomicity of the commit. See
		// ClientOptions.TestStorePreCommitHook.
		if c.storePreCommitHook != nil {
			c.storePreCommitHook()
		}
		cacheKey, storable := c.finishCacheKey(transport, operation.cacheKey)
		if !storable {
			return
		}
		c.storeCache(cacheKey, response, timeToLive)
		// A validated NXDOMAIN is a statement about the NAME, so record it once
		// and let every other record type for that name reuse it. Reaching here
		// means the response already passed the checker above, the exchange
		// succeeded, and caching is enabled.
		//
		// storeNXDomain re-checks the conditions that make widening safe:
		// RcodeNameError, the authoritative SOA TTL captured before the rewrite, and a
		// single question. NODATA and the error rcodes never reach it, because
		// disableCache already excludes them above.
		if response.Rcode == dns.RcodeNameError {
			c.storeNXDomain(cacheKey, response, timeToLive, authoritativeNegativeTTL)
		}
	}
	if c.policyStoreGuard == nil {
		// No policy concept on this client: the check-then-write behaviour is unchanged.
		commit()
		return
	}
	c.policyStoreGuard.StoreUnderPolicy(commit)
}

func (c *Client) Exchange(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) (*dns.Msg, error) {
	response, _, _, err := c.exchangeWithSource(ctx, transport, message, options, responseChecker)
	return response, err
}

// exchangeWithSource is Exchange plus the DNS environment generation the operation captured when it
// issued the question.
//
// The generation is the operation's own `captureGeneration` value - the same value the cache
// mutation and the delivery checks use. Reporting it is what lets the streaming router publish a
// source stamp that belongs to the answer rather than to a read taken around the call: a generation
// advanced after this capture belongs to the NEXT environment, and the late answer must keep the
// stamp of the one it was asked on.
func (c *Client) exchangeWithSource(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) (*dns.Msg, uint64, bool, error) {
	started := time.Now()
	if options.Timeout == 0 {
		options.Timeout = c.timeout
	}
	ctx, cancel := context.WithTimeout(ctx, options.Timeout)
	defer cancel()
	ctx, dialPath := c.openDialPath(ctx)
	operation, earlyResponse, status, source, shared, err := c.beginExchange(ctx, transport, message, options, responseChecker, true)
	if status != exchangeReady {
		c.emitQueryEvent(started, transport, message, source, shared, earlyResponse, err, dialPath)
		// An early response is still produced by THIS operation when one exists: a cache hit or a
		// cached NXDOMAIN found under the operation's key, which was built from the environment the
		// operation captured. Reporting that generation keeps a shared waiter's hit stamped like a
		// direct hit instead of degrading it to unknown; a response synthesized before any operation
		// had an environment (a blocked transition, a malformed question) still reports unknown.
		if operation != nil && operation.hasSource {
			return earlyResponse, operation.sourceGeneration, true, err
		}
		return earlyResponse, 0, false, err
	}
	defer operation.release()
	response, exchangeErr := c.exchangeToTransport(operation.ctx, transport, operation.message)
	if exchangeErr != nil {
		c.emitQueryEvent(started, transport, message, source, false, nil, exchangeErr, dialPath)
		return nil, operation.sourceGeneration, operation.hasSource, exchangeErr
	}
	response, exchangeErr = c.finishExchange(transport, operation, response)
	c.emitQueryEvent(started, transport, message, source, shared, response, exchangeErr, dialPath)
	return response, operation.sourceGeneration, operation.hasSource, exchangeErr
}

func (c *Client) ExchangeAsync(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool, callback func(response *dns.Msg, err error)) {
	started := time.Now()
	if options.Timeout == 0 {
		options.Timeout = c.timeout
	}
	ctx, cancel := context.WithTimeout(ctx, options.Timeout)
	ctx, dialPath := c.openDialPath(ctx)
	operation, earlyResponse, status, source, shared, err := c.beginExchange(ctx, transport, message, options, responseChecker, false)
	switch status {
	case exchangeDone:
		cancel()
		c.emitQueryEvent(started, transport, message, source, shared, earlyResponse, err, dialPath)
		callback(earlyResponse, err)
		return
	case exchangeWait:
		go func() {
			response, exchangeErr := c.Exchange(ctx, transport, message, options, responseChecker)
			cancel()
			callback(response, exchangeErr)
		}()
		return
	}
	finish := func(response *dns.Msg, exchangeErr error) {
		cancel()
		if exchangeErr != nil {
			operation.release()
			c.emitQueryEvent(started, transport, message, source, false, nil, exchangeErr, dialPath)
			callback(nil, exchangeErr)
			return
		}
		finishedResponse, finishErr := c.finishExchange(transport, operation, response)
		operation.release()
		c.emitQueryEvent(started, transport, message, source, shared, finishedResponse, finishErr, dialPath)
		callback(finishedResponse, finishErr)
	}
	c.exchangeToTransportAsync(operation.ctx, transport, operation.message, finish)
}

// openDialPath installs a dial-path record for one exchange, but only while somebody is observing.
//
// # Why it is conditional
//
// The record exists for the query EVENT. A process with no subscriber builds no event, so allocating
// a recorder and a context value for it would be pure cost on the hot path - the same rule the event
// bus itself follows. `adapter.DialPathFromContext` answers nil for a context without a recorder,
// and every recording point is nil-safe, so the unobserved path pays one nil check per dial.
//
// # Why a nested exchange must SHADOW an outer record
//
// A DNS exchange can cause another one: a transport whose server address is a name resolves it
// through this same router while the outer dial is in flight. The nested exchange inherits the
// outer context, so without this branch its dials would be recorded into the OUTER exchange's
// record - and the outer event would claim a path assembled from two different connections. The
// nested call gets its own record (which is discarded, because no event is built for an unobserved
// query) so the outer record stays a fact about the outer dial. The allocation is paid only when an
// outer record actually exists, which is exactly when a subscriber does.
func (c *Client) openDialPath(ctx context.Context) (context.Context, *adapter.DialPath) {
	if c.eventBus == nil || !c.eventBus.Active() {
		if adapter.DialPathFromContext(ctx) != nil {
			return adapter.WithDialPath(ctx, adapter.NewDialPath()), nil
		}
		return ctx, nil
	}
	dialPath := adapter.NewDialPath()
	return adapter.WithDialPath(ctx, dialPath), dialPath
}

// conflictingFamilyStrategy reports whether a forced single family and another strict family
// disagree.
//
// Preferences and AsIS never conflict: a preference says which family leads, not which families may
// be asked, so both remain admissible. Only two opposite "only" decisions are a conflict, because
// there is no family left that both of them permit.
func conflictingFamilyStrategy(forced C.DomainStrategy, other C.DomainStrategy) bool {
	switch forced {
	case C.DomainStrategyIPv4Only:
		return other == C.DomainStrategyIPv6Only
	case C.DomainStrategyIPv6Only:
		return other == C.DomainStrategyIPv4Only
	default:
		return false
	}
}

// lookupItem is the family decision for one lookup call: which QTYPE to ask, which options to ask it
// with, or that the item is forbidden by a policy conflict.
type lookupItem struct {
	qType     uint16
	options   adapter.DNSQueryOptions
	forbidden bool
	complete  bool
}

// lookupItemFor resolves the family decision once, so the public Lookup and the sourced variant
// cannot drift apart.
func lookupItemFor(options adapter.DNSQueryOptions) lookupItem {
	var strategy C.DomainStrategy
	if options.LookupStrategy != C.DomainStrategyAsIS {
		strategy = options.LookupStrategy
	} else {
		strategy = options.Strategy
	}
	// A forced family and a rule's family can disagree, and the rule must not be silently discarded.
	//
	// The streaming dual-stack caller asks for one family through LookupStrategy, while the legacy
	// DNS-rule path records the operator's decision in Strategy. This used to decide the QTYPE from
	// LookupStrategy and then overwrite the Strategy handed to the exchange layer, so a rule saying
	// `ipv4_only` for the AAAA item took effect nowhere: the AAAA query was still sent upstream, and
	// the caller believed its family restriction had been honoured.
	//
	// The conflict is a configuration decision, not a transport failure. The forbidden item issues
	// nothing and returns an empty answer with no error: an empty family result is a normal shape
	// (see adapter.DNSFamilyResult, and QuietEmptyFamilyResult), and turning a rule into a lookup
	// error would report a policy as a connection failure.
	if options.LookupStrategy != C.DomainStrategyAsIS && conflictingFamilyStrategy(options.LookupStrategy, options.Strategy) {
		return lookupItem{forbidden: true, options: options}
	}
	lookupOptions := options
	if options.LookupStrategy != C.DomainStrategyAsIS {
		lookupOptions.Strategy = strategy
	}
	switch strategy {
	case C.DomainStrategyIPv4Only:
		return lookupItem{qType: dns.TypeA, options: lookupOptions}
	case C.DomainStrategyIPv6Only:
		return lookupItem{qType: dns.TypeAAAA, options: lookupOptions}
	}
	return lookupItem{complete: true, options: lookupOptions}
}

func (c *Client) Lookup(ctx context.Context, transport adapter.DNSTransport, domain string, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) ([]netip.Addr, error) {
	addresses, _, _, err := c.lookupWithSource(ctx, transport, domain, options, responseChecker)
	return addresses, err
}

// lookupWithSource is Lookup plus the DNS environment generation the answer was actually produced
// under.
//
// # Why the source has to come from the producing operation
//
// A caller that wants to order a candidate against the current environment needs the generation the
// ANSWER belongs to, not a value read around the call. Reading it in the caller races the very thing
// it is trying to observe: the transport's own hooks (Type, Tag) run between a caller-side read and
// the exchange, and a generation advanced there made the answer's stamp older than its source - the
// candidate was then demoted as if it had come from the environment the flow had left.
//
// So the client reports what its operation captured at issue: exchangeOperation.generation, or, for
// a cache hit, the generation the hit is served under (the cache key includes the environment, so a
// hit is only ever served for the environment it is delivered in).
//
// Unknown is a first-class answer. A client without a generation callback, a complete lookup that
// combines two families, and a locally synthesized answer all report unknown, and the consumer must
// treat unknown as current - the same fail-open polarity the candidate policy documents.
func (c *Client) lookupWithSource(ctx context.Context, transport adapter.DNSTransport, domain string, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) ([]netip.Addr, uint64, bool, error) {
	domain = FqdnToDomain(domain)
	dnsName := dns.Fqdn(domain)
	item := lookupItemFor(options)
	switch {
	case item.forbidden:
		return nil, 0, false, nil
	case item.complete:
		// A complete lookup is ONE claim about a name assembled from two exchanges. There is no
		// single producing operation to name, so the source is unknown rather than fabricated.
		addresses, err := c.lookupComplete(ctx, transport, dnsName, item.options, responseChecker)
		return addresses, 0, false, err
	default:
		return c.lookupToExchangeWithSource(ctx, transport, dnsName, item.qType, item.options, responseChecker)
	}
}

// lookupComplete is the COMPLETE-lookup contract, and this is deliberate.
//
// Both families are exchanged concurrently but it waits for BOTH. Callers use it for routing, rule
// matching, the candidate list published on metadata, and diagnostics, and every one of them
// expects the whole address set. Returning as soon as one family answered would hand routing a
// half-populated candidate list, which is a correctness change disguised as a latency improvement.
//
// A family that answers slowly therefore delays the result. That is the intended trade-off here, and
// it is why latency-sensitive connection setup does NOT go through this function: a caller that
// wants to start connecting before both families have answered needs a different entry point, not a
// partial answer from this one.
//
// Concretely: a resolver answering A in 10ms and AAAA in 3s makes this take about 3s. That is
// correct for routing. It would be wrong to shorten it by dropping the second family, because
// DestinationAddresses and the rule matcher would then see only half the addresses the resolver
// returned.
func (c *Client) lookupComplete(ctx context.Context, transport adapter.DNSTransport, dnsName string, lookupOptions adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) ([]netip.Addr, error) {
	// The epoch this lookup belongs to, captured BEFORE either family is dispatched.
	//
	// # Why a complete lookup needs its own epoch
	//
	// collectFamiliesComplete runs A and AAAA as two independent exchanges, and each of those
	// captures the generation when its own request is issued. A reset landing between them therefore
	// splits them: the A half is answered on the network that has been left and the AAAA half on the
	// one that is current. Both are individually well-formed, and the caller receives ONE address
	// set that was never simultaneously true on any network - with nothing in the result
	// distinguishing the halves.
	//
	// Unlike the streaming API, where each family is its own published observation and a superseded
	// one simply loses a connection race, a complete lookup is a single claim about a name. The two
	// halves have to belong to the same epoch for that claim to mean anything.
	//
	// Refusing is the minimal behaviour change: the caller's answer was never valid, so it is
	// reported as an error rather than silently returned half-stale. The per-exchange generation
	// guard still does its own job - nothing from a superseded family is cached either way.
	var lookupEpoch uint64
	var lookupHasEpoch bool
	if c.networkGeneration != nil {
		lookupEpoch = c.networkGeneration()
		lookupHasEpoch = true
	}

	response4, response6, err := c.collectFamiliesComplete(
		ctx,
		transport,
		dnsName,
		lookupOptions,
		responseChecker,
	)
	if err != nil {
		return nil, err
	}

	// Refuse a set assembled across an epoch change.
	//
	// Checked after the family exchanges and before the result is assembled, so a split lookup can
	// never be observed as a complete answer.
	if lookupHasEpoch && c.networkGeneration() != lookupEpoch {
		return nil, E.New("network changed while resolving ", dnsName,
			"; the address families belong to different networks")
	}

	return sortAddresses(response4, response6, lookupOptions.Strategy), nil
}

// collectFamiliesComplete runs both family exchanges and waits for BOTH.
//
// This is the previous task.Group behaviour, kept because Lookup's contract depends on it:
// callers need the complete set, not the fastest answer.
func (c *Client) collectFamiliesComplete(
	ctx context.Context,
	transport adapter.DNSTransport,
	dnsName string,
	options adapter.DNSQueryOptions,
	responseChecker func(response *dns.Msg) bool,
) ([]netip.Addr, []netip.Addr, error) {
	var (
		response4 []netip.Addr
		response6 []netip.Addr
		err4      error
		err6      error
		access    sync.Mutex
		waitGroup sync.WaitGroup
	)

	exchange := func(qType uint16, ipv6 bool) {
		defer waitGroup.Done()
		// The complete lookup assembles two families and reports the combined set, so the per-family
		// source is discarded here on purpose; lookupWithSource reports unknown for the combination.
		addresses, _, _, err := c.lookupToExchangeWithSource(ctx, transport, dnsName, qType, options, responseChecker)
		access.Lock()
		if ipv6 {
			response6 = addresses
			err6 = err
		} else {
			response4 = addresses
			err4 = err
		}
		access.Unlock()
	}

	waitGroup.Add(2)
	go exchange(dns.TypeA, false)
	go exchange(dns.TypeAAAA, true)
	waitGroup.Wait()

	access.Lock()
	defer access.Unlock()
	if len(response4) == 0 && len(response6) == 0 {
		if err := E.Errors(err4, err6); err != nil {
			return nil, nil, err
		}
		return nil, nil, E.New("no address for ", dnsName)
	}

	// At least one family answered. Before returning it, honour the caller's own lifecycle.
	//
	// Lookup's contract is the COMPLETE set - that is why it waits for both families rather than
	// taking the fastest answer. If the caller cancelled or its deadline expired while the other
	// family was still outstanding, returning the partial result with a nil error reports a
	// completed operation that the caller had already withdrawn. The caller is then entitled to
	// treat the partial set as the whole answer.
	//
	// This is deliberately narrower than "any family error fails the lookup". An upstream family
	// failure with a live context is NOT a cancellation: one family answering while the other
	// SERVFAILs is an ordinary partial result, and it stays usable. Only the caller withdrawing
	// the operation changes the outcome here.
	if ctxErr := ctx.Err(); ctxErr != nil {
		return nil, nil, ctxErr
	}

	return response4, response6, nil
}

// TrimExpiredCaches removes entries the read path would already refuse, and reports how many it
// took. It is the L1 memory-layer action: no connection is touched and no epoch moves.
//
// # What the exact cache may lose
//
// An optimistic deployment serves a lapsed entry inside optimisticTimeout and refreshes it in the
// background. Purging those entries would not be a correctness bug - the caller still gets a fresh
// answer - but it would trade a free cache hit for an upstream exchange, which is exactly the
// trade a memory pass must not make silently. So the exact cache is trimmed by entry state rather
// than by freelru.PurgeExpired: an entry is dropped only once it is past expireAt AND past
// expireAt+optimisticTimeout. That is the same point at which loadResponse stops serving it and
// removes it on the next read; before that point it is still a valid optimistic hit, which the
// previous "skip the exact cache entirely while optimistic" rule left in place forever (old
// environment entries never read again would stay charged and unreachable). With optimistic
// serving disabled, every lapsed entry is dead and the expiry sweep is the cheap PurgeExpired.
//
// The negative cache has no optimistic exception: loadNXDomain removes a lapsed verdict on read
// rather than serving it, so expired entries there are dead weight by construction.
//
// Those entries are the ones that cannot be served; live entries, entries stored under
// disable_expire (which carry no lifetime), and the persistent bbolt cache are deliberately left
// alone. The persistent store's own cleanup loop owns its expiry, and forcing a bbolt write here
// would turn a memory pass into disk I/O.
func (c *Client) TrimExpiredCaches() int {
	trimmed := 0
	if c.cache != nil {
		if c.optimisticTimeout <= 0 {
			before := c.cache.Len()
			c.cache.PurgeExpired()
			if after := c.cache.Len(); after < before {
				trimmed += before - after
			}
		} else {
			trimmed += c.trimDeadExactOptimistic()
		}
	}
	if c.nxdomainCache != nil {
		before := c.nxdomainCache.Len()
		c.nxdomainCache.PurgeExpired()
		if after := c.nxdomainCache.Len(); after < before {
			trimmed += before - after
		}
	}
	return trimmed
}

func (c *Client) ClearCache() {
	// One critical section for both purges and the ledger reset: a store that landed
	// between the two purges would add a charge after the reset and leave the ledger
	// describing an entry that no longer exists.
	c.cacheBudgetAccess.Lock()
	// A clear that left name-wide NXDOMAIN verdicts behind would answer subsequent
	// queries from exactly the state the caller asked to discard.
	c.clearNXDomainCache()
	if c.cache != nil {
		c.cache.Purge()
	}
	// Every purge above returns its charges through OnEvict. A non-zero remainder would
	// be an accounting defect, and carrying it forward would permanently shrink the
	// cache for the rest of the process; converge to zero and count it instead.
	c.cacheBudget.settle()
	c.cacheBudgetAccess.Unlock()
	if c.dnsCache != nil {
		err := c.dnsCache.ClearDNSCache()
		if err != nil && c.logger != nil {
			c.logger.Warn("clear DNS cache: ", err)
		}
	}
}

func sortAddresses(response4 []netip.Addr, response6 []netip.Addr, strategy C.DomainStrategy) []netip.Addr {
	if strategy == C.DomainStrategyPreferIPv6 {
		return append(response6, response4...)
	} else {
		return append(response4, response6...)
	}
}

func (c *Client) storeCache(key dnsCacheKey, message *dns.Msg, timeToLive uint32) {
	if timeToLive == 0 {
		return
	}
	if c.dnsCache != nil {
		packed, err := message.Pack()
		if err == nil {
			expireAt := time.Now().Add(time.Second * time.Duration(timeToLive))
			c.dnsCache.SaveDNSCacheAsync(key.persistentName(), key.Name, key.Qtype, packed, expireAt, c.logger)
		}
		return
	}
	if c.cache == nil {
		return
	}
	if c.disableExpire {
		c.storeCacheWithLifetime(key, message, 0)
		return
	}
	c.storeCacheWithLifetime(key, message, time.Second*time.Duration(timeToLive))
}

// storeCacheWithLifetime is the memory-cache store protocol. A zero lifetime means "no expiry"
// (the disable_expire path); a negative lifetime is used by tests to place an entry in the past
// without sleeping. The production caller computes the lifetime from the TTL or disable_expire.
func (c *Client) storeCacheWithLifetime(key dnsCacheKey, message *dns.Msg, lifetime time.Duration) {
	// Reserve the charge BEFORE the copy: a response the budget cannot admit is not
	// copied at all, and the entries already cached are left untouched rather than
	// evicted for it. The estimate is computed from the source message, which is
	// content-identical to the copy the cache stores, so the release on eviction
	// returns exactly what was reserved.
	//
	// The reserve belongs INSIDE the store protocol's critical section, not before it.
	// ClearCache purges under the same mutex and then calls settle(), which forces the
	// ledger to zero; a reservation taken between the purge and the reset would be
	// swallowed by it, and returning that charge when the entry is later evicted would
	// then be counted as an excess release - the ledger would describe less than the
	// cache actually holds for the rest of the process. An independent reviewer found
	// that window with the reserve outside the lock.
	c.cacheBudgetAccess.Lock()
	if !c.cacheBudget.Reserve(estimateDNSResponseBytes(message)) {
		c.cacheBudgetAccess.Unlock()
		return
	}
	// Remove before Add. freelru replaces the value of an existing key without calling
	// OnEvict, so an overwrite would strand the previous entry's charge and shrink the
	// usable budget for the rest of the process. Remove returns the old charge through
	// OnEvict; a concurrent reader that removes the same lapsed entry first makes this a
	// no-op, so the charge is returned exactly once either way.
	c.cache.Remove(key)
	// Register the key before the add. A concurrent reader can remove the entry the moment it
	// exists, and its OnEvict must be able to find the index entry; TrimMemoryCache waits on
	// cacheBudgetAccess (held here) so it cannot observe the index before the add completes.
	c.cacheIndex.add(key, c.cacheSequence.Add(1))
	if lifetime == 0 {
		c.cache.Add(key, message.Copy())
	} else {
		c.cache.AddWithLifetime(key, message.Copy(), lifetime)
	}
	c.cacheBudgetAccess.Unlock()
}

// lookupToExchangeWithSource is lookupToExchange plus the DNS environment generation the answer was
// produced under.
//
// The two paths name different sources, and both are real:
//
//	a cache hit      the generation the hit is served under. The cache key includes the network
//	                 environment, so a hit is only ever served for the environment it is delivered
//	                 in; the entry is not a claim about an older network.
//	a fresh exchange the operation's own capture, taken when the question was issued. This is the
//	                 only value that stays correct for an answer that arrives after the environment
//	                 moved: a late answer keeps the stamp of the environment it was asked on.
func (c *Client) lookupToExchangeWithSource(ctx context.Context, transport adapter.DNSTransport, name string, qType uint16, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) ([]netip.Addr, uint64, bool, error) {
	question := dns.Question{
		Name:   name,
		Qtype:  qType,
		Qclass: dns.ClassINET,
	}
	message := dns.Msg{
		MsgHdr: dns.MsgHdr{
			RecursionDesired: true,
		},
		Question: []dns.Question{question},
	}
	// Lookup reaches the cache BEFORE it reaches Exchange, so the ownership gate that lives in
	// beginExchange cannot cover a cache hit here. Without this, a lookup issued during a transition
	// was answered from the old network's entry - exact or optimistic-stale - with no ownership
	// question asked at all.
	//
	// The gate is applied at the public operation level rather than inside loadResponse, because
	// loadResponse is also used by internal maintenance paths whose contract differs: refusing there
	// would change behaviour those callers depend on.
	if !c.networkTransitionStable() {
		return nil, 0, false, errNetworkTransitioning
	}

	disableCache := c.disableCache || options.DisableCache
	if !disableCache {
		cachedAddresses, generation, known, err := c.questionCache(ctx, transport, &message, options, responseChecker)
		if !errors.Is(err, ErrNotCached) {
			return cachedAddresses, generation, known, err
		}
	}
	response, generation, known, err := c.exchangeWithSource(ctx, transport, &message, options, responseChecker)
	if err != nil {
		return nil, generation, known, err
	}
	if response.Rcode != dns.RcodeSuccess {
		return nil, generation, known, RcodeError(response.Rcode)
	}
	return MessageToAddresses(response), generation, known, nil
}

// currentGeneration reports the environment generation in force right now, if the client can tell.
func (c *Client) currentGeneration() (uint64, bool) {
	if c.networkGeneration == nil {
		return 0, false
	}
	return c.networkGeneration(), true
}

func (c *Client) questionCache(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) ([]netip.Addr, uint64, bool, error) {
	question := message.Question[0]
	cacheKey := c.newCacheKey(transport, question, message, options)
	// Read immediately after the key is fixed and BEFORE the entry is selected (C2). The checker
	// below can advance the environment; reading the stamp after it relabelled the old answer with
	// the new generation. Capturing here also keeps an advance during key construction (a transport
	// hook) attributed to the environment the key was actually built on.
	sourceGeneration, sourceKnown := c.currentGeneration()
	response, _, isStale := c.loadResponse(cacheKey)
	if response == nil {
		// The name-wide NXDOMAIN lookup lives in beginExchange, which is the single
		// cache entry point for both Exchange and ExchangeAsync. Doing it here as well
		// would be a second site to keep in step for no additional coverage.
		return nil, sourceGeneration, sourceKnown, ErrNotCached
	}
	// This is a second read path onto the same entries, so it owes the caller the same
	// caller-appropriate answer the Exchange path produces. See cachedResponseForQuery.
	response = cachedResponseForQuery(question, response, options)
	if isStale {
		if options.DisableOptimisticCache {
			return nil, sourceGeneration, sourceKnown, ErrNotCached
		}
		c.backgroundRefreshDNS(transport, cacheKey, c.prepareExchangeMessage(message.Copy(), options), options, responseChecker)
	}
	if responseChecker != nil && !responseChecker(response) {
		logRejectedResponse(c.logger, ctx, response)
		return nil, sourceGeneration, sourceKnown, ErrResponseRejectedCached
	}
	if isStale {
		logOptimisticResponse(c.logger, ctx, response)
	}
	if response.Rcode != dns.RcodeSuccess {
		return nil, sourceGeneration, sourceKnown, RcodeError(response.Rcode)
	}
	return MessageToAddresses(response), sourceGeneration, sourceKnown, nil
}

func (c *Client) loadResponse(key dnsCacheKey) (*dns.Msg, int, bool) {
	if c.dnsCache != nil {
		return c.loadPersistentResponse(key)
	}
	if c.cache == nil {
		return nil, 0, false
	}
	if c.disableExpire {
		response, loaded := c.cache.Get(key)
		if !loaded {
			return nil, 0, false
		}
		return response.Copy(), 0, false
	}
	response, expireAt, loaded := c.cache.GetWithLifetimeNoExpire(key)
	if !loaded {
		return nil, 0, false
	}
	timeNow := time.Now()
	if timeNow.After(expireAt) {
		if c.optimisticTimeout > 0 && timeNow.Before(expireAt.Add(c.optimisticTimeout)) {
			response = response.Copy()
			normalizeTTL(response, 1)
			return response, 0, true
		}
		c.cache.Remove(key)
		return nil, 0, false
	}
	nowTTL := max(int(expireAt.Sub(timeNow).Seconds()), 0)
	response = response.Copy()
	normalizeTTL(response, uint32(nowTTL))
	return response, nowTTL, false
}

func (c *Client) loadPersistentResponse(key dnsCacheKey) (*dns.Msg, int, bool) {
	rawMessage, expireAt, loaded := c.dnsCache.LoadDNSCache(key.persistentName(), key.Name, key.Qtype)
	if !loaded {
		return nil, 0, false
	}
	response := new(dns.Msg)
	err := response.Unpack(rawMessage)
	if err != nil {
		return nil, 0, false
	}
	if c.disableExpire {
		return response, 0, false
	}
	timeNow := time.Now()
	if timeNow.After(expireAt) {
		if c.optimisticTimeout > 0 && timeNow.Before(expireAt.Add(c.optimisticTimeout)) {
			normalizeTTL(response, 1)
			return response, 0, true
		}
		return nil, 0, false
	}
	nowTTL := max(int(expireAt.Sub(timeNow).Seconds()), 0)
	normalizeTTL(response, uint32(nowTTL))
	return response, nowTTL, false
}

// filterFamilyHints applies the family strategy's SVCB/HTTPS hint filter in place.
//
// # Why this is separate from applyResponseOptions
//
// It is the only part of that function whose result depends on the CALLER's strategy rather than on
// the exchange, and that is exactly why it has to run on read as well as on write.
//
// The cache key is (question, transport, client subnet, environment). It carries no strategy,
// because a strategy is a property of the query, not of the answer - the same AAAA record is the
// same record whoever asks. The FILTERED answer, however, is not: ipv4hint/ipv6hint are removed
// according to the strategy in force at the time. Applying that only before the store left two
// holes in one mechanism:
//
//	store under AsIS, read under ipv4_only   the hint survives the cache hit, so the strict
//	                                         strategy is bypassed for the entry's whole TTL
//	store under ipv4_only, read under AsIS   the entry is hint-less for its whole TTL even though
//	                                         hint-less was never a statement about the name
//
// The second is the milder one and the first is the one that matters: a strict family strategy must
// not be defeatable by whichever strategy happened to populate the entry first.
//
// The filter is idempotent, so running it on both paths is safe. It is deliberately NOT folded into
// a single call with the TTL normalisation: re-normalising on a cache hit would reset the entry's
// remaining lifetime to its original value, which is a different defect.
func filterFamilyHints(question dns.Question, response *dns.Msg, options adapter.DNSQueryOptions) {
	if question.Qtype != dns.TypeHTTPS {
		return
	}
	if options.Strategy != C.DomainStrategyIPv4Only && options.Strategy != C.DomainStrategyIPv6Only {
		return
	}
	for _, rr := range response.Answer {
		https, isHTTPS := rr.(*dns.HTTPS)
		if !isHTTPS {
			continue
		}
		content := https.SVCB
		content.Value = common.Filter(content.Value, func(it dns.SVCBKeyValue) bool {
			if options.Strategy == C.DomainStrategyIPv4Only {
				return it.Key() != dns.SVCB_IPV6HINT
			}
			return it.Key() != dns.SVCB_IPV4HINT
		})
		https.SVCB = content
	}
}

// cachedResponseForQuery returns the cached response as the CALLER's strategy requires it to look.
//
// # Why the read side must apply this at all
//
// The cache key is (question, transport, client subnet, environment). It carries no strategy,
// because a strategy is a property of the QUERY, not of the answer - the same AAAA record is the
// same record whoever asks. The FILTERED answer is not the same record, though: ipv4hint/ipv6hint
// are removed according to the strategy in force at the time. So the stored entry is deliberately
// the NEUTRAL answer, and the family policy is applied per caller, here.
//
// Applying it only on the way in left the policy defeatable: an entry populated under AsIS carried
// the excluded hint back to a later ipv4_only caller, which is exactly the query the policy exists
// to constrain.
//
// A response that already satisfies the caller's strategy - every response for a non-HTTPS
// question, and every HTTPS response with no family-specific hint to remove - is handed back as it
// came, because copying it would put an allocation on the hottest path in the resolver to change
// nothing.
func cachedResponseForQuery(question dns.Question, response *dns.Msg, options adapter.DNSQueryOptions) *dns.Msg {
	if !strategyRemovesFamilyHint(question, response, options) {
		return response
	}
	// loadResponse already hands back a copy, so filtering in place here cannot reach the stored
	// entry. The copy is made anyway only when there IS something to remove, which keeps the
	// allocation off the path that does not need it.
	filtered := response.Copy()
	filterFamilyHints(question, filtered, options)
	return filtered
}

// strategyRemovesFamilyHint reports whether the caller's strategy would remove a hint this response
// carries. It is the cheap test that keeps cachedResponseForQuery from copying every HTTPS answer.
func strategyRemovesFamilyHint(question dns.Question, response *dns.Msg, options adapter.DNSQueryOptions) bool {
	if question.Qtype != dns.TypeHTTPS {
		return false
	}
	var unwanted dns.SVCBKey
	switch options.Strategy {
	case C.DomainStrategyIPv4Only:
		unwanted = dns.SVCB_IPV6HINT
	case C.DomainStrategyIPv6Only:
		unwanted = dns.SVCB_IPV4HINT
	default:
		return false
	}
	for _, rr := range response.Answer {
		https, isHTTPS := rr.(*dns.HTTPS)
		if !isHTTPS {
			continue
		}
		for _, value := range https.SVCB.Value {
			if value.Key() == unwanted {
				return true
			}
		}
	}
	return false
}

// applyResponseOptions normalises the answer for storage and for the caller who triggered it.
//
// # Why the family hint filter is NOT here
//
// It used to be, and that made the cache a policy carrier: this function's result is what
// commitCacheState stores, so an answer narrowed for one caller's family strategy became the shared
// entry for every later caller under every other strategy. Filtering belongs to the read side, where
// the strategy in force is the one that applies; see cachedResponseForQuery.
//
// The response returned to the caller that triggered the exchange is filtered separately, by the
// same read-side helper, so both paths out of this client produce a caller-appropriate answer.
func applyResponseOptions(_ dns.Question, response *dns.Msg, options adapter.DNSQueryOptions) uint32 {
	timeToLive := computeTimeToLive(response)
	if options.RewriteTTL != nil {
		timeToLive = *options.RewriteTTL
	}
	normalizeTTL(response, timeToLive)
	return timeToLive
}

func (c *Client) backgroundRefreshDNS(transport adapter.DNSTransport, key dnsCacheKey, message *dns.Msg, options adapter.DNSQueryOptions, responseChecker func(response *dns.Msg) bool) {
	_, loaded := c.backgroundRefresh.LoadOrStore(key, struct{}{})
	if loaded {
		return
	}
	go func() {
		defer c.backgroundRefresh.Delete(key)
		timeout := options.Timeout
		if timeout == 0 {
			timeout = c.timeout
		}
		ctx := adapter.ContextWithDNSTransportTag(c.ctx, transport.Tag())
		ctx, cancel := context.WithTimeout(ctx, timeout)
		defer cancel()

		// The sleep gate, and the first thing checked because it is the cheapest refusal.
		//
		// This refresh renews an entry the caller has ALREADY been served, so it is speculative
		// work: skipping it costs freshness and nothing else. See backgroundRefreshSuppressed for
		// why the predicate is not simply Allow().NetworkProbe.
		if c.backgroundRefreshSuppressed() {
			if c.logger != nil {
				c.logger.DebugContext(ctx, "optimistic refresh skipped for ", FqdnToDomain(key.Name),
					": background work is suppressed")
			}
			return
		}

		// The refresh makes its OWN round trip, so it captures its OWN start state rather than
		// inheriting anything from the stale read that scheduled it.
		//
		// Both halves are required. The generation alone is not enough: a refresh that STARTS while a
		// transition is pending captures the transition's own epoch, and a commit advances neither the
		// generation nor the pin, so the generation comparison finds no change and the deposit is
		// allowed. Recording startedStable is what refuses it.
		//
		// Without hasOwnershipGuard the ownership predicates short-circuit to "allowed", which is
		// exactly the hole this closes: the refresh previously set only the generation guard, so
		// responseAcceptable returned true unconditionally.
		refreshOperation := &exchangeOperation{cacheKey: key, options: options}
		if c.networkGeneration != nil {
			refreshOperation.generation = c.networkGeneration()
			refreshOperation.hasGenerationGuard = true
		}
		// The policy epoch is captured here too, for the same reason and at the same moment: this
		// refresh makes its own round trip, so it belongs to the policy that is current when it starts.
		if c.policyGeneration != nil {
			refreshOperation.policyGeneration = c.policyGeneration()
			refreshOperation.hasPolicyGuard = true
		}
		refreshOperation.startedStable = c.networkTransitionStable()
		refreshOperation.hasOwnershipGuard = true
		if !refreshOperation.startedStable {
			// Issued during a transition. There is no settled network for this answer to describe, so
			// the round trip is not even made: its result could neither be delivered nor recorded.
			if c.logger != nil {
				c.logger.DebugContext(ctx, "optimistic refresh skipped for ", FqdnToDomain(key.Name),
					": network is transitioning")
			}
			return
		}

		response, err := c.exchangeToTransport(ctx, transport, message)
		if err != nil {
			if c.logger != nil {
				c.logger.DebugContext(ctx, "optimistic refresh failed for ", FqdnToDomain(key.Name), ": ", err)
			}
			return
		}
		if responseChecker != nil {
			var rejected bool
			if response.Rcode != dns.RcodeSuccess && response.Rcode != dns.RcodeNameError {
				rejected = true
			} else {
				rejected = !responseChecker(response)
			}
			if rejected {
				if c.logger != nil {
					c.logger.DebugContext(ctx, "optimistic refresh rejected for ", FqdnToDomain(key.Name))
				}
				if c.rdrc != nil && c.stateMutationAllowed(refreshOperation) {
					c.rdrc.SaveRDRCAsync(rdrcNamespace(transport.Tag(), key.environment),
						key.Name, key.Qtype, c.logger)
				}
				return
			}
		} else if response.Rcode != dns.RcodeSuccess && response.Rcode != dns.RcodeNameError {
			return
		}
		// Depositing into the cache is a STATE MUTATION, so it takes the stricter predicate: the
		// refresh may only record a result if the network it was issued on is still the network that
		// holds. A refresh that started settled and whose network moved underneath it must not seed a
		// namespace that now belongs to a different network.
		//
		// It goes through the same commit path as an ordinary exchange, so the policy check and the
		// write are one step here too. A refresh is a cache WRITE like any other, and the epoch check
		// that authorises it is worth exactly as much as the atomicity around it.
		// Same capture-before-rewrite ordering as the ordinary exchange path: the refresh
		// deposits through the same commit, so it must hand it the same authoritative value.
		authoritativeNegativeTTL := authoritativeNegativeTTLFor(response)
		timeToLive := applyResponseOptions(key.Question, response, options)
		c.commitCacheState(transport, refreshOperation, response, timeToLive, authoritativeNegativeTTL)
		logRefreshedResponse(c.logger, ctx, response, timeToLive)
	}()
}

func (c *Client) prepareExchangeMessage(message *dns.Msg, options adapter.DNSQueryOptions) *dns.Msg {
	if options.RemoveClientSubnet {
		return removeClientSubnet(message)
	}
	clientSubnet := options.ClientSubnet
	if !clientSubnet.IsValid() {
		clientSubnet = c.clientSubnet
	}
	if clientSubnet.IsValid() {
		message = SetClientSubnet(message, clientSubnet)
	}
	return message
}

func stripDNSPadding(response *dns.Msg) {
	for _, record := range response.Extra {
		opt, isOpt := record.(*dns.OPT)
		if !isOpt {
			continue
		}
		opt.Option = common.Filter(opt.Option, func(it dns.EDNS0) bool {
			return it.Option() != dns.EDNS0PADDING
		})
	}
}

func (c *Client) exchangeToTransport(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg) (*dns.Msg, error) {
	response, err := transport.Exchange(ctx, message)
	if err == nil {
		stripDNSPadding(response)
		return response, nil
	}
	if rcodeError, ok := errors.AsType[RcodeError](err); ok {
		return FixedResponseStatus(message, int(rcodeError)), nil
	}
	return nil, err
}

func (c *Client) exchangeToTransportAsync(ctx context.Context, transport adapter.DNSTransport, message *dns.Msg, callback func(response *dns.Msg, err error)) {
	transport.ExchangeAsync(ctx, message, func(response *dns.Msg, err error) {
		if err == nil {
			stripDNSPadding(response)
			callback(response, nil)
			return
		}
		if rcodeError, ok := errors.AsType[RcodeError](err); ok {
			callback(FixedResponseStatus(message, int(rcodeError)), nil)
			return
		}
		callback(nil, err)
	})
}

func MessageToAddresses(response *dns.Msg) []netip.Addr {
	return adapter.DNSResponseAddresses(response)
}

func FixedResponseStatus(message *dns.Msg, rcode int) *dns.Msg {
	return &dns.Msg{
		MsgHdr: dns.MsgHdr{
			Id:                 message.Id,
			Response:           true,
			Authoritative:      true,
			RecursionDesired:   true,
			RecursionAvailable: true,
			Rcode:              rcode,
		},
		Question: message.Question,
	}
}

func FixedResponse(id uint16, question dns.Question, addresses []netip.Addr, timeToLive uint32) *dns.Msg {
	response := dns.Msg{
		MsgHdr: dns.MsgHdr{
			Id:                 id,
			Response:           true,
			Authoritative:      true,
			RecursionDesired:   true,
			RecursionAvailable: true,
			Rcode:              dns.RcodeSuccess,
		},
		Question: []dns.Question{question},
	}
	for _, address := range addresses {
		if address.Is4() && question.Qtype == dns.TypeA {
			response.Answer = append(response.Answer, &dns.A{
				Hdr: dns.RR_Header{
					Name:   question.Name,
					Rrtype: dns.TypeA,
					Class:  dns.ClassINET,
					Ttl:    timeToLive,
				},
				A: address.AsSlice(),
			})
		} else if address.Is6() && question.Qtype == dns.TypeAAAA {
			response.Answer = append(response.Answer, &dns.AAAA{
				Hdr: dns.RR_Header{
					Name:   question.Name,
					Rrtype: dns.TypeAAAA,
					Class:  dns.ClassINET,
					Ttl:    timeToLive,
				},
				AAAA: address.AsSlice(),
			})
		}
	}
	return &response
}

func FixedResponseCNAME(id uint16, question dns.Question, record string, timeToLive uint32) *dns.Msg {
	response := dns.Msg{
		MsgHdr: dns.MsgHdr{
			Id:                 id,
			Response:           true,
			Authoritative:      true,
			RecursionDesired:   true,
			RecursionAvailable: true,
			Rcode:              dns.RcodeSuccess,
		},
		Question: []dns.Question{question},
		Answer: []dns.RR{
			&dns.CNAME{
				Hdr: dns.RR_Header{
					Name:   question.Name,
					Rrtype: dns.TypeCNAME,
					Class:  dns.ClassINET,
					Ttl:    timeToLive,
				},
				Target: record,
			},
		},
	}
	return &response
}

func FixedResponseTXT(id uint16, question dns.Question, records []string, timeToLive uint32) *dns.Msg {
	response := dns.Msg{
		MsgHdr: dns.MsgHdr{
			Id:                 id,
			Response:           true,
			Authoritative:      true,
			RecursionDesired:   true,
			RecursionAvailable: true,
			Rcode:              dns.RcodeSuccess,
		},
		Question: []dns.Question{question},
		Answer: []dns.RR{
			&dns.TXT{
				Hdr: dns.RR_Header{
					Name:   question.Name,
					Rrtype: dns.TypeTXT,
					Class:  dns.ClassINET,
					Ttl:    timeToLive,
				},
				Txt: records,
			},
		},
	}
	return &response
}

func FixedResponseMX(id uint16, question dns.Question, records []*net.MX, timeToLive uint32) *dns.Msg {
	response := dns.Msg{
		MsgHdr: dns.MsgHdr{
			Id:                 id,
			Response:           true,
			Authoritative:      true,
			RecursionDesired:   true,
			RecursionAvailable: true,
			Rcode:              dns.RcodeSuccess,
		},
		Question: []dns.Question{question},
	}
	for _, record := range records {
		response.Answer = append(response.Answer, &dns.MX{
			Hdr: dns.RR_Header{
				Name:   question.Name,
				Rrtype: dns.TypeMX,
				Class:  dns.ClassINET,
				Ttl:    timeToLive,
			},
			Preference: record.Pref,
			Mx:         record.Host,
		})
	}
	return &response
}

// PreviewCacheFacts reports what the exact DNS cache holds for one question and transport, without
// storing, removing, refreshing or normalising anything it reads.
//
// # Why this lives on the client
//
// The cache key is (question, transport, client subnet, network environment), and the client is the
// only object that can build it: the environment fingerprint is pinned per transport here, so a
// preview that rebuilt the key itself would disagree with the exchange it explains exactly when the
// network moved. The read is the same lookup `loadResponse` performs, minus every side effect except
// the cache's own recency bookkeeping (an entry the diagnostic asked about counts as used; that cannot
// change hit/miss or the stored message).
//
// # What "age" is, and what it is not
//
// The entry is stored with the lifetime the answer's TTL bought, and the stored message still carries
// those original TTLs (storeCache copies before any normalisation), so age = original - remaining is
// the age of THIS entry rather than of some earlier observation of it. A caller that wants "when did
// this question last get answered", including after the entry expired, reads the history - that is
// what PreviewResult.CacheLastSource is.
func (c *Client) PreviewCacheFacts(transport adapter.DNSTransport, question dns.Question, options adapter.DNSQueryOptions) (hit bool, age time.Duration, ttl time.Duration, observed bool) {
	if c == nil || transport == nil {
		// No client means no cache to ask. Reported as NOT MEASURED, never as a miss.
		return false, 0, 0, false
	}
	if c.disableCache || options.DisableCache {
		// Measured, and the answer is that an exchange would never be served from a cache.
		return false, 0, 0, true
	}
	message := new(dns.Msg)
	message.Question = []dns.Question{question}
	key := c.newCacheKey(transport, question, message, options)
	now := time.Now()
	if c.dnsCache != nil {
		rawMessage, expireAt, loaded := c.dnsCache.LoadDNSCache(key.persistentName(), key.Name, key.Qtype)
		if !loaded {
			return false, 0, 0, true
		}
		if !c.disableExpire && !now.Before(expireAt) {
			return false, 0, 0, true
		}
		stored := new(dns.Msg)
		if err := stored.Unpack(rawMessage); err != nil {
			// A record the cache cannot decode is not a hit, and it is not a miss either: the
			// preview reports it the way the exchange would experience it, which is a miss.
			return false, 0, 0, true
		}
		hit, age, ttl = cacheEntryFacts(stored, expireAt, now, c.disableExpire)
		return hit, age, ttl, true
	}
	if c.cache == nil {
		return false, 0, 0, true
	}
	stored, expireAt, loaded := c.cache.GetWithLifetimeNoExpire(key)
	if !loaded {
		return false, 0, 0, true
	}
	if !c.disableExpire && !now.Before(expireAt) {
		return false, 0, 0, true
	}
	hit, age, ttl = cacheEntryFacts(stored, expireAt, now, c.disableExpire)
	return hit, age, ttl, true
}

// cacheEntryFacts turns one loaded entry into (hit, age, ttl). It is separate so the in-memory and the
// persistent backends report the same numbers from the same rule.
func cacheEntryFacts(stored *dns.Msg, expireAt time.Time, now time.Time, disableExpire bool) (hit bool, age time.Duration, ttl time.Duration) {
	original := time.Duration(computeTimeToLive(stored)) * time.Second
	if disableExpire {
		// The entry does not count down, so its remaining lifetime is its whole lifetime and it has
		// not aged. Reporting ttl=0 here would say "about to expire" about an entry that never does.
		return true, 0, original
	}
	remaining := expireAt.Sub(now)
	if remaining < 0 {
		remaining = 0
	}
	entryAge := original - remaining
	if entryAge < 0 {
		// The TTL was rewritten upward after the store (a cached answer served with a longer
		// lifetime than it was stored with). Age is unknown rather than negative.
		entryAge = 0
	}
	return true, entryAge, remaining
}
