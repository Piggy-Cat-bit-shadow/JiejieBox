package libbox

import "github.com/sagernet/sing-box/adapter"

// packetFlowMemoryControlLink is the production bridge from the memory scheduler's optional
// adapter.PacketFlowMemoryControl capability to the bound client's explicitly attached
// PacketFlowMemoryControlBridge (S4 CommandServer.SetPacketFlowMemoryControlBridge). It does not
// introduce a PlatformInterface method and it does not send anything to a host that did not attach
// the optional receiver: the S4 wrapper returns receiverUnavailable for that case.
type packetFlowMemoryControlLink struct {
	wrapper *platformInterfaceWrapper
}

func (w *platformInterfaceWrapper) PacketFlowMemoryControl() adapter.PacketFlowMemoryControl {
	if w == nil {
		return nil
	}
	return packetFlowMemoryControlLink{wrapper: w}
}

func (l packetFlowMemoryControlLink) ApplyPacketFlowMemoryPolicy(request adapter.PacketFlowMemoryPolicyRequest) adapter.PacketFlowMemoryApplyOutcome {
	result := l.wrapper.applyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{
		Generation:        request.Generation,
		Version:           request.Version,
		FreezeReads:       request.FreezeReads,
		MaxPendingPackets: request.MaxPendingPackets,
		MaxPendingBytes:   request.MaxPendingBytes,
	})
	return adapter.PacketFlowMemoryApplyOutcome{
		Accepted:                result.Accepted,
		Applied:                 result.Applied,
		Reason:                  result.Reason,
		PolicyGeneration:        result.PolicyGeneration,
		PolicyVersion:           result.PolicyVersion,
		BridgeGeneration:        result.BridgeGeneration,
		AppliedPolicyGeneration: result.AppliedPolicyGeneration,
		AppliedPolicyVersion:    result.AppliedPolicyVersion,
	}
}

func (l packetFlowMemoryControlLink) RetirePacketFlowMemoryGeneration(generation uint64) adapter.PacketFlowMemoryApplyOutcome {
	result := l.wrapper.retirePacketFlowMemoryGeneration(generation)
	return adapter.PacketFlowMemoryApplyOutcome{
		Accepted:                result.Accepted,
		Applied:                 result.Applied,
		Reason:                  result.Reason,
		PolicyGeneration:        result.PolicyGeneration,
		PolicyVersion:           result.PolicyVersion,
		BridgeGeneration:        result.BridgeGeneration,
		AppliedPolicyGeneration: result.AppliedPolicyGeneration,
		AppliedPolicyVersion:    result.AppliedPolicyVersion,
	}
}

// ReadPacketFlowMemorySnapshot is the read-only counterpart of the optional capability. It
// forwards to the same explicitly attached Apple receiver and maps the Swift snapshot one-to-one.
// It does not alter Apply/Retire state, and an unavailable snapshot keeps its explicit reason
// instead of turning missing measurements into zero usage.
func (l packetFlowMemoryControlLink) ReadPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) adapter.PacketFlowMemorySnapshot {
	snapshot := l.wrapper.readPacketFlowMemorySnapshot(expectedBridgeGeneration)
	result := adapter.PacketFlowMemorySnapshot{
		Available:                  snapshot.Available,
		Reason:                     snapshot.Reason,
		Generation:                 snapshot.Generation,
		AppliedPolicyGeneration:    snapshot.AppliedPolicyGeneration,
		AppliedPolicyVersion:       snapshot.AppliedPolicyVersion,
		FreezeReads:                snapshot.FreezeReads,
		MaxPendingPackets:          snapshot.MaxPendingPackets,
		MaxPendingBytes:            snapshot.MaxPendingBytes,
		PendingPackets:             snapshot.PendingPackets,
		PendingBytes:               snapshot.PendingBytes,
		RetainedPendingFrames:      snapshot.RetainedPendingFrames,
		RetainedPendingBytes:       snapshot.RetainedPendingBytes,
		PendingArrayCapacityFrames: snapshot.PendingArrayCapacityFrames,
		PendingArrayCapacityBytes:  snapshot.PendingArrayCapacityBytes,
		ReceiveBufferBytes:         snapshot.ReceiveBufferBytes,
		InFlightReadCallbacks:      snapshot.InFlightReadCallbacks,
		FrozenReadCallbacks:        snapshot.FrozenReadCallbacks,
		DroppedToCore:              snapshot.DroppedToCore,
		DroppedToSystem:            snapshot.DroppedToSystem,
		HasLastApplyResult:         snapshot.HasLastApplyResult,
	}
	if snapshot.HasLastApplyResult {
		last := snapshot.LastApplyResult
		result.LastApplyResult = adapter.PacketFlowMemoryApplyOutcome{
			Accepted:                last.Accepted,
			Applied:                 last.Applied,
			Reason:                  last.Reason,
			PolicyGeneration:        last.PolicyGeneration,
			PolicyVersion:           last.PolicyVersion,
			BridgeGeneration:        last.BridgeGeneration,
			AppliedPolicyGeneration: last.AppliedPolicyGeneration,
			AppliedPolicyVersion:    last.AppliedPolicyVersion,
		}
	}
	return result
}

// PacketFlowMemorySnapshot exposes the optional read-only capability over the same receiver that
// provides PacketFlowMemoryControl. The provider is always present on the libbox platform wrapper
// (like PacketFlowMemoryControlProvider); a missing attached receiver is reported by the returned
// snapshot as Available=false / receiverUnavailable rather than by a nil capability.
func (w *platformInterfaceWrapper) PacketFlowMemorySnapshot() adapter.PacketFlowMemorySnapshotReader {
	if w == nil {
		return nil
	}
	return packetFlowMemoryControlLink{wrapper: w}
}

var _ adapter.PacketFlowMemoryControlProvider = (*platformInterfaceWrapper)(nil)
var _ adapter.PacketFlowMemorySnapshotProvider = (*platformInterfaceWrapper)(nil)
