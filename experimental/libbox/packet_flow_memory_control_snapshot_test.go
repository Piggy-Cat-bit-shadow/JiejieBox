package libbox

import (
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

func packetFlowMemorySnapshotTestValue() PacketFlowMemorySnapshot {
	return PacketFlowMemorySnapshot{
		Available:                  true,
		Generation:                 42,
		AppliedPolicyGeneration:    7,
		AppliedPolicyVersion:       3,
		FreezeReads:                true,
		MaxPendingPackets:          1024,
		MaxPendingBytes:            4 << 20,
		PendingPackets:             11,
		PendingBytes:               9000,
		RetainedPendingFrames:      17,
		RetainedPendingBytes:       12000,
		PendingArrayCapacityFrames: 64,
		PendingArrayCapacityBytes:  64000,
		ReceiveBufferBytes:         2048,
		InFlightReadCallbacks:      1,
		FrozenReadCallbacks:        2,
		DroppedToCore:              3,
		DroppedToSystem:            4,
		HasLastApplyResult:         true,
		LastApplyResult: PacketFlowMemoryApplyResult{
			Accepted:                true,
			Applied:                 true,
			Reason:                  PacketFlowMemoryReasonApplied,
			PolicyGeneration:        7,
			PolicyVersion:           3,
			BridgeGeneration:        42,
			AppliedPolicyGeneration: 7,
			AppliedPolicyVersion:    3,
		},
	}
}

func assertPacketFlowMemorySnapshotUnavailable(t *testing.T, snapshot PacketFlowMemorySnapshot, reason string) {
	t.Helper()
	want := PacketFlowMemorySnapshot{Available: false, Reason: reason}
	if !reflect.DeepEqual(snapshot, want) {
		t.Fatalf("unavailable snapshot must keep only the explicit reason and zero placeholders: got=%+v want=%+v", snapshot, want)
	}
}

func TestPacketFlowMemorySnapshotWithoutBridgeIsExplicitlyUnavailable(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	for _, expected := range []uint64{0, 42} {
		snapshot := server.ReadPacketFlowMemorySnapshot(expected)
		assertPacketFlowMemorySnapshotUnavailable(t, snapshot, PacketFlowMemorySnapshotReasonReceiverUnavailable)
	}
}

func TestPacketFlowMemorySnapshotForwardsEveryFieldWithoutChangingPolicy(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{snapshotResult: packetFlowMemorySnapshotTestValue()}
	server.SetPacketFlowMemoryControlBridge(bridge)

	for _, expected := range []uint64{0, 42} {
		got := server.ReadPacketFlowMemorySnapshot(expected)
		if !reflect.DeepEqual(got, packetFlowMemorySnapshotTestValue()) {
			t.Fatalf("snapshot did not round-trip field-for-field for expected=%d: got=%+v", expected, got)
		}
	}
	if !reflect.DeepEqual(bridge.snapshotCalls, []uint64{0, 42}) {
		t.Fatalf("snapshot read did not forward the expected bridge generation unchanged: %v", bridge.snapshotCalls)
	}
	if len(bridge.applyCalls) != 0 || len(bridge.retireCalls) != 0 {
		t.Fatalf("read-only snapshot changed policy state: apply=%d retire=%d", len(bridge.applyCalls), len(bridge.retireCalls))
	}
	if generation, version, frozen := bridge.appliedState(); generation != 0 || version != 0 || frozen {
		t.Fatalf("read-only snapshot produced a policy state: gen=%d ver=%d frozen=%t", generation, version, frozen)
	}
}

func TestPacketFlowMemorySnapshotWithoutLastApplyResultIsNotFabricated(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	want := packetFlowMemorySnapshotTestValue()
	want.HasLastApplyResult = false
	want.LastApplyResult = PacketFlowMemoryApplyResult{}
	bridge := &packetFlowMemoryTestBridge{snapshotResult: want}
	server.SetPacketFlowMemoryControlBridge(bridge)

	got := server.ReadPacketFlowMemorySnapshot(0)
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("absent last apply result was changed: got=%+v want=%+v", got, want)
	}
	if got.HasLastApplyResult {
		t.Fatal("an absent last apply result was reported as present")
	}
}

func TestPacketFlowMemorySnapshotUnavailableFromBridgeKeepsReasonAndDropsNumbers(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	leaked := packetFlowMemorySnapshotTestValue()
	leaked.Available = false
	leaked.Reason = PacketFlowMemorySnapshotReasonBridgeUnavailable
	bridge := &packetFlowMemoryTestBridge{snapshotResult: leaked}
	server.SetPacketFlowMemoryControlBridge(bridge)

	got := server.ReadPacketFlowMemorySnapshot(0)
	assertPacketFlowMemorySnapshotUnavailable(t, got, PacketFlowMemorySnapshotReasonBridgeUnavailable)

	// A bridge that says unavailable without naming a reason still may not leak its placeholders as
	// though they were measurements.
	bridge.snapshotResult = PacketFlowMemorySnapshot{}
	got = server.ReadPacketFlowMemorySnapshot(0)
	assertPacketFlowMemorySnapshotUnavailable(t, got, PacketFlowMemorySnapshotReasonBridgeUnavailable)
}

func TestPacketFlowMemorySnapshotRejectsStaleAndInvalidGeneration(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{snapshotResult: packetFlowMemorySnapshotTestValue()}
	server.SetPacketFlowMemoryControlBridge(bridge)

	// The receiver answered for bridge 42 but the caller requires bridge 43.
	stale := server.ReadPacketFlowMemorySnapshot(43)
	assertPacketFlowMemorySnapshotUnavailable(t, stale, PacketFlowMemorySnapshotReasonStaleGeneration)

	// A live snapshot cannot have bridge generation zero.
	invalid := packetFlowMemorySnapshotTestValue()
	invalid.Generation = 0
	bridge.snapshotResult = invalid
	zeroGeneration := server.ReadPacketFlowMemorySnapshot(0)
	assertPacketFlowMemorySnapshotUnavailable(t, zeroGeneration, PacketFlowMemorySnapshotReasonInvalidGeneration)

	// Negative counters cannot come from the Swift queue and must not be forwarded.
	negative := packetFlowMemorySnapshotTestValue()
	negative.PendingPackets = -1
	bridge.snapshotResult = negative
	badCounters := server.ReadPacketFlowMemorySnapshot(42)
	assertPacketFlowMemorySnapshotUnavailable(t, badCounters, PacketFlowMemorySnapshotReasonInvalidSnapshot)
}

func TestPacketFlowMemorySnapshotUnavailableAfterDetach(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{snapshotResult: packetFlowMemorySnapshotTestValue()}
	server.SetPacketFlowMemoryControlBridge(bridge)
	if got := server.ReadPacketFlowMemorySnapshot(42); !got.Available {
		t.Fatalf("attached snapshot bridge was not readable: %+v", got)
	}
	server.SetPacketFlowMemoryControlBridge(nil)
	assertPacketFlowMemorySnapshotUnavailable(t, server.ReadPacketFlowMemorySnapshot(42), PacketFlowMemorySnapshotReasonReceiverUnavailable)
}

func TestPacketFlowMemorySnapshotProviderLinkMapsSnapshotAndReceipt(t *testing.T) {
	wrapper := &platformInterfaceWrapper{}
	var provider adapter.PacketFlowMemorySnapshotProvider = wrapper
	reader := provider.PacketFlowMemorySnapshot()
	if reader == nil {
		t.Fatal("production libbox wrapper must expose the optional snapshot reader")
	}
	assertAdapterUnavailable := func(got adapter.PacketFlowMemorySnapshot, reason string) {
		t.Helper()
		want := adapter.PacketFlowMemorySnapshot{Available: false, Reason: reason}
		if !reflect.DeepEqual(got, want) {
			t.Fatalf("adapter snapshot must be explicitly unavailable with zero placeholders: got=%+v want=%+v", got, want)
		}
	}
	assertAdapterUnavailable(reader.ReadPacketFlowMemorySnapshot(0), PacketFlowMemorySnapshotReasonReceiverUnavailable)

	bridge := &packetFlowMemoryTestBridge{snapshotResult: packetFlowMemorySnapshotTestValue()}
	wrapper.setPacketFlowMemoryControlBridge(bridge)
	got := reader.ReadPacketFlowMemorySnapshot(42)
	if !got.Available || got.Generation != 42 || got.PendingPackets != 11 || got.PendingBytes != 9000 ||
		got.RetainedPendingFrames != 17 || got.RetainedPendingBytes != 12000 ||
		got.PendingArrayCapacityFrames != 64 || got.PendingArrayCapacityBytes != 64000 ||
		got.ReceiveBufferBytes != 2048 || got.InFlightReadCallbacks != 1 || got.FrozenReadCallbacks != 2 ||
		got.DroppedToCore != 3 || got.DroppedToSystem != 4 || !got.FreezeReads {
		t.Fatalf("adapter snapshot mapping mismatch: %+v", got)
	}
	if got.AppliedPolicyGeneration != 7 || got.AppliedPolicyVersion != 3 || got.MaxPendingPackets != 1024 || got.MaxPendingBytes != 4<<20 {
		t.Fatalf("adapter snapshot policy fields mismatch: %+v", got)
	}
	if !got.HasLastApplyResult || got.LastApplyResult.Accepted != true || got.LastApplyResult.Applied != true ||
		got.LastApplyResult.Reason != PacketFlowMemoryReasonApplied || got.LastApplyResult.PolicyGeneration != 7 ||
		got.LastApplyResult.PolicyVersion != 3 || got.LastApplyResult.BridgeGeneration != 42 {
		t.Fatalf("adapter snapshot last apply receipt mismatch: %+v", got.LastApplyResult)
	}
	assertAdapterUnavailable(reader.ReadPacketFlowMemorySnapshot(43), PacketFlowMemorySnapshotReasonStaleGeneration)

	var nilWrapper *platformInterfaceWrapper
	if nilWrapper.PacketFlowMemorySnapshot() != nil {
		t.Fatal("nil platform wrapper must not advertise a snapshot reader")
	}
}

func TestNewCommandServerAutoAttachesGoPacketFlowMemorySnapshot(t *testing.T) {
	bridge := &packetFlowMemoryTestBridge{snapshotResult: packetFlowMemorySnapshotTestValue()}
	platform := packetFlowMemoryTestPlatform{bridge: bridge}
	server, err := NewCommandServer(tunFailureTestHandler{}, platform)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	got := server.ReadPacketFlowMemorySnapshot(42)
	if !got.Available || got.Generation != 42 || got.RetainedPendingBytes != 12000 {
		t.Fatalf("NewCommandServer did not auto-attach the Go embedder snapshot bridge: %+v", got)
	}
}
