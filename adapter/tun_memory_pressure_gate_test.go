package adapter

import (
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	"github.com/stretchr/testify/require"
)

func newTUNMemoryGateTestControl() *tunMemoryOwnerTestControl {
	return &tunMemoryOwnerTestControl{
		snapshot: tun.TUNMemorySnapshot{
			Running: true, ReadBatchCeiling: 16, ReadBatchLimit: 32, ReadSlotBytes: 512 << 10,
		},
		results: make(map[uint64]tun.TUNMemoryTrimReceipt), autoComplete: true,
	}
}

// TestTUNMemoryOwnerHandleCriticalTrimClosesAndReleasesReadGate: a TUN trim granted while
// pressure is Critical must also close the read-growth gate in the same engine directive. The
// gate is changed only by SetTUNMemoryPressureGate (no permit, no trim), keeps the existing
// ceiling, and a wrong generation cannot change this owner.
func TestTUNMemoryOwnerHandleCriticalTrimClosesAndReleasesReadGate(t *testing.T) {
	control := newTUNMemoryGateTestControl()
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	require.False(t, observation.Snapshot.FreezeReadGrowth)

	permit := TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 701, Level: 2, AuthorityVersion: 3, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	result := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.True(t, result.Receipt.Executed)

	directives := control.recordedDirectives()
	require.Len(t, directives, 1)
	require.Equal(t, permit.PermissionVersion, directives[0].TrimActionID)
	require.True(t, directives[0].FreezeReadGrowth, "a Critical trim must also close the read-growth gate")
	require.True(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)

	require.NoError(t, owner.SetTUNMemoryPressureGate(false, observation.Generation))
	directives = control.recordedDirectives()
	require.Len(t, directives, 2)
	require.Zero(t, directives[1].TrimActionID, "opening the gate is not a trim")
	require.False(t, directives[1].FreezeReadGrowth)
	require.Equal(t, 16, directives[1].ReadBatchCeiling, "the existing ceiling is preserved")
	require.Greater(t, directives[1].Version, directives[0].Version)
	require.False(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)

	// A second pressure-exit poll is idempotent: no repeated directive.
	require.NoError(t, owner.SetTUNMemoryPressureGate(false, observation.Generation))
	require.Len(t, control.recordedDirectives(), 2)

	// A stale generation can neither freeze nor unfreeze this generation.
	require.Error(t, owner.SetTUNMemoryPressureGate(true, observation.Generation+1))
	require.Error(t, owner.SetTUNMemoryPressureGate(false, observation.Generation+1))
	require.Len(t, control.recordedDirectives(), 2)
}

// TestTUNMemoryOwnerHandleArmedTrimDoesNotFreeze: the gate is not an unconditional freeze. A
// trim whose permit level is not Critical keeps the snapshot's existing FreezeReadGrowth value.
func TestTUNMemoryOwnerHandleArmedTrimDoesNotFreeze(t *testing.T) {
	control := newTUNMemoryGateTestControl()
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	permit := TUNMemoryExecutionPermit{
		Instance: 2, PermissionVersion: 711, Level: 1, AuthorityVersion: 4, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	result := owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit)
	require.True(t, result.Receipt.Executed)
	directives := control.recordedDirectives()
	require.Len(t, directives, 1)
	require.False(t, directives[0].FreezeReadGrowth)
	require.False(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)
}

// TestTUNMemoryOwnerHandlePressureGateRefusesWhileTrimOutstanding: a gate directive is a newer
// sing-tun version and would revoke an unclaimed trim, so the owner reports busy instead of
// sending it while an outstanding action is not terminal.
func TestTUNMemoryOwnerHandlePressureGateRefusesWhileTrimOutstanding(t *testing.T) {
	control := newTUNMemoryGateTestControl()
	control.autoComplete = false
	owner := NewTUNMemoryOwnerHandle(control)
	observation := owner.TUNMemoryObservation()
	permit := TUNMemoryExecutionPermit{
		Instance: 3, PermissionVersion: 721, Level: 2, AuthorityVersion: 5, Generation: observation.Generation,
	}
	owner.PublishTUNMemoryPermit(permit)
	done := make(chan TUNMemoryTrimResult, 1)
	go func() { done <- owner.TrimTUNMemoryWithPermit(permit.PermissionVersion, permit) }()
	require.Eventually(t, func() bool {
		owner.mu.Lock()
		defer owner.mu.Unlock()
		return owner.outstanding != nil
	}, 2*time.Second, time.Millisecond)

	require.Error(t, owner.SetTUNMemoryPressureGate(false, observation.Generation))
	require.Len(t, control.trimDirectives(), 1, "the busy refusal must not revoke or duplicate the trim")
	control.mu.Lock()
	control.results[permit.PermissionVersion] = tun.TUNMemoryTrimReceipt{
		ActionID: permit.PermissionVersion, Executed: true, Reason: "trimmed",
	}
	control.autoComplete = true
	control.mu.Unlock()
	require.True(t, (<-done).Receipt.Executed)

	require.NoError(t, owner.SetTUNMemoryPressureGate(false, observation.Generation))
	directives := control.recordedDirectives()
	require.Len(t, directives, 2)
	require.Zero(t, directives[1].TrimActionID)
	require.False(t, directives[1].FreezeReadGrowth)
}
