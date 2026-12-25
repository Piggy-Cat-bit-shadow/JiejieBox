package adapter

import (
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

type tunMemoryOwnerTestControl struct {
	mu           sync.Mutex
	snapshot     tun.TUNMemorySnapshot
	results      map[uint64]tun.TUNMemoryTrimReceipt
	directives   []tun.TUNMemoryDirective
	autoComplete bool
	pending      uint64
	version      uint64
}

func (c *tunMemoryOwnerTestControl) TUNMemorySnapshot() tun.TUNMemorySnapshot {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.snapshot
}

func (c *tunMemoryOwnerTestControl) TUNMemoryTrimResult(actionID uint64) (tun.TUNMemoryTrimReceipt, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	receipt, ok := c.results[actionID]
	return receipt, ok
}

func (c *tunMemoryOwnerTestControl) ApplyTUNMemoryDirective(directive tun.TUNMemoryDirective) error {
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
				ActionID: actionID, DirectiveVersion: directive.Version, Executed: false, Reason: "permission-revoked",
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
	c.snapshot.SlabLogicalBytes = 0
	c.results[directive.TrimActionID] = tun.TUNMemoryTrimReceipt{
		ActionID: directive.TrimActionID, DirectiveVersion: directive.Version,
		Executed: true, Reason: "trimmed",
		ReadBatchLimitBefore: before.ReadBatchLimit, ReadBatchLimitAfter: c.snapshot.ReadBatchLimit,
		ReadSlotBytesBefore: before.ReadSlotBytes, ReadSlotBytesAfter: 0,
		HandedReadBytesBefore: before.HandedReadBytes, HandedReadBytesAfter: 0,
		SlabsCachedBefore: before.SlabsCached, SlabsCachedAfter: 0,
		ReadSlotsReleased: before.ReadSlotsLive, HandedBuffersReleased: before.HandedReadBuffers,
		SlabsReleased: before.SlabsCached, SlabLogicalBytesReleased: before.SlabsCached * 32768,
		ReleasedLogicalBytes: released,
	}
	return nil
}

func (c *tunMemoryOwnerTestControl) recordedDirectives() []tun.TUNMemoryDirective {
	c.mu.Lock()
	defer c.mu.Unlock()
	return append([]tun.TUNMemoryDirective(nil), c.directives...)
}

func (c *tunMemoryOwnerTestControl) trimDirectives() []tun.TUNMemoryDirective {
	var trimmed []tun.TUNMemoryDirective
	for _, directive := range c.recordedDirectives() {
		if directive.TrimActionID != 0 {
			trimmed = append(trimmed, directive)
		}
	}
	return trimmed
}

func TestTUNMemoryOwnerHandleConsumesPermitOnceAndReturnsRealReceipt(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{
			Running: true, ReadBatchCeiling: 16, FreezeReadGrowth: true, ReadBatchLimit: 32,
			ReadSlotsLive: 8, ReadSlotBytes: 256 << 10,
			HandedReadBuffers: 2, HandedReadBytes: 64 << 10,
			SlabsLive: 1, SlabsCached: 2, SlabLogicalBytes: 96 << 10,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt), autoComplete: true,
	}
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	require.True(t, observation.Available)
	require.NotZero(t, observation.Generation)
	require.True(t, observation.Snapshot.Running)

	permit := TUNMemoryExecutionPermit{
		Instance: 9, PermissionVersion: 77, Level: 2, AuthorityVersion: 12, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	result := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.Equal(t, permit.Generation, result.Generation)
	require.Equal(t, permit.PermissionVersion, result.PermissionVersion)
	require.True(t, result.Receipt.Executed)
	require.Equal(t, "trimmed", result.Receipt.Reason)
	require.Equal(t, int64(256<<10+64<<10+2*32768), result.Receipt.ReleasedLogicalBytes)
	require.False(t, result.Receipt.PagesReturnedKnown)

	directives := control.recordedDirectives()
	require.Len(t, directives, 1)
	require.Equal(t, uint64(1), directives[0].Version)
	require.Equal(t, permit.PermissionVersion, directives[0].TrimActionID)
	require.Equal(t, 16, directives[0].ReadBatchCeiling, "owner preserves the current gate")
	require.True(t, directives[0].FreezeReadGrowth)

	// The one published permit can never replay an action, and no engine directive is sent.
	replay := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.False(t, replay.Receipt.Executed)
	require.Equal(t, "permission-revoked", replay.Receipt.Reason)
	require.Len(t, control.recordedDirectives(), 1)
}

func TestTUNMemoryOwnerHandleRevocationBoundary(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{
			Running: true, ReadBatchCeiling: 16, ReadBatchLimit: 32,
			ReadSlotBytes: 512 << 10, SlabsCached: 4,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt),
	}
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	permit := TUNMemoryExecutionPermit{
		Instance: 3, PermissionVersion: 91, Level: 2, AuthorityVersion: 5, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	done := make(chan TUNMemoryTrimResult, 1)
	go func() { done <- owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit) }()

	require.Eventually(t, func() bool {
		control.mu.Lock()
		defer control.mu.Unlock()
		return len(control.directives) == 1
	}, time.Second, time.Millisecond)
	// The owner CAS-claimed the permit before this revocation. That is the start boundary: the
	// revocation must not cancel the already-claimed action with another engine directive.
	owner.RevokeTUNMemoryPermit()
	require.Len(t, control.recordedDirectives(), 1, "revoke after claim must not send a cancel directive")

	// Let the already-claimed action finish. Its actual receipt is returned even though the
	// scheduler revoked the *next* grant while it was waiting for the engine.
	control.mu.Lock()
	control.results[permit.PermissionVersion] = tun.TUNMemoryTrimReceipt{
		ActionID: permit.PermissionVersion, DirectiveVersion: 1, Executed: true, Reason: "trimmed",
		ReleasedLogicalBytes: 4096,
	}
	control.mu.Unlock()
	select {
	case result := <-done:
		require.Equal(t, permit.PermissionVersion, result.PermissionVersion)
		require.True(t, result.Receipt.Executed)
		require.Equal(t, "trimmed", result.Receipt.Reason)
		require.Equal(t, int64(4096), result.Receipt.ReleasedLogicalBytes)
	case <-time.After(2 * time.Second):
		t.Fatal("the claimed action did not finish after its real receipt became available")
	}
	directives := control.recordedDirectives()
	require.Len(t, directives, 1)
	require.Equal(t, permit.PermissionVersion, directives[0].TrimActionID)
	require.Equal(t, uint64(1), directives[0].Version)
	require.Equal(t, 16, directives[0].ReadBatchCeiling)

	// A revoked permit cannot be replayed, and re-publishing the same (old) version is ignored.
	owner.PublishTUNMemoryPermit(permit)
	replay := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.False(t, replay.Receipt.Executed)
	require.Len(t, control.recordedDirectives(), 1)

	// A newer grant still applies; terminal action stays one-shot, and revoke after its receipt
	// must not send any extra engine directive.
	control.mu.Lock()
	control.autoComplete = true
	control.mu.Unlock()
	next := permit
	next.PermissionVersion = 92
	owner.PublishTUNMemoryPermit(next)
	executed := owner.TrimTUNMemoryWithPermit(next.PermissionVersion, next)
	require.True(t, executed.Receipt.Executed)
	require.Len(t, control.recordedDirectives(), 2)
	owner.RevokeTUNMemoryPermit()
	require.Len(t, control.recordedDirectives(), 2, "a terminal trim has nothing left to cancel")
}

func TestTUNMemoryOwnerHandleRefusesWrongGenerationAndStoppedControl(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{Running: true, ReadSlotBytes: 1 << 20},
		results:  make(map[uint64]tun.TUNMemoryTrimReceipt), autoComplete: true,
	}
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	wrong := TUNMemoryExecutionPermit{Instance: 1, PermissionVersion: 101, Generation: observation.Generation + 1}
	owner.PublishTUNMemoryPermit(wrong)
	result := owner.TrimTUNMemoryWithPermit(wrong.PermissionVersion, wrong)
	require.False(t, result.Receipt.Executed)
	require.Empty(t, control.recordedDirectives())

	control.mu.Lock()
	control.snapshot.Running = false
	control.mu.Unlock()
	require.False(t, owner.TUNMemoryObservation().Available)
	validGeneration := wrong
	validGeneration.Generation = observation.Generation
	owner.PublishTUNMemoryPermit(validGeneration)
	result = owner.TrimTUNMemoryWithPermit(validGeneration.PermissionVersion, validGeneration)
	require.False(t, result.Receipt.Executed)
	require.Empty(t, control.recordedDirectives())
}

func TestTUNMemoryOwnerHandleRevokeBeforeClaimBlocksDelayedOldPublish(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{Running: true, ReadSlotBytes: 1 << 20},
		results:  make(map[uint64]tun.TUNMemoryTrimReceipt), autoComplete: true,
	}
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	old := TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 201, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(old)
	owner.RevokeTUNMemoryPermit()
	// A delayed publication of the revoked version must not resurrect the gate.
	owner.PublishTUNMemoryPermit(old)
	result := owner.TrimTUNMemoryWithPermit(old.PermissionVersion, old)
	require.False(t, result.Receipt.Executed)
	require.Equal(t, "permission-revoked", result.Receipt.Reason)
	require.Empty(t, control.recordedDirectives())

	newer := old
	newer.PermissionVersion = 202
	owner.PublishTUNMemoryPermit(newer)
	result = owner.TrimTUNMemoryWithPermit(newer.PermissionVersion, newer)
	require.True(t, result.Receipt.Executed)
	require.Len(t, control.trimDirectives(), 1)
	require.Equal(t, newer.PermissionVersion, control.trimDirectives()[0].TrimActionID)
}

func TestTUNMemoryOwnerHandleReceiptTimeoutKeepsExclusiveOutstanding(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{
			Running: true, ReadSlotBytes: 512 << 10, HandedReadBytes: 64 << 10,
			ReadBatchCeiling: 16, ReadBatchLimit: 32,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt),
	}
	owner := NewTUNMemoryOwnerHandle(control)
	owner.receiptWaitLimit = 25 * time.Millisecond
	observation := owner.TUNMemoryObservation()
	permit := TUNMemoryExecutionPermit{
		Instance: 4, PermissionVersion: 301, Level: 2, AuthorityVersion: 7, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	started := time.Now()
	result := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.GreaterOrEqual(t, time.Since(started), 20*time.Millisecond, "a real wait was attempted before the local bound")
	require.False(t, result.Receipt.Executed, "a receipt timeout must never be a trim success")
	require.Equal(t, "receipt-timeout", result.Receipt.Reason)
	require.Equal(t, permit.PermissionVersion, result.Receipt.ActionID)
	require.Equal(t, uint64(1), result.Receipt.DirectiveVersion)

	// The waiter gave up, but the TUN action remains exclusively owned. A re-grant is consumed
	// without another directive until the engine terminal receipt actually arrives.
	next := permit
	next.PermissionVersion = 302
	owner.PublishTUNMemoryPermit(next)
	busy := owner.TrimTUNMemoryWithPermit(next.PermissionVersion, next)
	require.False(t, busy.Receipt.Executed)
	require.Equal(t, "previous-trim-outstanding", busy.Receipt.Reason)
	require.Len(t, control.recordedDirectives(), 1)

	// Late terminal evidence is reapable but is never replayed as the old call's success and
	// never causes another directive for that old action.
	control.mu.Lock()
	control.results[permit.PermissionVersion] = tun.TUNMemoryTrimReceipt{
		ActionID: permit.PermissionVersion, DirectiveVersion: 1, Executed: true, Reason: "trimmed-late",
		ReleasedLogicalBytes: 4096,
	}
	control.autoComplete = true
	control.mu.Unlock()
	owner.TUNMemoryObservation()
	owner.mu.Lock()
	require.Nil(t, owner.outstanding, "an actual terminal receipt releases the exclusive conflict")
	owner.mu.Unlock()
	owner.PublishTUNMemoryPermit(permit)
	oldReplay := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.False(t, oldReplay.Receipt.Executed)
	require.Equal(t, "permission-revoked", oldReplay.Receipt.Reason)
	require.Len(t, control.recordedDirectives(), 1)

	newer := permit
	newer.PermissionVersion = 303
	owner.PublishTUNMemoryPermit(newer)
	completed := owner.TrimTUNMemoryWithPermit(newer.PermissionVersion, newer)
	require.True(t, completed.Receipt.Executed)
	require.Equal(t, newer.PermissionVersion, completed.Receipt.ActionID)
	require.Len(t, control.trimDirectives(), 2)
	require.Equal(t, newer.PermissionVersion, control.trimDirectives()[1].TrimActionID)
}

func TestTUNMemoryOwnerHandleCancelWakesWaiterAndLeavesOutstandingConflict(t *testing.T) {
	control := &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{
			Running: true, ReadSlotBytes: 512 << 10, ReadBatchCeiling: 16, ReadBatchLimit: 32,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt),
	}
	owner := NewTUNMemoryOwnerHandle(control)
	owner.receiptWaitLimit = time.Minute
	observation := owner.TUNMemoryObservation()
	permit := TUNMemoryExecutionPermit{
		Instance: 5, PermissionVersion: 311, Level: 2, AuthorityVersion: 8, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	done := make(chan TUNMemoryTrimResult, 1)
	go func() { done <- owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit) }()
	require.Eventually(t, func() bool {
		control.mu.Lock()
		defer control.mu.Unlock()
		return len(control.directives) == 1
	}, time.Second, time.Millisecond)
	require.Eventually(t, func() bool {
		owner.mu.Lock()
		defer owner.mu.Unlock()
		return owner.outstanding != nil
	}, time.Second, time.Millisecond)
	// Cancel must not need owner.mu to stay free; the waiter released it before sleeping.
	started := time.Now()
	require.True(t, owner.CancelTUNMemoryTrim(permit.PermissionVersion, permit))
	require.Less(t, time.Since(started), time.Second)
	select {
	case result := <-done:
		require.False(t, result.Receipt.Executed)
		require.Equal(t, "receipt-wait-cancelled", result.Receipt.Reason)
		require.Equal(t, permit.PermissionVersion, result.Receipt.ActionID)
		require.Equal(t, uint64(1), result.Receipt.DirectiveVersion)
	case <-time.After(time.Second):
		t.Fatal("cancelled receipt waiter did not return promptly")
	}
	require.Len(t, control.recordedDirectives(), 1, "cancellation wakes the waiter without an engine rollback directive")
	owner.mu.Lock()
	require.NotNil(t, owner.outstanding, "cancelling the wait does not free the unconfirmed TUN resource")
	owner.mu.Unlock()

	// While the old engine trim is unconfirmed, another permit cannot emit a parallel directive.
	next := permit
	next.PermissionVersion = 312
	owner.PublishTUNMemoryPermit(next)
	busy := owner.TrimTUNMemoryWithPermit(next.PermissionVersion, next)
	require.False(t, busy.Receipt.Executed)
	require.Equal(t, "previous-trim-outstanding", busy.Receipt.Reason)
	require.Len(t, control.trimDirectives(), 1)

	// The real late receipt releases exclusivity. It is not delivered to the already-cancelled
	// waiter and it does not repeat the old action. A later, distinct permit can then execute.
	control.mu.Lock()
	control.results[permit.PermissionVersion] = tun.TUNMemoryTrimReceipt{
		ActionID: permit.PermissionVersion, DirectiveVersion: 1, Executed: true, Reason: "trimmed-late",
		ReleasedLogicalBytes: 4096,
	}
	control.autoComplete = true
	control.mu.Unlock()
	owner.TUNMemoryObservation()
	owner.mu.Lock()
	require.Nil(t, owner.outstanding)
	owner.mu.Unlock()
	newer := permit
	newer.PermissionVersion = 313
	owner.PublishTUNMemoryPermit(newer)
	completed := owner.TrimTUNMemoryWithPermit(newer.PermissionVersion, newer)
	require.True(t, completed.Receipt.Executed)
	require.Equal(t, newer.PermissionVersion, completed.Receipt.ActionID)
	require.Len(t, control.trimDirectives(), 2)
}
