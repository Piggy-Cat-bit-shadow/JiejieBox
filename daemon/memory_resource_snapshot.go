package daemon

import (
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/service/oomkiller"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/service"
)

// packetFlowMemoryReport is the stable JSON form of the optional Swift fallback view. The
// adapter's PacketFlowMemorySnapshot uses the same values for Go callers; this tagged form is
// what travels in the report. When available is false only reason is meaningful; no zero-valued
// counter is presented as a measurement.
type packetFlowMemoryReport struct {
	Available                  bool   `json:"available"`
	Reason                     string `json:"reason,omitempty"`
	Generation                 uint64 `json:"generation,omitempty"`
	AppliedPolicyGeneration    uint64 `json:"appliedPolicyGeneration,omitempty"`
	AppliedPolicyVersion       uint64 `json:"appliedPolicyVersion,omitempty"`
	FreezeReads                bool   `json:"freezeReads,omitempty"`
	MaxPendingPackets          int    `json:"maxPendingPackets,omitempty"`
	MaxPendingBytes            int    `json:"maxPendingBytes,omitempty"`
	PendingPackets             int    `json:"pendingPackets"`
	PendingBytes               int64  `json:"pendingBytes"`
	RetainedPendingFrames      int    `json:"retainedPendingFrames"`
	RetainedPendingBytes       int64  `json:"retainedPendingBytes"`
	PendingArrayCapacityFrames int    `json:"pendingArrayCapacityFrames"`
	PendingArrayCapacityBytes  int64  `json:"pendingArrayCapacityBytes"`
	ReceiveBufferBytes         int64  `json:"receiveBufferBytes"`
	InFlightReadCallbacks      int    `json:"inFlightReadCallbacks"`
	FrozenReadCallbacks        uint64 `json:"frozenReadCallbacks,omitempty"`
	DroppedToCore              uint64 `json:"droppedToCore,omitempty"`
	DroppedToSystem            uint64 `json:"droppedToSystem,omitempty"`
	HasLastApplyResult         bool   `json:"hasLastApplyResult,omitempty"`
}

func packetFlowReportFromAdapter(snapshot adapter.PacketFlowMemorySnapshot) packetFlowMemoryReport {
	return packetFlowMemoryReport{
		Available: snapshot.Available, Reason: snapshot.Reason,
		Generation:              snapshot.Generation,
		AppliedPolicyGeneration: snapshot.AppliedPolicyGeneration,
		AppliedPolicyVersion:    snapshot.AppliedPolicyVersion,
		FreezeReads:             snapshot.FreezeReads,
		MaxPendingPackets:       snapshot.MaxPendingPackets, MaxPendingBytes: snapshot.MaxPendingBytes,
		PendingPackets: snapshot.PendingPackets, PendingBytes: int64(snapshot.PendingBytes),
		RetainedPendingFrames:      snapshot.RetainedPendingFrames,
		RetainedPendingBytes:       int64(snapshot.RetainedPendingBytes),
		PendingArrayCapacityFrames: snapshot.PendingArrayCapacityFrames,
		PendingArrayCapacityBytes:  int64(snapshot.PendingArrayCapacityBytes),
		ReceiveBufferBytes:         int64(snapshot.ReceiveBufferBytes),
		InFlightReadCallbacks:      snapshot.InFlightReadCallbacks,
		FrozenReadCallbacks:        snapshot.FrozenReadCallbacks,
		DroppedToCore:              snapshot.DroppedToCore, DroppedToSystem: snapshot.DroppedToSystem,
		HasLastApplyResult: snapshot.HasLastApplyResult,
	}
}

// MemoryResourceSnapshot is called by the existing Power Report sampling worker outside the
// recorder lock. It captures the active instance once, then reads only optional, immutable
// provider values. It never starts/closes nodes, sockets, bridges or policy operations.
func (s *StartedService) MemoryResourceSnapshot() powerreport.AuxiliaryMemorySnapshot {
	observed := time.Now()
	result := powerreport.AuxiliaryMemorySnapshot{
		Provider: "daemon.instanceResources", ObservedAt: observed,
	}
	if s == nil || s.ctx == nil {
		result.Completeness = powerreport.DiagnosticUnavailable
		result.Missing = []string{"serviceUnavailable"}
		return result
	}
	s.serviceAccess.RLock()
	instance := s.instance
	generation := s.instanceID
	if instance == nil || instance.ctx == nil {
		s.serviceAccess.RUnlock()
		result.Completeness = powerreport.DiagnosticUnavailable
		result.Missing = []string{"instanceNotRunning"}
		return result
	}
	data := map[string]any{"instanceGeneration": generation}
	missing := make([]string, 0, 2)
	// Box-owned reads are local scalar/ledger snapshots. Hold the service read lock only for
	// these, never across the optional Swift queue.sync read below: a stuck platform callback
	// must not block reload/stop waiting for serviceAccess.
	if boxInstance := instance.Box(); boxInstance != nil {
		// Capture the recorder token this sample belongs to. Authorization below re-reads it
		// under powerReportAccess together with Enable/Disable, so a stop between the read and
		// the write cannot be overwritten and an old recording's sample cannot grant a newer one.
		var expectedRecorder *powerreport.Recorder
		if powerManager := service.FromContext[*powerreport.Manager](instance.ctx); powerManager != nil {
			expectedRecorder = powerManager.Recorder()
		}
		if hook := instance.copyObservationTestHook; hook != nil {
			hook(0)
		}
		instance.authorizeCopyBufferObservation(boxInstance, expectedRecorder)
		data["box"] = boxInstance.MemoryResourceDiagnostics()
	}
	platform := service.FromContext[adapter.PlatformInterface](instance.ctx)
	reclaimService := service.FromContext[*oomkiller.Service](instance.ctx)
	s.serviceAccess.RUnlock()
	// Drop the local Box/Instance pointer before the optional platform read. A provider blocked
	// in a platform queue must not keep the retired instance alive or mix its Box account with
	// a bridge belonging to a replacement. The final check below uses only opaque UUID equality.
	instance = nil
	expectedBridgeGeneration := uint64(0)
	if reclaimService != nil {
		expectedBridgeGeneration = reclaimService.PacketFlowBridgeGeneration()
	}
	if provider, capable := platform.(adapter.PacketFlowMemorySnapshotProvider); capable {
		reader := provider.PacketFlowMemorySnapshot()
		if reader == nil {
			data["packetFlow"] = map[string]any{"available": false, "reason": "receiverUnavailable"}
			missing = append(missing, "packetFlow.receiverUnavailable")
		} else {
			snapshot := reader.ReadPacketFlowMemorySnapshot(expectedBridgeGeneration)
			var report any = map[string]any{"available": false, "reason": snapshot.Reason}
			if snapshot.Available {
				report = packetFlowReportFromAdapter(snapshot)
			} else {
				missing = append(missing, "packetFlow."+snapshot.Reason)
			}
			data["packetFlow"] = report
			data["packetFlowExpectedGeneration"] = expectedBridgeGeneration
		}
	} else {
		// Absence of this optional Apple-only capability is normal on Windows and on stacks
		// without a controllable fallback. It is "not applicable", not zero pending packets.
		data["packetFlow"] = map[string]any{"available": false, "reason": "capabilityNotPresent"}
	}
	result.ObservedAt = time.Now()
	result.Generation = generation
	s.serviceAccess.RLock()
	stillCurrent := s.instance != nil && s.instanceID == generation
	s.serviceAccess.RUnlock()
	if !stillCurrent {
		result.Completeness = powerreport.DiagnosticUnavailable
		result.Missing = []string{"instanceChangedDuringRead"}
		return result
	}
	result.Data = data
	if len(missing) > 0 {
		result.Completeness = powerreport.DiagnosticPartial
		result.Missing = missing
	} else {
		result.Completeness = powerreport.DiagnosticComplete
	}
	return result
}

// AuxiliarySnapshotStillCurrent is the recorder worker's post-read identity check. A snapshot
// produced for a retired instance (reload or stop during a slow bridge read) must not be
// attached to the next instance's sample.
func (s *StartedService) AuxiliarySnapshotStillCurrent(snapshot powerreport.AuxiliaryMemorySnapshot) bool {
	if s == nil || snapshot.Generation == "" {
		return false
	}
	// Worker-path validation is lock-free: it must remain bounded even while a reload holds
	// serviceAccess for write. setInstanceLocked publishes this pointer on every change.
	current := s.diagnosticInstanceID.Load()
	return current != nil && *current == snapshot.Generation
}
