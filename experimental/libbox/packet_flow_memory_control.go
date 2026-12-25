package libbox

// Optional M15/M09 Go-libbox -> Apple Swift memory-control bridge.
//
// The Swift fallback PacketFlowBridge owns a queue of pendingToCore frames that Go cannot see or
// touch. Its optional PacketFlowMemoryControlReceiver (defined in the Apple source, commit
// 890634cc) accepts a versioned freeze/tighter-cap gate and returns the actual apply receipt. This
// file is the Go half of that contract: a separate optional Go interface plus an explicit setter
// (and Go-embedder auto-detection), never a new required PlatformInterface method. An older bound
// client that does not attach the bridge simply leaves it nil; Apply reports receiverUnavailable
// and never claims it applied.
//
// The Swift receiver's optional types cannot be passed through sing-ffi by identity. A generated
// Swift callback protocol uses the value types below, so a bound Apple client needs a tiny adapter
// that converts Libbox.PacketFlowMemoryPolicy to its local Swift PacketFlowMemoryPolicy and back.
// This Go layer is deliberately usable (and tested) without that macOS-only generated glue.

// PacketFlowMemoryPolicy is the versioned owner policy for the Swift fallback's pendingToCore
// lane. A zero MaxPendingPackets or MaxPendingBytes means "no cap override" (the Swift contract's
// nil optional); positive caps can only tighten the bridge's own budget. Negative values and a
// non-zero byte cap below 4096 are invalid and must be reported as invalidPolicy, never applied.
//
// Generation is the caller's monotonic owner/fallback generation; Version is strictly increasing
// inside one generation. The Apple provider is the authority that stores the latest policy and
// rejects old generations/versions. This bridge forwards the receipt unchanged.
type PacketFlowMemoryPolicy struct {
	Generation        uint64
	Version           uint64
	FreezeReads       bool
	MaxPendingPackets int
	MaxPendingBytes   int
}

// PacketFlowMemoryApplyResult is the Go-facing form of the Swift receiver's receipt. Accepted
// means the version/generation passed the receiver's ordering check; Applied means a live
// fallback bridge serial queue holds the policy. In particular Accepted=true, Applied=false with
// Reason=storedForNextBridge is NOT an application to a live bridge.
type PacketFlowMemoryApplyResult struct {
	Accepted                bool
	Applied                 bool
	Reason                  string
	PolicyGeneration        uint64
	PolicyVersion           uint64
	BridgeGeneration        uint64
	AppliedPolicyGeneration uint64
	AppliedPolicyVersion    uint64
}

// PacketFlowMemorySnapshot is one optional, read-only observation of the Apple fallback's
// pendingToCore lane. It is a measurement, never a policy receipt: reading it does not apply,
// renew or retire any policy and must not be used to claim that a gate took effect.
//
// The Swift packetFlowMemorySnapshot() returns nil when there is no live fallback bridge (no
// receiver attached, the bridge stopped, or the bridge never started). This Go value carries that
// as Available=false with a Reason instead of a second return value: sing-ffi accepts one result
// value and an optional error, so a (snapshot, bool) pair would not cross the generated boundary.
// When Available is false every numeric field and LastApplyResult are zero placeholders. They are
// NOT measurements: a consumer must check Available before using any number, and "unavailable"
// must never be rendered as a measured zero.
//
// Generation is the Swift PacketFlowBridge generation that produced the snapshot. It is not the
// owner/policy generation (that is AppliedPolicyGeneration); a caller that wants the snapshot of
// one particular bridge passes that bridge generation as expectedBridgeGeneration.
// LastApplyResult is the receiver's most recent apply/retire receipt. It is optional in Swift, so
// HasLastApplyResult separates "no receipt yet" from an all-zero receipt.
type PacketFlowMemorySnapshot struct {
	Available bool
	// Reason is meaningful when Available is false: receiverUnavailable (no Go bridge attached),
	// bridgeUnavailable (the receiver has no live fallback bridge), staleGeneration,
	// invalidGeneration or invalidSnapshot. It is empty for an available snapshot.
	Reason string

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
	LastApplyResult    PacketFlowMemoryApplyResult
}

// Reasons synthesized or recognized by this layer. Reasons returned by the Apple receiver use
// the same raw strings as its Swift enum: applied, unchanged, retired, storedForNextBridge,
// bridgeStopped, staleGeneration, staleVersion, invalidPolicy.
const (
	PacketFlowMemoryReasonApplied             = "applied"
	PacketFlowMemoryReasonStoredForNextBridge = "storedForNextBridge"
	PacketFlowMemoryReasonInvalidPolicy       = "invalidPolicy"
	PacketFlowMemoryReasonInvalidGeneration   = "invalidGeneration"
	PacketFlowMemoryReasonReceiverUnavailable = "receiverUnavailable"
)

// Reasons carried by an unavailable PacketFlowMemorySnapshot. They are strings, not the policy
// reasons above: a snapshot can also be unavailable because the receiver has no live fallback
// bridge, or because it belongs to a different bridge generation.
const (
	PacketFlowMemorySnapshotReasonReceiverUnavailable = "receiverUnavailable"
	PacketFlowMemorySnapshotReasonBridgeUnavailable   = "bridgeUnavailable"
	PacketFlowMemorySnapshotReasonStaleGeneration     = "staleGeneration"
	PacketFlowMemorySnapshotReasonInvalidGeneration   = "invalidGeneration"
	PacketFlowMemorySnapshotReasonInvalidSnapshot     = "invalidSnapshot"
)

// PacketFlowMemoryControlBridge is the optional generated-boundary counterpart of the Apple
// receiver. It is intentionally not PlatformInterface and not the Apple-local protocol name.
// The bound-client generated adapter should forward all three methods and map the value types
// one-to-one, including the zero-cap => nil-sentinel conversion. ReadPacketFlowMemorySnapshot
// is read-only and runs the receiver's serial queue synchronously, so callers must not use it
// from a pressure hot path or while holding the power-report recorder lock; it belongs on the
// existing sampling worker outside those locks.
type PacketFlowMemoryControlBridge interface {
	ApplyPacketFlowMemoryPolicy(policy PacketFlowMemoryPolicy) PacketFlowMemoryApplyResult
	RetirePacketFlowMemoryGeneration(generation uint64) PacketFlowMemoryApplyResult
	ReadPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) PacketFlowMemorySnapshot
}

func (p PacketFlowMemoryPolicy) validPacketFlowMemoryPolicy() bool {
	if p.Generation == 0 || p.Version == 0 {
		return false
	}
	if p.MaxPendingPackets < 0 || p.MaxPendingBytes < 0 {
		return false
	}
	if p.MaxPendingBytes > 0 && p.MaxPendingBytes < 4096 {
		return false
	}
	return true
}

func (w *platformInterfaceWrapper) setPacketFlowMemoryControlBridge(bridge PacketFlowMemoryControlBridge) {
	w.packetFlowMemoryAccess.Lock()
	w.packetFlowMemoryBridge = bridge
	w.packetFlowMemoryAccess.Unlock()
}

func (w *platformInterfaceWrapper) currentPacketFlowMemoryControlBridge() PacketFlowMemoryControlBridge {
	w.packetFlowMemoryAccess.Lock()
	defer w.packetFlowMemoryAccess.Unlock()
	return w.packetFlowMemoryBridge
}

// applyPacketFlowMemoryPolicy sends one versioned policy through the explicitly attached optional
// bridge. Missing bridge and unsupported/invalid fields are explicit non-applications. All valid
// decisions (including stale generation/version and the no-live-bridge storedForNextBridge case)
// come from the Apple receiver's own result; this layer never invents Applied=true.
func (w *platformInterfaceWrapper) applyPacketFlowMemoryPolicy(policy PacketFlowMemoryPolicy) PacketFlowMemoryApplyResult {
	result := PacketFlowMemoryApplyResult{
		PolicyGeneration: policy.Generation,
		PolicyVersion:    policy.Version,
	}
	if !policy.validPacketFlowMemoryPolicy() {
		result.Reason = PacketFlowMemoryReasonInvalidPolicy
		return result
	}
	bridge := w.currentPacketFlowMemoryControlBridge()
	if bridge == nil {
		result.Reason = PacketFlowMemoryReasonReceiverUnavailable
		return result
	}
	return bridge.ApplyPacketFlowMemoryPolicy(policy)
}

// retirePacketFlowMemoryGeneration asks the receiver to clear only that owner generation.
// The Apple provider keeps a retired-generation floor, so a delayed old offer cannot re-authorize
// afterward. A zero generation is invalid and a missing bridge is explicitly not applied.
func (w *platformInterfaceWrapper) retirePacketFlowMemoryGeneration(generation uint64) PacketFlowMemoryApplyResult {
	result := PacketFlowMemoryApplyResult{PolicyGeneration: generation}
	if generation == 0 {
		result.Reason = PacketFlowMemoryReasonInvalidGeneration
		return result
	}
	bridge := w.currentPacketFlowMemoryControlBridge()
	if bridge == nil {
		result.Reason = PacketFlowMemoryReasonReceiverUnavailable
		return result
	}
	return bridge.RetirePacketFlowMemoryGeneration(generation)
}

func packetFlowMemorySnapshotUnavailable(reason string) PacketFlowMemorySnapshot {
	return PacketFlowMemorySnapshot{Available: false, Reason: reason}
}

// validPacketFlowMemorySnapshot guards a claimed-available snapshot against a malformed receiver
// reply. All counters are counts or byte sizes produced by the Swift bridge and can never be
// negative; a zero generation cannot name a live bridge (PacketFlowBridge increments it on start).
func validPacketFlowMemorySnapshot(snapshot PacketFlowMemorySnapshot) bool {
	if snapshot.Generation == 0 {
		return false
	}
	for _, value := range []int{
		snapshot.MaxPendingPackets,
		snapshot.MaxPendingBytes,
		snapshot.PendingPackets,
		snapshot.PendingBytes,
		snapshot.RetainedPendingFrames,
		snapshot.RetainedPendingBytes,
		snapshot.PendingArrayCapacityFrames,
		snapshot.PendingArrayCapacityBytes,
		snapshot.ReceiveBufferBytes,
		snapshot.InFlightReadCallbacks,
	} {
		if value < 0 {
			return false
		}
	}
	return true
}

// readPacketFlowMemorySnapshot returns the receiver's snapshot for expectedBridgeGeneration.
// A zero expectedBridgeGeneration means "whatever live bridge the receiver holds"; a non-zero
// value requires the snapshot to name that exact bridge. Missing bridges, a missing/stopped
// receiver bridge, a stale generation and a malformed reply are all explicit Available=false
// values (and never a fabricated measured zero). The host callback is made outside every Go lock
// (the bridge pointer is copied first); it is synchronous with the receiver's own serial queue.
func (w *platformInterfaceWrapper) readPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) PacketFlowMemorySnapshot {
	bridge := w.currentPacketFlowMemoryControlBridge()
	if bridge == nil {
		return packetFlowMemorySnapshotUnavailable(PacketFlowMemorySnapshotReasonReceiverUnavailable)
	}
	snapshot := bridge.ReadPacketFlowMemorySnapshot(expectedBridgeGeneration)
	if !snapshot.Available {
		reason := snapshot.Reason
		if reason == "" {
			reason = PacketFlowMemorySnapshotReasonBridgeUnavailable
		}
		return packetFlowMemorySnapshotUnavailable(reason)
	}
	if !validPacketFlowMemorySnapshot(snapshot) {
		if snapshot.Generation == 0 {
			return packetFlowMemorySnapshotUnavailable(PacketFlowMemorySnapshotReasonInvalidGeneration)
		}
		return packetFlowMemorySnapshotUnavailable(PacketFlowMemorySnapshotReasonInvalidSnapshot)
	}
	if expectedBridgeGeneration != 0 && snapshot.Generation != expectedBridgeGeneration {
		return packetFlowMemorySnapshotUnavailable(PacketFlowMemorySnapshotReasonStaleGeneration)
	}
	return snapshot
}
