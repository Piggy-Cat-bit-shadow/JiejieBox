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

var _ adapter.PacketFlowMemoryControlProvider = (*platformInterfaceWrapper)(nil)
