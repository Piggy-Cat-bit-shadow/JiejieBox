package oomkiller

import (
	"context"
	"encoding/binary"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	singlogger "github.com/sagernet/sing/common/logger"
	singservice "github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

type memoryDirectorTUNTestControl struct {
	mu           sync.Mutex
	snapshot     tun.TUNMemorySnapshot
	results      map[uint64]tun.TUNMemoryTrimReceipt
	directives   []tun.TUNMemoryDirective
	autoComplete bool
	pending      uint64
	version      uint64
}

func newMemoryDirectorTUNTestControl() *memoryDirectorTUNTestControl {
	return &memoryDirectorTUNTestControl{
		snapshot: tun.TUNMemorySnapshot{
			Running: true, ReadBatchCeiling: 16, FreezeReadGrowth: true, ReadBatchLimit: 32,
			ReadSlotsLive: 16, ReadSlotBytes: 512 << 10,
			HandedReadBuffers: 4, HandedReadBytes: 64 << 10,
			SlabsLive: 2, SlabsCached: 2, SlabLogicalBytes: 128 << 10,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt), autoComplete: true,
	}
}

func (c *memoryDirectorTUNTestControl) TUNMemorySnapshot() tun.TUNMemorySnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

func (c *memoryDirectorTUNTestControl) TUNMemoryTrimResult(actionID uint64) (tun.TUNMemoryTrimReceipt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	receipt, ok := c.results[actionID]
	return receipt, ok
}

func (c *memoryDirectorTUNTestControl) ApplyTUNMemoryDirective(directive tun.TUNMemoryDirective) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if directive.Version == 0 || directive.Version <= c.version {
		return tun.ErrTUNMemoryDirectiveStale
	}
	c.version = directive.Version
	c.directives = append(c.directives, directive)
	c.snapshot.DirectiveVersion = directive.Version
	c.snapshot.ReadBatchCeiling = directive.ReadBatchCeiling
	c.snapshot.FreezeReadGrowth = directive.FreezeReadGrowth
	if directive.TrimActionID == 0 {
		if c.pending != 0 {
			actionID := c.pending
			c.results[actionID] = tun.TUNMemoryTrimReceipt{
				ActionID: actionID, DirectiveVersion: directive.Version,
				Executed: false, Reason: "permission-revoked",
			}
			c.pending = 0
		}
		return nil
	}
	if !c.autoComplete {
		c.pending = directive.TrimActionID
		return nil
	}
	before := c.snapshot
	released := before.ReadSlotBytes + before.HandedReadBytes + before.SlabsCached*32768
	c.snapshot.ReadBatchLimit = 4
	c.snapshot.ReadSlotsLive = 0
	c.snapshot.ReadSlotBytes = 0
	c.snapshot.HandedReadBuffers = 0
	c.snapshot.HandedReadBytes = 0
	c.snapshot.SlabsCached = 0
	c.snapshot.SlabsReusable += before.SlabsCached
	c.snapshot.SlabLogicalBytes = 64 << 10 // live slabs remain; cached logical bytes are gone
	c.results[directive.TrimActionID] = tun.TUNMemoryTrimReceipt{
		ActionID: directive.TrimActionID, DirectiveVersion: directive.Version,
		Executed: true, Reason: "trimmed",
		ReadBatchLimitBefore: before.ReadBatchLimit, ReadBatchLimitAfter: 4,
		ReadSlotsLiveBefore: before.ReadSlotsLive, ReadSlotsLiveAfter: 0,
		ReadSlotBytesBefore: before.ReadSlotBytes, ReadSlotBytesAfter: 0,
		HandedReadBuffersBefore: before.HandedReadBuffers, HandedReadBuffersAfter: 0,
		HandedReadBytesBefore: before.HandedReadBytes, HandedReadBytesAfter: 0,
		SlabsCachedBefore: before.SlabsCached, SlabsCachedAfter: 0,
		SlabsReleased: before.SlabsCached, SlabLogicalBytesReleased: before.SlabsCached * 32768,
		ReadSlotsReleased: before.ReadSlotsLive, HandedBuffersReleased: before.HandedReadBuffers,
		ReleasedLogicalBytes: released,
	}
	return nil
}

func (c *memoryDirectorTUNTestControl) recordedDirectives() []tun.TUNMemoryDirective {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]tun.TUNMemoryDirective(nil), c.directives...)
}

func (c *memoryDirectorTUNTestControl) trimDirectives() []tun.TUNMemoryDirective {
	var trimmed []tun.TUNMemoryDirective
	for _, directive := range c.recordedDirectives() {
		if directive.TrimActionID != 0 {
			trimmed = append(trimmed, directive)
		}
	}
	return trimmed
}

func wireMemoryDirectorTUN(timer *adaptiveTimer, owner adapter.TUNMemoryOwner) {
	timer.memoryDirectorTUNObservation = owner.TUNMemoryObservation
	timer.memoryDirectorTUNPublishPermit = owner.PublishTUNMemoryPermit
	timer.memoryDirectorTUNRevokePermit = owner.RevokeTUNMemoryPermit
	timer.memoryDirectorTUNTrimPermit = owner.TrimTUNMemoryWithPermit
	if canceller, ok := owner.(adapter.TUNMemoryOwnerCanceller); ok {
		timer.memoryDirectorTUNCancelPermit = canceller.CancelTUNMemoryTrim
	}
}

func tunMemoryDirectorReport(t *testing.T, timer *adaptiveTimer) memoryDirectorReport {
	t.Helper()
	produced := timer.memoryDirectorMetadata()
	require.NotNil(t, produced)
	report, ok := produced.(memoryDirectorReport)
	require.True(t, ok)
	return report
}

func memoryDirectorRealFallbackFrame() []byte {
	frame := make([]byte, 28+64)
	frame[0] = 0x45
	binary.BigEndian.PutUint16(frame[2:], uint16(len(frame)))
	frame[8] = 64
	frame[9] = 17
	copy(frame[12:16], []byte{203, 0, 113, 7})
	copy(frame[16:20], []byte{203, 0, 113, 8})
	binary.BigEndian.PutUint16(frame[20:], 40000)
	binary.BigEndian.PutUint16(frame[22:], 40001)
	binary.BigEndian.PutUint16(frame[24:], uint16(8+64))
	return frame
}

func waitMemoryDirectorTUNReceipt(t *testing.T, timer *adaptiveTimer) {
	t.Helper()
	require.Eventually(t, func() bool {
		timer.access.Lock()
		n := len(timer.memoryDirectorReceipts)
		timer.access.Unlock()
		return timer.executorIdle() && n > 0
	}, 5*time.Second, time.Millisecond, "TUN director action did not finish on the reclaim executor")
}

func memoryDirectorTUNAwaitActive(timer *adaptiveTimer) bool {
	timer.access.Lock()
	defer timer.access.Unlock()
	return timer.memoryDirectorTUNAwaitDone != nil
}

func waitMemoryDirectorTUNAwaitSettled(t *testing.T, timer *adaptiveTimer) {
	t.Helper()
	require.Eventually(t, func() bool { return !memoryDirectorTUNAwaitActive(timer) },
		5*time.Second, time.Millisecond, "detached TUN receipt waiter did not deliver its completion")
}

// TestMemoryDirectorTUNHostRealMemoryTunFallback connects the production owner handle to the
// real sing-tun goMemoryIO control (MemoryTun + Go stack), not a fake snapshot. A real handed
// buffer becomes the Director's TUN candidate at sustained 46 MiB; the owner's terminal receipt
// carries the actual handed-buffer bytes, and a later packet is still read after the trim.
func TestMemoryDirectorTUNHostRealMemoryTunFallback(t *testing.T) {
	device := tun.NewMemoryTun(tun.MemoryTunOptions{MTU: 1500})
	stack, err := tun.NewGo(tun.StackOptions{
		Context: context.Background(), Tun: device, TunOptions: tun.Options{MTU: 1500}, Logger: singlogger.NOP(),
	})
	require.NoError(t, err)
	require.NoError(t, stack.Start())
	t.Cleanup(func() {
		_ = stack.Close()
		_ = device.Close()
	})
	_, err = device.WritePackets([][]byte{memoryDirectorRealFallbackFrame()})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return stack.TUNMemorySnapshot().HandedReadBuffers >= 1 },
		3*time.Second, time.Millisecond, "real goMemoryIO did not hand a buffer to the engine")

	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	owner := adapter.NewTUNMemoryOwnerHandle(stack)
	wireMemoryDirectorTUN(timer, owner)
	require.True(t, owner.TUNMemoryObservation().Available)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	before := stack.TUNMemorySnapshot()
	require.Zero(t, before.ReadSlotBytes, "fallback owns handed buffers, not reusable goReadSlots")
	require.Greater(t, before.HandedReadBytes, int64(0))
	expected := memoryDirectorTUNReclaimableBytes(owner.TUNMemoryObservation())
	require.Greater(t, expected, uint64(0))
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	selected := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, selected.LastDecision.Action.Kind)
	require.Equal(t, memoryDirectorTUNCandidateID, selected.LastDecision.Action.CandidateID)
	require.Equal(t, expected, selected.LastDecision.Action.EstimateBytes)
	actionID := selected.LastDecision.ActionID
	waitMemoryDirectorTUNReceipt(t, timer)
	after := stack.TUNMemorySnapshot()
	require.Zero(t, after.HandedReadBuffers)
	require.Zero(t, after.HandedReadBytes)

	host.poll()
	final := tunMemoryDirectorReport(t, timer)
	require.True(t, final.LastDecision.ReceiptApplied)
	require.Equal(t, actionID, final.LastDecision.Receipt.ActionID)
	require.True(t, final.LastDecision.Receipt.Executed)
	require.Equal(t, uint64(before.HandedReadBytes), final.LastDecision.Receipt.ActualReleasedBytes)
	require.NotNil(t, final.LastDecision.Receipt.TUNReceipt)
	realReceipt := final.LastDecision.Receipt.TUNReceipt
	require.True(t, realReceipt.Executed)
	require.Equal(t, before.HandedReadBuffers, realReceipt.HandedReadBuffersBefore)
	require.Equal(t, before.HandedReadBuffers, realReceipt.HandedBuffersReleased)
	require.Zero(t, realReceipt.HandedReadBuffersAfter)
	require.Equal(t, before.HandedReadBytes, realReceipt.ReleasedLogicalBytes)
	require.False(t, realReceipt.PagesReturnedKnown)
	require.Zero(t, realReceipt.PagesReturnedBytes)

	// The fallback still accepts and hands the next packet after the owner trim.
	_, err = device.WritePackets([][]byte{memoryDirectorRealFallbackFrame()})
	require.NoError(t, err)
	require.Eventually(t, func() bool { return stack.TUNMemorySnapshot().HandedReadBuffers >= 1 },
		3*time.Second, time.Millisecond, "fallback did not read the next packet after the owner trim")
}

// TestMemoryDirectorWiringHost45To41To46ChoosesDNSCheapThenTUN is the real host-level
// multi-holder comparison. DNS is the existing real router/cache/ledger. TUN is the same
// production adapter.TUNMemoryOwnerHandle used by protocol/tun.Inbound, over the real S1
// TUNMemoryControl contract with a deterministic in-process control (no device/page claim).
//
//	45 Critical edge -> existing crisis pass (no director action)
//	41 with 5 connections -> existing idle pass, no directed trim
//	46 sustained -> DNS is cheaper (cost 1 vs 30), selected first and trimmed to zero;
//	               the still-available TUN candidate is then selected and its real snapshot falls.
func TestMemoryDirectorWiringHost45To41To46ChoosesDNSCheapThenTUN(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	control := newMemoryDirectorTUNTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	initialDNS := host.router.MemoryCacheStats()
	require.Greater(t, initialDNS.UsedBytes, int64(6*1024*1024))
	observation := owner.TUNMemoryObservation()
	require.True(t, observation.Available)
	require.NotZero(t, observation.Generation)
	initialTUN := observation.Snapshot
	require.Greater(t, memoryDirectorTUNReclaimableBytes(observation), uint64(0))
	candidate, offered := memoryDirectorTUNCandidate(observation, 1)
	require.True(t, offered)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, candidate.Kind)
	require.Equal(t, memoryDirectorTUNCandidateID, candidate.ID)
	require.Equal(t, memoryDirectorTUNOwner, candidate.Owner)
	require.Equal(t, memoryDirectorTUNConfidence, candidate.Confidence)
	require.Equal(t, memoryDirectorTUNCostRank, candidate.CostRank)
	expectedTUNBytes := memoryDirectorTUNReclaimableBytes(observation)
	require.Equal(t, expectedTUNBytes, candidate.EstimateBytes)
	require.Equal(t, uint64(initialTUN.ReadSlotBytes+initialTUN.HandedReadBytes+initialTUN.SlabsCached*memoryDirectorTUNSlabBytes), expectedTUNBytes)
	require.Zero(t, candidate.TargetBytes, "the owner has one idle-capacity trim, not a DNS-style byte target")

	// 45 -> crisis, not the director.
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	snapshot := host.observer.snapshot(*host.clock)
	require.Equal(t, uint64(1), snapshot.CrisisActions)
	require.Zero(t, snapshot.IdleActions)
	host.pollStable()
	require.Equal(t, uint64(1), host.actions())

	// 41 with five connections -> the legacy idle opportunity still runs once.
	host.advance(31 * time.Second)
	host.setUsage(41)
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 2)
	snapshot = host.observer.snapshot(*host.clock)
	require.Equal(t, uint64(1), snapshot.IdleActions)
	require.Equal(t, 5, host.conns.Count())
	host.pollStable()
	require.Equal(t, uint64(2), host.actions())
	require.Equal(t, initialDNS.UsedBytes, host.router.MemoryCacheStats().UsedBytes)
	require.Equal(t, initialTUN, owner.TUNMemoryObservation().Snapshot,
		"the RFC idle pass must not touch TUN without a director-selected permit")

	// 46 -> DNS is cheaper and is chosen before the offered TUN candidate.
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	selected := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, selected.LastDecision.Action.Kind)
	require.Equal(t, memoryDirectorDNSCandidateID, selected.LastDecision.Action.CandidateID)
	require.Zero(t, len(control.trimDirectives()), "no TUN side effect before the TUN candidate is selected")
	host.waitDirectorExecuted(t)
	host.pollStable()
	afterFirstDNS := host.report(t)
	require.True(t, afterFirstDNS.LastDecision.ReceiptApplied)
	require.Equal(t, memoryDirectorDNSCandidateID, afterFirstDNS.LastDecision.Receipt.CandidateID)
	require.Greater(t, afterFirstDNS.LastDecision.CreditedBytes, uint64(0))
	require.Equal(t, MemoryDirectorDecisionAction, afterFirstDNS.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindDNSCacheTrim, afterFirstDNS.LastDecision.Action.Kind)

	// The planner's own continuation trims the real DNS cache to zero; no TUN side effect yet.
	host.waitDirectorExecuted(t)
	require.Zero(t, host.router.MemoryCacheStats().UsedBytes)
	require.Zero(t, len(control.trimDirectives()))
	host.pollStable()
	afterDNS := host.report(t)
	require.True(t, afterDNS.LastDecision.ReceiptApplied)
	require.Equal(t, memoryDirectorDNSCandidateID, afterDNS.LastDecision.Receipt.CandidateID)
	require.Equal(t, MemoryDirectorDecisionAction, afterDNS.LastDecision.Kind,
		"with DNS exhausted the still-available TUN candidate is selected next")
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, afterDNS.LastDecision.Action.Kind)
	require.Equal(t, memoryDirectorTUNCandidateID, afterDNS.LastDecision.Action.CandidateID)
	require.Equal(t, memoryDirectorTUNOwner, afterDNS.LastDecision.Action.Owner)
	require.Equal(t, expectedTUNBytes, afterDNS.LastDecision.Action.EstimateBytes)
	tunActionID := afterDNS.LastDecision.ActionID

	host.waitDirectorExecuted(t)
	require.Equal(t, 5, host.conns.Count(), "idle-capacity trim never retires a connection")
	trimmed := control.trimDirectives()
	require.Len(t, trimmed, 1)
	require.Equal(t, 16, trimmed[0].ReadBatchCeiling)
	require.True(t, trimmed[0].FreezeReadGrowth)
	require.NotZero(t, trimmed[0].TrimActionID)
	afterTUN := owner.TUNMemoryObservation()
	require.Equal(t, trimmed[0].Version, afterTUN.Snapshot.DirectiveVersion)
	require.Zero(t, afterTUN.Snapshot.ReadSlotBytes)
	require.Zero(t, afterTUN.Snapshot.HandedReadBytes)
	require.Zero(t, afterTUN.Snapshot.SlabsCached)

	host.pollStable()
	final := host.report(t)
	require.True(t, final.LastDecision.ReceiptApplied)
	require.Equal(t, tunActionID, final.LastDecision.Receipt.ActionID)
	require.Equal(t, memoryDirectorTUNCandidateID, final.LastDecision.Receipt.CandidateID)
	require.True(t, final.LastDecision.Receipt.Executed)
	require.Equal(t, expectedTUNBytes, final.LastDecision.Receipt.ActualReleasedBytes,
		"only the owner's logical capacity receipt is credited")
	require.NotNil(t, final.LastDecision.Receipt.TUNReceipt)
	tunReceipt := final.LastDecision.Receipt.TUNReceipt
	require.True(t, tunReceipt.Executed)
	require.Equal(t, int64(16), tunReceipt.ReadSlotsReleased)
	require.Equal(t, int64(4), tunReceipt.HandedBuffersReleased)
	require.Equal(t, int64(2), tunReceipt.SlabsReleased)
	require.Equal(t, int64(2*32768), tunReceipt.SlabLogicalBytesReleased)
	require.Equal(t, expectedTUNBytes, uint64(tunReceipt.ReleasedLogicalBytes))
	require.False(t, tunReceipt.PagesReturnedKnown)
	require.Zero(t, tunReceipt.PagesReturnedBytes)
	require.Equal(t, uint64(initialDNS.UsedBytes)+expectedTUNBytes, final.LastDecision.CreditedBytes)
	require.NotEqual(t, MemoryDirectorOutcomeNotExecuted, final.LastDecision.Outcome)
	require.Equal(t, MemoryDirectorDecisionStop, final.LastDecision.Kind)
	require.Equal(t, 5, host.conns.Count())
	completed := false
	for _, event := range memoryDirectorEventsFor(final, tunActionID) {
		if event.Event == "completed" {
			completed = true
			require.Equal(t, expectedTUNBytes, event.ActualReleasedBytes)
			require.Contains(t, event.Reason, "pagesKnown=false")
			require.NotNil(t, event.TUNReceipt)
			require.Equal(t, int64(16), event.TUNReceipt.ReadSlotsReleased)
			require.False(t, event.TUNReceipt.PagesReturnedKnown)
		}
	}
	require.True(t, completed, "owner completion receipt must be recorded for the TUN action")
	require.Equal(t, uint64(initialDNS.UsedBytes)+expectedTUNBytes, timer.memoryDirector.CreditedBytes())
}

// TestTUNMemoryDirectorBindingInvalidatesOldOwnerGeneration checks the dynamic-owner boundary:
// owning a previous owner's permit cannot trim the successor, and the old handle's consumed/revoked
// right cannot be replayed. No engine directive is sent for the refused old permit.
func TestTUNMemoryDirectorBindingInvalidatesOldOwnerGeneration(t *testing.T) {
	controlA := newMemoryDirectorTUNTestControl()
	controlB := newMemoryDirectorTUNTestControl()
	ownerA := adapter.NewTUNMemoryOwnerHandle(controlA)
	ownerB := adapter.NewTUNMemoryOwnerHandle(controlB)
	current := adapter.TUNMemoryOwner(ownerA)
	binding := newTUNMemoryDirectorBinding(func() adapter.TUNMemoryOwner { return current })

	observationA := binding.Observation()
	require.True(t, observationA.Available)
	require.NotZero(t, observationA.Generation)
	permitA := adapter.TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 501, Level: 2, AuthorityVersion: 7, Generation: observationA.Generation,
	}
	binding.Publish(permitA)

	current = ownerB
	observationB := binding.Observation()
	require.True(t, observationB.Available)
	require.NotEqual(t, observationA.Generation, observationB.Generation)
	require.Greater(t, observationB.Generation, observationA.Generation)
	old := binding.Trim(permitA.PermissionVersion, permitA)
	require.False(t, old.Receipt.Executed)
	require.Contains(t, old.Receipt.Reason, "revoked")
	require.Empty(t, controlA.recordedDirectives())
	// The binding revoked the old concrete handle as well: calling it directly is also refused.
	oldOwner := ownerA.TrimTUNMemoryWithPermit(permitA.PermissionVersion, permitA)
	require.False(t, oldOwner.Receipt.Executed)
	require.Empty(t, controlA.recordedDirectives())

	// A late stale publish for A cannot grant anything, while a fresh permit for B still works.
	binding.Publish(permitA)
	permitB := adapter.TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 502, Level: 2, AuthorityVersion: 8, Generation: observationB.Generation,
	}
	binding.Publish(permitB)
	fresh := binding.Trim(permitB.PermissionVersion, permitB)
	require.True(t, fresh.Receipt.Executed)
	require.Equal(t, 1, len(controlB.trimDirectives()))
	require.Equal(t, permitB.PermissionVersion, controlB.trimDirectives()[0].TrimActionID)
	require.Empty(t, controlA.recordedDirectives())
}

// TestMemoryDirectorTUNRevokedBeforeOwnerCallDoesNotExecute parks the selected TUN action at the
// owner-call seam. Pressure falls Triggered->Armed before it reaches the owner; Armed still
// permits a TUN trim, so the pending action is NOT cancelled but the scheduler re-grants a new
// Armed-level permission version (never reusing the Critical permit). The real owner refuses the
// old Critical permit without sending a trim directive or setting FreezeReadGrowth. The action is
// completed as not-executed, never as a release.
func TestMemoryDirectorTUNRevokedBeforeOwnerCallDoesNotExecute(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	publishInsideBoundary := false
	revokeInsideBoundary := false
	realPublish := timer.memoryDirectorTUNPublishPermit
	timer.memoryDirectorTUNPublishPermit = func(permit adapter.TUNMemoryExecutionPermit) {
		acquired := timer.access.TryLock()
		if acquired {
			timer.access.Unlock()
		}
		publishInsideBoundary = !acquired
		realPublish(permit)
	}
	realRevoke := timer.memoryDirectorTUNRevokePermit
	timer.memoryDirectorTUNRevokePermit = func() {
		acquired := timer.access.TryLock()
		if acquired {
			timer.access.Unlock()
		}
		revokeInsideBoundary = !acquired
		realRevoke()
	}
	initial := owner.TUNMemoryObservation().Snapshot
	require.Equal(t, uint64(1), func() uint64 {
		host.poll()
		waitForReclaimActions(t, timer, host.observer, host.clock, 1)
		return host.actions()
	}())

	entered := make(chan struct{})
	release := make(chan struct{})
	realTrim := timer.memoryDirectorTUNTrimPermit
	timer.memoryDirectorTUNTrimPermit = func(actionID uint64, permit adapter.TUNMemoryExecutionPermit) adapter.TUNMemoryTrimResult {
		close(entered)
		<-release
		return realTrim(actionID, permit)
	}
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.True(t, publishInsideBoundary,
		"the TUN grant must be published synchronously before t.access is released")
	selected := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, selected.LastDecision.Action.Kind)
	actionID := selected.LastDecision.ActionID
	timer.access.Lock()
	criticalPermit := timer.memoryDirectorTUNPermit
	timer.access.Unlock()
	require.Equal(t, uint8(resourceguard.LevelCritical), criticalPermit.Level)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("TUN director trim never reached the owner-call seam")
	}

	host.setUsage(33)
	host.poll()
	require.Equal(t, pressureStateArmed, timer.state)
	falling := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorDecisionWait, falling.LastDecision.Kind,
		"Armed still permits TUN, so the pending action awaits its old permit's receipt")
	require.Equal(t, actionID, falling.LastDecision.PendingActionID)
	_, pending := timer.memoryDirector.PendingAction()
	require.True(t, pending)
	require.False(t, revokeInsideBoundary, "Armed re-grant must not be mistaken for a revocation")
	timer.access.Lock()
	armedPermit := timer.memoryDirectorTUNPermit
	timer.access.Unlock()
	require.Equal(t, uint8(resourceguard.LevelArmed), armedPermit.Level,
		"the falling poll must publish a fresh Armed-level permit")
	require.Greater(t, armedPermit.PermissionVersion, criticalPermit.PermissionVersion,
		"re-grant gets a new permission version; the old Critical permit is invalid")
	close(release)
	// Under -race the owner reply can exceed the 5 ms inline wait, so the executor returns
	// before finishMemoryDirectorTUNTrim appends its receipt/event from the detached waiter.
	// Wait for the actual receipt (and executor idle), not just executorIdle.
	require.Eventually(t, func() bool {
		timer.access.Lock()
		defer timer.access.Unlock()
		return timer.pendingReclaim == nil && timer.inFlightReclaim == reclaimNone &&
			len(timer.memoryDirectorReceipts) > 0
	}, 5*time.Second, time.Millisecond,
		"the detached owner refusal receipt/completed event was not delivered")
	require.Empty(t, control.recordedDirectives(),
		"the old Critical permit is refused by the owner after the Armed re-grant; no trim or freeze directive")
	require.Equal(t, initial, owner.TUNMemoryObservation().Snapshot)
	require.False(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth,
		"Armed must not inherit the Critical permit's FreezeReadGrowth")
	require.Zero(t, timer.memoryDirector.CreditedBytes())
	completed := false
	report := tunMemoryDirectorReport(t, timer)
	for _, event := range memoryDirectorEventsFor(report, actionID) {
		if event.Event == "completed" {
			completed = true
			require.Equal(t, MemoryDirectorOutcomeNotExecuted, event.Outcome)
			require.Contains(t, event.Reason, "permission-revoked")
		}
	}
	require.True(t, completed)
}

// TestMemoryDirectorTUNLateExecutedReceiptAfterTimeoutIsNotCredited: the owner already claimed
// and actually trimmed before the Director's deadline, but the executor only delivers that real
// receipt after the timeout poll. The late success is recorded by the owner and ignored by the
// planner (pending was cleared), so it earns no credit and triggers no retry of the same dead
// candidate.
func TestMemoryDirectorTUNLateExecutedReceiptAfterTimeoutIsNotCredited(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newMemoryDirectorTUNTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)

	entered := make(chan struct{})
	release := make(chan struct{})
	realTrim := timer.memoryDirectorTUNTrimPermit
	timer.memoryDirectorTUNTrimPermit = func(actionID uint64, permit adapter.TUNMemoryExecutionPermit) adapter.TUNMemoryTrimResult {
		resultChannel := make(chan adapter.TUNMemoryTrimResult, 1)
		go func() { resultChannel <- realTrim(actionID, permit) }()
		result := <-resultChannel
		close(entered)
		<-release
		return result
	}
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	selected := tunMemoryDirectorReport(t, timer)
	actionID := selected.LastDecision.ActionID
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the real TUN trim never finished before the simulated timeout")
	}
	require.Zero(t, owner.TUNMemoryObservation().Snapshot.ReadSlotBytes,
		"the engine side effect really happened; only the Director receipt is delayed")
	require.Len(t, control.trimDirectives(), 1)

	// Pass the 30 second default receipt deadline. The planner times out its pending action;
	// refreshTUNPermitLocked marks the old grant invalid but the already-claimed trim has no
	// pending directive left to cancel.
	host.advance(31 * time.Second)
	host.poll()
	timedOut := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorOutcomeTimedOut, timedOut.LastDecision.Outcome)
	require.Equal(t, actionID, timedOut.LastDecision.ActionID)
	require.Zero(t, timer.memoryDirector.CreditedBytes())
	require.Len(t, control.trimDirectives(), 1)
	require.Len(t, control.recordedDirectives(), 1, "terminal owner trim was already claimed; revoke does not send another")

	close(release)
	waitMemoryDirectorTUNAwaitSettled(t, timer)
	host.poll()
	late := tunMemoryDirectorReport(t, timer)
	require.True(t, late.LastDecision.IgnoredReceipts > 0,
		"the real but late receipt must be ignored after the planner timeout")
	require.Zero(t, timer.memoryDirector.CreditedBytes(), "a late success earns no credit")
	require.NotEqual(t, MemoryDirectorDecisionAction, late.LastDecision.Kind,
		"no new TUN action while the previously claimed resource is unchanged")
}

type memoryDirectorTUNProviderInbound struct {
	adapter.Inbound
	owner adapter.TUNMemoryOwner
}

func (i *memoryDirectorTUNProviderInbound) TUNMemoryOwner() adapter.TUNMemoryOwner { return i.owner }

type memoryDirectorInboundManagerStub struct {
	adapter.InboundManager
	mu       sync.Mutex
	inbounds []adapter.Inbound
}

func (m *memoryDirectorInboundManagerStub) setInbounds(inbounds ...adapter.Inbound) {
	m.mu.Lock()
	m.inbounds = append([]adapter.Inbound(nil), inbounds...)
	m.mu.Unlock()
}

func (m *memoryDirectorInboundManagerStub) Inbounds() []adapter.Inbound {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]adapter.Inbound(nil), m.inbounds...)
}

// TestServiceStartTimerWiresProductionTUNOwnerDiscovery uses the production Service.startTimer
// path (not a timer fixture assignment): it installs the TUN callbacks even while no TUN exists,
// discovers a real provider Inbound later through adapter.InboundManager.Inbounds(), and routes
// permit/trim/revoke through the same adapter.TUNMemoryOwnerHandle. No test-only fake is injected
// into the Service.
func TestServiceStartTimerWiresProductionTUNOwnerDiscovery(t *testing.T) {
	control := newMemoryDirectorTUNTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	manager := new(memoryDirectorInboundManagerStub)
	service := newNetworkExtensionLifecycleService(t, "m08-tun-service")
	service.ctx = singservice.ContextWith[adapter.InboundManager](service.ctx, manager)
	require.NoError(t, service.startTimer())
	t.Cleanup(service.stopTimer)
	timer := service.adaptiveTimer.Load()
	require.NotNil(t, timer)
	require.NotNil(t, timer.memoryDirectorTUNObservation)
	require.NotNil(t, timer.memoryDirectorTUNPublishPermit)
	require.NotNil(t, timer.memoryDirectorTUNRevokePermit)
	require.NotNil(t, timer.memoryDirectorTUNTrimPermit)
	require.NotNil(t, timer.memoryDirectorTUNReleaseGate)
	require.False(t, timer.memoryDirectorTUNObservation().Available,
		"no InboundManager entry means no invented TUN candidate")

	manager.setInbounds(&memoryDirectorTUNProviderInbound{owner: owner})
	observation := timer.memoryDirectorTUNObservation()
	require.True(t, observation.Available)
	require.NotZero(t, observation.Generation)
	require.True(t, observation.Snapshot.Running)
	permit := adapter.TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 601, Level: 2, AuthorityVersion: 9, Generation: observation.Generation,
	}
	timer.memoryDirectorTUNPublishPermit(permit)
	result := timer.memoryDirectorTUNTrimPermit(permit.PermissionVersion, permit)
	require.True(t, result.Receipt.Executed)
	require.Len(t, control.trimDirectives(), 1)
	require.Equal(t, permit.PermissionVersion, control.trimDirectives()[0].TrimActionID)
	timer.memoryDirectorTUNRevokePermit()
}
