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
