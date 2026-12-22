package oomkiller

// D-stage plateau low-yield drift regressions.
//
// The condition key must be stable across volatile candidate declarations (EstimateBytes /
// TargetBytes derived from live UsedBytes / HandedReadBytes, and ranking hints): a one-byte
// drift must not reset low-yield attempts, cooldown or the exhausted latch. Real credited
// release (with the holder's changed next declaration), a new generation/resource epoch or a
// level re-entry remain the re-open paths.

import (
	"runtime"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

// TestMemoryDirectorStableConditionKeySurvivesVolatileDeclarationDrift is the pure planner
// regression: one condition key survives estimate/target/ranking drift, keeps LowYields=1 and
// cooling during the full 30s cooldown, retries once after the cooldown at the same key, then
// stays exhausted across further drift.
func TestMemoryDirectorStableConditionKeySurvivesVolatileDeclarationDrift(t *testing.T) {
	base := time.Unix(1800002000, 0).UTC()
	planner := MemoryDirectorPlanner{Config: MemoryDirectorConfig{
		LowYieldCooldown: 30 * time.Second, LowYieldMaxAttempts: 2, SuccessCooldown: time.Hour,
	}}
	candidate := mdTestCandidate("dns-drift", MemoryDirectorKindDNSCacheTrim, 1, 6)
	candidate.Owner = "dns"
	candidate.TargetBytes = 2 * mdTestMiB
	candidate.SharedGroup = "dns-drift"
	obs := mdTestObs(base, 46, resourceguard.LevelCritical, 1, 1)

	first := planner.Next(obs, []MemoryDirectorCandidate{candidate}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	low := planner.Next(obs.Later(time.Second), []MemoryDirectorCandidate{candidate},
		[]MemoryDirectorReceipt{mdTestReceipt(first.Action, true, 0, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorOutcomeLowYield, low.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, low.Kind)

	drifted := candidate
	drifted.EstimateBytes = candidate.EstimateBytes - 1
	drifted.TargetBytes = candidate.TargetBytes + 1
	drifted.Confidence = candidate.Confidence - 1
	drifted.CostRank = candidate.CostRank + 1
	for i := 1; i <= 8; i++ {
		next := planner.Next(obs.Later(time.Duration(1+i)*time.Second), []MemoryDirectorCandidate{drifted}, nil)
		require.NotEqual(t, MemoryDirectorDecisionAction, next.Kind,
			"volatile estimate drift %d must not re-key / re-emit the low-yield candidate", i)
		require.Equal(t, MemoryDirectorDecisionWait, next.Kind)
	}
	require.Len(t, planner.attempts, 1, "the one low-yield attempt must not be re-keyed into new attempts")
	require.Equal(t, 1, planner.attempts[0].LowYields)
	require.False(t, planner.attempts[0].Exhausted)
	require.Equal(t, first.DedupKey, planner.attempts[0].Key)

	// After the 30s cooldown the SAME condition key gets its second, final attempt.
	second := planner.Next(obs.Later(32*time.Second), []MemoryDirectorCandidate{drifted}, nil)
	require.Equal(t, MemoryDirectorDecisionAction, second.Kind)
	require.Equal(t, first.DedupKey, second.DedupKey, "the stable key is reused, not re-keyed by drift")
	require.NotEqual(t, first.ActionID, second.ActionID)
	d2 := planner.Next(obs.Later(33*time.Second), []MemoryDirectorCandidate{drifted},
		[]MemoryDirectorReceipt{mdTestReceipt(second.Action, true, 0, MemoryDirectorWaitNone)})
	require.Equal(t, MemoryDirectorOutcomeLowYield, d2.Outcome)
	require.Equal(t, MemoryDirectorDecisionStop, d2.Kind)
	require.Len(t, planner.attempts, 1)
	require.Equal(t, 2, planner.attempts[0].LowYields)
	require.True(t, planner.attempts[0].Exhausted)

	// The exhausted latch is also stable across further estimate drift and time.
	further := drifted
	further.EstimateBytes += 7
	further.TargetBytes -= 3
	still := planner.Next(obs.Later(10*time.Minute), []MemoryDirectorCandidate{further}, nil)
	require.NotEqual(t, MemoryDirectorDecisionAction, still.Kind)
	require.Contains(t, still.Reason, "low-yield-exhausted=1")
	require.Len(t, planner.attempts, 1)
}

type memoryDirectorDriftDNSFixture struct {
	*zeroIdleFixture
	stats       adapter.MemoryCacheStats
	trimCalls   int
	lastTrimArg int64
}

func newMemoryDirectorDriftDNSFixture(t *testing.T) *memoryDirectorDriftDNSFixture {
	t.Helper()
	f := &memoryDirectorDriftDNSFixture{zeroIdleFixture: newZeroIdleFixture(t, 45)}
	f.conns.count.Store(5)
	f.stats = adapter.MemoryCacheStats{
		Available:         true,
		UsedBytes:         8 << 20,
		ExactEntries:      120,
		LimitBytes:        8 << 20,
		PolicyGeneration:  10,
		NetworkGeneration: 20,
	}
	timer := f.adaptiveTimer
	timer.memoryDirectorDNSStats = func() adapter.MemoryCacheStats { return f.stats }
	timer.memoryDirectorDNSTrim = func(target int64) adapter.MemoryCacheTrimReceipt {
		f.trimCalls++
		f.lastTrimArg = target
		return adapter.MemoryCacheTrimReceipt{
			Executed:          true,
			Reason:            adapter.MemoryCacheTrimReasonWithinTarget,
			TargetBytes:       target,
			PolicyGeneration:  10,
			NetworkGeneration: 20,
			EvictedBytes:      0,
			UsedBefore:        f.stats.UsedBytes,
			UsedAfter:         f.stats.UsedBytes,
		}
	}
	return f
}

func (f *memoryDirectorDriftDNSFixture) pollStable() {
	f.adaptiveTimer.access.Lock()
	f.adaptiveTimer.lastGoroutines = runtime.NumGoroutine()
	f.adaptiveTimer.access.Unlock()
	f.adaptiveTimer.poll()
}

func (f *memoryDirectorDriftDNSFixture) receiptCount() int {
	f.adaptiveTimer.access.Lock()
	defer f.adaptiveTimer.access.Unlock()
	return len(f.adaptiveTimer.memoryDirectorReceipts)
}

func (f *memoryDirectorDriftDNSFixture) waitTrimDone(t *testing.T) {
	t.Helper()
	require.Eventually(t, func() bool {
		return f.adaptiveTimer.executorIdle() && f.receiptCount() > 0
	}, 5*time.Second, time.Millisecond)
}

// TestMemoryDirectorWiringDNSPlateauByteDriftDoesNotRepeatLowYield is the original D-stage
// counterexample: an executed zero-release DNS trim followed by eight polls of 1-byte footprint
// drift (7 seconds total, below the 30s cooldown). It must stay one attempt with one low-yield,
// some Wait decisions, and never call the owner again until the cooldown is genuinely over.
func TestMemoryDirectorWiringDNSPlateauByteDriftDoesNotRepeatLowYield(t *testing.T) {
	f := newMemoryDirectorDriftDNSFixture(t)
	timer := f.adaptiveTimer

	f.pollStable()
	waitForReclaimActions(t, timer, f.observer, f.clock, 1)
	f.advance(31 * time.Second)
	f.setUsage(46)
	f.pollStable()
	first := timer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, first.Action.Kind)
	f.waitTrimDone(t)
	require.Equal(t, 1, f.trimCalls)
	f.pollStable()
	low := timer.memoryDirectorLastDecision
	require.True(t, low.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeLowYield, low.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, low.Kind)

	for i := 1; i <= 8; i++ {
		f.advance(time.Second)
		f.usage.Store(uint64(46<<20) - uint64(i))
		f.pollStable()
		d := timer.memoryDirectorLastDecision
		require.NotEqual(t, MemoryDirectorDecisionAction, d.Kind,
			"1-byte DNS footprint drift %d must not re-key the low-yield attempt: %s", i, d.ActionID)
		require.Equal(t, MemoryDirectorDecisionWait, d.Kind)
		require.Equal(t, 1, f.trimCalls, "no new real owner trim may be sent during cooldown")
	}
	require.Len(t, timer.memoryDirector.attempts, 1)
	require.Equal(t, 1, timer.memoryDirector.attempts[0].LowYields)
	require.False(t, timer.memoryDirector.attempts[0].Exhausted)
	require.Equal(t, first.DedupKey, timer.memoryDirector.attempts[0].Key)

	// After the cooldown is genuinely over, the same condition gets its second attempt (same
	// key), which exhausts it; another byte drift cannot reset the cumulative latch.
	f.advance(24 * time.Second) // t0+31 low receipt + 30s cooldown = t0+61; now t0+62
	f.pollStable()
	second := timer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorDecisionAction, second.Kind)
	require.Equal(t, first.DedupKey, second.DedupKey)
	f.waitTrimDone(t)
	require.Equal(t, 2, f.trimCalls)
	f.pollStable()
	require.Equal(t, MemoryDirectorOutcomeLowYield, timer.memoryDirectorLastDecision.Outcome)
	require.Len(t, timer.memoryDirector.attempts, 1)
	require.Equal(t, 2, timer.memoryDirector.attempts[0].LowYields)
	require.True(t, timer.memoryDirector.attempts[0].Exhausted)

	f.advance(time.Second)
	f.usage.Store(uint64(46<<20) - 9)
	f.pollStable()
	require.NotEqual(t, MemoryDirectorDecisionAction, timer.memoryDirectorLastDecision.Kind)
	require.Contains(t, timer.memoryDirectorLastDecision.Reason, "low-yield-exhausted=1")
	require.Equal(t, 2, f.trimCalls)
}

// memoryDirectorDriftTUNControl is a faithful fake TUN owner: directives are accepted with
// Executed=true but release zero logical bytes (the truthful low-yield outcome).
type memoryDirectorDriftTUNControl struct {
	mu         sync.Mutex
	snapshot   tun.TUNMemorySnapshot
	results    map[uint64]tun.TUNMemoryTrimReceipt
	version    uint64
	trimCalls  int
	trimAction []uint64
}

func newMemoryDirectorDriftTUNControl() *memoryDirectorDriftTUNControl {
	return &memoryDirectorDriftTUNControl{
		snapshot: tun.TUNMemorySnapshot{
			Running:           true,
			ReadBatchCeiling:  16,
			ReadBatchLimit:    32,
			ReadSlotsLive:     16,
			ReadSlotBytes:     512 << 10,
			HandedReadBuffers: 4,
			HandedReadBytes:   64 << 10,
			SlabsLive:         2,
			SlabLogicalBytes:  128 << 10,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt),
	}
}

func (c *memoryDirectorDriftTUNControl) TUNMemorySnapshot() tun.TUNMemorySnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

func (c *memoryDirectorDriftTUNControl) TUNMemoryTrimResult(actionID uint64) (tun.TUNMemoryTrimReceipt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	receipt, ok := c.results[actionID]
	return receipt, ok
}

func (c *memoryDirectorDriftTUNControl) ApplyTUNMemoryDirective(directive tun.TUNMemoryDirective) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if directive.Version == 0 || directive.Version <= c.version {
		return tun.ErrTUNMemoryDirectiveStale
	}
	c.version = directive.Version
	c.snapshot.DirectiveVersion = directive.Version
	if directive.TrimActionID == 0 {
		return nil
	}
	c.trimCalls++
	c.trimAction = append(c.trimAction, directive.TrimActionID)
	c.results[directive.TrimActionID] = tun.TUNMemoryTrimReceipt{
		ActionID:             directive.TrimActionID,
		DirectiveVersion:     directive.Version,
		Executed:             true,
		Reason:               "no-idle-capacity-released",
		ReleasedLogicalBytes: 0,
	}
	return nil
}

func (c *memoryDirectorDriftTUNControl) addHandedByte() {
	c.mu.Lock()
	c.snapshot.HandedReadBytes++
	c.mu.Unlock()
}

func (c *memoryDirectorDriftTUNControl) trimCount() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.trimCalls
}

// TestMemoryDirectorWiringTUNPlateauByteDriftDoesNotRepeatLowYield is the TUN half: one handed
// byte (HandedReadBytes +1) changes the TUN candidate's EstimateBytes but must not re-key the
// zero-yield attempt or issue another trim directive inside the 30s cooldown.
func TestMemoryDirectorWiringTUNPlateauByteDriftDoesNotRepeatLowYield(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	host.conns.count.Store(5)
	control := newMemoryDirectorDriftTUNControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)

	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	first := timer.memoryDirectorLastDecision
	require.Equal(t, MemoryDirectorDecisionAction, first.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, first.Action.Kind)
	waitMemoryDirectorTUNReceipt(t, timer)
	require.Equal(t, 1, control.trimCount())
	host.poll()
	low := timer.memoryDirectorLastDecision
	require.True(t, low.ReceiptApplied)
	require.Equal(t, MemoryDirectorOutcomeLowYield, low.Outcome)
	require.Equal(t, MemoryDirectorDecisionWait, low.Kind)

	for i := 1; i <= 8; i++ {
		host.advance(time.Second)
		control.addHandedByte()
		host.poll()
		second := timer.memoryDirectorLastDecision
		require.NotEqual(t, MemoryDirectorDecisionAction, second.Kind,
			"handed-byte drift %d must not re-key the TUN low-yield attempt: %s", i, second.ActionID)
		require.Equal(t, MemoryDirectorDecisionWait, second.Kind)
		require.Equal(t, 1, control.trimCount(), "no second real TUN trim directive inside cooldown")
		require.True(t, timer.executorIdle())
	}
	require.Len(t, timer.memoryDirector.attempts, 1)
	require.Equal(t, 1, timer.memoryDirector.attempts[0].LowYields)
	require.False(t, timer.memoryDirector.attempts[0].Exhausted)
	require.Equal(t, first.DedupKey, timer.memoryDirector.attempts[0].Key)
}
