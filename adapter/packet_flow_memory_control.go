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

// PacketFlowMemorySnapshot is the optional read-only view of the Apple fallback's pendingToCore
// lane at one bridge generation. It is a point-in-time measurement, not a policy receipt and not
// permission for any action. All byte counts are logical bytes (the frames retained by the
// Swift array), never RSS, and the array capacity is reported separately from the live backlog.
//
// Available=false is the only meaning of the zero-valued fields in that case: they are
// placeholders, not measured zero. A consumer must check Available before using any number.
// Generation is the Swift PacketFlowBridge generation; AppliedPolicyGeneration is the owner /
// policy generation last applied to that bridge. LastApplyResult is the receiver's latest
// apply/retire receipt and is optional (HasLastApplyResult distinguishes "no receipt yet").
type PacketFlowMemorySnapshot struct {
	Available bool
	Reason    string

	Generation              uint64
	AppliedPolicyGeneration uint64
	AppliedPolicyVersion    uint64
	FreezeReads             bool
	MaxPendingPackets       int
	MaxPendingBytes         int

	PendingPackets             int
	PendingBytes               int
	RetainedPendingFrames      int
	RetainedPendingBytes       int
	PendingArrayCapacityFrames int
	PendingArrayCapacityBytes  int
	ReceiveBufferBytes         int
	InFlightReadCallbacks      int
	FrozenReadCallbacks        uint64
	DroppedToCore              uint64
	DroppedToSystem            uint64

	HasLastApplyResult bool
	LastApplyResult    PacketFlowMemoryApplyOutcome
}

// PacketFlowMemorySnapshotReader is the scheduler-facing, read-only counterpart of
// PacketFlowMemoryControl. ReadPacketFlowMemorySnapshot is synchronous with the Apple fallback's
// serial queue and can block until that queue is idle: call it only from an existing sampling
// worker, outside the power-report recorder lock and never from a pressure/policy hot path.
// expectedBridgeGeneration == 0 reads the current live bridge; a non-zero value requires the
// snapshot to name exactly that bridge generation (otherwise the result is explicitly unavailable).
type PacketFlowMemorySnapshotReader interface {
	ReadPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) PacketFlowMemorySnapshot
}

// PacketFlowMemorySnapshotProvider is discovered by a sampler on the optional platform interface
// object in its service context (the same platform interface that may implement
// PacketFlowMemoryControlProvider). Returning nil means no snapshot capability exists. It is a
// separate optional interface so a platform that implements only the scheduler-facing
// PacketFlowMemoryControl contract keeps compiling and behaving as before.
type PacketFlowMemorySnapshotProvider interface {
	PacketFlowMemorySnapshot() PacketFlowMemorySnapshotReader
}
