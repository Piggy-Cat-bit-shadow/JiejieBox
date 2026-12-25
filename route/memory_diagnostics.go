package route

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
)

// copyDiagnosticState is the bounded aggregate behind CopyBufferStats. It is updated only at
// copy-owner lifecycle and growth-grant boundaries, never per byte or per packet, so observing it
// adds no work to the forwarding path. Every field is a scalar: no connection, buffer, slice or
// owner pointer is retained here. Actual backing-capacity observations live in the opt-in
// copyCapacityGeneration buckets (copy_capacity.go); their per-buffer callbacks run only after
// EnableCopyBufferObservation and never touch this state.
type copyDiagnosticState struct {
	active       int
	attached     int
	detached     int
	unattributed int
	started      uint64
	completed    uint64

	peakActive   int
	peakDetached int

	attachedEstimate     int64
	detachedEstimate     int64
	unattributedEstimate int64
	peakInUseEstimate    int64
	peakDetachedEstimate int64

	growthGrants            uint64
	growthBuffers           uint64
	growthCurrentDirections int64
	growthCurrentBuffers    int64
}

func (s *copyDiagnosticState) recordPeaksLocked() {
	if s.active > s.peakActive {
		s.peakActive = s.active
	}
	if s.detached > s.peakDetached {
		s.peakDetached = s.detached
	}
	inUse := s.attachedEstimate + s.detachedEstimate + s.unattributedEstimate
	if inUse > s.peakInUseEstimate {
		s.peakInUseEstimate = inUse
	}
	if s.detachedEstimate > s.peakDetachedEstimate {
		s.peakDetachedEstimate = s.detachedEstimate
	}
}

// markCopyOwnerDetachedLocked moves one attached owner's estimate from the attached bucket to the
// detached bucket. Caller holds state.copyAccess; the diagnostic mutex is a leaf lock taken after
// it everywhere (capture, ordinary Close and copyFinished all obey this order).
func (m *ConnectionManager) markCopyOwnerDetachedLocked(owner *copyOwner) {
	if owner == nil || owner.detached {
		return
	}
	owner.detached = true
	if owner.state == nil {
		// Owners created by the legacy un-attached entry points never belong to state.copyOwners,
		// so no detach path reaches them. Keep this branch explicit rather than stealing an
		// unattributed estimate into the detached bucket.
		return
	}
	estimate := owner.estimateBytes
	m.copyDiagnosticsAccess.Lock()
	diagnostics := &m.copyDiagnostics
	if diagnostics.attached > 0 {
		diagnostics.attached--
	}
	diagnostics.attachedEstimate -= estimate
	diagnostics.detached++
	diagnostics.detachedEstimate += estimate
	diagnostics.recordPeaksLocked()
	m.copyDiagnosticsAccess.Unlock()
}

// copyBufferEstimateBasis names both the constants and the deliberately excluded memory. The
// constants are sing's own buf.BufferSize/buf.UDPBufferSize (build-tag dependent, so the estimate
// moves with the build) and the ~64 KiB unit the growth budget documents.
const copyBufferEstimateBasis = "read-buffer estimate only: one buf.BufferSize per plain stream copy direction, one buf.UDPBufferSize per packet direction, 64 KiB per granted grown-buffer unit; not measured capacity; excludes batch multiples, writer hand-offs, sync.Pool retention, kernel splice pages and every protocol queue; separately observed actual capacities are in ObservedCapacity/DrainingCapacity"

func (m *ConnectionManager) copyBufferStats(now time.Time) adapter.CopyBufferStats {
	m.copyDiagnosticsAccess.Lock()
	diagnostics := m.copyDiagnostics
	m.copyDiagnosticsAccess.Unlock()
	generation := m.generation.Load()
	observedCapacity, drainingCapacity := m.copyCapacitySnapshot(generation)
	inUse := diagnostics.attachedEstimate + diagnostics.detachedEstimate + diagnostics.unattributedEstimate
	return adapter.CopyBufferStats{
		OwnerID:                   m.ownerInstanceID(),
		Generation:                generation,
		CapturedAt:                now,
		ActiveCopies:              diagnostics.active,
		AttachedCopies:            diagnostics.attached,
		DetachedCopies:            diagnostics.detached,
		UnattributedCopies:        diagnostics.unattributed,
		StartedCopies:             diagnostics.started,
		CompletedCopies:           diagnostics.completed,
		PeakActiveCopies:          diagnostics.peakActive,
		PeakDetachedCopies:        diagnostics.peakDetached,
		GrowthGrants:              diagnostics.growthGrants,
		GrowthBuffers:             diagnostics.growthBuffers,
		GrowthCurrentDirections:   diagnostics.growthCurrentDirections,
		GrowthCurrentBuffers:      diagnostics.growthCurrentBuffers,
		AttachedEstimateBytes:     diagnostics.attachedEstimate,
		DetachedEstimateBytes:     diagnostics.detachedEstimate,
		UnattributedEstimateBytes: diagnostics.unattributedEstimate,
		InUseEstimateBytes:        inUse,
		PeakInUseEstimateBytes:    diagnostics.peakInUseEstimate,
		PeakDetachedEstimateBytes: diagnostics.peakDetachedEstimate,
		ObservedCapacity:          observedCapacity,
		DrainingCapacity:          drainingCapacity,
		CopyOwnersObserved:        true,
		ActualCapacityObserved:    observedCapacity.Observed || len(drainingCapacity) > 0,
		KernelSpliceObserved:      false,
		ProtocolQueuesObserved:    false,
		PoolRetentionObserved:     false,
		WriteBuffersIncluded:      false,
		EstimateBasis:             copyBufferEstimateBasis,
	}
}

// CopyBufferStats returns the bounded copy-owner snapshot. TrackedFlows is read before the copy
// ledger; the two are separate observations, not one transaction, so a caller that needs a
// strict joint instant must account for concurrent lifecycle changes.
func (m *ConnectionManager) CopyBufferStats() adapter.CopyBufferStats {
	tracked := m.Count()
	stats := m.copyBufferStats(time.Now())
	stats.TrackedFlows = tracked
	return stats
}

// connectionDisposalStats reads the physical-close ledger under its own lock. The queue and
// condemned timestamps are read at the head only (O(1)); nothing traverses the queue.
func (m *ConnectionManager) connectionDisposalStats(now time.Time) adapter.ConnectionDisposalStats {
	m.disposal.mu.Lock()
	defer m.disposal.mu.Unlock()
	diagnostics := &m.disposal
	stats := adapter.ConnectionDisposalStats{
		OwnerID:            m.ownerInstanceID(),
		Generation:         m.generation.Load(),
		CapturedAt:         now,
		Pending:            diagnostics.pending,
		Queue:              len(diagnostics.queue),
		Condemned:          len(diagnostics.condemned),
		Syncing:            diagnostics.syncing,
		Admitted:           diagnostics.admitted,
		PriorityAdmitted:   diagnostics.priorityAdmitted,
		AdmissionLimit:     m.disposalBudget(),
		Shutdown:           diagnostics.shutdown,
		WorkerRunning:      diagnostics.worker,
		CloseReturnedTotal: diagnostics.completed,
	}
	stats.InFlight = stats.Pending - stats.Queue
	if stats.InFlight < 0 {
		stats.InFlight = 0
	}
	stats.Backlog = stats.Pending + stats.Condemned + stats.Syncing + stats.Admitted
	if !diagnostics.inFlightAt.IsZero() {
		stats.OldestPendingWait = nonNegativeDuration(now.Sub(diagnostics.inFlightAt))
		stats.OldestPendingWaitKnown = true
	} else if len(diagnostics.queue) > 0 {
		stats.OldestPendingWait = nonNegativeDuration(now.Sub(diagnostics.queue[0].enqueuedAt))
		stats.OldestPendingWaitKnown = true
	}
	if len(diagnostics.queue) > 0 {
		stats.OldestQueueWait = nonNegativeDuration(now.Sub(diagnostics.queue[0].enqueuedAt))
		stats.OldestQueueWaitKnown = true
	}
	if len(diagnostics.condemned) > 0 {
		stats.OldestCondemnedWait = nonNegativeDuration(now.Sub(diagnostics.condemned[0].enqueuedAt))
		stats.OldestCondemnedWaitKnown = true
	}
	return stats
}

func nonNegativeDuration(value time.Duration) time.Duration {
	if value < 0 {
		return 0
	}
	return value
}

// ConnectionDisposalStats returns the physical-close ownership snapshot. It takes only the
// disposal ledger's mutex (a leaf lock) and reads the queue head timestamp, never the queue body.
func (m *ConnectionManager) ConnectionDisposalStats() adapter.ConnectionDisposalStats {
	return m.connectionDisposalStats(time.Now())
}

// ConnectionMemoryDiagnostics implements adapter.ConnectionMemoryDiagnosticsProvider. The
// returned value keeps no live pointer and the call starts/changes no lifecycle operation.
func (m *ConnectionManager) ConnectionMemoryDiagnostics() adapter.ConnectionMemoryDiagnostics {
	now := time.Now()
	tracked := m.Count()
	copyStats := m.copyBufferStats(now)
	copyStats.TrackedFlows = tracked
	return adapter.ConnectionMemoryDiagnostics{
		CopyBufferStats:         copyStats,
		ConnectionDisposalStats: m.connectionDisposalStats(now),
	}
}

var _ adapter.ConnectionMemoryDiagnosticsProvider = (*ConnectionManager)(nil)

// GrowthBudgetStats implements adapter.GrowthBudgetStatsProvider. It reads the existing growth
// budget's own snapshot; it admits, releases, advances or samples nothing. The unit meaning and
// the unknown-vs-zero boundary are the resourceguard.GrowthStats ones, not redefined here.
func (m *ConnectionManager) GrowthBudgetStats() (resourceguard.GrowthStats, bool) {
	if m == nil || m.growth == nil {
		return resourceguard.GrowthStats{}, false
	}
	return m.growth.Stats(), true
}

var _ adapter.GrowthBudgetStatsProvider = (*ConnectionManager)(nil)
