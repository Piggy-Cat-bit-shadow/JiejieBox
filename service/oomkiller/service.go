package oomkiller

import (
	"context"
	"sync/atomic"
	"time"

	"github.com/sagernet/sing-box/adapter"
	boxService "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/common/buildgate"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/urltest"
	boxConstant "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-tun"
	E "github.com/sagernet/sing/common/exceptions"
	"github.com/sagernet/sing/service"
)

func RegisterService(registry *boxService.Registry) {
	boxService.Register[option.OOMKillerServiceOptions](registry, boxConstant.TypeOOMKiller, NewService)
}

type Service struct {
	boxService.Adapter
	ctx         context.Context
	logger      log.ContextLogger
	network     adapter.NetworkManager
	connections adapter.ConnectionManager
	recorder    *Recorder
	timerConfig timerConfig
	// adaptiveTimer is set once when the service starts and read from the daemon's
	// CloseAllConnections RPC goroutine. An atomic pointer, not a plain field: the daemon publishes
	// the instance before Start() runs, so a close-all during startup can reach this read while
	// startTimer writes it, and a plain field would be a data race with a nil/partial timer.
	adaptiveTimer atomic.Pointer[adaptiveTimer]
	pressure      atomic.Uint32
	// postCloseRequests counts explicit close-all reclaim requests DELIVERED to this instance,
	// including the ones its platform policy declines (a non-NetworkExtension build) and the ones
	// merged into an armed pass. It is the delivery half of the daemon wiring: the pass itself is
	// reported by the reclaim record's post-close kind, and this counter is what lets the daemon
	// path be asserted on a platform where the policy legitimately refuses. It schedules nothing.
	postCloseRequests atomic.Uint64
	// guard is the admission policy for expensive creations, or nil when this build has no
	// process budget to protect. See NewService for the only condition that installs one.
	guard *resourceguard.Guard
	// authority is the NE-only versioned budget snapshot the guard reads its Level from. It is
	// nil on every other platform, where the legacy pressure-closure Guard remains unchanged.
	// The oomkiller poll publishes this observation's level/valid into it before advancing the
	// guard, so GrowthBudget/buildgate/deferred readers cannot stay on a stale applied level.
	authority *resourceguard.BudgetAuthority
	// lifecycleGeneration is this Service object's process-unique budget generation. It is
	// allocated in NewService and stamped into the Authority's initial snapshot and every valid
	// publication. Tickets/waiters from an older Service belong to that older Authority and its
	// generation; Stop is terminal for it, and a reload's new Service gets a fresh identity.
	lifecycleGeneration uint64
	// budgetPublishErrors counts failed BudgetAuthority.Publish calls from this Service's timer
	// publishers. Publish failures are also logged at Error and exposed in guard metadata; the
	// last-safe Authority snapshot is not replaced by a rejected publication.
	budgetPublishErrors atomic.Uint64
	// reclaim observes what the memory-reclaim executor actually did. It owns no policy and cannot
	// start a pass; it is the bounded record the report reads. See reclaim_observation.go.
	reclaim *reclaimObserver
	// diagnostics is the optional additive memory-diagnostics feed. It is nil until
	// EnableMemoryDiagnostics installs one; nil means every old path stays cost-free.
	diagnostics atomic.Pointer[MemoryDiagnosticObserver]
	// powerReportHooks is the optional Power Report observer pair installed by daemon wiring.
	// It is shared by the current and future adaptiveTimers; nil keeps every old path unchanged.
	powerReportHooks atomic.Pointer[powerReportHooks]
}

// EnableMemoryDiagnostics installs (or replaces) the optional read-only diagnostics feed for this
// Service and its current/new timer. sink may be nil to keep only the bounded in-process
// snapshot; see MemoryDiagnosticSink for the non-blocking callback contract. It schedules no work
// and changes no policy. Call it before Start for a deterministic enable.
func (s *Service) EnableMemoryDiagnostics(sink MemoryDiagnosticSink) *MemoryDiagnosticObserver {
	observer := newMemoryDiagnosticObserver(sink)
	s.diagnostics.Store(observer)
	if timer := s.adaptiveTimer.Load(); timer != nil {
		timer.diagnostics.Store(observer)
	}
	return observer
}

// DisableMemoryDiagnostics removes the optional feed from this Service and its current timer.
// It exists for a runtime Power Report switch-off: closing the recorder alone must also stop
// the producer-side staging (the per-poll offer snapshot and the bounded ring/pending copy)
// instead of leaving it feeding a recorder that is no longer there. A later
// EnableMemoryDiagnostics installs a fresh observer; a timer that starts in between does not
// inherit one. It schedules no work and changes no policy.
func (s *Service) DisableMemoryDiagnostics() {
	// Finalize the observer while its sink is still attached: seal any trailing repeated-Offer
	// aggregate and deliver ready events before the feed is detached. This is a no-op when the
	// sink/recorder is already stopping; Snapshot still retains the sealed aggregate regardless.
	if observer := s.diagnostics.Load(); observer != nil {
		observer.Finalize()
	}
	s.diagnostics.Store(nil)
	if timer := s.adaptiveTimer.Load(); timer != nil {
		timer.diagnostics.Store(nil)
	}
}

// MemoryDiagnostics returns the observer installed by EnableMemoryDiagnostics, or nil. A nil
// observer is the default (off) state; it can be distinguished from an enabled empty snapshot.
func (s *Service) MemoryDiagnostics() *MemoryDiagnosticObserver {
	return s.diagnostics.Load()
}

// PacketFlowBridgeGeneration returns the bridge generation named by the latest actual Apple
// policy receipt, or zero when no applied receipt has named one yet. It is read-only and used by
// the off-worker optional snapshot reader to reject a bridge replaced under the same Box UUID.
func (s *Service) PacketFlowBridgeGeneration() uint64 {
	if s == nil {
		return 0
	}
	timer := s.adaptiveTimer.Load()
	if timer == nil {
		return 0
	}
	timer.access.Lock()
	defer timer.access.Unlock()
	if !timer.memoryDirectorApplePolicyHasOutcome {
		return 0
	}
	return timer.memoryDirectorApplePolicyLastOutcome.BridgeGeneration
}

var serviceLifecycleGenerationSeq atomic.Uint64

func NewService(ctx context.Context, logger log.ContextLogger, tag string, options option.OOMKillerServiceOptions) (adapter.Service, error) {
	memoryLimit, mode := resolvePolicyMode(ctx, options)
	return newServiceWithMode(ctx, logger, tag, options, memoryLimit, mode)
}

// newServiceWithMode is the constructor body with the resolved policy mode supplied explicitly.
// NewService is its only production caller; tests use the same path to build a NetworkExtension
// Service on a host where resolvePolicyMode cannot select that mode. Every call allocates a fresh
// lifecycle generation before any Authority exists.
func newServiceWithMode(ctx context.Context, logger log.ContextLogger, tag string, options option.OOMKillerServiceOptions, memoryLimit uint64, mode policyMode) (adapter.Service, error) {
	config, err := buildTimerConfig(options, memoryLimit, mode, options.KillerDisabled)
	if err != nil {
		return nil, err
	}
	s := &Service{
		Adapter:             boxService.NewAdapter(boxConstant.TypeOOMKiller, tag),
		ctx:                 ctx,
		logger:              logger,
		network:             service.FromContext[adapter.NetworkManager](ctx),
		connections:         service.FromContext[adapter.ConnectionManager](ctx),
		recorder:            service.FromContext[*Recorder](ctx),
		timerConfig:         config,
		reclaim:             newReclaimObserver(),
		lifecycleGeneration: serviceLifecycleGenerationSeq.Add(1),
	}
	service.MustRegister[*Service](ctx, s)
	// The reclaim record is contributed under its own top-level key, next to the client's document
	// and next to the admission guard's. Registration is unconditional on a recorder existing, for
	// the same reason the report itself is: a build without a recorder has nowhere to write, and one
	// with a recorder gets the same additive key whether or not this process has a strict budget.
	if s.recorder != nil {
		s.recorder.SetExtraMetadata("memoryReclaim", s.reclaimMetadata)
	}
	// The residency inventory is contributed the same way and for the same reason: an additive
	// top-level key produced at write time from the owner that can actually answer. The producer is
	// looked up lazily, because the reference manager registers itself while starting - after this
	// service is constructed - and a build with no started box simply reports no key.
	if s.recorder != nil {
		s.recorder.SetExtraMetadata("residency", s.residencyMetadata)
	}
	// The object-identity ledger is the second half of the same question, contributed as its own key.
	// It is DELIBERATELY not folded into "residency": that key's contract says its numbers are
	// owner-reach and not resource counts, and mixing real object counts into it would restore the
	// exact misreading the contract exists to prevent. A reader that wants "how much is resident"
	// reads this key; a reader that wants "who can be asked" reads the other.
	if s.recorder != nil {
		s.recorder.SetExtraMetadata("objectResidency", s.objectResidencyMetadata)
	}
	// And the build reservation, which is the third ledger the audit asks to be readable from one
	// entry: creation admission ("resourceGuard"), parked builds (this key's queue/wait/waiters) and
	// residency ("objectResidency"). The gate is looked up lazily because the Box installs it on the
	// construction context before this service exists; a build with no gate writes no key.
	if s.recorder != nil {
		s.recorder.SetExtraMetadata("buildGate", s.buildGateMetadata)
	}
	// The relay copy-growth budget is the third admission ledger: it owns the grown-buffer
	// units of the stream copy path, which is a different resource from the creation gate and
	// the build overlap. Its counters already exist on resourceguard.GrowthBudget; this only
	// makes the snapshot readable next to the other two (additive, no new sampler).
	if s.recorder != nil {
		s.recorder.SetExtraMetadata("growthBudget", s.growthBudgetMetadata)
	}
	// The queue ledger is the measurement side of the same question (audit Q08/Q15): how many rounds
	// and probes are running, how many are WAITING, and what the round queue's bound is. Without it a
	// reader can see the build reservation and the resident objects but not the one queue whose growth
	// the audit measured. It is contributed as its own key for the same reason as the others.
	if s.recorder != nil {
		s.recorder.SetExtraMetadata("queueLedger", s.queueMetadata)
	}
	// The admission guard is installed ONLY for a Network Extension with a process budget.
	//
	// That condition, and not "a memory limit was configured", is what makes this safe to
	// ship: a desktop or Android process has no 50 MiB ceiling to police, and imposing
	// admission there would trade throughput for a limit the platform does not enforce. The
	// guard is registered in the context so protocol code reads the POLICY OWNER's decision
	// instead of deciding for itself whether it is running inside a Network Extension.
	if mode == policyModeNetworkExtension {
		s.authority = resourceguard.NewBudgetAuthorityWithGeneration(s.lifecycleGeneration)
		s.guard = resourceguard.NewGuardWithAuthority(resourceguard.DefaultNetworkExtensionConfig(), s.authority)
		service.MustRegister[*resourceguard.Guard](ctx, s.guard)
		if s.recorder != nil {
			s.recorder.SetExtraMetadata("resourceGuard", s.guardMetadata)
		}
	}
	return s, nil
}

// guardLevel maps the legacy timer pressure atom onto the admission levels. It is kept for
// builds without a BudgetAuthority; a NetworkExtension Service's authority-mode consumers read
// the accepted Authority snapshot through Guard.Level or MemoryPressure instead. The mapping
// is deliberately total: an unknown legacy value is treated as normal rather than as pressure,
// because refusing traffic on an unrecognised state would turn a wiring mistake into an outage.
func (s *Service) guardLevel() resourceguard.Level {
	return guardLevelForPressure(tun.MemoryPressure(s.pressure.Load()))
}

// guardLevelForPressure is the single pressure-to-budget-level mapping used by both the legacy
// guardLevel read and the poll's authority publication. Keeping one function makes it impossible
// for the service's published snapshot to disagree with the mapping its legacy callers test.
func guardLevelForPressure(pressure tun.MemoryPressure) resourceguard.Level {
	switch pressure {
	case tun.MemoryPressureCritical:
		return resourceguard.LevelCritical
	case tun.MemoryPressureWarning:
		return resourceguard.LevelArmed
	default:
		return resourceguard.LevelNormal
	}
}

// memoryPressureForBudgetLevel is the read-only projection used when a TUN asks for pressure from
// a Service with a BudgetAuthority. Only the three documented budget levels select pressure; a
// malformed value stays Normal, matching guardLevelForPressure's total default. Neither Valid nor
// GenerationActive participates in this mapping: the Authority has already applied invalid-sample
// tightening and last-safe retention to Level, and Stop must not reopen an owner gate.
func memoryPressureForBudgetLevel(level resourceguard.Level) tun.MemoryPressure {
	switch level {
	case resourceguard.LevelCritical:
		return tun.MemoryPressureCritical
	case resourceguard.LevelArmed:
		return tun.MemoryPressureWarning
	default:
		return tun.MemoryPressureNone
	}
}

// BudgetAuthority returns the NE budget authority this service publishes into, or nil for a
// non-NetworkExtension build. Read-only callers (and tests) use Snapshot for the current version.
func (s *Service) BudgetAuthority() *resourceguard.BudgetAuthority {
	if s == nil {
		return nil
	}
	return s.authority
}

// GuardStats reports the admission counters, or the zero value when this build has no guard.
//
// It exists so a pressure report can say not only "the process was at 47 MiB" but "the
// admission policy refused N creations and the peak in flight was M": the first is a symptom,
// the second is what the system did about it.
func (s *Service) GuardStats() resourceguard.GuardStats {
	if s.guard == nil {
		return resourceguard.GuardStats{}
	}
	return s.guard.Stats()
}

// guardMetadata renders the guard's counters for the OOM report's metadata document.
//
// # Why it is a map and not a struct
//
// The report schema belongs to the client, and this package must not extend it. A key the client
// does not know is ignored by every existing reader, which is what makes the addition safe; a
// struct with tags would be a second schema to keep in step with the first.
//
// It returns nil when there is no guard, so a platform without a NetworkExtension budget writes
// exactly the document it wrote before.
func (s *Service) guardMetadata() any {
	if s.guard == nil {
		return nil
	}
	stats := s.guard.Stats()
	gate := stats.Gate
	return map[string]any{
		"level":       stats.Level.String(),
		"transitions": stats.Transitions,
		// Budget generation identity for the snapshot this guard reports: the authorization
		// Version (changes only on policy/generation), the every-Publish SampleSeq, validity and
		// the active instance generation. Legacy pressure-source guards report their zero values.
		"budgetVersion":          stats.BudgetVersion,
		"budgetSampleSeq":        stats.BudgetSampleSeq,
		"budgetValid":            stats.BudgetValid,
		"budgetGeneration":       stats.BudgetGeneration,
		"budgetGenerationActive": stats.BudgetGenerationActive,
		"budgetPublishErrors":    s.budgetPublishErrors.Load(),
		"limit":                  gate.Limit,
		"queueLimit":             gate.QueueLimit,
		"waitBudgetMs":           gate.WaitBudget.Milliseconds(),
		"inflight":               gate.Inflight,
		"waiters":                gate.Waiters,
		"maxInflight":            gate.MaxInflight,
		"requested":              gate.Requested,
		"admitted":               gate.Admitted,
		"queued":                 gate.Queued,
		"refused":                gate.Refused,
		"timedOut":               gate.TimedOut,
		"canceled":               gate.Canceled,
		"released":               gate.Released,
		// The fast-fail policy is reported separately from the capacity counters: "the limit
		// refused 3" and "starting 12 more would have been wasted" are different events, and a
		// reader must not have to infer one from the other.
		"rateDelayMs":      stats.Rate.Delay.Milliseconds(),
		"rateWindows":      stats.Rate.Windows,
		"rateDelayed":      stats.Rate.Delayed,
		"rateRefused":      stats.Rate.Refused,
		"rateFastFailures": stats.Rate.FastFailures,
		"rateRecovered":    stats.Rate.Recovered,
	}
}

// growthBudgetMetadata renders the route copy-growth budget for the OOM report. The numbers are
// the existing resourceguard.GrowthBudget snapshot's own counters (the same snapshot the copy
// seam consults), not a byte estimate: in ordinary mode a unit is one grown read buffer and a
// vectorised direction holds DefaultBatchSize units; geometry has its own fixed account. A
// manager without an installed growth budget writes no key, and TicketMode is the caller's
// evidence of whether the ledger is the Authority-backed ticket mode or the legacy counters.
func (s *Service) growthBudgetMetadata() any {
	if s == nil || s.connections == nil {
		return nil
	}
	provider, isProvider := s.connections.(adapter.GrowthBudgetStatsProvider)
	if !isProvider {
		return nil
	}
	stats, known := provider.GrowthBudgetStats()
	if !known {
		return nil
	}
	return map[string]any{
		"measure":                 "growth-budget-units",
		"unit":                    "grown-buffer units (about 64 KiB each), not bytes",
		"level":                   stats.Level.String(),
		"flows":                   stats.Flows,
		"reserve":                 stats.Reserve,
		"inUse":                   stats.InUse,
		"reservedInUse":           stats.ReservedInUse,
		"peak":                    stats.Peak,
		"granted":                 stats.Granted,
		"released":                stats.Released,
		"refused":                 stats.Refused,
		"geometryNeeded":          stats.GeometryNeeded,
		"doubleReleases":          stats.DoubleReleases,
		"ticketMode":              stats.TicketMode,
		"budgetVersion":           stats.BudgetVersion,
		"budgetSampleSeq":         stats.BudgetSampleSeq,
		"budgetGeneration":        stats.BudgetGeneration,
		"budgetGenerationActive":  stats.BudgetGenerationActive,
		"ticketGranted":           stats.TicketGranted,
		"ticketCommitted":         stats.TicketCommitted,
		"ticketCancelled":         stats.TicketCancelled,
		"ticketRefused":           stats.TicketRefused,
		"ticketStale":             stats.TicketStale,
		"ticketGenerationRejects": stats.TicketGenerationRejects,
		"ticketReleased":          stats.TicketReleased,
		"ticketOpen":              stats.TicketOpen,
		"geometryLimit":           stats.GeometryLimit,
		"geometryInUse":           stats.GeometryInUse,
		"geometryGranted":         stats.GeometryGranted,
		"geometryRefused":         stats.GeometryRefused,
	}
}

// reclaimMetadata renders the reclaim executor's bounded record for the OOM report's metadata
// document.
//
// # Why this is separate from the events stream
//
// events.jsonl records the events that CHANGE what the report reader must explain: start, stop,
// state transitions, resets and snapshots. A reclaim pass can run many times without changing any of
// those, so writing each one there would grow the report with rows nobody asked for. The metadata
// key answers the other question - "what has the executor been doing lately, and did it pay" - with
// a fixed-size recent ring plus totals, and it is only as fresh as the document's rewrite cadence.
//
// It returns nil when there is no observer, so a platform without a reclaim executor writes exactly
// the document it wrote before.
func (s *Service) reclaimMetadata() any {
	if s.reclaim == nil {
		return nil
	}
	return s.reclaim.metadata(time.Now())
}

// residencyMetadata renders the retirement walk's owner inventory for the OOM report's metadata
// document.
//
// # What the numbers mean
//
// Per owner kind (outbound, endpoint, DNS transport, HTTP client manager) it reports two counts: how
// many owners the walk can reach, and how many of those expose the release capability. Both are
// OWNER-REACH counts. They are not connection, stream, session or byte counts, and they are not
// termination counts - see adapter.ResidencyOwnerCount, which is the type that carries this contract.
//
// "measure": "owner-reach" is part of the document rather than a comment so a reader that finds the
// key without this file cannot mistake the numbers for a resource ledger. The per-pool
// active/idle/draining ledger is the pool's own and is not inferred here.
//
// It returns nil when no started reference manager has registered itself, so a build without a box -
// or one that has not started yet - writes exactly the document it wrote before.
func (s *Service) residencyMetadata() any {
	if s == nil || s.ctx == nil {
		return nil
	}
	reporter := service.FromContext[adapter.ResidencyReporter](s.ctx)
	if reporter == nil {
		return nil
	}
	snapshot := reporter.ResidencySnapshot()
	return map[string]any{
		"measure":       "owner-reach",
		"outbounds":     residencyOwnerCount(snapshot.Outbounds),
		"endpoints":     residencyOwnerCount(snapshot.Endpoints),
		"dnsTransports": residencyOwnerCount(snapshot.DNSTransports),
		"httpClients":   residencyOwnerCount(snapshot.HTTPClients),
	}
}

// residencyOwnerCount renders one kind's counts. The field names repeat the semantics on purpose: a
// reader of the document alone must not read "reachable" as a number of live resources.
func residencyOwnerCount(count adapter.ResidencyOwnerCount) map[string]any {
	return map[string]any{
		"reachableOwners":  count.Reachable,
		"releasableOwners": count.Releasable,
	}
}

// objectResidencyMetadata renders the object-identity ledger for the OOM report's metadata
// document (audit Q15).
//
// # What the numbers are, and what they are not
//
// Per owner kind: how many owners the walk reaches, how many of them could answer with a ledger,
// how many could not (Unknown), how many answered with an estimate (Estimated), and the summed
// Creating/Active/Idle/Draining states plus the cumulative Terminated release count. The four states
// are exclusive per object, so Live = Creating+Active+Idle+Draining cannot double count; an owner is
// visited once by the shared walk, so summing across owners cannot either.
//
// "measure": "object-identity" makes the difference from the "residency" key readable from the
// document alone. Coverage is reported rather than hidden: a kind whose owners cannot answer reads
// {reportingOwners: 0, unknownOwners: N}, never a precise zero.
//
// It returns nil when no started reference manager has registered itself, or when the registered one
// only implements owner-reach - in both cases the document is exactly what it was before this key.
func (s *Service) objectResidencyMetadata() any {
	if s == nil || s.ctx == nil {
		return nil
	}
	ownerReporter := service.FromContext[adapter.ResidencyReporter](s.ctx)
	if ownerReporter == nil {
		return nil
	}
	reporter, isReporter := ownerReporter.(adapter.ObjectResidencyReporter)
	if !isReporter {
		return nil
	}
	snapshot := reporter.ObjectResidencySnapshot()
	return map[string]any{
		"measure":       "object-identity",
		"outbounds":     objectResidencyCount(snapshot.Outbounds),
		"endpoints":     objectResidencyCount(snapshot.Endpoints),
		"dnsTransports": objectResidencyCount(snapshot.DNSTransports),
		"httpClients":   objectResidencyCount(snapshot.HTTPClients),
		"terminated":    "cumulative completed releases per kind, not part of liveObjects",
		"unknown":       "an owner that cannot answer is counted here, never as zero objects",
	}
}

// objectResidencyCount renders one kind's object ledger.
//
// The per-unit records are the Q15 fix made readable: a kind can hold owners that count different
// objects (a stream, a session, a device, a pool generation), and a reader must not add their Active
// counts together. MixedUnits says when the flat totals below span more than one unit, and Units
// carries the split, so a document that only shows the flat numbers cannot silently conflate them.
func objectResidencyCount(count adapter.ResidencyObjectCounts) map[string]any {
	units := make([]map[string]any, 0, len(count.Units))
	for _, unit := range count.Units {
		units = append(units, map[string]any{
			"unit":               string(unit.Unit),
			"owners":             unit.Owners,
			"exact":              unit.Exact,
			"generation":         unit.Generation,
			"generations":        unit.Generations,
			"retiredGenerations": unit.RetiredGenerations,
			"creating":           unit.Creating,
			"active":             unit.Active,
			"idle":               unit.Idle,
			"draining":           unit.Draining,
			"liveObjects":        unit.Creating + unit.Active + unit.Idle + unit.Draining,
			"terminated":         unit.Terminated,
		})
	}
	return map[string]any{
		"owners":             count.Owners,
		"reportingOwners":    count.Reporting,
		"unknownOwners":      count.Unknown,
		"unknownReasons":     append([]string(nil), count.UnknownReasons...),
		"estimatedOwners":    count.Estimated,
		"mixedUnits":         count.MixedUnits,
		"units":              units,
		"generations":        count.Generations,
		"retiredGenerations": count.RetiredGenerations,
		"creating":           count.Creating,
		"active":             count.Active,
		"idle":               count.Idle,
		"draining":           count.Draining,
		"liveObjects":        count.Creating + count.Active + count.Idle + count.Draining,
		"terminated":         count.Terminated,
		"mixedUnitsRule":     "when mixedUnits is true the flat totals add unlike objects; read units instead",
	}
}

// queueMetadata renders the measurement coordinator's queue ledger for the OOM report (audit Q08/Q15).
//
// # Why it is a separate key
//
// The audit asks for three readable accounts - creation, build and queue. Creation is the admission
// guard's, the build reservation has its own key, and this is the queue: how many rounds and probes
// are in flight, how many are waiting, and what the round queue's bound is. The round queue is the one
// the audit measured growing with the number of rounds (2 waiting entries for 4 rounds, 30 for 32), so
// the document states the bound next to the two counts that can be compared with it: roundsQueued
// (inside the bound) and roundsOverflow (demand past it, waiting without a queue entry).
//
// It returns nil when the context carries no coordinator (a unit test, an embedder, a process that
// never built a box), so such a document is exactly what it was before.
func (s *Service) queueMetadata() any {
	if s == nil || s.ctx == nil {
		return nil
	}
	coordinator := urltest.CoordinatorFromContext(s.ctx)
	if coordinator == nil {
		return nil
	}
	return map[string]any{
		"measure":             "queue",
		"measurementLimit":    coordinator.Limit(),
		"measurementsInUse":   coordinator.InFlight(),
		"measurementsQueued":  coordinator.Queued(),
		"roundLimit":          coordinator.RoundLimit(),
		"roundsInUse":         coordinator.RoundsInFlight(),
		"roundsQueued":        coordinator.RoundsQueued(),
		"roundQueueBound":     coordinator.RoundWaiterLimit(),
		"roundsOverflow":      coordinator.RoundsOverflow(),
		"roundsOverflowTotal": coordinator.RoundsOverflowTotal(),
		"roundQueueRule": "roundsQueued never exceeds roundQueueBound; the demand past it waits " +
			"without a queue entry (roundsOverflow) and is never refused, so every round still " +
			"measures every member",
	}
}

// buildGateMetadata renders the build reservation for the OOM report's metadata document (Q20).
//
// It reports the budget the reservation is currently running under - level, limit, queue, wait and
// the countable overlap bound - next to the counters that say what it did (admitted, deferred,
// inflight, waiters, maxInflight). ByteBoundKnown is carried rather than assumed: the audit's rule
// is that an estimate must not be presented as a bound, so the document states which part is exact.
//
// It returns nil when the Box installed no gate, so an embedder's document is unchanged.
func (s *Service) buildGateMetadata() any {
	if s == nil || s.ctx == nil {
		return nil
	}
	gate := buildgate.FromContext(s.ctx)
	if gate == nil {
		return nil
	}
	stats := gate.Stats()
	budget := gate.Budget()
	return map[string]any{
		"measure": "build-count",
		"level":   budget.Level.String(),
		// The admission limit and the overlap are separate numbers on purpose (Q20): a permit is
		// never revoked, so builds admitted before pressure rose are still running. "limit" is what
		// the gate admits from now on; "maxOverlapping" is the bound that is still true now;
		// "peakOverlapping" is the largest overlap ever observed.
		"limit":            budget.Limit,
		"inflightBuilds":   budget.Inflight,
		"maxOverlapping":   budget.MaxOverlappingBuilds,
		"peakOverlapping":  budget.PeakOverlapping,
		"queueLimit":       budget.Queue,
		"waitBudgetMs":     budget.Wait.Milliseconds(),
		"oldDocumentBound": budget.MaxOldDocuments,
		"byteBoundKnown":   budget.ByteBoundKnown,
		"budgetNote":       budget.Note,
		"inflight":         stats.Gate.Inflight,
		"waiters":          stats.Gate.Waiters,
		"maxInflight":      stats.Gate.MaxInflight,
		"requested":        stats.Gate.Requested,
		"admitted":         stats.Gate.Admitted,
		"queued":           stats.Gate.Queued,
		"refused":          stats.Gate.Refused,
		"timedOut":         stats.Gate.TimedOut,
		"canceled":         stats.Gate.Canceled,
		"released":         stats.Gate.Released,
		"admittedBuilds":   stats.AdmittedBuilds,
		"deferredBuilds":   stats.Deferred,
		"succeededBuilds":  stats.Succeeded,
		"failedBuilds":     stats.Failed,
		"abandonedBuilds":  stats.Abandoned,
		"replacingBuilds":  stats.BuildsWithPreviousVersion,
		"firstBuilds":      stats.BuildsWithoutPreviousVersion,
		"transitions":      stats.Transitions,
		"outcomes":         "admittedBuilds = succeeded + failed + abandoned + inflight; every outcome returns the slot",
	}
}

func MemoryPressure(ctx context.Context) func() tun.MemoryPressure {
	oomKiller := service.FromContext[*Service](ctx)
	if oomKiller == nil {
		return nil
	}
	return oomKiller.MemoryPressure
}

// MemoryPressure is the callback installed in a TUN stack's StackOptions.
//
// In authority mode it projects the Level of the Authority's currently accepted snapshot through
// EffectiveLevel: publication changes are observed without cloning the snapshot on the TUN hot
// path, and a rejected Publish, an unavailable sample, a stale timer atom, Stop or a later stale
// Publish cannot move it to a different band. The result is exactly the band read by Guard.Level
// and Snapshot().Level, including last-safe Critical after Stop. It does not mean Valid=true and
// is not a ticket or an authorization to grow.
//
// On legacy Services without an Authority the original timer atom remains the source, including
// its existing stop behaviour (stopTimer publishes None). This keeps non-NetworkExtension builds
// byte-for-byte unchanged.
func (s *Service) MemoryPressure() tun.MemoryPressure {
	if s.authority != nil {
		return memoryPressureForBudgetLevel(s.authority.EffectiveLevel())
	}
	return tun.MemoryPressure(s.pressure.Load())
}

func (s *Service) startTimer() error {
	if !s.timerConfig.policyMode.hasTimerMode() {
		return E.New("memory pressure monitoring is not available on this platform without memory_limit")
	}
	if s.authority != nil && s.authority.Stopped() {
		// Stop is terminal for an Authority (and the Guard that reads it). Reusing this Service
		// object would install a timer whose every admission is closed. Refuse at the start
		// boundary; a reload/successor must be a new Service with its own Authority generation.
		return E.New("memory pressure monitoring cannot restart after this Service lifecycle was stopped")
	}
	timer := newAdaptiveTimer(s.logger, s.network, s.connections, service.FromContext[adapter.CacheFile](s.ctx), s.recorder, &s.pressure, s.timerConfig)
	timer.memoryDirectorLifecycleGeneration = s.lifecycleGeneration
	if reporter, ok := service.FromContext[adapter.PlatformInterface](s.ctx).(adapter.IOSMemoryFusePlatformReporter); ok {
		if generation, bound := reporter.BindIOSMemoryFuseGeneration(); bound {
			timer.memoryFuseReporter = reporter
			timer.memoryFuseGeneration = generation
			timer.applyIOSMemoryFusePolicy()
		}
	}
	// The timer reads the Service-owned atomic hook pointer directly. Recording-state rewiring and
	// timer start/stop can then race without copying stale callbacks into a new timer.
	timer.powerReport = &s.powerReportHooks
	if observer := s.diagnostics.Load(); observer != nil {
		timer.diagnostics.Store(observer)
	}
	// The observer and shared reclaim claim are attached before the timer is started: start() may
	// schedule a poll immediately, and the guard's shed hooks must already race the same claim.
	timer.reclaimClaim.Store(s.guard.ReclaimClaim())
	// The observer is attached before the timer is started: start() may schedule a poll immediately,
	// and a pass that ran before the field was set would be missing from the report.
	timer.reclaim = s.reclaim
	if s.guard != nil {
		guard := s.guard
		if authority := s.authority; authority != nil {
			publishBudget := func(level resourceguard.Level, valid bool) resourceguard.BudgetVersion {
				growthLimits, growthShared := resourceguard.GrowthBudgetLimits(resourceguard.DefaultGrowthConfig(), level)
				published, publishErr := authority.Publish(resourceguard.BudgetPublication{
					Level:      level,
					Valid:      valid,
					Generation: s.lifecycleGeneration,
					Limits:     growthLimits,
					Shared:     growthShared,
				})
				if publishErr != nil {
					s.budgetPublishErrors.Add(1)
					s.logger.Error("oomkiller: budget authority publish failed: level=", level, " valid=", valid, ": ", publishErr)
				}
				return published.Version
			}
			// Run with timer.access held, immediately after the poll published the pressure atom
			// for this observation. This keeps snapshot Version order equal to the poll order: a
			// delayed older poll cannot publish a stale level over a newer one. Publish is a pure
			// ledger update and never calls an owner, so holding the timer lock is bounded and
			// cannot run shed hooks. Advance (which may run shed hooks) stays after the unlock.
			timer.publishPressure = func(sample memorySample, state pressureState) {
				// Authorization version: after the M03 contract it advances only when the
				// published shape/generation changes, so the director may use it as evidence.
				timer.memoryDirectorBudgetVersion = publishBudget(guardLevelForPressure(state.memoryPressure()), !sample.footprintUnavailable)
			}
			// releaseMemoryCollecting is the second pressure writer (Darwin notifyPressure and
			// crisis). It goes through the same publication helper and timer.access boundary
			// instead of only storing the Critical atom. If the snapshot is already Critical,
			// returning its Version is sufficient: the atom already agrees with the policy and no
			// observation fields need to change.
			timer.publishCriticalPressure = func() resourceguard.BudgetVersion {
				snapshot := authority.Snapshot()
				if snapshot.Level == resourceguard.LevelCritical {
					return snapshot.Version
				}
				return publishBudget(resourceguard.LevelCritical, false)
			}
			// M1: the poll arms this one-edge cover before publishing a Critical snapshot that
			// submits a crisis. The executor reports the actual outcome after releasing the shared
			// claim: a real network reset covers idle-owner hooks (covered=true); report-only or
			// revoked crises run them via Finish(false) instead of racing the claim. The timer's
			// pressure reclaim also arms this cover for the Critical edge its cache+GC pass raises
			// and reports covered=false, since that pass does not own the idle-owner layer.
			timer.beginCrisisShedCover = guard.BeginAuthorityCrisisCoverage
			timer.finishCrisisShedCover = guard.FinishAuthorityCrisisCoverage
			timer.cancelCrisisShedCover = guard.CancelAuthorityCrisisCoverage
			// stop() closes new budget admissions inside the same lifecycle boundary, before
			// it waits for an already-claimed action. Old committed tickets can still Release.
			// The fuse callback is synchronous under the timer lock and on the
			// memory-critical path. It only needs terminal withdrawal; the
			// diagnostic snapshot Stop returns would clone Limits and Shared
			// for no consumer.
			timer.stopAuthorization = authority.StopWithoutSnapshot
		}
		// Pressure is published by poll; refresh the guard's applied plan after the timer lock is
		// released (shed hooks must never run under it). The legacy manual-guard tests keep the
		// old pressure-closure path, which this same Advance reads.
		timer.afterPressurePublished = func() { guard.Advance() }
	}
	// MemoryDirector's initial holder: the DNS in-memory cache trimmer. It is optional and wired
	// only for the iOS NetworkExtension policy; a missing DNS router or trim capability leaves
	// these callbacks nil without disabling the separately discovered Flow and TUN providers
	// below. When none of the holders is wired, the old timer behaviour is unchanged. Every
	// owner call happens on the reclaim executor goroutine or its owner callback, never here.
	if s.timerConfig.policyMode == policyModeNetworkExtension {
		if dnsRouter := service.FromContext[adapter.DNSRouter](s.ctx); dnsRouter != nil {
			if trimmer, isTrimmer := dnsRouter.(adapter.MemoryCacheTrimmer); isTrimmer {
				timer.memoryDirectorDNSTrim = trimmer.TrimMemoryCache
				timer.memoryDirectorDNSStats = trimmer.MemoryCacheStats
				timer.memoryDirectorDNSRestore = trimmer.RestoreMemoryCacheBudget
			}
			if generationTrimmer, isGenerationTrimmer := dnsRouter.(adapter.MemoryCacheGenerationTrimmer); isGenerationTrimmer {
				timer.memoryDirectorDNSTrimGeneration = generationTrimmer.TrimMemoryCacheIfGeneration
			}
			if permitTrimmer, isPermitTrimmer := dnsRouter.(adapter.MemoryCachePermitTrimmer); isPermitTrimmer {
				timer.memoryDirectorDNSPublishPermit = permitTrimmer.PublishMemoryCachePermit
				timer.memoryDirectorDNSRevokePermit = permitTrimmer.RevokeMemoryCachePermit
				timer.memoryDirectorDNSTrimPermit = permitTrimmer.TrimMemoryCacheWithPermit
				timer.memoryDirectorDNSRestorePermit = permitTrimmer.RestoreMemoryCacheBudgetWithPermit
			}
		}
		// M15 connection holder: only a manager that implements the read-only flow observation
		// capability, the explicit permit-gated retirement contract AND the shared lock-free
		// FlowRetirePermitGateProvider is wired. The gate is required: the scheduler applies the
		// grant/revocation synchronously before releasing t.access and the owner claims it under
		// m.access, so no production flow permission relies on the legacy post-unlock callback.
		if flowReclaimer, isFlowReclaimer := s.connections.(adapter.FlowReclaimer); isFlowReclaimer {
			if permitReclaimer, isPermitReclaimer := s.connections.(adapter.FlowPermitReclaimer); isPermitReclaimer {
				if gateProvider, isGateProvider := s.connections.(adapter.FlowRetirePermitGateProvider); isGateProvider {
					// Shared lock-free gate: the scheduler updates it before releasing t.access,
					// the owner claims it under m.access. No owner lock is taken under t.access.
					timer.memoryDirectorFlowPermitGate = gateProvider.FlowRetirePermitGate()
					timer.memoryDirectorFlowObservations = flowReclaimer.FlowObservations
					timer.memoryDirectorFlowSummary = flowReclaimer.FlowReclaimSummary
					timer.memoryDirectorFlowPublishPermit = permitReclaimer.PublishFlowRetirePermit
					timer.memoryDirectorFlowRevokePermit = permitReclaimer.RevokeFlowRetirePermit
					timer.memoryDirectorFlowRetirePermit = permitReclaimer.RetireFlowWithPermit
				}
			}
		}
		// Shared-carrier lifecycle evidence: every currently registered outbound owner that
		// reports its all-state lease ledger (adapter.CarrierLeaseObserver). Production
		// CarrierReferences are produced only by LazyOutbound (and its lazyConn), which
		// implements this observer for every LazyState including the terminal "closed" state;
		// the walk uses the same Outbounds() slice as adapter.CollectCarrierLeaseDiagnostics.
		// The timer samples this only together with the flow snapshot, outside t.access. If no
		// manager/snapshot is available the provider stays nil and the planner treats every
		// owner state as unknown (never absence-as-exit).
		if outboundManager := service.FromContext[adapter.OutboundManager](s.ctx); outboundManager != nil {
			timer.memoryDirectorCarrierStates = func() []MemoryDirectorCarrierState {
				var states []MemoryDirectorCarrierState
				for _, outbound := range outboundManager.Outbounds() {
					leaseObserver, isLeaseObserver := outbound.(adapter.CarrierLeaseObserver)
					if !isLeaseObserver {
						continue
					}
					for _, observation := range leaseObserver.CarrierLeaseObservations() {
						if observation.Reference.OwnerID == 0 {
							continue
						}
						states = append(states, MemoryDirectorCarrierState{
							OwnerID:    observation.Reference.OwnerID,
							Generation: observation.Reference.Generation,
							// "closed" is LazyStateClosed.String(): terminal, no dial succeeds and
							// no build starts, so this owner can never produce a flow again.
							Terminal: observation.State == "closed",
						})
					}
				}
				return states
			}
		}
		// M08/M09 TUN holder: discover the concrete production Inbound dynamically on every poll.
		// The InboundManager may exist before any tun.Inbound is built; Box reload can replace it.
		// Only an available adapter.TUNMemoryOwnerProvider participates; other stacks simply have
		// no candidate, without a test-side fake or a fabricated zero-byte offer.
		tunBinding := newTUNMemoryDirectorBinding(func() adapter.TUNMemoryOwner {
			inboundManager := service.FromContext[adapter.InboundManager](s.ctx)
			if inboundManager == nil {
				return nil
			}
			for _, inbound := range inboundManager.Inbounds() {
				provider, isProvider := inbound.(adapter.TUNMemoryOwnerProvider)
				if !isProvider {
					continue
				}
				owner := provider.TUNMemoryOwner()
				if owner != nil && owner.TUNMemoryObservation().Available {
					return owner
				}
			}
			return nil
		})
		timer.memoryDirectorTUNObservation = tunBinding.Observation
		timer.memoryDirectorTUNPublishPermit = tunBinding.Publish
		timer.memoryDirectorTUNRevokePermit = tunBinding.Revoke
		timer.memoryDirectorTUNTrimPermit = tunBinding.Trim
		timer.memoryDirectorTUNCancelPermit = tunBinding.Cancel
		timer.memoryDirectorTUNReleaseGate = tunBinding.ReleasePressureGate
		// M15/M09 S5: optional scheduler-to-Swift policy sender. Production libbox's platform
		// wrapper implements the provider over its explicitly attached Apple receiver; absent
		// platforms/providers simply leave the link nil. The call below only configures the
		// sender; the real host Apply/Retire happens from the timer outside t.access.
		if platformInterface := service.FromContext[adapter.PlatformInterface](s.ctx); platformInterface != nil {
			if provider, isProvider := platformInterface.(adapter.PacketFlowMemoryControlProvider); isProvider {
				timer.configureMemoryDirectorApplePolicy(provider.PacketFlowMemoryControl())
			}
		}
	}
	if s.recorder != nil && (timer.memoryDirectorDNSTrim != nil || timer.memoryDirectorFlowObservations != nil || timer.memoryDirectorTUNObservation != nil || timer.memoryDirectorApplePolicyLink != nil) {
		// Additive metadata key; reclaimActionRecord and its existing consumers are untouched.
		s.recorder.SetExtraMetadata("memoryDirector", timer.memoryDirectorMetadata)
	}
	// Publish before start(): the poll may run as soon as start() arms it, and a request that
	// arrives in between must see the timer (and its nil internal timer) rather than a nil pointer.
	s.adaptiveTimer.Store(timer)
	var carriedState *timerState
	if s.recorder != nil {
		carriedState = s.recorder.instanceStarted(s.timerConfig, timer.effectiveThresholds())
	}
	timer.start(carriedState)
	return nil
}

func (s *Service) stopTimer() {
	var state timerState
	if timer := s.adaptiveTimer.Load(); timer != nil {
		state = timer.stop()
		if timer.memoryDirectorDNSRevokePermit != nil {
			timer.memoryDirectorDNSRevokePermit()
		}
		if timer.memoryDirectorFlowRevokePermit != nil {
			timer.memoryDirectorFlowRevokePermit()
		}
		if timer.memoryDirectorFlowPermitGate != nil {
			timer.memoryDirectorFlowPermitGate.Revoke()
		}
		if timer.memoryDirectorTUNRevokePermit != nil {
			timer.memoryDirectorTUNRevokePermit()
		}
		timer.retireMemoryDirectorApplePolicy()
	}
	if s.authority != nil {
		// timer.stop normally closed this through stopAuthorization before waiting for the
		// executor. This idempotent call is the fallback for a Service with no timer object.
		// Stop closes admission for this instance generation but keeps the last-safe snapshot as
		// history; existing holders may still Release/Shrink what they committed.
		s.authority.Stop()
	}
	s.pressure.Store(uint32(tun.MemoryPressureNone))
	if s.recorder != nil {
		// The timer barrier above stops new urgent handoffs (and their accepted reclaim has
		// already joined the executor); drain accepted diagnostic facts before the stop event
		// so a reload cannot write old pressure/reset evidence after its stop marker.
		s.recorder.flushDiagnostics()
		s.recorder.instanceStopped(state)
	}
}

// RequestPostCloseReclaim asks this instance's reclaim policy to schedule ONE explicit post-close
// pass. The daemon calls it after the user closed every connection, on the context of the instance
// it captured for that close.
//
// # What it does NOT do
//
// It runs no reclaim inline and holds no daemon lifecycle lock: it only arms the existing poll, and
// the existing single-flight executor performs the pass. It is a no-op on every platform whose
// policy is not the iOS NetworkExtension: macOS, Android and a plain memory_limit build keep their
// current automatic pressure/periodic behaviour unchanged.
//
// # Why a refusal is still logged
//
// The delivered count is incremented before the policy decides, so a call can be answered false
// for three different reasons: no running timer, a non-NetworkExtension policy, and a stopped
// lifecycle. None of them touches anything, and a silent false would hide the one case an operator
// cares about - "the daemon asked and this build declined". They are Trace, because a click is a
// user action and a burst merges. A repeated click is NOT a refusal: it merges into the armed pass,
// or, when the previous pass already started, is kept as ONE delayed recheck (see
// adaptiveTimer.requestPostCloseReclaim); the timing contract lives in the timer, not here.
func (s *Service) RequestPostCloseReclaim() bool {
	return s.RequestPostCloseReclaimForOperation("")
}

// RequestPostCloseReclaimForOperation is RequestPostCloseReclaim with the control-plane operation
// that asked. The identity is carried into the action record; it does not change scheduling.
func (s *Service) RequestPostCloseReclaimForOperation(operationID string) bool {
	return s.RequestPostCloseReclaimForOperationWithCopyBatch(operationID, nil)
}

// RequestPostCloseReclaimForOperationWithCopyBatch carries the credential captured by THIS
// CloseAll traversal. The daemon passes the return of CloseAllAndCaptureCopyOwners explicitly, so
// a later concurrent close can never substitute its batch for the operation's own owners.
func (s *Service) RequestPostCloseReclaimForOperationWithCopyBatch(operationID string, copyBatch adapter.CopyOwnerBatch) bool {
	if s == nil {
		return false
	}
	s.postCloseRequests.Add(1)
	timer := s.adaptiveTimer.Load()
	if timer == nil {
		s.logger.Trace("post-close reclaim not scheduled: the timer is not running")
		return false
	}
	// Production startTimer already attached the claim; ensure the same binding on a manually
	// constructed service/timer pair (used by the focused guard-claim regressions).
	if claim := s.guard.ReclaimClaim(); claim != nil {
		timer.reclaimClaim.CompareAndSwap(nil, claim)
	}
	if !timer.requestPostCloseReclaimForOperationWithCopyBatch(operationID, copyBatch) {
		s.logger.Trace("post-close reclaim not scheduled: policy, lifecycle, throttle or an armed pass")
		return false
	}
	return true
}

// PostCloseReclaimRequests reports how many explicit close-all requests reached this instance. It
// is a diagnostic counter; the policy decides independently whether one ran.
func (s *Service) PostCloseReclaimRequests() uint64 {
	if s == nil {
		return 0
	}
	return s.postCloseRequests.Load()
}

// SetReclaimSink forwards each completed reclaim action to sink. It is optional wiring: a service
// without a sink keeps its own bounded record and changes no decision. Passing nil detaches.
func (s *Service) SetReclaimSink(sink ReclaimEventSink) {
	if s == nil {
		return
	}
	s.reclaim.SetSink(sink)
}
