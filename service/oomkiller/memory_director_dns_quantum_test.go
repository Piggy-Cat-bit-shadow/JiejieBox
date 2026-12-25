package oomkiller

// DNS MemoryDirector quantum tests.
//
// The v0.1.68 13:36:59 report (historical device evidence, not a current-candidate result)
// shows four dns-memory-cache-trim actions selected back-to-back inside 351 ms:
//
//	estimate 2650 -> 1233 -> 489 -> 244 B, actual 2835 + 1488 + 490 + 487 = 5300 B
//	used     5300 -> 2465 ->  977 -> 487 -> 0
//
// Each success changed the candidate's EstimateBytes/TargetBytes, and
// reopenAfterPositiveReleaseLocked re-opened the same condition key immediately. The
// candidate target was re-derived from the ledger after every eviction (used/2 in the
// Triggered hysteresis band, used-excess above the trigger), so the sequence walked down
// geometrically to zero -- or, above the trigger with a one-byte excess, asked for one byte
// per action. Those are real actions through the single executor, not free measurements.
//
// The fix keeps the cheap-first ordering and the bytes the chain used to evict: the band
// half-step gets the same 512 KiB benefit floor as other reclaim decisions. If the half is
// below the floor the candidate asks for the floor, or for the whole (smaller) ledger in one
// action. Above the trigger the quantum is max(excess, floor), capped by the ledger, so a
// genuinely over-trigger process still gets every rebuildable byte.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

const (
	dnsQuantumTestTrigger = uint64(40 * 1024 * 1024)
	dnsQuantumTestUSize   = uint64(1024 * 1024)
)

// The first observed band state (used 5,300 B, footprint 41,895,680 B < 40 MiB trigger) now
// asks for the whole ledger in ONE action instead of a 2,650 B half-step that would be
// followed by three more shrinking steps. Its receipt then leaves used=0 -> empty ledger.
func TestMemoryDirectorDNSCandidateBatchesObservedBandMicroLedger(t *testing.T) {
	stats := adapter.MemoryCacheStats{Available: true, UsedBytes: 5300}
	candidate, reason, ok := memoryDirectorDNSCacheOffer(stats, 41895680, dnsQuantumTestTrigger, 24)
	require.True(t, ok)
	require.Equal(t, memoryDirectorSupplyReasonOffered, reason)
	require.Equal(t, uint64(5300), candidate.EstimateBytes,
		"one action must still reclaim the bytes the four-action chain reclaimed")
	require.Zero(t, candidate.TargetBytes)

	stats.UsedBytes = 0
	_, reason, ok = memoryDirectorDNSCacheOffer(stats, 41895680, dnsQuantumTestTrigger, 24)
	require.False(t, ok)
	require.Equal(t, memoryDirectorSupplyReasonEmpty, reason)

	stats = adapter.MemoryCacheStats{Available: false, UsedBytes: 5300}
	_, reason, ok = memoryDirectorDNSCacheOffer(stats, 41895680, dnsQuantumTestTrigger, 24)
	require.False(t, ok)
	require.Equal(t, memoryDirectorSupplyReasonUnavailable, reason)
}

// Band quantization: above the floor the half-step is unchanged; at/below it the quantum is
// rounded up to the floor or the whole ledger.
func TestMemoryDirectorDNSCandidateBandQuantumFloor(t *testing.T) {
	for _, tc := range []struct {
		name     string
		used     uint64
		estimate uint64
		target   uint64
	}{
		{name: "8MiB half unchanged", used: 8 * dnsQuantumTestUSize, estimate: 4 * dnsQuantumTestUSize, target: 4 * dnsQuantumTestUSize},
		{name: "1MiB half exactly the floor", used: dnsQuantumTestUSize, estimate: 512 * 1024, target: 512 * 1024},
		{name: "just below 1MiB rounds up to floor", used: dnsQuantumTestUSize - 2, estimate: 512 * 1024, target: dnsQuantumTestUSize - 2 - 512*1024},
		{name: "700KiB rounds up to floor", used: 700 * 1024, estimate: 512 * 1024, target: 188 * 1024},
		{name: "ledger exactly at floor is one action", used: 512 * 1024, estimate: 512 * 1024, target: 0},
		{name: "observed 5300B ledger is one action", used: 5300, estimate: 5300, target: 0},
		{name: "one byte ledger is one action", used: 1, estimate: 1, target: 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			stats := adapter.MemoryCacheStats{Available: true, UsedBytes: int64(tc.used)}
			candidate, reason, ok := memoryDirectorDNSCacheOffer(stats, 38*1024*1024, dnsQuantumTestTrigger, 9)
			require.True(t, ok)
			require.Equal(t, memoryDirectorSupplyReasonOffered, reason)
			require.Equal(t, tc.estimate, candidate.EstimateBytes)
			require.Equal(t, tc.target, candidate.TargetBytes)
		})
	}
}

// Above the trigger, a tiny excess must not produce a tiny one-byte action and re-loop:
// one action asks for at least the floor (or the whole used ledger when it is smaller).
func TestMemoryDirectorDNSCandidateOverTriggerQuantumHasFloor(t *testing.T) {
	// One byte above the trigger, 8 MiB used: ask for the floor, not for one byte.
	stats := adapter.MemoryCacheStats{Available: true, UsedBytes: int64(8 * dnsQuantumTestUSize)}
	triggerPlusOne := dnsQuantumTestTrigger + 1
	candidate, reason, ok := memoryDirectorDNSCacheOffer(stats, triggerPlusOne, dnsQuantumTestTrigger, 1)
	require.True(t, ok)
	require.Equal(t, memoryDirectorSupplyReasonOffered, reason)
	require.Equal(t, memoryDirectorDNSCacheMinStepBytes, candidate.EstimateBytes)
	require.Equal(t, uint64(8*dnsQuantumTestUSize)-memoryDirectorDNSCacheMinStepBytes, candidate.TargetBytes)

	// Critical true need is preserved: when the whole rebuildable ledger is small, the
	// over-trigger branch still offers all of it (estimate == used, target 0).
	small := adapter.MemoryCacheStats{Available: true, UsedBytes: 5300}
	candidate, _, ok = memoryDirectorDNSCacheOffer(small, triggerPlusOne, dnsQuantumTestTrigger, 1)
	require.True(t, ok, "over-trigger must not lose a small but real cache holding")
	require.Equal(t, uint64(5300), candidate.EstimateBytes)
	require.Zero(t, candidate.TargetBytes)

	// Excess above the floor keeps the old exact "amount the over-trigger pressure
	// justifies" target: 8 MiB used, 6 MiB excess -> target 2 MiB.
	stats.UsedBytes = int64(8 * dnsQuantumTestUSize)
	candidate, _, ok = memoryDirectorDNSCacheOffer(stats, dnsQuantumTestTrigger+6*dnsQuantumTestUSize, dnsQuantumTestTrigger, 1)
	require.True(t, ok)
	require.Equal(t, uint64(6*dnsQuantumTestUSize), candidate.EstimateBytes)
	require.Equal(t, uint64(2*dnsQuantumTestUSize), candidate.TargetBytes)
}

// Feeding the exact observed ledger states through the real candidate builder + pure planner:
// the old chain was four actions; with the quantum floor the first action asks for all 5,300 B
// and the next observation has nothing left. The following fresh-ledger declaration can still
// start a new action (a new declaration after a positive release is still allowed).
func TestMemoryDirectorObservedMicroChainIsOneBandAction(t *testing.T) {
	const generation = uint64(24)
	planner := MemoryDirectorPlanner{}
	base := time.Unix(1800001000, 0).UTC()
	obsAt := func(index int, footprint uint64) MemoryDirectorObs {
		obs := mdTestObs(base.Add(time.Duration(index)*time.Second), 1, resourceguard.LevelCritical, generation, 1)
		obs.FootprintBytes = footprint
		return obs
	}

	used := uint64(5300)
	stats := adapter.MemoryCacheStats{Available: true, UsedBytes: int64(used)}
	candidate, ok := memoryDirectorDNSCacheCandidate(stats, 41895680, dnsQuantumTestTrigger, generation)
	require.True(t, ok)
	require.Equal(t, used, candidate.EstimateBytes)
	first := planner.Next(obsAt(0, 41895680), []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)

	// The owner executes the trim and reports the whole ledger evicted.
	receipt := MemoryDirectorReceipt{
		ActionID: first.Action.ActionID, CandidateID: first.Action.CandidateID,
		Generation: first.Action.Generation, Executed: true,
		RequestedBytes: first.Action.EstimateBytes, ActualReleasedBytes: used,
		WaitKind: MemoryDirectorWaitNone, OwnerCalled: true,
		ReceivedAt: base.Add(100 * time.Millisecond),
	}
	used = 0
	stats.UsedBytes = int64(used)
	_, ok = memoryDirectorDNSCacheCandidate(stats, 41928448, dnsQuantumTestTrigger, generation)
	require.False(t, ok, "the single action emptied the ledger; no further DNS candidate")
	second := planner.Next(obsAt(1, 41928448), nil, []MemoryDirectorReceipt{receipt})
	require.NotEqual(t, MemoryDirectorDecisionAction, second.Kind)
	require.Equal(t, MemoryDirectorOutcomeSuccess, second.Outcome)
	require.Equal(t, uint64(5300), second.CreditedBytes)

	// A genuinely new declaration (new cache bytes) is still eligible after the success.
	used = 2 * 1024 * 1024
	stats.UsedBytes = int64(used)
	refilled, ok := memoryDirectorDNSCacheCandidate(stats, 38*1024*1024, dnsQuantumTestTrigger, generation)
	require.True(t, ok, "new cache growth is new evidence and must be re-evaluated")
	third := planner.Next(obsAt(2, 38*1024*1024), []MemoryDirectorCandidate{refilled}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, third.Kind)
	require.Equal(t, uint64(1024*1024), third.Action.EstimateBytes, "2 MiB ledger half-step is above the floor")
}

// Poll-level production path: real timer poll -> gate -> candidate builder -> single reclaim
// queue -> real executor -> router.TrimMemoryCache -> receipt -> next poll. With a small DNS
// ledger in the Triggered band the whole ledger is one action (not the old geometric chain).
func TestMemoryDirectorPollSmallBandLedgerIsOneAction(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 1)
	timer := host.adaptiveTimer
	initial := host.router.MemoryCacheStats()
	require.True(t, initial.Available)
	require.Greater(t, initial.UsedBytes, int64(0))
	require.Less(t, initial.UsedBytes, int64(memoryDirectorDNSCacheMinStepBytes))

	// 45 MiB Critical edge: the legacy crisis pass runs first (it does not trim live DNS entries).
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// +31 s, 39 MiB (still Triggered, inside the hysteresis band): the drop-triggered idle pass
	// runs and sets the ordinary idle cooldown. Its L1 TrimExpiredCaches leaves live entries.
	host.advance(31 * time.Second)
	host.setUsage(39)
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	require.Equal(t, initial.UsedBytes, host.router.MemoryCacheStats().UsedBytes)

	// +31 s, same 39 MiB: the cooldown and release interval have elapsed, no drop is claimed.
	// The gate opens and the real DNS ledger is offered as ONE whole-ledger action.
	host.advance(31 * time.Second)
	host.pollStable()
	selected := host.report(t)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind, selected.LastDecision.Reason)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, selected.LastDecision.Action.Kind)
	require.Equal(t, uint64(initial.UsedBytes), selected.LastDecision.Action.EstimateBytes)
	require.Zero(t, selected.LastDecision.Action.TargetBytes)
	t.Logf("band ledger: used=%d -> one action estimate=%d target=%d actionID=%s",
		initial.UsedBytes, selected.LastDecision.Action.EstimateBytes,
		selected.LastDecision.Action.TargetBytes, selected.LastDecision.ActionID)
	firstActionID := selected.LastDecision.ActionID

	host.waitDirectorExecuted(t)
	afterTrim := host.router.MemoryCacheStats()
	require.Zero(t, afterTrim.UsedBytes, "the single real owner action emptied the small ledger")

	// The next poll consumes the receipt: exactly one DNS action ran, and its actual logical
	// release is the credited amount (the 512 KiB floor did not suppress the small gain).
	host.pollStable()
	final := host.report(t)
	require.Equal(t, MemoryDirectorDecisionStop, final.LastDecision.Kind)
	require.True(t, final.LastDecision.ReceiptApplied)
	require.Equal(t, firstActionID, final.LastDecision.Receipt.ActionID)
	require.Equal(t, uint64(initial.UsedBytes), final.CreditedBytes)
	t.Logf("after receipt: used=%d credited=%d receiptAction=%s outcome=%s decision=%s",
		afterTrim.UsedBytes, final.CreditedBytes, final.LastDecision.Receipt.ActionID,
		final.LastDecision.Outcome, final.LastDecision.Kind)

	dnsActions := 0
	for _, event := range final.Events {
		if event.ActionID == firstActionID && event.CandidateID == memoryDirectorDNSCandidateID &&
			event.Event == "completed" {
			dnsActions++
		}
	}
	require.Equal(t, 1, dnsActions, "one band action, not the old four-step geometric chain")
}
