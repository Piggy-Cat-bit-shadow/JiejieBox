package libbox

import (
	"sync"
	"testing"
)

// packetFlowMemoryTestBridge models the ordering/storage half of the Swift provider receiver. It
// does not stand in for Apple's PacketFlowBridge runtime: a successful fake receipt proves the Go
// optional bridge was discovered and its versioned request/receipt/retire was forwarded, not that
// NetworkExtension applied a policy on a device.
type packetFlowMemoryTestBridge struct {
	access sync.Mutex

	appliedGeneration uint64
	appliedVersion    uint64
	freezeReads       bool
	retiredGeneration uint64
	applyCalls        []PacketFlowMemoryPolicy
	retireCalls       []uint64
	forcedResult      *PacketFlowMemoryApplyResult

	snapshotResult PacketFlowMemorySnapshot
	snapshotCalls  []uint64
}

func (b *packetFlowMemoryTestBridge) ApplyPacketFlowMemoryPolicy(policy PacketFlowMemoryPolicy) PacketFlowMemoryApplyResult {
	b.access.Lock()
	defer b.access.Unlock()
	b.applyCalls = append(b.applyCalls, policy)
	result := PacketFlowMemoryApplyResult{
		PolicyGeneration:        policy.Generation,
		PolicyVersion:           policy.Version,
		AppliedPolicyGeneration: b.appliedGeneration,
		AppliedPolicyVersion:    b.appliedVersion,
	}
	if b.forcedResult != nil {
		forced := *b.forcedResult
		result = forced
		result.PolicyGeneration = policy.Generation
		result.PolicyVersion = policy.Version
		return result
	}
	if policy.Generation <= b.retiredGeneration || policy.Generation < b.appliedGeneration {
		result.Reason = "staleGeneration"
		return result
	}
	if policy.Generation == b.appliedGeneration {
		switch {
		case policy.Version < b.appliedVersion:
			result.Reason = "staleVersion"
			return result
		case policy.Version == b.appliedVersion:
			result.Accepted = true
			result.Applied = true
			result.Reason = "unchanged"
			return result
		}
	}
	b.appliedGeneration = policy.Generation
	b.appliedVersion = policy.Version
	b.freezeReads = policy.FreezeReads
	result.Accepted = true
	result.Applied = true
	result.Reason = "applied"
	result.AppliedPolicyGeneration = b.appliedGeneration
	result.AppliedPolicyVersion = b.appliedVersion
	return result
}

func (b *packetFlowMemoryTestBridge) RetirePacketFlowMemoryGeneration(generation uint64) PacketFlowMemoryApplyResult {
	b.access.Lock()
	defer b.access.Unlock()
	b.retireCalls = append(b.retireCalls, generation)
	result := PacketFlowMemoryApplyResult{
		PolicyGeneration:        generation,
		AppliedPolicyGeneration: b.appliedGeneration,
		AppliedPolicyVersion:    b.appliedVersion,
	}
	if generation == 0 || generation != b.appliedGeneration {
		result.Reason = "staleGeneration"
		return result
	}
	retiredVersion := b.appliedVersion
	if generation > b.retiredGeneration {
		b.retiredGeneration = generation
	}
	b.appliedGeneration = 0
	b.appliedVersion = 0
	b.freezeReads = false
	result.Accepted = true
	result.Applied = true
	result.Reason = "retired"
	result.PolicyVersion = retiredVersion
	return result
}

// ReadPacketFlowMemorySnapshot returns exactly the configured observation; generation/availability
// validation lives in the Go wrapper under test, not in this stub.
func (b *packetFlowMemoryTestBridge) ReadPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) PacketFlowMemorySnapshot {
	b.access.Lock()
	defer b.access.Unlock()
	b.snapshotCalls = append(b.snapshotCalls, expectedBridgeGeneration)
	return b.snapshotResult
}

func (b *packetFlowMemoryTestBridge) appliedState() (generation, version uint64, frozen bool) {
	b.access.Lock()
	defer b.access.Unlock()
	return b.appliedGeneration, b.appliedVersion, b.freezeReads
}

func newPacketFlowMemoryTestServer() *CommandServer {
	return &CommandServer{platformWrapper: &platformInterfaceWrapper{}}
}

func TestPacketFlowMemoryControlWithoutBridgeIsExplicitlyNotApplied(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	policy := PacketFlowMemoryPolicy{Generation: 7, Version: 1, FreezeReads: true}
	result := server.ApplyPacketFlowMemoryPolicy(policy)
	if result.Accepted || result.Applied || result.Reason != PacketFlowMemoryReasonReceiverUnavailable {
		t.Fatalf("no bridge must be explicit not-applied: %+v", result)
	}
	if result.PolicyGeneration != policy.Generation || result.PolicyVersion != policy.Version {
		t.Fatalf("not-applied receipt lost the requested policy identity: %+v", result)
	}
	retired := server.RetirePacketFlowMemoryGeneration(policy.Generation)
	if retired.Accepted || retired.Applied || retired.Reason != PacketFlowMemoryReasonReceiverUnavailable {
		t.Fatalf("retire without a bridge must be explicit not-applied: %+v", retired)
	}
}

func TestPacketFlowMemoryControlInvalidFieldsAreNotForwarded(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{}
	server.SetPacketFlowMemoryControlBridge(bridge)
	invalid := []PacketFlowMemoryPolicy{
		{Generation: 0, Version: 1},
		{Generation: 1, Version: 0},
		{Generation: 1, Version: 1, MaxPendingPackets: -1},
		{Generation: 1, Version: 1, MaxPendingBytes: -1},
		{Generation: 1, Version: 1, MaxPendingBytes: 1},
		{Generation: 1, Version: 1, MaxPendingBytes: 4095},
	}
	for _, policy := range invalid {
		result := server.ApplyPacketFlowMemoryPolicy(policy)
		if result.Accepted || result.Applied || result.Reason != PacketFlowMemoryReasonInvalidPolicy {
			t.Fatalf("invalid policy was not explicitly refused: policy=%+v result=%+v", policy, result)
		}
		if result.PolicyGeneration != policy.Generation || result.PolicyVersion != policy.Version {
			t.Fatalf("invalid-policy receipt lost policy identity: %+v", result)
		}
	}
	if len(bridge.applyCalls) != 0 {
		t.Fatalf("invalid policies reached the host callback: %+v", bridge.applyCalls)
	}
	badRetire := server.RetirePacketFlowMemoryGeneration(0)
	if badRetire.Accepted || badRetire.Applied || badRetire.Reason != PacketFlowMemoryReasonInvalidGeneration {
		t.Fatalf("generation zero was not refused: %+v", badRetire)
	}
	if len(bridge.retireCalls) != 0 {
		t.Fatalf("invalid retire reached the host callback: %v", bridge.retireCalls)
	}
}

func TestPacketFlowMemoryControlVersionedApplyReceiptAndRetire(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{}
	server.SetPacketFlowMemoryControlBridge(bridge)

	firstPolicy := PacketFlowMemoryPolicy{
		Generation: 7, Version: 1, FreezeReads: true,
		MaxPendingPackets: 32, MaxPendingBytes: 64 * 1024,
	}
	result := server.ApplyPacketFlowMemoryPolicy(firstPolicy)
	if !result.Accepted || !result.Applied || result.Reason != PacketFlowMemoryReasonApplied {
		t.Fatalf("valid policy was not applied through the attached bridge: %+v", result)
	}
	if result.BridgeGeneration != 0 || result.AppliedPolicyGeneration != 7 || result.AppliedPolicyVersion != 1 {
		t.Fatalf("applied receipt mismatch: %+v", result)
	}
	if generation, version, frozen := bridge.appliedState(); generation != 7 || version != 1 || !frozen {
		t.Fatalf("bridge state after apply = generation %d version %d frozen %t", generation, version, frozen)
	}
	if len(bridge.applyCalls) != 1 || bridge.applyCalls[0] != firstPolicy {
		t.Fatalf("policy fields did not reach the bridge unchanged: %+v", bridge.applyCalls)
	}

	// Same version cannot rewrite the payload. The receiver says unchanged and keeps the freeze.
	rewrite := PacketFlowMemoryPolicy{Generation: 7, Version: 1, FreezeReads: false}
	unchanged := server.ApplyPacketFlowMemoryPolicy(rewrite)
	if !unchanged.Accepted || unchanged.Reason != "unchanged" {
		t.Fatalf("same version must be an unchanged receipt: %+v", unchanged)
	}
	if _, _, frozen := bridge.appliedState(); !frozen {
		t.Fatal("same-version payload rewrite cleared the applied freeze")
	}

	// Older version is rejected by the receiver and the Go layer returns that receipt unchanged.
	stale := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 7, Version: 0, FreezeReads: false})
	if stale.Accepted || stale.Applied || stale.Reason != PacketFlowMemoryReasonInvalidPolicy {
		t.Fatalf("version zero must be an invalid policy at the Go boundary: %+v", stale)
	}

	newer := PacketFlowMemoryPolicy{Generation: 7, Version: 2, FreezeReads: false, MaxPendingPackets: 8}
	updated := server.ApplyPacketFlowMemoryPolicy(newer)
	if !updated.Accepted || !updated.Applied || updated.Reason != PacketFlowMemoryReasonApplied {
		t.Fatalf("newer version was not applied: %+v", updated)
	}
	if generation, version, frozen := bridge.appliedState(); generation != 7 || version != 2 || frozen {
		t.Fatalf("newer bridge state = generation %d version %d frozen %t", generation, version, frozen)
	}
	oldVersion := server.ApplyPacketFlowMemoryPolicy(firstPolicy)
	if oldVersion.Accepted || oldVersion.Applied || oldVersion.Reason != "staleVersion" {
		t.Fatalf("old version receipt = %+v", oldVersion)
	}

	// Old generation retire is refused without clearing the current generation.
	oldOwnerRetire := server.RetirePacketFlowMemoryGeneration(6)
	if oldOwnerRetire.Accepted || oldOwnerRetire.Applied || oldOwnerRetire.Reason != "staleGeneration" {
		t.Fatalf("stale retire receipt = %+v", oldOwnerRetire)
	}
	if generation, version, _ := bridge.appliedState(); generation != 7 || version != 2 {
		t.Fatal("a stale retire cleared the current owner generation")
	}
	retired := server.RetirePacketFlowMemoryGeneration(7)
	if !retired.Accepted || !retired.Applied || retired.Reason != "retired" {
		t.Fatalf("current retire receipt = %+v", retired)
	}
	if generation, version, frozen := bridge.appliedState(); generation != 0 || version != 0 || frozen {
		t.Fatalf("retire left applied state generation %d version %d frozen %t", generation, version, frozen)
	}
	if len(bridge.retireCalls) != 2 || bridge.retireCalls[0] != 6 || bridge.retireCalls[1] != 7 {
		t.Fatalf("retire calls = %v", bridge.retireCalls)
	}

	// Old owner generation cannot come back even with a larger version.
	delayedOld := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 7, Version: 99, FreezeReads: true})
	if delayedOld.Accepted || delayedOld.Applied || delayedOld.Reason != "staleGeneration" {
		t.Fatalf("delayed old generation receipt = %+v", delayedOld)
	}
	nextOwner := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 8, Version: 1, FreezeReads: true})
	if !nextOwner.Accepted || !nextOwner.Applied || nextOwner.Reason != PacketFlowMemoryReasonApplied {
		t.Fatalf("new owner generation was not applied: %+v", nextOwner)
	}
}

func TestPacketFlowMemoryControlPassesReceiverRefusalWithoutClaimingApplied(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{forcedResult: &PacketFlowMemoryApplyResult{
		Accepted: false, Applied: false, Reason: "bridgeStopped",
	}}
	server.SetPacketFlowMemoryControlBridge(bridge)
	result := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 2, Version: 1, FreezeReads: true})
	if result.Accepted || result.Applied || result.Reason != "bridgeStopped" {
		t.Fatalf("receiver refusal was rewritten as success: %+v", result)
	}
	if result.PolicyGeneration != 2 || result.PolicyVersion != 1 {
		t.Fatalf("refusal lost policy identity: %+v", result)
	}
	if len(bridge.applyCalls) != 1 {
		t.Fatalf("the refusal must still have gone through the bridge once: %+v", bridge.applyCalls)
	}
}

func TestPacketFlowMemoryControlStoredForNextBridgeIsAcceptedButNotApplied(t *testing.T) {
	server := newPacketFlowMemoryTestServer()
	bridge := &packetFlowMemoryTestBridge{forcedResult: &PacketFlowMemoryApplyResult{
		Accepted: true, Applied: false, Reason: PacketFlowMemoryReasonStoredForNextBridge,
	}}
	server.SetPacketFlowMemoryControlBridge(bridge)
	result := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 3, Version: 1, FreezeReads: true})
	if !result.Accepted || result.Applied || result.Reason != PacketFlowMemoryReasonStoredForNextBridge {
		t.Fatalf("receiver accepted-only receipt was not preserved as not applied: %+v", result)
	}
}

type packetFlowMemoryTestPlatform struct {
	PlatformInterface
	bridge *packetFlowMemoryTestBridge
}

func (packetFlowMemoryTestPlatform) LocalDNSTransport() LocalDNSTransport { return nil }
func (p packetFlowMemoryTestPlatform) ApplyPacketFlowMemoryPolicy(policy PacketFlowMemoryPolicy) PacketFlowMemoryApplyResult {
	return p.bridge.ApplyPacketFlowMemoryPolicy(policy)
}
func (p packetFlowMemoryTestPlatform) RetirePacketFlowMemoryGeneration(generation uint64) PacketFlowMemoryApplyResult {
	return p.bridge.RetirePacketFlowMemoryGeneration(generation)
}
func (p packetFlowMemoryTestPlatform) ReadPacketFlowMemorySnapshot(expectedBridgeGeneration uint64) PacketFlowMemorySnapshot {
	return p.bridge.ReadPacketFlowMemorySnapshot(expectedBridgeGeneration)
}

func TestNewCommandServerAutoAttachesGoPacketFlowMemoryBridge(t *testing.T) {
	bridge := &packetFlowMemoryTestBridge{}
	platform := packetFlowMemoryTestPlatform{bridge: bridge}
	server, err := NewCommandServer(tunFailureTestHandler{}, platform)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	result := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 5, Version: 1, FreezeReads: true})
	if !result.Accepted || !result.Applied || result.Reason != PacketFlowMemoryReasonApplied {
		t.Fatalf("NewCommandServer did not auto-attach a Go embedder receiver: %+v", result)
	}
	if generation, version, frozen := bridge.appliedState(); generation != 5 || version != 1 || !frozen {
		t.Fatalf("auto-attached receiver state = generation %d version %d frozen %t", generation, version, frozen)
	}
}

func TestSetPacketFlowMemoryControlBridgeIsExplicitBoundClientPath(t *testing.T) {
	server, err := NewCommandServer(tunFailureTestHandler{}, tunFailureTestPlatformWithoutReporter{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(server.Close)
	policy := PacketFlowMemoryPolicy{Generation: 9, Version: 1, FreezeReads: true, MaxPendingPackets: 16}
	before := server.ApplyPacketFlowMemoryPolicy(policy)
	if before.Accepted || before.Applied || before.Reason != PacketFlowMemoryReasonReceiverUnavailable {
		t.Fatalf("bound platform without explicit bridge must report unapplied: %+v", before)
	}
	bridge := &packetFlowMemoryTestBridge{}
	server.SetPacketFlowMemoryControlBridge(bridge)
	after := server.ApplyPacketFlowMemoryPolicy(policy)
	if !after.Accepted || !after.Applied || after.Reason != PacketFlowMemoryReasonApplied {
		t.Fatalf("explicitly attached bridge was not used: %+v", after)
	}
	if len(bridge.applyCalls) != 1 || bridge.applyCalls[0] != policy {
		t.Fatalf("explicit receiver did not receive the exact versioned fields: %+v", bridge.applyCalls)
	}
	// Detaching is explicit too: no stale pointer to the old receiver may report applied.
	server.SetPacketFlowMemoryControlBridge(nil)
	detached := server.ApplyPacketFlowMemoryPolicy(PacketFlowMemoryPolicy{Generation: 9, Version: 2})
	if detached.Accepted || detached.Applied || detached.Reason != PacketFlowMemoryReasonReceiverUnavailable {
		t.Fatalf("detached receiver must be explicitly unapplied: %+v", detached)
	}
}
