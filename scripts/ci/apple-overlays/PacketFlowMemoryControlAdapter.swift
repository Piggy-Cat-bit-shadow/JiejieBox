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
}
