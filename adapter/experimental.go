package adapter

import (
	"bytes"
	"context"
	"encoding/binary"
	"io"
	"net"
	"time"

	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/common/varbin"
)

type URLTestHistory struct {
	Time  time.Time `json:"time"`
	Delay uint16    `json:"delay"`
}

type V2RayServer interface {
	LifecycleService
	StatsService() ConnectionTracker
}

type CacheFile interface {
	LifecycleService

	CacheID() string

	StoreFakeIP() bool
	FakeIPStorage

	StoreRDRC() bool
	RDRCStore

	StoreDNS() bool
	DNSCacheStore

	SetDisableExpire(disableExpire bool)
	SetOptimisticTimeout(timeout time.Duration)
	Flush()

	LoadMode() string
	StoreMode(mode string) error
	LoadSelected(group string) string
	StoreSelected(group string, selected string) error
	LoadGroupExpand(group string) (isExpand bool, loaded bool)
	StoreGroupExpand(group string, expand bool) error
	LoadRuleSet(tag string) *SavedBinary
	SaveRuleSet(tag string, set *SavedBinary) error
	LoadSubscription(tag string) *SavedBinary
	SaveSubscription(tag string, subscription *SavedBinary) error
}

type SavedBinary struct {
	Content     []byte
	LastUpdated time.Time
	LastEtag    string
	URLHash     []byte
}

// PolicyStoreGuard makes a policy-guarded state commit one step.
//
// # The window it closes
//
// A DNS answer that was in flight across a routing-policy change may be DELIVERED to the caller that
// asked for it, but it may not be RECORDED: it was produced by the server the policy moved away from.
// Checking an epoch before the write is not enough to enforce that, because the check and the write are
// two steps:
//
//	old exchange captures policy epoch E
//	old response returns and passes the E check          <- guard says yes
//	                                                      <- ClearCache runs to completion: E+1, purge
//	old response stores its answer                        <- E's answer is now live under E+1
//
// The next query under the new policy reads that entry and is served an answer about the policy the
// user left. Re-checking E immediately before the write does not close it either - the re-check and the
// write are still two steps, and the purge can land between them.
//
// # What this interface requires
//
// StoreUnderPolicy must run the epoch check AND the state mutation as one step with respect to whatever
// advances the epoch: every invalidation of that state must be serialised against it, so that the store
// either happens entirely before an invalidation - and is then removed by it - or entirely after it, in
// which case its own epoch check fails and it writes nothing. There is no third ordering.
//
// The implementer is a reader/writer lock held for the duration of the commit and taken exclusively by
// the invalidation. It is deliberately NOT a lock the query path takes: it must not create a barrier
// between a DNS exchange and the cache clear that would make the clear wait for in-flight queries.
type PolicyStoreGuard interface {
	// PolicyStoreEpoch reports the current policy epoch.
	PolicyStoreEpoch() uint64
	// StoreUnderPolicy runs commit while the epoch cannot advance and no invalidation can interleave.
	// commit must read the epoch itself, through PolicyStoreEpoch, and decide whether to write.
	StoreUnderPolicy(commit func())
}

func (s *SavedBinary) MarshalBinary() ([]byte, error) {
	var buffer bytes.Buffer
	err := binary.Write(&buffer, binary.BigEndian, uint8(2))
	if err != nil {
		return nil, err
	}
	_, err = varbin.WriteUvarint(&buffer, uint64(len(s.Content)))
	if err != nil {
		return nil, err
	}
	_, err = buffer.Write(s.Content)
	if err != nil {
		return nil, err
	}
	err = binary.Write(&buffer, binary.BigEndian, s.LastUpdated.Unix())
	if err != nil {
		return nil, err
	}
	_, err = varbin.WriteUvarint(&buffer, uint64(len(s.LastEtag)))
	if err != nil {
		return nil, err
	}
	_, err = buffer.WriteString(s.LastEtag)
	if err != nil {
		return nil, err
	}
	_, err = varbin.WriteUvarint(&buffer, uint64(len(s.URLHash)))
	if err != nil {
		return nil, err
	}
	_, err = buffer.Write(s.URLHash)
	if err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func (s *SavedBinary) UnmarshalBinary(data []byte) error {
	reader := bytes.NewReader(data)
	var version uint8
	err := binary.Read(reader, binary.BigEndian, &version)
	if err != nil {
		return err
	}
	// The version byte is load-bearing, not decoration: this layout is version 2, and a record
	// written by a different version has a different field order. Parsing it as v2 would either
	// fail halfway or, when the lengths happen to fit, produce a silently wrong document. A cache
	// that cannot be read is refused and refetched; a cache that is read incorrectly is a bug that
	// surfaces as the wrong nodes.
	if version != 2 {
		return E.New("unsupported cache record version: ", version)
	}
	contentLength, err := binary.ReadUvarint(reader)
	if err != nil {
		return err
	}
	if contentLength > uint64(reader.Len()) {
		return E.New("invalid content length: ", contentLength)
	}
	s.Content = make([]byte, contentLength)
	_, err = io.ReadFull(reader, s.Content)
	if err != nil {
		return err
	}
	var lastUpdated int64
	err = binary.Read(reader, binary.BigEndian, &lastUpdated)
	if err != nil {
		return err
	}
	s.LastUpdated = time.Unix(lastUpdated, 0)
	etagLength, err := binary.ReadUvarint(reader)
	if err != nil {
		return err
	}
	if etagLength > uint64(reader.Len()) {
		return E.New("invalid etag length: ", etagLength)
	}
	etagBytes := make([]byte, etagLength)
	_, err = io.ReadFull(reader, etagBytes)
	if err != nil {
		return err
	}
	s.LastEtag = string(etagBytes)
	if version < 2 {
		return nil
	}
	urlHashLength, err := binary.ReadUvarint(reader)
	if err != nil {
		return err
	}
	if urlHashLength > uint64(reader.Len()) {
		return E.New("invalid url hash length: ", urlHashLength)
	}
	s.URLHash = make([]byte, urlHashLength)
	_, err = io.ReadFull(reader, s.URLHash)
	if err != nil {
		return err
	}
	return nil
}

type OutboundGroup interface {
	Outbound
	All() []string
	// Selected returns the member a flow of this network would use, or nil when the group has none.
	//
	// CONTRACT: the result is a SNAPSHOT for immediate inspection or a hand-off the caller protects.
	// A provider refresh may replace the member's tag and, after the publication barrier, close the
	// object this call returned. A caller that intends to DIAL it must either use the group's
	// DialContext/ListenPacket (which lease the member for the hand-off) or acquire a lease through
	// adapter.OutboundLeaseManager; retaining it across a publication and dialling it later can
	// observe a closed object. Tag()/Network()/Type() remain readable as plain data.
	Selected(network string) Outbound
	AttachConnection(closer io.Closer) (detach func())
}

// HiddenOutboundGroup is an OPTIONAL capability of a group that must not be presented as a group of
// its own, while remaining a fully functional group.
//
// # What it separates
//
// The group's EXISTENCE and the group's DISPLAY CARD are two different facts, and this capability is
// the only place the second one is stated. A hidden group is created, registered, started, closed,
// routable, resolvable by tag, usable as another group's member or as a detour, and it keeps its
// selection, its health evidence and its persisted state exactly as a visible one does. The one thing
// it does not get is an entry in the list a client builds its group screen from.
//
// # What reads it
//
// The daemon's group listing only: daemon.StartedService.readGroups builds the payload that the
// existing SubscribeGroups stream pushes, and the daemon tests call that builder directly. There is
// no other group RPC - no unary GetGroups exists - so that one builder is the whole display surface.
// It is deliberately NOT read by the router, the outbound manager, the provider path, the Clash API
// or the outbound list, because none of those is a group DISPLAY.
//
// # Why it is a capability and not a method on OutboundGroup
//
// OutboundGroup's method set is exactly what a group-shaped test double or any future group type
// provides, so adding a method there would force every implementation - including the doubles in
// this tree and any extension outside it - to state a display property it may have no opinion about.
// A group that does not implement this interface is simply visible, which is the behaviour every
// group had before this capability existed.
type HiddenOutboundGroup interface {
	OutboundGroup

	// Hidden reports that this group must not be listed as a group of its own.
	//
	// It is fixed at construction from the configuration and never changes, so it may be read without
	// synchronisation and must never be used to suppress the group's own operation.
	Hidden() bool
}

// ProviderBackedGroup is a group whose membership can be extended AFTER Start by outbound providers.
//
// # Why an empty group is not always a broken group
//
// A provider that downloads its document (remote) or reads its file in its own start stage (local)
// has published nothing at the moment the outbound manager runs its start-time dry run: providers
// start after the outbound manager, and a remote download must never block a Box start. So a group
// whose only member source is a provider is legitimately EMPTY during that dry run, and the nodes
// arrive later through the provider's callback.
//
// Without this capability the dry run cannot tell that state apart from a permanent one: a static
// outbound dialling through a group that materialises no member is a route that never reaches its
// far end, and that is fatal. The distinction is a property of the GROUP - whether a later publish
// can populate it - so it is published by the group rather than guessed from options by the walk.
//
// # What it does NOT say
//
// It does not promise that members will arrive, and it is not read by the dependency sort: the
// declared `outbounds` edges stay the sort's business. It only tells a read-only walk that "no
// member yet" is a WAIT rather than an empty declaration, so the walk reports the route as pending
// instead of fabricating a structural failure. The dial path still refuses a flow with a named
// error until a member exists.
//
// The provider feed is also what makes the group part of a BOOTSTRAP question: a provider whose own
// download is routed through a group this provider feeds can never perform its first download. The
// tags published here are what lets that be diagnosed instead of silently dead.
type ProviderBackedGroup interface {
	OutboundGroup

	// ProviderMembership reports which providers may add members to this group: the explicitly
	// named provider tags, and whether `use_all_providers` was set.
	//
	// It is a read of configuration state and must be safe to call while the Box is running: a
	// diagnostics path may read it concurrently with a provider update.
	ProviderMembership() (providerTags []string, usesAllProviders bool)
}

type URLTestGroup interface {
	OutboundGroup
	URLTest(ctx context.Context) (map[string]uint16, error)
	PerformUpdateCheck()
}

// FlowAwareOutboundGroup is an OPTIONAL capability of a group whose member choice
// depends on which flow is being routed rather than only on the network.
//
// # Why it is a separate interface
//
// Selected(network) is the contract every group already implements, and it is the right
// contract for the groups whose choice does not depend on the flow: a selector has one
// answer, a urltest has one best node. Load balancing does not: its answer is a property
// of the flow, so it needs the flow, which Selected does not receive.
//
// Adding the parameter to Selected would have changed every implementation and every
// caller at once. This capability is asked for where the flow exists and is absent
// everywhere else, so an existing group is untouched and only a balancing group pays
// for the fewer than one interface assertion per routing decision.
type FlowAwareOutboundGroup interface {
	OutboundGroup

	// SelectForFlow chooses the member that serves this flow.
	//
	// commit reports whether the caller will own the connection this choice is for. A
	// speculative caller - the pre-match preview, a leaf-labeling traversal, a
	// control-plane read - passes false, and the implementation MUST then answer
	// purely: no balanced cursor advance, no affinity write, no accounting side effect.
	// Its answer may be used to make a decision about a connection that is never
	// created, so consuming state for it would spend a slot on nothing and let two
	// callers for one flow disagree about the member.
	//
	// It returns nil only when the group cannot serve the network at all, which the
	// caller reports as an error rather than falling through to another outbound.
	SelectForFlow(metadata *InboundContext, network string, commit bool) Outbound
}

// FastPathAuthorizedGroup is an OPTIONAL capability declared by a logical group that may carry the
// fast_path policy, and whose members therefore MAY be reached by the Direct Fast Path.
//
// # What declaring it asserts
//
// Two things, and the router relies on both:
//
//  1. The group's ONLY effect on a flow is CHOOSING which member serves it. It does not own the
//     dial, does not retry, does not rebalance after the fact, and adds nothing about the flow that
//     would be lost if the flow never reached it. In the vocabulary of route.Router.canFastBypass, a
//     chain of these groups down to one leaf is semantically TRANSPARENT.
//  2. Configuration may set "fast_path" on it. The same assertion is what lets the reader REFUSE
//     that key everywhere else: an outbound that does not declare this is telling the configuration
//     layer it has no group policy to carry.
//
// # Why it has a method rather than being an empty marker
//
// An empty interface embedding OutboundGroup was tried first and is WRONG, which is worth recording
// because the mistake is invisible until a test proves it. OutboundGroup's method set -
// All/Selected/AttachConnection plus the Outbound surface - is exactly what a test double or any
// group-shaped type provides, so `anyType.(FastPathAuthorizedGroup)` succeeds for a group that
// means the opposite of transparency. A test that asserted an opaque group was refused therefore
// passed for the wrong reason, and the safety property it was meant to protect was not being
// checked at all.
//
// A named method cannot be satisfied by accident. It has to be written down by the type that means
// it, which is the same reason BypassableOutbound is an interface a leaf implements rather than a
// list of type names.
//
// # Where it is inert
//
// The capability is declared everywhere and the key is accepted everywhere, but the decision it
// feeds only runs for an entry whose transport applies a Bypass verdict: sing-tun's nfqueue
// consumer, which is what auto_redirect uses. Every other transport - the go, gVisor and system TUN
// stacks on every platform, iOS included - turns that verdict into the same accept entry as an
// ordinary accept, so on those entries the router never reads this policy. The configuration
// surface is deliberately kept rather than special-cased per platform; see
// adapter.InboundContext.ConsumesBypassVerdict for the consumer inventory and the dispatcher
// evidence.
type FastPathAuthorizedGroup interface {
	OutboundGroup

	// FastPathTransparent reports that this group adds no flow semantics of its own, so a chain
	// through it may be treated as reaching its leaf directly.
	//
	// It is not configuration-dependent. A group either is a pure selection over its members or it
	// is not, and no option changes that - which is why this is a method with one honest answer
	// rather than a field read from the configuration.
	FastPathTransparent() bool
}

// FailoverOutboundGroup is an OPTIONAL capability of a group that can own the DIAL of a
// flow it has selected, not only the choice of member.
//
// # Why the dial has to move into the group
//
// The route path walks a group chain down to a leaf and dials that leaf itself, which is
// what keeps a group a control-plane object: it never wraps a connection and never sees a
// byte. The cost of that split is that the group never learns that its choice failed, so a
// member a probe marked healthy that then times out on live traffic is simply reported to
// the caller.
//
// Retrying above the group is not equivalent and not safe here: a caller that reconnects
// cannot know how far the first attempt got, so it cannot know whether a second attempt
// would replay a request the destination already received. A retry that runs INSIDE the
// group, immediately after a failure that proves nothing was delivered, does not have that
// problem - and that is why the capability owns the dial rather than handing the error
// back.
//
// # Why the interface is implemented unconditionally and the behaviour is not
//
// A group implements this interface whenever it COULD own a dial, and reports through
// FailoverEnabled whether its configuration actually asked for the retry. Splitting the two
// keeps the route path's assertion cheap and free of a registry, while making the behaviour
// opt-in: a group that reports false is resolved and dialled by the old path, so an
// existing configuration that never asked for failover keeps the single attempt it had
// before this capability existed.
type FailoverOutboundGroup interface {
	OutboundGroup

	// FailoverEnabled reports whether this group's configuration opted into the retry.
	//
	// A group that reports false MUST NOT be asked to DialWithFailover. The route path
	// treats it as an outbound without the capability - the chain is resolved with commit
	// and the resolved leaf is handed to the connection manager - and a parent group
	// resolves it to a leaf and dials once. That is what makes "opt-in" mean exactly the
	// pre-capability behaviour rather than "the same path with the retry disabled".
	FailoverEnabled() bool

	// DialWithFailover dials this flow through the group's own selection.
	//
	// A group that implements this MUST own the whole decision: it resolves the chain to a
	// leaf for each attempt, and on a failure that proves the PATH to the chosen member is
	// dead it re-runs its own selection with that member excluded and dials ONE alternate.
	// It MUST NOT simply index to the next member, because that would bypass the strategy,
	// the health filter and the failure filter at once.
	//
	// The contract the caller depends on:
	//
	//   - One alternate for the WHOLE flow, across nesting. The budget is carried in the
	//     context from the outermost capability dial to every nested one, so a chain of
	//     groups cannot spend one alternate per level. A group whose nested member reports
	//     that it spent the alternate and failed may RECLAIM that alternate once and replace
	//     the whole member; a second reclaim is refused, and the replacement chain itself
	//     carries a spent budget, so the flow makes at most three dial attempts (nested
	//     primary, nested alternate, the reclaim) and never scans a member list on an outage.
	//   - The caller's context is used unchanged, so the retry shares the remaining
	//     deadline instead of extending it. The retry is worth having only while the caller
	//     is still waiting.
	//   - A failure that does not implicate the path - the destination refused, the caller
	//     cancelled - is returned without a retry. A second member cannot fix a target that
	//     answered.
	//   - Existing connections are never interrupted. The failure being replaced belongs to
	//     the attempt that has not produced a connection yet; a connection already handed to
	//     a caller is a different object.
	//   - ListenPacket is NOT covered. A packet connection is one session, and replacing it
	//     would change the source address underneath NAT, QUIC and DNS.
	//
	// The implementation is free to fail OPEN: if it has no alternate to offer, or if the
	// dial fails in a way that is not about the path, it returns the error the first member
	// produced.
	DialWithFailover(ctx context.Context, metadata *InboundContext, network string, destination M.Socksaddr) (net.Conn, error)
}
