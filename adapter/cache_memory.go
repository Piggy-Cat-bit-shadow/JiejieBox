package adapter

import "sync/atomic"

// MemoryCacheTrimReceipt is the owner's report for one "shrink the rebuildable in-memory cache
// toward a byte target" action. It is a pure value: no file, socket, timer or goroutine is involved
// in producing or reading it, so a scheduler can carry it across the decision boundary without
// depending on the DNS package.
//
// It deliberately separates the three questions a memory director has to tell apart:
//
//   - did the owner actually run (Executed) and did it have a target that could be acted on;
//   - what did the ledger stop retaining (EvictedEntries / EvictedBytes), and is that the whole
//     story before/after (LimitBefore/After, UsedBefore/After);
//   - if the target was not reached, why (Reason, AtTarget, ProtectedOptimistic).
//
// EvictedBytes is a BELIEVED number: the sum of the existing per-entry budget estimates for the
// entries this call removed. It is not a measured heap size, a page count or a claim that RSS fell.
// PagesReturned is deliberately absent: this package cannot observe page reclamation, and a
// scheduler that needs that fact must take it from its own fresh process measurement.
type MemoryCacheTrimReceipt struct {
	// Executed is true only when a real in-memory cache existed and the target was actionable.
	// A disabled or persistent-only cache (or an invalid target) is Executed=false with a Reason.
	// A call that ran and found the target already satisfied is Executed=true with zero evictions.
	Executed bool
	// Reason is one of the MemoryCacheTrimReason* values below.
	Reason string
	// TargetBytes is the byte budget the caller asked for. Reflected even when not executed.
	TargetBytes int64

	// LimitBefore/LimitAfter are the effective byte-budget limits around the call.
	LimitBefore int64
	LimitAfter  int64
	// ConfiguredLimitBytes is the immutable limit derived from configuration (CacheBytes, or the
	// capacity-derived value). RestoreMemoryCacheBudget returns to exactly this value.
	ConfiguredLimitBytes int64
	// UsedBefore/UsedAfter are the byte ledger's charged total around the call.
	UsedBefore int64
	UsedAfter  int64
	// EntriesBefore/EntriesAfter count the exact and name-level negative caches together.
	EntriesBefore int
	EntriesAfter  int

	// EvictedEntries is the number of entries this call actually removed. Entries which were
	// already gone when the removal was attempted (a concurrent reader removed a lapsed entry)
	// are not counted here: the boolean returned by the cache removal is the evidence.
	EvictedEntries         int
	EvictedExactEntries    int
	EvictedNegativeEntries int
	// EvictedExpiredEntries is the subset of EvictedEntries that was already unservable (past
	// its lifetime and, for an optimistic exact entry, past its optimistic window).
	EvictedExpiredEntries int
	// EvictedBytes is the believed number: the sum of estimateDNSResponseBytes for the values this
	// call removed. It is an estimate of retained heap, not a measurement of pages returned.
	EvictedBytes int64
	// ProtectedOptimistic is the number of optimistic-window stale exact entries still present
	// after the call. They are still servable, so they are never evicted to reach a target.
	ProtectedOptimistic int
	// AtTarget reports UsedAfter <= TargetBytes at the end of the call.
	AtTarget bool
	// ExcessReleases is the budget's cumulative accounting-defect counter when the receipt was
	// produced. A non-zero value means an OnEvict release did not match a recorded charge; it is
	// reported rather than hidden because it changes how much the ledger can be trusted.
	ExcessReleases uint64
	// Optimistic reports whether the optimistic (stale-while-revalidate) policy is in force.
	Optimistic bool

	// PolicyGeneration and NetworkGeneration are the client's generations observed when the
	// receipt was produced. A scheduler compares them with its own observation before crediting
	// the receipt to the current instance/epoch. Trim itself advances neither.
	PolicyGeneration  uint64
	NetworkGeneration uint64

	// ReverseMappingExpired is the number of already-expired address-to-name mappings the
	// Router-level entry point removed from the separate reverse-mapping cache. That cache is
	// not part of the byte ledger and has no byte estimate, so these entries are counted here
	// and are deliberately NOT included in EvictedEntries or EvictedBytes. Valid mappings and
	// the generations are untouched.
	ReverseMappingExpired int
}

// MemoryCacheStats is a read-only snapshot of the rebuildable in-memory cache's ledger, for a
// scheduler deciding whether an action is worth emitting. It is pure data for the same reason as
// MemoryCacheTrimReceipt.
type MemoryCacheStats struct {
	Available            bool
	Optimistic           bool
	LimitBytes           int64
	ConfiguredLimitBytes int64
	UsedBytes            int64
	PeakBytes            int64
	ExactEntries         int
	NegativeEntries      int
	Refused              uint64
	ExcessReleases       uint64
	PolicyGeneration     uint64
	NetworkGeneration    uint64
}

// The closed vocabulary for MemoryCacheTrimReceipt.Reason.
const (
	// MemoryCacheTrimReasonNoMemoryCache: no in-memory cache exists (disabled, or only a persistent
	// backend was configured for exact answers and the negative cache is absent too).
	MemoryCacheTrimReasonNoMemoryCache = "no-memory-cache"
	// MemoryCacheTrimReasonInvalidTarget: a negative byte target was supplied; nothing was touched.
	MemoryCacheTrimReasonInvalidTarget = "invalid-target"
	// MemoryCacheTrimReasonWithinTarget: the call ran, the ledger was already at or below the
	// target (the limit may still have been lowered), and no entry was evicted.
	MemoryCacheTrimReasonWithinTarget = "within-target"
	// MemoryCacheTrimReasonTargetReached: entries were really evicted and UsedAfter <= TargetBytes.
	MemoryCacheTrimReasonTargetReached = "target-reached"
	// MemoryCacheTrimReasonProtectedOptimistic: the target was not reached because the only
	// entries left are optimistic-window stale answers the read path still serves. They are
	// retained by contract and reported; a caller wanting them gone must wait for the window to
	// lapse (after which a normal trim or TrimExpiredCaches can remove them).
	MemoryCacheTrimReasonProtectedOptimistic = "protected-optimistic"
	// MemoryCacheTrimReasonTargetUnreached: UsedAfter > TargetBytes with no optimistic protection;
	// the ledger did not fall as far as requested. This is a defect-shaped outcome to investigate
	// (concurrent readers can also have released entries; compare UsedBefore/After and
	// ExcessReleases), never a claim of success.
	MemoryCacheTrimReasonTargetUnreached = "target-unreached"
	// MemoryCacheTrimReasonStaleGeneration: the caller supplied the generation pair it observed
	// when selecting the trim, and the owner's current pair was different when the operation ran
	// under the owner's lock. Nothing was changed: no limit, no entry and no ledger amount.
	MemoryCacheTrimReasonStaleGeneration = "stale-generation"
	// MemoryCacheTrimReasonPermissionRevoked: the execution permit the scheduler carried is not
	// the owner's currently published permit (or was revoked before the owner's lock). Nothing was
	// changed: no limit, no entry, no ledger amount.
	MemoryCacheTrimReasonPermissionRevoked = "permission-revoked"
	// MemoryCacheTrimReasonRestored: RestoreMemoryCacheBudget ran and the effective limit is
	// back at ConfiguredLimitBytes.
	MemoryCacheTrimReasonRestored = "restored"
)

// MemoryCacheTrimmer is the optional owner capability for shrinking rebuildable in-memory caches
// to an explicit byte target. It is distinct from CacheMemoryReleaser: that interface may only
// drop entries the read path already refuses, while this one may also evict live-but-rebuildable
// entries once a scheduler has decided the pressure justifies the extra upstream exchanges.
//
// Contract for an implementation:
//
//   - Lowering the effective byte limit and evicting real entries (dead entries first, then the
//     oldest live ones) must be observable in the ledger. Merely changing a reported limit is not a
//     release.
//   - Optimistic-window stale entries are still servable and must not be evicted to reach a target;
//     report them via ProtectedOptimistic and AtTarget=false instead.
//   - Persistent stores, FakeIP state, in-flight exchanges, the network/policy generations and any
//     platform DNS hooks must be left alone. Trimming is memory-only.
//   - RestoreMemoryCacheBudget raises the effective limit back to the configured maximum; it never
//     raises it above that, and it evicts nothing.
//
// The receipt must be safe to produce without I/O so a scheduler can drop it into an action record.
type MemoryCacheTrimmer interface {
	// TrimMemoryCache shrinks the byte-budgeted in-memory caches toward targetBytes. See
	// MemoryCacheTrimReceipt for field semantics and Reason for the outcome vocabulary.
	TrimMemoryCache(targetBytes int64) MemoryCacheTrimReceipt
	// RestoreMemoryCacheBudget returns the effective byte limit to the configured maximum after a
	// trim. It does not re-admit evicted entries; it only makes the capacity available again.
	RestoreMemoryCacheBudget() MemoryCacheTrimReceipt
	// MemoryCacheStats returns a read-only snapshot of the in-memory cache ledger.
	MemoryCacheStats() MemoryCacheStats
}

// MemoryCacheGenerationTrimmer is the optional generation-checked extension of
// MemoryCacheTrimmer. A scheduler that selected a trim from a MemoryCacheStats snapshot can
// pass that snapshot's PolicyGeneration/NetworkGeneration here.
//
// The implementation MUST make the generation comparison and the whole limit/entry change one
// owner critical section: a pair that is no longer current must return Executed=false with
// Reason=MemoryCacheTrimReasonStaleGeneration and change nothing (no limit lowering, no
// eviction, no ledger or reverse-mapping change). This is stronger than checking a receipt's
// generations after the call: the old action must not evict anything at all.
type MemoryCacheGenerationTrimmer interface {
	MemoryCacheTrimmer
	// TrimMemoryCacheIfGeneration is TrimMemoryCache only if the owner's current
	// (policyGeneration, networkGeneration) equals the expected pair. The comparison is made
	// while holding the owner's ledger lock together with the evictions.
	TrimMemoryCacheIfGeneration(targetBytes int64, policyGeneration, networkGeneration uint64) MemoryCacheTrimReceipt
}

// MemoryCacheExecutionPermit is the scheduler-issued permission a DNS owner checks under its own
// lock immediately before a trim or restore changes anything. The carry permit names the shared
// authorization gate (Gate) that the scheduler updates directly under its own state lock. The
// owner claims an action by loading that gate inside its owner lock: a revocation that is already
// in the gate wins and refuses the old permit; a revocation stored after that load is after the
// claim and does not undo the real result.
//
//	Instance          the Service/timer instance that issued the permit (old instances differ);
//	PermissionVersion a globally monotonic epoch; each revocation/re-grant gets a new value;
//	Level             0=Normal, 1=Armed, 2=Critical (the resourceguard.Level numeric values);
//	AuthorityVersion  the effective budget authorization version observed with Level;
//	PolicyGeneration / NetworkGeneration are the DNS resource generations observed with it.
//	Gate              the shared atomic authorization slot; nil keeps the legacy owner-private
//	                 publication path used by older callers/tests.
//
// Publishing/revoking is a single atomic store done by the scheduler without taking the owner's
// locks, so it can run while an owner is validating or executing without lock-order inversion.
// The owner never calls back into the scheduler or Authority while holding its lock.
type MemoryCacheExecutionPermit struct {
	Instance          uint64
	PermissionVersion uint64
	Level             uint8
	AuthorityVersion  uint64
	PolicyGeneration  uint64
	NetworkGeneration uint64
	Gate              *MemoryCacheExecutionGate
}

// MemoryCacheExecutionGate is the one synchronization boundary between the scheduler's
// revocation/regrant and an owner's claim of an action. It is zero-value ready and lock-free.
//
// The scheduler must write it DIRECTLY, inside the same t.access/style state critical section
// that computes the new permit, not only through a notification callback that can be delayed or
// stuck after that lock is released. The owner loads Current under its own lock together with
// the mutation. The atomic load/store is the ordering fact:
//
//   - a Publish/Revoke that happened before the owner's load is observed (old permit refused);
//   - an owner load that saw the matching permit has claimed the action; a later store is too
//     late and the real result is reported and re-measured.
//
// Neither Publish nor Revoke takes an owner lock or calls back into the scheduler/Authority.
type MemoryCacheExecutionGate struct {
	state atomic.Pointer[memoryCacheExecutionGateState]
}

type memoryCacheExecutionGateState struct {
	permit  *MemoryCacheExecutionPermit
	highest uint64
}

// Publish stores permit unless this gate has ever accepted/revoked an equal or newer
// PermissionVersion. The highest-seen version survives Revoke, so a delayed older notification
// can neither overwrite a newer authorization nor resurrect a revoked one. A re-grant must use a
// strictly higher PermissionVersion.
func (g *MemoryCacheExecutionGate) Publish(permit MemoryCacheExecutionPermit) {
	for {
		current := g.state.Load()
		if current != nil && current.highest >= permit.PermissionVersion {
			return
		}
		permitCopy := permit
		next := &memoryCacheExecutionGateState{permit: &permitCopy, highest: permit.PermissionVersion}
		if g.state.CompareAndSwap(current, next) {
			return
		}
	}
}

// Revoke atomically withdraws the gate while keeping its highest PermissionVersion as a floor:
// a delayed older Publish cannot resurrect the permit. It never waits for an owner lock; an owner
// load after this store sees no current permit and refuses the action.
func (g *MemoryCacheExecutionGate) Revoke() {
	for {
		current := g.state.Load()
		if current == nil || current.permit == nil {
			return
		}
		next := &memoryCacheExecutionGateState{highest: current.highest}
		if g.state.CompareAndSwap(current, next) {
			return
		}
	}
}

// Current returns the permit the gate holds now, and whether one is held.
func (g *MemoryCacheExecutionGate) Current() (MemoryCacheExecutionPermit, bool) {
	current := g.state.Load()
	if current == nil || current.permit == nil {
		return MemoryCacheExecutionPermit{}, false
	}
	return *current.permit, true
}

// MemoryCachePermitTrimmer is the optional permit-aware extension of MemoryCacheTrimmer used by
// the memory director for the DNS in-memory cache. The scheduler publishes the latest permit and
// passes that same value with every trim/restore. The owner MUST, while holding the same locks as
// the ledger change, require:
//
//   - the permit equals the current gate value when Gate is non-nil (revocation is a newer atomic
//     permit store done by the scheduler directly, not a delayed notification), otherwise the
//     legacy owner-private currently published permit;
//   - its PolicyGeneration/NetworkGeneration still equal the owner's current generations;
//   - the operation fits the permit Level (trim requires Armed or Critical; restore requires
//     below Critical).
//
// If any check fails, return Executed=false with Reason=permission-revoked (or stale-generation)
// and change NOTHING. If all checks pass the owner has started; a revocation published after that
// comparison does not undo the real result (the scheduler records the receipt and re-measures).
// PublishMemoryCachePermit ignores a permit with a lower PermissionVersion than the current one.
type MemoryCachePermitTrimmer interface {
	MemoryCacheGenerationTrimmer
	PublishMemoryCachePermit(permit MemoryCacheExecutionPermit)
	RevokeMemoryCachePermit()
	TrimMemoryCacheWithPermit(targetBytes int64, permit MemoryCacheExecutionPermit) MemoryCacheTrimReceipt
	RestoreMemoryCacheBudgetWithPermit(permit MemoryCacheExecutionPermit) MemoryCacheTrimReceipt
}
