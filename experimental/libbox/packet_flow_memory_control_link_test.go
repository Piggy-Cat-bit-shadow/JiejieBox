package libbox

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

func TestPacketFlowMemoryControlLinkForwardsToRegisteredOptionalReceiver(t *testing.T) {
	wrapper := &platformInterfaceWrapper{}
	var provider adapter.PacketFlowMemoryControlProvider = wrapper
	link := provider.PacketFlowMemoryControl()
	if link == nil {
		t.Fatal("production libbox wrapper must expose the optional scheduler capability")
	}
	bridge := &packetFlowMemoryTestBridge{}
	wrapper.setPacketFlowMemoryControlBridge(bridge)

	first := link.ApplyPacketFlowMemoryPolicy(adapter.PacketFlowMemoryPolicyRequest{
		Generation: 71, Version: 1, FreezeReads: true,
		MaxPendingPackets: 1024, MaxPendingBytes: 4 << 20,
	})
	if !first.Accepted || !first.Applied || first.Reason != PacketFlowMemoryReasonApplied ||
		first.PolicyGeneration != 71 || first.PolicyVersion != 1 ||
		first.AppliedPolicyGeneration != 71 || first.AppliedPolicyVersion != 1 {
		t.Fatalf("real optional receiver was not applied through scheduler link: %+v", first)
	}
	generation, version, frozen := bridge.appliedState()
	if generation != 71 || version != 1 || !frozen {
		t.Fatalf("receiver state after apply = gen %d ver %d freeze=%v", generation, version, frozen)
	}

	recovered := link.ApplyPacketFlowMemoryPolicy(adapter.PacketFlowMemoryPolicyRequest{
		Generation: 71, Version: 2,
	})
	if !recovered.Accepted || !recovered.Applied || recovered.Reason != PacketFlowMemoryReasonApplied ||
		recovered.AppliedPolicyVersion != 2 {
		t.Fatalf("newer unfreeze version was not applied: %+v", recovered)
	}
	_, version, frozen = bridge.appliedState()
	if version != 2 || frozen {
		t.Fatalf("recovery did not replace the old freeze: version=%d freeze=%v", version, frozen)
	}

	retired := link.RetirePacketFlowMemoryGeneration(71)
	if !retired.Accepted || !retired.Applied || retired.Reason != "retired" {
		t.Fatalf("generation retire was not applied by optional receiver: %+v", retired)
	}
	if len(bridge.applyCalls) != 2 || len(bridge.retireCalls) != 1 {
		t.Fatalf("link did not preserve exact call counts: apply=%d retire=%d", len(bridge.applyCalls), len(bridge.retireCalls))
	}
	old := bridge.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{
		Generation: 70, Version: 99, FreezeReads: true,
	})
	if old.Accepted || old.Applied || old.Reason != "staleGeneration" {
		t.Fatalf("receiver must reject an older generation after retirement: %+v", old)
	}
}

func TestPacketFlowMemoryControlLinkWithoutRegisteredReceiverIsNotApplied(t *testing.T) {
	wrapper := &platformInterfaceWrapper{}
	link := wrapper.PacketFlowMemoryControl()
	if link == nil {
		t.Fatal("the platform capability exists even when the optional client receiver is not attached")
	}
	result := link.ApplyPacketFlowMemoryPolicy(adapter.PacketFlowMemoryPolicyRequest{
		Generation: 5, Version: 1, FreezeReads: true,
	})
	if result.Accepted || result.Applied || result.Reason != PacketFlowMemoryReasonReceiverUnavailable ||
		result.PolicyGeneration != 5 || result.PolicyVersion != 1 {
		t.Fatalf("no registered receiver must report explicit not-applied: %+v", result)
	}
	retired := link.RetirePacketFlowMemoryGeneration(5)
	if retired.Accepted || retired.Applied || retired.Reason != PacketFlowMemoryReasonReceiverUnavailable {
		t.Fatalf("retire without receiver must report explicit not-applied: %+v", retired)
	}
	var nilWrapper *platformInterfaceWrapper
	if nilWrapper.PacketFlowMemoryControl() != nil {
		t.Fatal("nil platform wrapper must not advertise a link")
	}
}
