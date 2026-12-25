package adapter

import (
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
)

// CopyBufferCapacityScope describes exactly what CopyBufferCapacityStats covers. It is
// narrower than the estimate fields: only userspace stream read buffers allocated through sing's
// ReadWaitOptions and finalized at Buffer.Release are observed. Kernel splice/direct, packet
// copy, protocol/writer-private buffers and sync.Pool retention remain outside this scope.
const CopyBufferCapacityScope = "observed userspace stream read buffers allocated via sing ReadWaitOptions (extended/wait/vectorised) and finalized at Buffer.Release; Requested is the buf.NewSize request, Backing is cap(data); excludes kernel splice/direct, packet copy, protocol/writer-private buffers and sync.Pool retention"

// CopyBufferCapacityStats is one network generation's observed read-buffer capacity ledger.
//
// Requested bytes are the sizes the copy engine passed to buf.NewSize; backing bytes are the
// real Go cap(data) of the returned slices (not buf.Buffer.Cap()/RawCap()). Current and peak
// are sums of all live observed buffers, including buffers a writer still holds after
// WriteBuffer returned. Granted/Returned are cumulative across this generation's lifetime;
// Returned moves only at the successful final Buffer.Release. OutstandingBuffers is
// AcquireCount-ReleaseCount and ActiveCopies counts observed copy calls still running. A
// generation's buckets are separate: an old buffer's late release debits only its own bucket.
type CopyBufferCapacityStats struct {
	Generation uint64
	Observed   bool
	Scope      string

	ActiveCopies           int
	CurrentRequestedBytes  int64
	CurrentBackingBytes    int64
	PeakRequestedBytes     int64
	PeakBackingBytes       int64
	GrantedRequestedBytes  uint64
	GrantedBackingBytes    uint64
	ReturnedRequestedBytes uint64
	ReturnedBackingBytes   uint64
	AcquireCount           uint64
	ReleaseCount           uint64
	OutstandingBuffers     int64
}

// CopyBufferStats is a read-only snapshot of the connection manager's copy-owner ledger.
//
// # What is a real count
//
// ActiveCopies, AttachedCopies, DetachedCopies, UnattributedCopies, StartedCopies,
// CompletedCopies, PeakActiveCopies, PeakDetachedCopies and the Growth* counters are real
// observations of the manager's copy owners and growth-grant seams. "Attached" means the owner is
// still reachable from a tracked connection. "Detached" means the tracked connection was removed
// (Close, CloseAll, RetireFlow or an equivalent owner action) while this copy goroutine is still
// running. DetachedCopies and the associated bytes therefore remain nonzero after TrackedFlows=0:
// tracker zero is NOT proof that the copy engine has returned its buffers.
//
// # What is an estimate
//
// AttachedEstimateBytes, DetachedEstimateBytes, UnattributedEstimateBytes, InUseEstimateBytes and
// their peaks are ESTIMATES. They use the same read-buffer accounting as FlowObservation: one
// buf.BufferSize for a plain stream direction, one buf.UDPBufferSize for a packet direction, and
// 64 KiB per granted grown-buffer unit for a grown stream direction. They are not a measurement of
// allocated capacity or RSS. EstimateBasis names the constants. The estimate counts only the
// read-buffer shape attributed to a copy owner: it does not see a batch's extra buffers, a writer
// that still owns a handed-off buffer, sync.Pool retention, kernel splice pages, protocol queues
// or any other owner's memory. Those limits are explicit in the observed booleans below; zero is
// never claimed for a path this ledger cannot see.
//
// The snapshot is a value. It carries no connection, buffer, map or live owner pointer, and
// reading it does not keep a tracked object alive.
type CopyBufferStats struct {
	OwnerID    uint64
	Generation uint64
	CapturedAt time.Time

	// TrackedFlows is read separately from the manager's tracked set. The copy counters below
	// describe copy owners, not tracked flows. A zero value here together with nonzero
	// DetachedCopies is the normal post-CloseAll state.
	TrackedFlows int

	// Real copy-owner counts.
	ActiveCopies       int
	AttachedCopies     int
	DetachedCopies     int
	UnattributedCopies int
	StartedCopies      uint64
	CompletedCopies    uint64
	PeakActiveCopies   int
	PeakDetachedCopies int

	// Real growth-grant counts. GrowthGrants counts granted directions (admission events);
	// GrowthBuffers sums the granted buffer units. GrowthCurrentDirections/Buffers are the
	// directions/units still held by a running copy.
	GrowthGrants            uint64
	GrowthBuffers           uint64
	GrowthCurrentDirections int64
	GrowthCurrentBuffers    int64

	// Estimated read-buffer bytes, not measured capacity. InUseEstimateBytes is all active copy
	// owners (attached + detached + unattributed).
	AttachedEstimateBytes     int64
	DetachedEstimateBytes     int64
	UnattributedEstimateBytes int64
	InUseEstimateBytes        int64
	PeakInUseEstimateBytes    int64
	PeakDetachedEstimateBytes int64

	// ObservedCapacity is the actual requested/backing-capacity ledger for the current
	// network generation's observed stream copies. It is separate from the estimate bytes
	// above. DrainingCapacity lists older generations that still hold observed buffers:
	// a late release from such a generation must never reduce the current generation's
	// numbers. ActualCapacityObserved is true only when at least one of these blocks exists;
	// it does not change the kernel/splice/pool/write-buffer limits below.
	ObservedCapacity CopyBufferCapacityStats
	DrainingCapacity []CopyBufferCapacityStats

	// Coverage limits. True means this snapshot actually observes that part of the memory.
	CopyOwnersObserved     bool
	ActualCapacityObserved bool
	KernelSpliceObserved   bool
	ProtocolQueuesObserved bool
	PoolRetentionObserved  bool
	WriteBuffersIncluded   bool
	EstimateBasis          string
}

// ConnectionDisposalStats is the physical-close ownership ledger of one ConnectionManager.
//
// Pending is the manager's commissioned-not-finished count (queue + the one close inside the
// worker). Queue is the subset not started yet, Condemned is the retired-but-not-queued set,
// Syncing is a CloseAll caller closing inline, and Admitted counts authorized dials that have not
// produced a tracked connection. PriorityAdmitted is the control-plane subset of Admitted.
// Backlog is their sum, the quantity the admission budget limits.
//
// OldestPendingWait/OldestQueueWait/OldestCondemnedWait are known only for entries this ledger
// timestamps: the queue and condemned entries carry the time they entered that ledger. An in-flight
// close is timed from the queue timestamp of the entry the worker popped. Syncing and admitted
// have no per-item timestamp in this ledger, so their oldest-wait fields are deliberately absent
// (the corresponding Known field is false) rather than reported as zero.
//
// CloseReturnedTotal counts physical Close calls that have returned in this manager's lifetime.
// It proves the Close call returned, never that pages went back to the OS or that a blocked Close
// is progressing.
type ConnectionDisposalStats struct {
	OwnerID    uint64
	Generation uint64
	CapturedAt time.Time

	Pending          int
	Queue            int
	InFlight         int
	Condemned        int
	Syncing          int
	Admitted         int
	PriorityAdmitted int
	Backlog          int
	AdmissionLimit   int

	Shutdown bool
	// WorkerRunning reports that the disposal worker goroutine exists. It stays true while the
	// worker is idle waiting for work; InFlight/Pending are the facts about an active close.
	WorkerRunning      bool
	CloseReturnedTotal uint64

	OldestPendingWait        time.Duration
	OldestPendingWaitKnown   bool
	OldestQueueWait          time.Duration
	OldestQueueWaitKnown     bool
	OldestCondemnedWait      time.Duration
	OldestCondemnedWaitKnown bool
}

// ConnectionMemoryDiagnostics is the immutable two-block value a ConnectionManager exposes to a
// report provider. The copy block fills TrackedFlows with the existing short Count() read; the
// other fields use only the copy ledger mutex and the disposal ledger mutex. No block calls a
// network operation or triggers cleanup.
type ConnectionMemoryDiagnostics struct {
	CopyBufferStats         CopyBufferStats
	ConnectionDisposalStats ConnectionDisposalStats
}

// ConnectionMemoryDiagnosticsProvider is the optional read-only capability the report backend can
// type-assert on a ConnectionManager. It is separate from adapter.ConnectionManager so unrelated
// managers do not have to invent a snapshot.
type ConnectionMemoryDiagnosticsProvider interface {
	ConnectionMemoryDiagnostics() ConnectionMemoryDiagnostics
}

// GrowthBudgetStatsProvider is the optional read-only capability a ConnectionManager exposes for
// the process's relay copy-growth budget. The snapshot is the budget's OWN existing accounting:
// capacity units, in-use/reserved units, grant/refusal and ticket outcomes, and the geometry
// account. A unit is one grown read buffer (the copy engine's vectorised path holds
// DefaultBatchSize units per direction); these are NOT bytes and not a heap measurement.
// known=false means this manager has no growth budget installed, not a measured zero.
type GrowthBudgetStatsProvider interface {
	GrowthBudgetStats() (stats resourceguard.GrowthStats, known bool)
}

// TUNMemorySnapshotValue is a host-independent, flattened copy of the pinned sing-tun owner's
// snapshot. Available is false when the platform stack has no controllable TUN memory view (or its
// control is stopped); when it is false the numeric fields are not a measured zero. ReadSlotBytes
// and HandedReadBytes are the engine's logical read-slot/handed bytes; Slab* are its slab ledger.
// None of these values is RSS and the flow map has no portable byte count.
type TUNMemorySnapshotValue struct {
	Available        bool
	Running          bool
	Generation       uint64
	DirectiveVersion uint64

	ReadBatchCeiling  int
	FreezeReadGrowth  bool
	ReadBatchLimit    int
	ReadSlotsLive     int64
	ReadSlotBytes     int64
	HandedReadBuffers int64
	HandedReadBytes   int64
	SlabsLive         int64
	SlabsCached       int64
	SlabsReusable     int64
	SlabLogicalBytes  int64
	SlabMappedBytes   int64
	Flows             int
	FlowMapHighWater  int
	FlowMapRebuilds   uint64
}

// TUNMemoryHolderSnapshot is one provider-capable inbound's answer. OwnerFound is false when the
// inbound implements TUNMemoryOwnerProvider but has no live owner right now (for example it is
// closed). In that case Observation.Available is false and the numbers are unknown, not zero.
type TUNMemoryHolderSnapshot struct {
	InboundIndex int
	InboundType  string
	OwnerFound   bool
	Observation  TUNMemorySnapshotValue
}

// TUNMemoryDiagnostics is a bounded list: one entry per inbound that exposes the optional TUN
// memory owner capability. Inbounds that do not expose it are not TUN memory owners and are not
// listed as zero holders. A nil/empty list means no controllable TUN holder was found, not that a
// native or platform stack holds zero.
type TUNMemoryDiagnostics struct {
	CapturedAt time.Time
	Holders    []TUNMemoryHolderSnapshot
}

// TUNMemorySnapshotValueFromObservation converts one owner observation to the report value. It
// copies scalar fields only; no live control or owner object leaves this function.
func TUNMemorySnapshotValueFromObservation(observation TUNMemoryObservation) TUNMemorySnapshotValue {
	snapshot := observation.Snapshot
	return TUNMemorySnapshotValue{
		Available:         observation.Available && snapshot.Running,
		Running:           snapshot.Running,
		Generation:        observation.Generation,
		DirectiveVersion:  snapshot.DirectiveVersion,
		ReadBatchCeiling:  snapshot.ReadBatchCeiling,
		FreezeReadGrowth:  snapshot.FreezeReadGrowth,
		ReadBatchLimit:    snapshot.ReadBatchLimit,
		ReadSlotsLive:     snapshot.ReadSlotsLive,
		ReadSlotBytes:     snapshot.ReadSlotBytes,
		HandedReadBuffers: snapshot.HandedReadBuffers,
		HandedReadBytes:   snapshot.HandedReadBytes,
		SlabsLive:         snapshot.SlabsLive,
		SlabsCached:       snapshot.SlabsCached,
		SlabsReusable:     snapshot.SlabsReusable,
		SlabLogicalBytes:  snapshot.SlabLogicalBytes,
		SlabMappedBytes:   snapshot.SlabMappedBytes,
		Flows:             snapshot.Flows,
		FlowMapHighWater:  snapshot.FlowMapHighWater,
		FlowMapRebuilds:   snapshot.FlowMapRebuilds,
	}
}

// TUNMemoryPassiveObserver is the optional companion for an owner whose TUNMemoryObservation
// performs bookkeeping (the production handle reaps an abandoned terminal trim there). The report
// uses this passive read when available, so reading a report never advances owner state. An owner
// that does not implement it still answers through TUNMemoryObservation as before.
type TUNMemoryPassiveObserver interface {
	TUNMemoryPassiveObservation() TUNMemoryObservation
}

// CollectTUNMemoryDiagnostics reads the optional TUN owners of an InboundManager. It prefers the
// owner's passive read (which does not reap an abandoned trim); it creates no node, stack, timer
// or goroutine. Inbound enumeration is bounded by the configured inbound set.
func CollectTUNMemoryDiagnostics(manager InboundManager) TUNMemoryDiagnostics {
	result := TUNMemoryDiagnostics{CapturedAt: time.Now()}
	if manager == nil {
		return result
	}
	for index, inbound := range manager.Inbounds() {
		provider, isProvider := inbound.(TUNMemoryOwnerProvider)
		if !isProvider {
			continue
		}
		holder := TUNMemoryHolderSnapshot{InboundIndex: index, InboundType: inbound.Type()}
		owner := provider.TUNMemoryOwner()
		if owner != nil {
			holder.OwnerFound = true
			if passive, isPassive := owner.(TUNMemoryPassiveObserver); isPassive {
				holder.Observation = TUNMemorySnapshotValueFromObservation(passive.TUNMemoryPassiveObservation())
			} else {
				holder.Observation = TUNMemorySnapshotValueFromObservation(owner.TUNMemoryObservation())
			}
		}
		result.Holders = append(result.Holders, holder)
	}
	return result
}

// Apple PacketFlow snapshot types live in adapter/packet_flow_memory_control.go: that is the
// optional bridge owned by the real Swift receiver, with explicit availability/generation
// checks and an off-lock sampling API. Keeping one definition avoids confusing a host-neutral
// placeholder with an actual bridge reading.
