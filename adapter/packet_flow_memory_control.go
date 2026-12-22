package adapter

// PacketFlowMemoryPolicyRequest is the scheduler-facing, versioned memory gate for the optional
// Apple Swift PacketFlow fallback. Zero MaxPendingPackets/MaxPendingBytes mean "no cap override"
// (the Swift optional nil); a positive cap can only tighten the bridge's configured budget.
//
// Generation identifies one memory-scheduler/timer instance and is globally monotonic. Version
// is strictly increasing within a generation. `Generation`/`Version` are assigned by the memory
// scheduler, not by the platform owner.
type PacketFlowMemoryPolicyRequest struct {
	Generation        uint64
	Version           uint64
	FreezeReads       bool
	MaxPendingPackets int
	MaxPendingBytes   int
}

// PacketFlowMemoryApplyOutcome is the owner's actual receipt for one optional-policy request.
// Accepted/Applied are deliberately separate: accepted=true/applied=false is a policy stored by
// an existing receiver for the next fallback bridge (or a bridge stopped before application),
// never a claim that a live bridge is now frozen.
type PacketFlowMemoryApplyOutcome struct {
	Accepted                bool
	Applied                 bool
	Reason                  string
	PolicyGeneration        uint64
	PolicyVersion           uint64
	BridgeGeneration        uint64
	AppliedPolicyGeneration uint64
	AppliedPolicyVersion    uint64
}

// PacketFlowMemoryControl is the optional scheduler-facing capability backed by the libbox
// CommandServer's explicitly attached Apple receiver. Implementations must be safe to call from
// the timer goroutine outside its state lock; they forward the request and return its receipt
// unchanged. No required PlatformInterface method or wire format is involved.
type PacketFlowMemoryControl interface {
	ApplyPacketFlowMemoryPolicy(request PacketFlowMemoryPolicyRequest) PacketFlowMemoryApplyOutcome
	RetirePacketFlowMemoryGeneration(generation uint64) PacketFlowMemoryApplyOutcome
}

// PacketFlowMemoryControlProvider is discovered by the memory scheduler on the optional platform
// interface object in its service context. Returning nil means no optional bridge exists.
type PacketFlowMemoryControlProvider interface {
	PacketFlowMemoryControl() PacketFlowMemoryControl
}
