package adapter

import "time"

// FlowObservation is a read-only snapshot of one live tracked flow. It deliberately carries no
// connection, callback or copy-owner pointer: a scheduler may keep this value, but only the
// owner's own RetireFlow may act on it, and only after that owner re-checks the current state.
//
// Identity is the pair (ID, Generation), scoped to OwnerID. ID is allocated once when the
// connection is tracked and is never reused; Generation is the route transition generation the
// connection was stamped with at that moment. Comparing only an address, tag or list position is
// not identity: such a selector would hit a newer connection after the observed one is gone.
//
// Busy and Reclaimable are the owner's own idle-only safety judgement at the snapshot instant.
// Busy is true while the flow is not provably idle: a successful transfer was observed within
// the idle grace (or the grace since creation has not yet elapsed), or activity cannot be
// observed at all (a kernel-owned connection). Reclaimable is the complement: it is the same
// proof ReclaimIdle uses. It is a point-in-time answer, not a reservation - the owner must check
// it again under its lock before detaching anything.
//
// EstimatedCopyBytes is ENTIRELY an estimate of userspace copy read buffers, never a measurement
// of RSS or retained native memory. For streams it is the un-grown active copy directions times
// the small read buffer plus grown buffer units times roughly 64 KiB; for packets it is the
// active copy directions times one UDP read buffer. It excludes kernel socket buffers, protocol
// wrapper state, shared carrier resident bytes and every other allocation. CopyEstimateKnown is
// false when no copy owner currently exists. Different flows may share a carrier, so these
// estimates must not be summed as if they were disjoint resident bytes. A tracked entry whose
// owner has already detached it for a close is omitted from the observations.
type FlowObservation struct {
	ID                 uint64
	OwnerID            uint64
	Generation         uint64
	CreatedAt          time.Time
	LastActive         time.Time
	ActivityObservable bool
	Packet             bool
	CopyOwners         int
	IdleKnown          bool
	IdleFor            time.Duration
	Busy               bool
	Reclaimable        bool
	EstimatedCopyBytes int64
	CopyEstimateKnown  bool
	// Carrier is zero when no carrier identity could be obtained for this flow.
	Carrier CarrierReference
}

// FlowReclaimSummary is the part of a connection manager's live state that cannot be addressed
// as a flow yet. PendingFlows counts NewConnection/NewPacketConnection calls that are still in
// their dial: they have no tracked flow ID and no per-flow cancel handle, so they are visible but
// not individually selectable. Their creation is limited upstream by the resourceguard creation
// gate, and their dial context is revoked by the existing dialSetupGate generation advance (or
// permanently by Close); the pending count returns when the call unwinds.
//
// PendingAdmissions is the number of ConnectionTickets acquired by a dialer (adapter.ConnectionAdmission)
// that have neither been consumed by TrackConn/TrackPacketConn nor returned by Release. The manager
// admits a ticket only while its disposal backlog (queued/in-flight closes + condemned + synchronous
// closes + admitted tickets) is below AdmissionLimit, so that ledger is the in-flight limit; every
// ticket settles exactly once (Track consumes it or Release/consume returns the slot).
//
// ActiveCopies and CompletedCopies mirror CopyDrainStats and are the completion side of a
// previously accepted close. Generation is the manager's current network transition generation
// (a flow observation carries the generation it was stamped with).
type FlowReclaimSummary struct {
	OwnerID           uint64
	Generation        uint64
	PendingFlows      int
	PendingAdmissions int
	AdmissionLimit    int
	ActiveCopies      int
	CompletedCopies   uint64
}

// FlowRetireStatus is the result of one RetireFlow call. Its zero value is not accepted.
type FlowRetireStatus uint8

const (
	// FlowRetireUnknown is the zero value and means no accepted/rejected result was produced.
	FlowRetireUnknown FlowRetireStatus = iota
	// FlowRetireAccepted means the exact live flow was detached under the owner's lock, its copy
	// owners were captured in the receipt, and its physical close was commissioned. It is the
	// "close requested" observation, not proof that anything was released.
	FlowRetireAccepted
	// FlowRetireStale means no currently tracked flow has this (ID, Generation), or that the flow
	// was already detached. Nothing changed. Repeating a closed flow's receipt gets this answer.
	FlowRetireStale
	// FlowRetireNotIdle means the exact flow exists but is not provably idle under the owner's
	// idle rule at this instant. Nothing changed.
	FlowRetireNotIdle
	// FlowRetireNotPermitted means the explicit authorization carried by RetireFlowWithPermit did
	// not equal the owner's currently published permit (or was revoked / has the wrong level,
	// owner, flow or generation). Nothing changed.
	FlowRetireNotPermitted
)

// FlowRetireReceipt separates the three observations of one close:
//
//   - Status == FlowRetireAccepted is the close REQUEST being accepted at the owner-lock boundary.
//     Removal from the tracked set also happens at that point.
//   - CopyOwners is the credential for the copy owners that were attached at that detachment
//     point; Remaining reaches zero only after those copy goroutines really return.
//   - DisposalDone is closed after the owner's physical Close call for the tracked connection has
//     returned. That is still not proof that pages went back to the OS.
//
// CopyOwners and DisposalDone are nil unless the status is Accepted.
type FlowRetireReceipt struct {
	FlowID       uint64
	Generation   uint64
	Status       FlowRetireStatus
	CopyOwners   CopyOwnerBatch
	DisposalDone <-chan struct{}
}

// Accepted reports whether this call detached the flow and commissioned its close.
func (r FlowRetireReceipt) Accepted() bool { return r.Status == FlowRetireAccepted }

// FlowReclaimer is the optional connection-manager capability a future memory scheduler can use
// to enumerate flows and retire ONE proven-idle flow without the blast radius of CloseAll.
//
// RetireFlow is deliberately idle-only: it refuses a flow whose activity is recent or unknown.
// FlowPermitReclaimer (below) is the separate explicit-authorized extension that can retire a
// busy flow. In-flight dials are reported only as a count in FlowReclaimSummary and remain
// cancellable only in aggregate through the existing close paths.
type FlowReclaimer interface {
	FlowObservations() []FlowObservation
	FlowReclaimSummary() FlowReclaimSummary
	RetireFlow(id, generation uint64) FlowRetireReceipt
}

// FlowRetirePermit is the scheduler-issued, explicitly scoped authorization to retire ONE flow.
// It is an opaque value to the owner except for the equality and identity checks the owner makes
// under its own lock:
//
//	Instance / PermissionVersion  the issuing scheduler instance and a globally monotonic epoch;
//	                               every revocation or re-grant has a new PermissionVersion;
//	Level                          resourceguard.Level numeric value. Active-flow retirement
//	                               (AllowActive) REQUIRES LevelCritical (2);
//	AuthorityVersion               the effective budget authorization version observed with it;
//	OwnerID / FlowID / Generation  the exact connection manager instance and stamped flow identity;
//	AllowActive                    true is explicit authority to retire a currently busy flow. False
//	                               keeps the idle-only rule for that target.
//
// Publish/Revoke update the shared FlowRetirePermitGate (a lock-free atomic CAS; scheduler writes
// it at its own decision boundary, before releasing its lock, with no owner lock or owner call).
// The owner's RetireFlowWithPermit calls gate.Claim in the SAME owner-lock critical section that
// looks up the flow, re-checks its status, claims its copy owners and detaches it. Claim consumes
// the grant atomically: a revocation/newer grant that wins first returns NotPermitted and changes
// nothing; a successful Claim commits the action, so a later revocation cannot cancel it and the
// normal accepted receipt describes the real exit. Higher PermissionVersions only; after a
// revoke/claim tombstone a delayed old Publish is ignored.
type FlowRetirePermit struct {
	Instance          uint64
	PermissionVersion uint64
	Level             uint8
	AuthorityVersion  uint64
	OwnerID           uint64
	FlowID            uint64
	Generation        uint64
	AllowActive       bool
}

// FlowPermitReclaimer is the optional authorized-active extension of FlowReclaimer. It is kept
// separate from FlowReclaimer so existing idle-only implementations need not claim a permission
// contract they do not enforce. PublishFlowRetirePermit ignores a lower/equal PermissionVersion;
// RevokeFlowRetirePermit withdraws the permission; RetireFlowWithPermit is the only entry that can
// retire a flow that is not provably idle (and only when the live permit says AllowActive at
// Critical for that exact flow generation).
type FlowPermitReclaimer interface {
	PublishFlowRetirePermit(permit FlowRetirePermit)
	RevokeFlowRetirePermit()
	RetireFlowWithPermit(id, generation uint64, permit FlowRetirePermit) FlowRetireReceipt
}

// CarrierReference identifies one shared carrier (for example one deferred outbound expansion)
// that produced a flow connection. Zero is the absence of an obtainable identity.
type CarrierReference struct {
	Kind       string
	OwnerTag   string
	OwnerID    uint64
	Generation uint64
}

// Valid reports whether this reference names a carrier.
func (r CarrierReference) Valid() bool { return r.OwnerID != 0 }

// FlowCarrierReferenceProvider is implemented by a connection wrapper produced by a shared
// carrier owner. It must be a non-blocking observation: it never builds, dials or retires.
type FlowCarrierReferenceProvider interface {
	FlowCarrierReference() CarrierReference
}

// CarrierObservation is a read-only snapshot of one shared carrier, owned by the object that
// really holds it. OpenConns is the owner's count of still-open connections produced by the
// expansion; Leased is its count of outstanding manager hand-off leases, which is a DIFFERENT
// resource from a flow. Idle is true only when the expansion is published and Dialing, Leased and
// OpenConns are all zero. Closing one flow can make OpenConns drop to one and must not make the
// whole carrier idle or released.
//
// EstimatedBytes is the owner's own per-expansion estimate; zero means the owner did not provide
// one, not zero occupancy.
type CarrierObservation struct {
	Reference      CarrierReference
	Expanded       bool
	State          string
	OpenConns      int
	Leased         int
	Dialing        int
	IdleFor        time.Duration
	Idle           bool
	EstimatedBytes int64
}

// CarrierObserver is the optional capability of a shared carrier owner. A scheduler reads these
// observations instead of copying the owner's lease counters into a second ledger.
type CarrierObserver interface {
	CarrierObservations() []CarrierObservation
}
