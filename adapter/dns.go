package adapter

import (
	"context"
	"net/netip"
	"time"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/logger"

	"github.com/miekg/dns"
)

// DNSFamilyResult is one address family's outcome from a dual-stack lookup.
type DNSFamilyResult struct {
	// IPv6 reports which family this result is for.
	IPv6 bool
	// Addresses are the usable addresses for this family, empty when none were returned.
	Addresses []netip.Addr
	// Err is the lookup error, if any. A nil error with no addresses means the family
	// answered with nothing usable, which is not a failure of the other family.
	Err error
	// EffectiveStrategy is the strategy the resolver actually applied, after its own defaults
	// have been taken into account. Both families of one lookup report the same value.
	//
	// # Why the caller cannot derive this itself
	//
	// A connection-layer caller sees only DNSQueryOptions, whose Strategy is frequently AsIS.
	// AsIS is not a preference - it means "use the resolver's default", and that default is
	// owned by the DNS router (defaultDomainStrategy). A caller that read Strategy directly
	// would therefore treat AsIS as "not PreferIPv6" and rank IPv4 first even when the resolver
	// is configured to prefer IPv6, giving the opposite of the configured behaviour.
	//
	// The resolver is the only component that knows the effective value, so it reports it. The
	// caller must not guess, and must not reach into DNS options to reconstruct it.
	//
	// AsIS is still reported as AsIS when nothing overrides it: the caller then keeps the
	// existing project behaviour rather than inventing a third interpretation.
	EffectiveStrategy C.DomainStrategy
	// SourceGeneration is the DNS environment generation this answer was requested under, and
	// HasSourceGeneration reports whether the producer could tell.
	//
	// # Why the connection layer needs it
	//
	// An answer may legitimately be delivered after the DNS environment changed - that delivery
	// contract is deliberate and test-pinned, because the answer was true when it was asked. What
	// must not happen is an address resolved for the OLD environment being dialled as if it
	// belonged to the new one: a split-horizon name whose A record moved from a LAN address to a
	// tunnel address would send the new socket to the address the previous environment selected.
	//
	// The generation is read by the producer at ISSUE time, which is the same instant the DNS
	// client stamps the exchange with. A cache hit is stamped with the generation it is served
	// under, which is correct: the hit is answered from the current key namespace.
	//
	// Zero with HasSourceGeneration false means "unknown", and unknown must be ALLOWED. Every
	// third-party implementation of the optional streaming interface predates this field, and a
	// conservative unknown-as-stale rule would turn every one of them into a flow that cannot
	// dial.
	SourceGeneration    uint64
	HasSourceGeneration bool
}

// DNSDualStackRouter is an OPTIONAL capability for resolving both families incrementally.
//
// # Why optional
//
// The connection path needs each family's addresses as they arrive, so a late family can join
// a race already in progress. The complete-lookup contract Lookup provides cannot express
// that. Adding the method to DNSRouter itself would force every implementation and every mock
// to provide it, so it is a separate interface that callers type-assert for and fall back from.
//
// # What an implementation must NOT do
//
// It must not issue its own queries. Every exchange has to pass through the same rule
// evaluation, transport selection, response checking, caching, singleflight, ECS handling and
// negative caching as Lookup. A second query path that bypasses any of that is worse than a
// slower one, because it silently changes what policy applies.
type DNSDualStackRouter interface {
	// LookupFamilies resolves both families concurrently and calls publish once per family,
	// as each completes. The two calls run from the families' own goroutines and may overlap,
	// so publish must synchronize any state it reads or writes.
	//
	// It returns an error only when neither family could be resolved at all. A family that
	// fails while the other succeeds is reported through its own DNSFamilyResult.
	LookupFamilies(ctx context.Context, domain string, options DNSQueryOptions, publish func(DNSFamilyResult)) error
}

type DNSRouter interface {
	Lifecycle
	Exchange(ctx context.Context, message *dns.Msg, options DNSQueryOptions) (*dns.Msg, error)
	ExchangeAsync(ctx context.Context, message *dns.Msg, options DNSQueryOptions, callback func(response *dns.Msg, err error))
	Lookup(ctx context.Context, domain string, options DNSQueryOptions) ([]netip.Addr, error)
	ClearCache()
	LookupReverseMapping(ip netip.Addr) (string, bool)
	ResetNetwork()
}

// DNSStrategyResolver is implemented by DNS routers that can report the strategy they will
// actually apply for a set of query options.
//
// AsIS means "use the router's default", so a caller that needs to plan with the same policy the
// lookup will use must ask. This is a separate, optional interface rather than a method on
// DNSRouter so existing implementations keep compiling.
type DNSStrategyResolver interface {
	ResolveStrategy(options DNSQueryOptions) C.DomainStrategy
}

// DNSGenerationReporter is implemented by DNS routers that can report the DNS environment generation
// they are currently serving.
//
// # Why optional, and why it is separate from the answer's own stamp
//
// An answer says which environment it was asked under (DNSFamilyResult.SourceGeneration). The
// consumer that races it also needs "now", to tell a current answer from one that outlived its
// environment. A router that cannot answer leaves the comparison unavailable, which degrades to the
// previous behaviour - the candidate is dialled - rather than to a guess.
//
// It is a separate interface rather than a DNSRouter method for the same reason DNSStrategyResolver
// is: adding to DNSRouter would force every implementation and every mock to provide it.
type DNSGenerationReporter interface {
	DNSGeneration() uint64
}

// DNSPolicyGenerationReporter is implemented by DNS routers that expose the
// routing-policy epoch carried by the DNS caches. ClearCache advances it (for
// example on a clash_mode switch or an explicit flush), distinct from the
// network-environment generation above. Consumers that memoise a decision
// derived from resolved addresses use it to drop that decision eagerly.
type DNSPolicyGenerationReporter interface {
	DNSPolicyGeneration() uint64
}

type DNSClient interface {
	Start()
	Exchange(ctx context.Context, transport DNSTransport, message *dns.Msg, options DNSQueryOptions, responseChecker func(response *dns.Msg) bool) (*dns.Msg, error)
	ExchangeAsync(ctx context.Context, transport DNSTransport, message *dns.Msg, options DNSQueryOptions, responseChecker func(response *dns.Msg) bool, callback func(response *dns.Msg, err error))
	Lookup(ctx context.Context, transport DNSTransport, domain string, options DNSQueryOptions, responseChecker func(response *dns.Msg) bool) ([]netip.Addr, error)
	ClearCache()
}

type DNSQueryOptions struct {
	Transport              DNSTransport
	Strategy               C.DomainStrategy
	LookupStrategy         C.DomainStrategy
	DisableCache           bool
	DisableOptimisticCache bool
	RewriteTTL             *uint32
	Timeout                time.Duration
	ClientSubnet           netip.Prefix
	RemoveClientSubnet     bool
	// QuietEmptyFamilyResult marks a lookup that asks for ONE family on behalf of a caller which
	// will combine the answer with the other family's.
	//
	// "This name has no records of this family" is then the normal answer, not a fault: the
	// dual-stack probe in LookupFamilies asks A and AAAA separately, and a name published only as
	// A or only as AAAA leaves one of them empty on every connection. Without this flag the router
	// logged `lookup failed for <domain>` at ERROR for that family each time, which is the same
	// cost the local-verdict marker removed for blocked names: log I/O on the dial path, and an
	// ERROR line that trains an operator to ignore ERROR lines. The per-family error is still
	// returned to the caller and still published per family; only its log level changes.
	QuietEmptyFamilyResult bool
}

type RDRCStore interface {
	LoadRDRC(transportName string, qName string, qType uint16) (rejected bool)
	SaveRDRC(transportName string, qName string, qType uint16) error
	SaveRDRCAsync(transportName string, qName string, qType uint16, logger logger.Logger)
}

type DNSCacheStore interface {
	LoadDNSCache(transportName string, qName string, qType uint16) (rawMessage []byte, expireAt time.Time, loaded bool)
	SaveDNSCache(transportName string, qName string, qType uint16, rawMessage []byte, expireAt time.Time) error
	SaveDNSCacheAsync(transportName string, qName string, qType uint16, rawMessage []byte, expireAt time.Time, logger logger.Logger)
	ClearDNSCache() error
}

type DNSTransport interface {
	Lifecycle
	Type() string
	Tag() string
	Dependencies() []string
	// Reset closes the transport's existing connections so later requests use fresh connections.
	// Exchanges that are currently using those connections may fail.
	Reset()
	Exchange(ctx context.Context, message *dns.Msg) (*dns.Msg, error)
	ExchangeAsync(ctx context.Context, message *dns.Msg, callback func(response *dns.Msg, err error))
}

type DNSTransportWithPreferredDomain interface {
	DNSTransport
	PreferredDomain(domain string) bool
}

type DNSTransportWithConfiguration interface {
	DNSTransport
	ServerAddresses() []netip.Addr
	SearchDomains() []string
}

type DNSTransportWithEnvironment interface {
	DNSTransport
	Environment() []string
}

type DNSTransportRegistry interface {
	option.DNSTransportOptionsRegistry
	CreateDNSTransport(ctx context.Context, logger log.ContextLogger, tag string, transportType string, options any) (DNSTransport, error)
}

type DNSTransportManager interface {
	Lifecycle
	Transports() []DNSTransport
	Transport(tag string) (DNSTransport, bool)
	Default() DNSTransport
	FakeIP() FakeIPTransport
	Create(ctx context.Context, logger log.ContextLogger, tag string, outboundType string, options any) error
}
