import Foundation
import Libbox

/// Apple-side glue for the generated sing-ffi callback protocol `Libbox.PacketFlowMemoryControlBridge`.
///
/// The pinned Apple commit's receiver is Apple-local (`PacketFlowMemoryControlReceiver`, with
/// optional caps), while the generated callback protocol uses module-qualified Libbox value types
/// and Int zero sentinels. This adapter is the explicit type conversion at that boundary; it is
/// not a second policy/owner. prepare-apple-client.sh installs it into the working tree of the
/// pinned Apple checkout without changing that checkout's commit.
final class PacketFlowMemoryControlAdapter: Libbox.PacketFlowMemoryControlBridge, @unchecked Sendable {
    private let receiver: any PacketFlowMemoryControlReceiver

    init(_ receiver: any PacketFlowMemoryControlReceiver) {
        self.receiver = receiver
    }

    private func convert(_ result: PacketFlowMemoryApplyResult) -> Libbox.PacketFlowMemoryApplyResult {
        Libbox.PacketFlowMemoryApplyResult(
            accepted: result.accepted,
            applied: result.applied,
            reason: result.reason.rawValue,
            policyGeneration: result.policyGeneration,
            policyVersion: result.policyVersion,
            bridgeGeneration: result.bridgeGeneration,
            appliedPolicyGeneration: result.appliedPolicyGeneration,
            appliedPolicyVersion: result.appliedPolicyVersion
        )
    }

    func applyPacketFlowMemoryPolicy(_ policy: Libbox.PacketFlowMemoryPolicy) -> Libbox.PacketFlowMemoryApplyResult {
        // Go sends 0 for an unset optional cap. The S3 Swift contract uses nil for no override;
        // Go already refuses negative and below-floor byte caps without calling this bridge.
        let localPolicy = PacketFlowMemoryPolicy(
            generation: policy.generation,
            version: policy.version,
            freezeReads: policy.freezeReads,
            maxPendingPackets: policy.maxPendingPackets == 0 ? nil : policy.maxPendingPackets,
            maxPendingBytes: policy.maxPendingBytes == 0 ? nil : policy.maxPendingBytes
        )
        return convert(receiver.applyPacketFlowMemoryPolicy(localPolicy))
    }

    func retirePacketFlowMemoryGeneration(_ generation: UInt64) -> Libbox.PacketFlowMemoryApplyResult {
        convert(receiver.retirePacketFlowMemoryGeneration(generation))
    }

    /// Read-only snapshot of the receiver's live fallback bridge. Nothing here applies or retires
    /// a policy. A nil receiver snapshot (no attached receiver bridge or a stopped bridge) and a
    /// bridge from any other generation are explicit unavailable values; their numeric fields are
    /// placeholders and must not be presented as measured zero.
    func readPacketFlowMemorySnapshot(_ expectedBridgeGeneration: UInt64) -> Libbox.PacketFlowMemorySnapshot {
        guard let snapshot = receiver.packetFlowMemorySnapshot() else {
            return Self.unavailableSnapshot("bridgeUnavailable")
        }
        guard snapshot.generation != 0 else {
            return Self.unavailableSnapshot("invalidGeneration")
        }
        if expectedBridgeGeneration != 0, snapshot.generation != expectedBridgeGeneration {
            return Self.unavailableSnapshot("staleGeneration")
        }
        let lastApplyResult: Libbox.PacketFlowMemoryApplyResult
        if let result = snapshot.lastApplyResult {
            lastApplyResult = convert(result)
        } else {
            lastApplyResult = Self.noApplyResult
        }
        return Libbox.PacketFlowMemorySnapshot(
            available: true,
            reason: "",
            generation: snapshot.generation,
            appliedPolicyGeneration: snapshot.appliedPolicyGeneration,
            appliedPolicyVersion: snapshot.appliedPolicyVersion,
            freezeReads: snapshot.freezeReads,
            maxPendingPackets: snapshot.maxPendingPackets,
            maxPendingBytes: snapshot.maxPendingBytes,
            pendingPackets: snapshot.pendingPackets,
            pendingBytes: snapshot.pendingBytes,
            retainedPendingFrames: snapshot.retainedPendingFrames,
            retainedPendingBytes: snapshot.retainedPendingBytes,
            pendingArrayCapacityFrames: snapshot.pendingArrayCapacityFrames,
            pendingArrayCapacityBytes: snapshot.pendingArrayCapacityBytes,
            receiveBufferBytes: snapshot.receiveBufferBytes,
            inFlightReadCallbacks: snapshot.inFlightReadCallbacks,
            frozenReadCallbacks: snapshot.frozenReadCallbacks,
            droppedToCore: snapshot.droppedToCore,
            droppedToSystem: snapshot.droppedToSystem,
            hasLastApplyResult: snapshot.lastApplyResult != nil,
            lastApplyResult: lastApplyResult
        )
    }

    private static let noApplyResult = Libbox.PacketFlowMemoryApplyResult(
        accepted: false,
        applied: false,
        reason: "",
        policyGeneration: 0,
        policyVersion: 0,
        bridgeGeneration: 0,
        appliedPolicyGeneration: 0,
        appliedPolicyVersion: 0
    )

    private static func unavailableSnapshot(_ reason: String) -> Libbox.PacketFlowMemorySnapshot {
        Libbox.PacketFlowMemorySnapshot(
            available: false,
            reason: reason,
            generation: 0,
            appliedPolicyGeneration: 0,
            appliedPolicyVersion: 0,
            freezeReads: false,
            maxPendingPackets: 0,
            maxPendingBytes: 0,
            pendingPackets: 0,
            pendingBytes: 0,
            retainedPendingFrames: 0,
            retainedPendingBytes: 0,
            pendingArrayCapacityFrames: 0,
            pendingArrayCapacityBytes: 0,
            receiveBufferBytes: 0,
            inFlightReadCallbacks: 0,
            frozenReadCallbacks: 0,
            droppedToCore: 0,
            droppedToSystem: 0,
            hasLastApplyResult: false,
            lastApplyResult: noApplyResult
        )
    }
}
