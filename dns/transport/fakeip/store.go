package fakeip

import (
	"context"
	"net/netip"
	"sync"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/common/logger"
	"github.com/sagernet/sing/service"
)

const reservedAddressCount = 1024

// The two generation indices a store uses. They are constants rather than counters because a store
// serves exactly one live generation at a time and retires at most one, and the LEDGER tick - not the
// index - is what separates one store's live generation from another's. `FakeIPMetadata` carries no
// generation index at all, so a restart finds the same index again; if the index were a counter it
// would have to be persisted, which is exactly the new disk format this change must not introduce.
const (
	generationRetired = 0
	generationLive    = 1
)

var _ adapter.FakeIPStore = (*Store)(nil)

type Store struct {
	ctx        context.Context
	logger     logger.Logger
	inet4Range netip.Prefix
	inet6Range netip.Prefix
	inet4Last  netip.Addr
	inet6Last  netip.Addr
	storage    adapter.FakeIPStorage

	// ledger remembers what this store has handed out, for longer than this store lives. It is looked
	// up from the context, so it belongs to whoever owns the sequence of Boxes; when there is none,
	// nothing is recorded and the Box has no cross-Box issuance memory. See adapter.FakeIPIssuanceLedger.
	//
	// It is held as the CONCRETE adapter type, not as an interface, because that is what the registry
	// hands back: `service.MustRegisterPtr[adapter.FakeIPIssuanceLedger]` keys on
	// `common.DefaultValue[*adapter.FakeIPIssuanceLedger]()` and `service.PtrFromContext` returns
	// exactly that pointer. A pointer to an interface would be a different key, and a mismatched pair
	// returns nil rather than failing to compile - which is why the pair is pinned by a test.
	ledger *adapter.FakeIPIssuanceLedger
	// generationSequence is the ledger tick this store's ranges belong to, taken once at Start.
	// `FakeIPMetadata` carries no generation index, so a restart finds the same index again; the tick
	// is what separates the generation this store serves from the one it retired.
	generationSequence uint64

	// addressAccess serialises the whole allocation decision: the committed/staged lookups, the
	// durable write a staged mapping still owes, the ownership recheck, the address search (which
	// reads the issued-address sets) and the cross-generation ledger record.
	//
	// It is ONE lock on purpose. The previous split - an `issueAccess` around write/recheck/record,
	// with `addressAccess` around the search - left `markIssued` writing `inet4Issued` under one
	// mutex while `skipProtected` read the same map under the other, which is a data race the moment
	// a cached hit and a fresh allocation run concurrently after an overlapping-pool reload. The
	// record of what was issued and the search that must avoid it are the same invariant.
	addressAccess sync.Mutex
	inet4Current  netip.Addr
	inet6Current  netip.Addr
	reservedCount int
	// protected is what the PREVIOUS generations issued inside this store's ranges, clipped to the
	// issuable span, captured once at Start. It is a standing constraint on every allocation, not just
	// a cursor seed: once the free tail is used up, nextAddress wraps to the start of the pool and the
	// naive candidate is an address a client may still hold. Create skips past each protected interval
	// and refuses when nothing safe remains, instead of letting the wrap re-bind it.
	//
	// Only the snapshot taken at Start is protected: the addresses THIS generation issues are recorded
	// in the ledger as they are allocated, and treating those as forbidden would starve the pool.
	inet4Protected []adapter.FakeIPIssuanceInterval
	inet6Protected []adapter.FakeIPIssuanceInterval
	// inet4Issued / inet6Issued are the addresses THIS store has already handed out. They matter while
	// searching past a protected interval: after skipping it the candidate can land on an address this
	// generation gave to another name, which would be the same wrong destination one step later. The
	// set is only consulted while that search is running, so a pool with no inherited issuance keeps
	// the previous wrap behaviour.
	inet4Issued map[netip.Addr]struct{}
	inet6Issued map[netip.Addr]struct{}
	// exhaustion is what Create does when the pool has no unused address left. See ExhaustionPolicy.
	exhaustion ExhaustionPolicy
}

// ExhaustionPolicy is what Create does when every address the pool may issue is already issued.
type ExhaustionPolicy string

const (
	// ExhaustionRefuse fails the allocation instead of rebinding a live address. The DEFAULT, and the
	// semantics `docs/fork/debt-decisions-2026-12.md` §A-3 already chose for the same class: an
	// exhausted pool must not hand out an address a client may still hold.
	ExhaustionRefuse ExhaustionPolicy = "refuse"
	// ExhaustionWrap advances past the last address and rebinds the oldest one: the explicit opt-out
	// for callers that need every name to keep resolving.
	ExhaustionWrap ExhaustionPolicy = "wrap"
)

// StoreOption configures a Store at construction. Variadic so the shipped call sites stay unchanged.
type StoreOption func(*Store)

// WithExhaustionPolicy sets what Create does when the pool is exhausted. Without it the store uses
// ExhaustionRefuse, the policy the fork decided on: an exhausted pool must not hand a live address to
// a second name. `wrap` is the explicit opt-out, and the configuration field can still select it.
func WithExhaustionPolicy(policy ExhaustionPolicy) StoreOption {
	return func(store *Store) {
		store.exhaustion = policy
	}
}

func NewStore(ctx context.Context, logger logger.Logger, inet4Range netip.Prefix, inet6Range netip.Prefix, options ...StoreOption) *Store {
	store := &Store{
		exhaustion: ExhaustionRefuse,
		ctx:        ctx,
		logger:     logger,
		inet4Range: inet4Range,
		inet6Range: inet6Range,
	}
	for _, option := range options {
		option(store)
	}
	if inet4Range.IsValid() {
		store.inet4Last = broadcastAddress(inet4Range)
	}
	if inet6Range.IsValid() {
		store.inet6Last = broadcastAddress(inet6Range)
	}
	return store
}

func broadcastAddress(prefix netip.Prefix) netip.Addr {
	addr := prefix.Addr()
	raw := addr.As16()
	bits := prefix.Bits()
	if addr.Is4() {
		bits += 96
	}
	for i := bits; i < 128; i++ {
		raw[i/8] |= 1 << (7 - i%8)
	}
	if addr.Is4() {
		return netip.AddrFrom4([4]byte(raw[12:]))
	}
	return netip.AddrFrom16(raw)
}

func nextAddress(addressRange netip.Prefix, last netip.Addr, current netip.Addr) netip.Addr {
	address := current.Next()
	if address == last || !addressRange.Contains(address) {
		address = addressRange.Addr().Next().Next()
	}
	return address
}

func (s *Store) Start() error {
	// The ledger, when one exists, is owned by whoever owns the sequence of Boxes rather than by this
	// Box, so it is looked up from the context exactly as the cache file is. Nothing is recorded at
	// construction: a configuration check builds a Box and closes it without ever starting it, and a
	// write from there would land in a shared ledger while a real Box is running.
	s.ledger = service.PtrFromContext[adapter.FakeIPIssuanceLedger](s.ctx)
	if s.ledger != nil {
		// The tick is taken BEFORE the retired generation is recorded, so the two do not collide.
		// `FakeIPMetadata` carries no generation index, so a restart finds the same index again and the
		// tick is the only thing separating "the generation that just handed this address out" from
		// "the generation that is replacing it".
		s.generationSequence = s.ledger.Advance()
	}
	var storage adapter.FakeIPStorage
	cacheFile := service.FromContext[adapter.CacheFile](s.ctx)
	if cacheFile != nil && cacheFile.StoreFakeIP() {
		storage = cacheFile
	}
	if storage == nil {
		storage = NewMemoryStorage()
	}
	metadata := storage.FakeIPMetadata()
	if metadata != nil && metadata.Inet4Range == s.inet4Range && metadata.Inet6Range == s.inet6Range {
		s.inet4Current = metadata.Inet4Current
		s.inet6Current = metadata.Inet6Current
	} else {
		// The persisted metadata describes a generation that is about to be DESTROYED by the reset
		// below, and it is the only surviving statement of what that generation handed out. Its ranges
		// and cursors are read here, BEFORE the reset, so the addresses a client may still be holding
		// stay attributable after the configuration that issued them is gone.
		//
		// This is the durable proof source, and it exists only when `experimental.cache_file` has
		// `store_fakeip` on: `MemoryStorage.FakeIPMetadata` returns nil, so on the default in-memory
		// path there is nothing here to read and the ledger records only what this process issues.
		if metadata != nil {
			s.recordRetired(metadata)
		}
		// The RETIREMENT RECORD is written here too, and it is deliberately separate from the ledger
		// above.
		//
		// The ledger is one per application session and dies with the process, so it can only attribute
		// an address THIS process issued or saw retired. The reset below then deletes the cursor
		// metadata - the only other on-disk statement of the retired range - so after a restart nothing
		// at all remembers it, and an address the previous process issued is dialled as an ordinary
		// literal. MEASURED on the reported machine: four such addresses (198.18.0.6/.8/.9/.20), each
		// burning a five-second connect timeout, 94 log lines in total.
		if err := s.recordRetiredRanges(storage, metadata); err != nil {
			return E.Cause(err, "record retired fakeip ranges")
		}
		if s.inet4Range.IsValid() {
			s.inet4Current = s.inet4Range.Addr().Next()
			// Resume past what THIS PROCESS already handed out, when there is no durable cursor to
			// restore (no `store_fakeip`, i.e. MemoryStorage). See resumeAfterLedger: an overlap that
			// leaves no safe address refuses the start instead of re-binding a held address, and the
			// clipped overlaps become a standing constraint Create consults on every allocation.
			resumed, protected, ok, resumeErr := s.resumeAfterLedger(s.inet4Range, s.inet4Last)
			if resumeErr != nil {
				return resumeErr
			}
			s.inet4Protected = protected
			if ok {
				s.inet4Current = resumed
			}
		}
		if s.inet6Range.IsValid() {
			s.inet6Current = s.inet6Range.Addr().Next()
			resumed, protected, ok, resumeErr := s.resumeAfterLedger(s.inet6Range, s.inet6Last)
			if resumeErr != nil {
				return resumeErr
			}
			s.inet6Protected = protected
			if ok {
				s.inet6Current = resumed
			}
		}
		if err := storage.FakeIPReset(); err != nil {
			return E.Cause(err, "reset fakeip storage")
		}
	}
	s.storage = storage
	// Seed this generation at the point it starts from, which is either what the metadata restored or
	// the beginning of the configured range. The cursor can lead the true high-water mark by the
	// reservation window `Create` persists; that over-approximation is bounded and documented on
	// IssuanceLedger.RecordSeed.
	if s.ledger != nil {
		s.ledger.RecordSeed(s.generationSequence, generationLive, s.inet4Range, s.inet4Current, s.inet6Range, s.inet6Current)
	}
	return nil
}

// recordRetired records the generation whose metadata is about to be reset.
//
// The retired generation is recorded at the tick BEFORE the one this store advanced to, and under the
// retired generation index, so it cannot be overwritten by the generation replacing it: both
// identifiers take part in the record's identity, and `Store.Start` advances the tick exactly once per
// generation.
func (s *Store) recordRetired(metadata *adapter.FakeIPMetadata) {
	if s.ledger == nil {
		return
	}
	retiredSequence := s.generationSequence
	if retiredSequence > 0 {
		retiredSequence--
	}
	s.ledger.RecordSeed(retiredSequence, generationRetired, metadata.Inet4Range, metadata.Inet4Current,
		metadata.Inet6Range, metadata.Inet6Current)
}

func (s *Store) Contains(address netip.Addr) bool {
	return s.inet4Range.Contains(address) || s.inet6Range.Contains(address)
}

func (s *Store) Close() error {
	if s.storage == nil {
		return nil
	}
	s.addressAccess.Lock()
	defer s.addressAccess.Unlock()
	metadata := &adapter.FakeIPMetadata{
		Inet4Range:   s.inet4Range,
		Inet6Range:   s.inet6Range,
		Inet4Current: s.inet4Current,
		Inet6Current: s.inet6Current,
	}
	// Keep addressAccess across the save: a Create that slips in after the snapshot can advance
	// and persist a newer cursor, and the old snapshot written afterwards would roll that cursor
	// back. A restart would then re-issue an address this generation already handed out. The
	// lock is the same one Create holds for its reserve/write sequence, so snapshot and save are
	// one step relative to every allocation and metadata update.
	return s.storage.FakeIPSaveMetadata(metadata)
}

// recordRetiredRanges persists the ranges whose generation is ending, so a LATER process can still
// attribute an address a client is holding.
//
// # What it records, and why it is an INTERVAL built from the metadata's own cursor
//
// `adapter.FakeIPIssuanceInterval{range.Addr().Next(), cursor}` is exactly what the retiring generation
// really handed out: addresses are allocated by walking the range in order, so everything from the first
// issuable address up to the persisted cursor was issued and nothing beyond it was. That bound is the
// same one `seedFamily` applies to the ledger, and it is what keeps `198.18.4.200` - on a range whose
// cursor stopped near `198.18.0.2` - crossing as an ordinary literal, which the A7b end-to-end row pins.
//
// Recording the RANGE instead would refuse those addresses, and the cross-process end-to-end row caught
// exactly that on its first run.
//
// # What it deliberately does not record
//
// `s.inet4Range` - the range this Store is ABOUT to be configured with - is not recorded: on a first run
// it has issued nothing, and on a move it is recorded by the NEXT move, from its own metadata. Recording
// it here would be a union for its own sake, and it would make a freshly configured range refusable on
// the strength of an issuance that never happened.
//
// # The case this cannot reach, and why that is the right boundary
//
// If the metadata is nil - no cache file, `store_fakeip` off, or a failed read - nothing on disk names
// the range or the cursor being retired, so the store genuinely cannot know them, and guessing from the
// range it is about to use is the blanket refusal this design exists to avoid. That case is covered
// where it can be: the in-memory ledger records what THIS process issued, and an in-process range move
// is exactly the ledger's case (`TestFIPAddressFromThePreviousGenerationDoesNotEscape`). Across a
// process boundary with no cache file there is no evidence at all.
//
// # Why it must run BEFORE FakeIPReset
//
// The reset deletes `bucketFakeIP`, and `keyMetadata` lives in it. The record lives in its own bucket
// precisely because it is the statement the reset must not destroy.
//
// # Why it takes the storage as an argument
//
// `s.storage` is assigned AFTER this call, because that assignment is the last statement of the branch
// this runs in. Reading the field here returned nil and recorded nothing - which the cross-process
// end-to-end row caught as a plain "the address still crossed", with no hint as to why.
func (s *Store) recordRetiredRanges(storage adapter.FakeIPStorage, metadata *adapter.FakeIPMetadata) error {
	if storage == nil || metadata == nil {
		return nil
	}
	var errs []error
	if err := storage.FakeIPRetireInterval(issuedInterval(metadata.Inet4Range, metadata.Inet4Current)); err != nil {
		errs = append(errs, E.Cause(err, "retire IPv4 fakeip range"))
	}
	if err := storage.FakeIPRetireInterval(issuedInterval(metadata.Inet6Range, metadata.Inet6Current)); err != nil {
		errs = append(errs, E.Cause(err, "retire IPv6 fakeip range"))
	}
	return E.Errors(errs...)
}

// resumeAfterLedger answers where a NEW generation may start issuing without handing out an address
// this process already used for something else.
//
// # The failure it prevents
//
// With no `experimental.cache_file` (the default), the storage is MemoryStorage, whose metadata is
// nil, so Start has no cursor to restore and begins at the first address of the range. A reload then
// re-issues 198.18.0.2 to whichever domain asks first, while a client may still be holding that
// address for the domain the PREVIOUS generation resolved. `route/route.go` looks the address up and
// finds the new domain, so the client's connection is delivered to the wrong destination - not
// refused, silently wrong, which is worse than the placeholder leak the refusal exists for.
//
// # Why the ledger is the right evidence, and what it cannot see
//
// The ledger is owned by whoever owns the sequence of Boxes, so it survives a reload: it is the only
// in-process statement of what the retiring generation issued. After a process RESTART without
// `store_fakeip` it is empty - there is genuinely no evidence then, and the durable-record path
// (`recordRetiredRanges`) covers the restarts where the cache file exists.
//
// The answer is conservative: the cursor is placed past the highest address any generation recorded in
// THIS range, so the next allocation starts past it. Addresses stay inside the range, and a range that
// is exhausted wraps exactly as it did before.
//
// # Intersections, not endpoints
//
// The first version of this only considered an interval whose *endpoint* lay inside the range. The audit
// found what that misses: shrink the range so the new pool is a SUBSET of what the previous generation
// issued, and the interval's endpoint is outside the new range while its body covers the whole pool. The
// interval was then skipped, allocation restarted at the pool's beginning, and a client's held address
// was re-bound to a new domain - the wrong-destination failure this whole path exists to prevent.
//
// So the intersection is what matters. For each interval, clip it to the issuable span of the range:
//
//   - no overlap: ignore it;
//   - overlap that does not reach the pool's last issuable address: the next safe address is just past
//     the overlap, and this generation resumes there;
//   - overlap that reaches the last issuable address: there is NO safe address above it, and the wrap
//     would re-enter the overlap. That range cannot be served without risking a re-bind, so Start
//     refuses instead of starting and silently mis-routing. Refusing is the safe failure the audit asked
//     for; the operator gets a message naming the interval and the range.
//
// It also returns the clipped overlaps as the caller's standing constraint: Start stores them, and
// Create consults them on every allocation, because the wrap after the free tail is exhausted would
// otherwise land inside a protected interval again. The re-review found that second half: the first
// fix only seeded the cursor, so the fourth allocation in a /29 free-tail case re-bound a previous
// generation's address.
func (s *Store) resumeAfterLedger(addressRange netip.Prefix, last netip.Addr) (netip.Addr, []adapter.FakeIPIssuanceInterval, bool, error) {
	if s.ledger == nil || !addressRange.IsValid() {
		return netip.Addr{}, nil, false, nil
	}
	if !last.IsValid() || !addressRange.Contains(last) {
		return netip.Addr{}, nil, false, nil
	}
	issuableFirst := addressRange.Addr().Next()
	issuableLast := last.Prev()
	if !addressRange.Contains(issuableFirst) || !addressRange.Contains(issuableLast) ||
		issuableFirst.Compare(issuableLast) > 0 {
		// A range with no issuable address at all is the range guard's business, not this function's.
		return netip.Addr{}, nil, false, nil
	}
	var (
		resume    netip.Addr
		protected []adapter.FakeIPIssuanceInterval
	)
	for _, interval := range s.ledger.IssuedIntervals() {
		if !interval.From.IsValid() || !interval.To.IsValid() {
			continue
		}
		if interval.From.BitLen() != addressRange.Addr().BitLen() ||
			interval.To.BitLen() != addressRange.Addr().BitLen() {
			continue
		}
		low := interval.From
		if low.Compare(issuableFirst) < 0 {
			low = issuableFirst
		}
		high := interval.To
		if high.Compare(issuableLast) > 0 {
			high = issuableLast
		}
		if low.Compare(high) > 0 {
			// The interval lies entirely outside the issuable span.
			continue
		}
		if high.Compare(issuableLast) == 0 {
			return netip.Addr{}, nil, false, E.New("the configured fakeip range ", addressRange,
				" overlaps addresses issued by a previous generation (", interval.From, " - ",
				interval.To, ") and has no free address above them; refusing to start rather than "+
					"bind a client's held address to a new domain")
		}
		// The cursor is the last address of the overlap, not the one after it: Create advances the
		// cursor before it hands the address out, so a cursor at the overlap's end yields the first
		// safe address on the next allocation.
		if !resume.IsValid() || high.Compare(resume) > 0 {
			resume = high
		}
		// The clipped overlap is also a standing constraint: when the free tail is exhausted,
		// nextAddress wraps to the pool's start and would land inside it again.
		protected = append(protected, adapter.FakeIPIssuanceInterval{From: low, To: high})
	}
	return resume, protected, resume.IsValid(), nil
}

// skipProtected advances `address` past every protected interval it falls inside and past every address
// this generation already issued, and reports false when doing so leaves the issuable span (the wrap
// point, the range's last address, or outside the range) with no safe address at all.
//
// The bound is the interval count plus the issued count plus one: each pass either leaves the interval
// that blocked it or moves one address on, so the work is bounded by the number of things that can
// block, and the extra pass is the one that finds the candidate free.
func (s *Store) skipProtected(address netip.Addr, protected []adapter.FakeIPIssuanceInterval, isIPv6 bool) (netip.Addr, bool) {
	issued := s.inet4Issued
	if isIPv6 {
		issued = s.inet6Issued
	}
	limit := len(protected) + len(issued) + 1
	for attempt := 0; attempt < limit; attempt++ {
		blockedByInterval := false
		for _, interval := range protected {
			if interval.From.Compare(address) <= 0 && address.Compare(interval.To) <= 0 {
				address = interval.To.Next()
				blockedByInterval = true
				break
			}
		}
		if blockedByInterval {
			if !s.issuableAddress(address, isIPv6) {
				return netip.Addr{}, false
			}
			continue
		}
		if _, alreadyIssued := issued[address]; alreadyIssued {
			address = address.Next()
			if !s.issuableAddress(address, isIPv6) {
				return netip.Addr{}, false
			}
			continue
		}
		return address, true
	}
	return netip.Addr{}, false
}

// markIssued records an address this store handed out, for the search in skipProtected.
func (s *Store) markIssued(address netip.Addr, isIPv6 bool) {
	if isIPv6 {
		if s.inet6Issued == nil {
			s.inet6Issued = make(map[netip.Addr]struct{})
		}
		s.inet6Issued[address] = struct{}{}
		return
	}
	if s.inet4Issued == nil {
		s.inet4Issued = make(map[netip.Addr]struct{})
	}
	s.inet4Issued[address] = struct{}{}
}

// issuedInterval is the range of addresses a generation really handed out, or an empty interval when
// the range or the cursor cannot describe one.
//
// It mirrors `seedFamily` in adapter/fakeip_issuance.go, deliberately: the ledger and the persisted
// record answer the same question about the same generation, and a second derivation of "what was
// issued" is how the two would come to disagree.
func issuedInterval(addressRange netip.Prefix, cursor netip.Addr) adapter.FakeIPIssuanceInterval {
	if !addressRange.IsValid() || !cursor.IsValid() {
		return adapter.FakeIPIssuanceInterval{}
	}
	if cursor.BitLen() != addressRange.Addr().BitLen() || !addressRange.Contains(cursor) {
		return adapter.FakeIPIssuanceInterval{}
	}
	firstIssuable := addressRange.Addr().Next()
	if !firstIssuable.IsValid() || cursor.Compare(firstIssuable) < 0 {
		return adapter.FakeIPIssuanceInterval{}
	}
	return adapter.FakeIPIssuanceInterval{From: firstIssuable, To: cursor}
}

// RetiredAddresses reports the intervals an earlier generation of this installation issued from.
//
// Two sources with different lifetimes, and both are needed:
//
//	the storage's record   survives a restart, an in-process reload and - with `store_fakeip` - a
//	                       reboot; it answers "this INSTALLATION once issued from here".
//	the in-memory ledger   survives only the process, but it knows intervals the storage never sees
//	                       when there is no cache file at all.
//
// Both are already cursor-bounded, so they are reported as they are: this method does not widen
// anything, and the caller uses them as the same kind of evidence.
func (s *Store) RetiredAddresses() []adapter.FakeIPIssuanceInterval {
	s.addressAccess.Lock()
	defer s.addressAccess.Unlock()
	var retired []adapter.FakeIPIssuanceInterval
	if s.storage != nil {
		retired = append(retired, s.storage.FakeIPRetired()...)
	}
	if s.ledger != nil {
		retired = append(retired, s.ledger.IssuedIntervals()...)
	}
	return adapter.FakeIPNormalizeRetiredIntervals(retired)
}

// The storage extensions the allocation fast path needs in order to answer the durability question
// correctly. Both are optional: a storage that cannot separate committed from staged mappings keeps
// the previous single-lookup behaviour.
//
// The separation matters because `Create` must not report success for a mapping that only exists in
// the cache file's pending batch: after a failed `FakeIPStore` the mapping is retained for the next
// flush, and `FakeIPLoadDomain` still answers from it. Before R79 the fast path asked that
// pending-aware question, so the second `Create` for a domain whose write had just failed returned
// the staged address with a nil error - a durability promise a restart cannot honour.
type fakeIPCommittedLoader interface {
	FakeIPLoadCommittedDomain(domain string, isIPv6 bool) (netip.Addr, bool)
}

type fakeIPStagedLoader interface {
	// FakeIPLoadStagedDomain returns the staged reverse entry for domain. loaded is true whenever a
	// staged entry exists, including a tombstone (an invalid address) that supersedes the committed
	// record; the caller checks IsValid itself.
	FakeIPLoadStagedDomain(domain string, isIPv6 bool) (address netip.Addr, loaded bool)
	// FakeIPLoadStagedAddress returns the staged forward entry for address, so the store can tell that
	// a rebind has already assigned this address to a different domain.
	FakeIPLoadStagedAddress(address netip.Addr) (domain string, loaded bool)
}

// loadCommittedDomain answers what a process that opened the same storage now would find - but only
// while a staged write has not superseded that record. A committed reverse entry can be stale two
// ways, and both make it wrong to report the address as a success for this domain:
//
//   - the address has been reassigned to another domain (a rebind, and the tombstone written for the
//     old owner), so `Lookup(address)` already answers the other domain;
//   - the domain itself has a newer staged reverse entry - another address, or a tombstone - so the
//     bbolt record is not the current answer any more.
//
// In both cases the committed record is "not current", Create falls through to the retry/allocate
// path, and no success is reported from a mapping the staged state has already replaced.
func (s *Store) loadCommittedDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	address, loaded := s.loadCommittedStorageDomain(domain, isIPv6)
	if !loaded {
		return netip.Addr{}, false
	}
	if s.committedIsShadowed(domain, isIPv6, address) {
		return netip.Addr{}, false
	}
	return address, true
}

func (s *Store) loadCommittedStorageDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	if loader, ok := s.storage.(fakeIPCommittedLoader); ok {
		return loader.FakeIPLoadCommittedDomain(domain, isIPv6)
	}
	return s.storage.FakeIPLoadDomain(domain, isIPv6)
}

func (s *Store) committedIsShadowed(domain string, isIPv6 bool, address netip.Addr) bool {
	if loader, ok := s.storage.(fakeIPStagedLoader); ok {
		if owner, found := loader.FakeIPLoadStagedAddress(address); found && owner != domain {
			return true
		}
		if stagedAddress, found := loader.FakeIPLoadStagedDomain(domain, isIPv6); found && stagedAddress != address {
			return true
		}
		return false
	}
	// A storage without the split view: the pending-aware lookups still expose a rebind (forward
	// ownership) and a newer address. A tombstone is indistinguishable from absence there, but
	// queueFakeIP writes a tombstone only when the address is reassigned, which the forward check
	// already sees.
	if owner, ownerLoaded := s.storage.FakeIPLoad(address); ownerLoaded && owner != domain {
		return true
	}
	if stagedAddress, stagedLoaded := s.storage.FakeIPLoadDomain(domain, isIPv6); stagedLoaded && stagedAddress != address {
		return true
	}
	return false
}

// loadStagedDomain answers what is retained but not yet durable, as an address Create may retry.
func (s *Store) loadStagedDomain(domain string, isIPv6 bool) (netip.Addr, bool) {
	if loader, ok := s.storage.(fakeIPStagedLoader); ok {
		address, loaded := loader.FakeIPLoadStagedDomain(domain, isIPv6)
		if !loaded || !address.IsValid() {
			return netip.Addr{}, false
		}
		return address, true
	}
	return s.storage.FakeIPLoadDomain(domain, isIPv6)
}

// confirmIssued is the ONLY path that turns an address into a successful Create.
//
// It performs, under one critical section, the three steps that have to agree:
//
//  1. the durable write, when one is still owed (a staged mapping from a failed earlier write);
//  2. the ownership recheck against the storage's current view - the address must now be attributed
//     to the requesting domain, otherwise the write did not produce the mapping we are about to
//     promise;
//  3. the cross-generation ledger record, so the refusal that reads that ledger covers every
//     address Create ever returned - including one that only reached the disk on a retry. Before
//     this helper the retry path returned before the ledger block, so a successful retry was
//     invisible to the ledger (the fourth R79 counterexample).
//
// A failure at step 1 or 2 returns an error and records nothing: the ledger must never claim an
// address whose write or ownership check did not go through.
func (s *Store) confirmIssued(domain string, isIPv6 bool, address netip.Addr, write bool) (netip.Addr, error) {
	if write {
		if err := s.storage.FakeIPStore(address, domain); err != nil {
			return netip.Addr{}, E.Cause(err, "store fakeip record")
		}
	}
	// Ownership recheck: a storage that can answer (the cache file, the in-memory storage) must now
	// attribute the address to this domain. A storage that cannot answer at all - the counting double
	// in the cursor tests only records metadata - is not a counterexample to that; the check applies
	// where the answer exists, which includes every production storage.
	if owner, loaded := s.storage.FakeIPLoad(address); loaded && owner != domain {
		return netip.Addr{}, E.New("the fakeip address ", address, " is attributed to ", owner,
			" after the write, not to ", domain)
	}
	if protected := protectedOf(s, isIPv6); len(protected) > 0 {
		// The per-address set only feeds skipProtected, which only runs when there is inherited
		// issuance to step around; recording elsewhere would add an entry nobody reads.
		s.markIssued(address, isIPv6)
	}
	if s.ledger != nil {
		// The exact record: this is one address the store really handed out, so the ledger narrows
		// whatever the persisted cursor over-approximated at Start.
		s.ledger.RecordIssued(s.generationSequence, generationLive, address)
	}
	return address, nil
}

func (s *Store) Create(domain string, isIPv6 bool) (netip.Addr, error) {
	if s.storage == nil {
		// Before Start, or after a failed one, there is no storage to allocate from. A nil interface
		// would panic on the next line instead of returning the state error the caller can act on - the
		// same class the batch's Xray #6442 records, where a fake-DNS store queried before Start panicked.
		return netip.Addr{}, E.New("the fakeip store is not started")
	}
	s.addressAccess.Lock()
	defer s.addressAccess.Unlock()

	// Fast path: a committed mapping that the staged view does not shadow. confirmIssued rechecks
	// ownership and records it, so even this path cannot return an address that is not in the ledger.
	if address, loaded := s.loadCommittedDomain(domain, isIPv6); loaded {
		return s.confirmIssued(domain, isIPv6, address, false)
	}
	// A mapping that is only staged is NOT success: the write is retried at the same address, and the
	// caller gets either that write's success or its error.
	if address, staged := s.loadStagedDomain(domain, isIPv6); staged {
		return s.confirmIssued(domain, isIPv6, address, true)
	}

	if !isIPv6 && !s.inet4Current.IsValid() {
		return netip.Addr{}, E.New("missing IPv4 fakeip address range")
	} else if isIPv6 && !s.inet6Current.IsValid() {
		return netip.Addr{}, E.New("missing IPv6 fakeip address range")
	}
	// Advance and persist the cursor a whole window ahead of the addresses this
	// store is about to hand out, and then leave the metadata alone until the
	// window is exhausted. The allocation path therefore never depends on a
	// metadata write that could still be buffered when the process dies: whatever
	// point it dies at, the cursor on disk is already past every address issued in
	// this window, so a restart resumes past them instead of re-issuing addresses
	// that are still live.
	if s.reservedCount == 0 {
		metadata := &adapter.FakeIPMetadata{
			Inet4Range:   s.inet4Range,
			Inet6Range:   s.inet6Range,
			Inet4Current: s.inet4Current,
			Inet6Current: s.inet6Current,
		}
		for range reservedAddressCount {
			if metadata.Inet4Current.IsValid() {
				metadata.Inet4Current = nextAddress(s.inet4Range, s.inet4Last, metadata.Inet4Current)
			}
			if metadata.Inet6Current.IsValid() {
				metadata.Inet6Current = nextAddress(s.inet6Range, s.inet6Last, metadata.Inet6Current)
			}
		}
		err := s.storage.FakeIPSaveMetadata(metadata)
		if err != nil {
			// addressAccess is unlocked by the defer at the top of Create. Do not unlock it
			// again here: sync.Mutex.Unlock on an unlocked mutex is a fatal runtime error.
			return netip.Addr{}, E.Cause(err, "save fakeip metadata")
		}
		s.reservedCount = reservedAddressCount
	}
	var address netip.Addr
	var previous netip.Addr
	if !isIPv6 {
		previous = s.inet4Current
		address = nextAddress(s.inet4Range, s.inet4Last, s.inet4Current)
	} else {
		previous = s.inet6Current
		address = nextAddress(s.inet6Range, s.inet6Last, s.inet6Current)
	}
	// The wrap is the exhaustion event: the cursor moved BACKWARDS or came back to the address it was
	// on, so every address in the pool has been issued at least once in this generation. The `<=` is
	// not cosmetic: a pool with ONE issuable address (a /30 or a /128) wraps onto the same address
	// every time, and a strict `<` never saw that wrap - the review measured `/30 + refuse` handing
	// out `.2` twice with a nil error, which is exactly the silent rebind the policy exists to stop.
	//
	// Rebinding the oldest one is what makes a client that still holds it reach a different host, so
	// a policy may refuse here instead. The default is refuse (see the Store field); an unknown value
	// (a typo reaching the store directly) fails closed rather than silently rebinding.
	//
	// Only when there is no inherited issuance to step around: with protected intervals the path below
	// owns the decision and reports which interval blocked it, which is the message its own cases pin.
	if len(protectedOf(s, isIPv6)) == 0 &&
		s.exhaustion != ExhaustionWrap && previous.IsValid() && address.Compare(previous) <= 0 {
		if isIPv6 {
			return netip.Addr{}, E.New("the IPv6 fakeip range ", s.inet6Range,
				" is exhausted and its exhaustion policy refuses to rebind an address a client may "+
					"still hold")
		}
		return netip.Addr{}, E.New("the IPv4 fakeip range ", s.inet4Range,
			" is exhausted and its exhaustion policy refuses to rebind an address a client may "+
				"still hold")
	}
	// The previous generation's addresses stay protected for the whole life of this store, not just at
	// the first allocation.
	//
	// nextAddress wraps to the start of the pool once the cursor reaches the last address, so after the
	// free tail above a previous generation's issuance is used up, the naive candidate is exactly an
	// address a client may still hold. The re-review reproduced that: a /29 with two addresses
	// inherited from a /15 handed out .4, .5, .6 and then re-bound .2 to a fourth name. Skipping past
	// each protected interval keeps the promise at every allocation, and refusing when nothing safe
	// remains is the only alternative to the wrap - a refusal writes nothing, so no mapping is
	// corrupted.
	protected := s.inet4Protected
	if isIPv6 {
		protected = s.inet6Protected
	}
	if len(protected) > 0 {
		safeAddress, safe := s.skipProtected(address, protected, isIPv6)
		if !safe {
			if isIPv6 {
				return netip.Addr{}, E.New("the IPv6 fakeip range ", s.inet6Range,
					" has no address left that a previous generation did not issue; refusing to "+
						"re-bind one of them to a new domain")
			}
			return netip.Addr{}, E.New("the IPv4 fakeip range ", s.inet4Range,
				" has no address left that a previous generation did not issue; refusing to re-bind "+
					"one of them to a new domain")
		}
		address = safeAddress
	}
	// An issued address MUST be inside the configured range, and must not be the range's network or
	// broadcast address: `Contains` is what route/route.go uses to decide "this is a placeholder" and
	// to restore its domain, so an address outside it is handed on as a LITERAL destination and
	// dialled for real.
	//
	// It is reachable with a degenerate prefix. `nextAddress` wraps to `range.Addr().Next().Next()`,
	// which assumes at least two addresses above the network address: for a /31 or /32 (or a /127 or
	// /128) the wrap target itself is outside the range, so every allocation would return it. A
	// caller that configures such a range gets an error on the first query instead of a stream of
	// synthetic addresses that the router will treat as real ones.
	if !s.issuableAddress(address, isIPv6) {
		if isIPv6 {
			return netip.Addr{}, E.New("the IPv6 fakeip range ", s.inet6Range,
				" has no issuable address; it must contain more than one address")
		}
		return netip.Addr{}, E.New("the IPv4 fakeip range ", s.inet4Range,
			" has no issuable address; it must contain more than one address")
	}
	// Only an admitted allocation advances the cursor or consumes a slot of the reservation window.
	// The refusal paths above must leave both untouched: advancing the cursor to the wrapped
	// candidate before the exhaustion check made the first refusal leave it at the pool head, so
	// the very next call saw a forward move and handed the same exhausted addresses out again.
	s.reservedCount--
	if isIPv6 {
		s.inet6Current = address
	} else {
		s.inet4Current = address
	}
	// The mapping MUST be durable before Create returns. The address is already being handed to the
	// application that asked for it, and a client holds the answer for a DNS TTL that spans a daemon
	// restart, so a mapping that only exists in the cache file's in-memory pending batch is lost by
	// an exit before the background flush - the address then survives only as a cursor reservation
	// that stops it being re-issued, and the domain it stood for is unrecoverable.
	//
	// This is the other half of upstream 936a7bcd2 ("persist FakeIP records synchronously ... retain
	// failed cache flushes"). The fork had absorbed the retention half (CacheFile.flush merges a
	// failed batch back) but still queued the mapping with FakeIPStoreAsync, so the retention was
	// only reachable from Close. Measured by
	// TestAMappingCreatedBeforeAnAbnormalExitSurvivesARestart: with the async call the restarted
	// store finds no mapping; with this call it finds the same domain.
	//
	// confirmIssued owns the write, the ownership recheck and the ledger record as one critical
	// section, so this path cannot report an address that is not written and recorded.
	return s.confirmIssued(domain, isIPv6, address, true)
}

// protectedOf is the inherited-issuance snapshot for one family, as Create uses it.
func protectedOf(s *Store, isIPv6 bool) []adapter.FakeIPIssuanceInterval {
	if isIPv6 {
		return s.inet6Protected
	}
	return s.inet4Protected
}

func (s *Store) Lookup(address netip.Addr) (string, bool) {
	if s.storage == nil {
		// See Create: a query before Start must answer "not ours", not panic on a nil interface.
		return "", false
	}
	return s.storage.FakeIPLoad(address)
}

// issuableAddress reports whether an allocated address may be handed to a client at all.
//
// Two things are required, and both are about the address being USABLE as a placeholder rather than
// merely present in the arithmetic: it must be inside its configured range (route/route.go's
// `Contains` is the only thing that makes the address recognizable as one of ours), and it must be a
// host address rather than the range's network or broadcast address.
func (s *Store) issuableAddress(address netip.Addr, isIPv6 bool) bool {
	addressRange := s.inet4Range
	last := s.inet4Last
	if isIPv6 {
		addressRange = s.inet6Range
		last = s.inet6Last
	}
	if !addressRange.IsValid() || !address.IsValid() {
		return false
	}
	if !addressRange.Contains(address) {
		return false
	}
	if address == addressRange.Addr() || address == last {
		return false
	}
	return true
}

func (s *Store) Reset() error {
	if s.storage == nil {
		return E.New("the fakeip store is not started")
	}
	return s.storage.FakeIPReset()
}
