package oomkiller

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

// wireMemoryDirectorTUNReleaseGate installs the same pressure-exit capability the production
// Service wires through tunMemoryDirectorBinding.ReleasePressureGate.
func wireMemoryDirectorTUNReleaseGate(timer *adaptiveTimer, owner adapter.TUNMemoryOwner) {
	gate, ok := owner.(adapter.TUNMemoryPressureGate)
	if !ok {
		return
	}
	timer.memoryDirectorTUNReleaseGate = func(generation uint64) bool {
		return gate.SetTUNMemoryPressureGate(false, generation) == nil
	}
}

func newUnfrozenTUNGateTestControl() *memoryDirectorTUNTestControl {
	control := newMemoryDirectorTUNTestControl()
	control.mu.Lock()
	control.snapshot.FreezeReadGrowth = false
	control.mu.Unlock()
	return control
}

// selectCriticalTUNTrim drives the existing real poll/crisis/director path until a TUN trim has
// executed under sustained Critical (Triggered) pressure, then consumes its receipt.
func selectCriticalTUNTrim(t *testing.T, host *zeroIdleFixture, timer *adaptiveTimer, control *memoryDirectorTUNTestControl, owner adapter.TUNMemoryOwner) {
	t.Helper()
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	selected := tunMemoryDirectorReport(t, timer)
	require.Equal(t, MemoryDirectorDecisionAction, selected.LastDecision.Kind)
	require.Equal(t, MemoryDirectorKindTUNPoolTrim, selected.LastDecision.Action.Kind)
	waitMemoryDirectorTUNReceipt(t, timer)
	host.poll()
	require.Len(t, control.trimDirectives(), 1)
	require.True(t, control.trimDirectives()[0].FreezeReadGrowth)
	require.True(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)
	require.Equal(t, pressureStateTriggered, timer.state)
}

// TestMemoryDirectorTUNCriticalTrimKeepsReadGateUntilPressureLeavesTriggered: a Critical
// pressure TUN trim must not become a 30s trim鈫抮ebuild loop. The trim carries FreezeReadGrowth
// (read growth is capped at the floor the trim just set), sustained Triggered polls do not
// release it, and the first poll that leaves Triggered reopens the gate without executing a new
// trim. Further non-Triggered polls are idempotent.
func TestMemoryDirectorTUNCriticalTrimKeepsReadGateUntilPressureLeavesTriggered(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	wireMemoryDirectorTUNReleaseGate(timer, owner)

	selectCriticalTUNTrim(t, host, timer, control, owner)

	// Sustained Triggered pressure and another cooldown pass never release the gate.
	host.advance(31 * time.Second)
	host.poll()
	require.Equal(t, pressureStateTriggered, timer.state)
	require.Len(t, control.recordedDirectives(), 1, "a sustained Triggered state must not reopen the gate")
	require.True(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)

	// Pressure leaves Triggered: the gate opens without a new trim.
	host.setUsage(33)
	host.poll()
	require.Equal(t, pressureStateArmed, timer.state)
	directives := control.recordedDirectives()
	require.GreaterOrEqual(t, len(directives), 2)
	last := directives[len(directives)-1]
	require.Zero(t, last.TrimActionID, "opening the gate is not a trim")
	require.False(t, last.FreezeReadGrowth)
	require.Equal(t, 16, last.ReadBatchCeiling, "opening the gate keeps the existing ceiling")
	require.False(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth)

	count := len(control.recordedDirectives())
	host.poll()
	require.Len(t, control.recordedDirectives(), count, "non-Triggered polls are idempotent")
}

// TestMemoryDirectorTUNStopReleasesReadGate: stopping the timer while pressure is still
// Triggered must not leave the owner frozen forever. stop() reopens the gate after the joins so
// the owner is usable again by a successor lifecycle.
func TestMemoryDirectorTUNStopReleasesReadGate(t *testing.T) {
	host := newZeroIdleFixture(t, 45)
	timer := host.adaptiveTimer
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	wireMemoryDirectorTUNReleaseGate(timer, owner)

	selectCriticalTUNTrim(t, host, timer, control, owner)
	timer.stop()
	require.False(t, owner.TUNMemoryObservation().Snapshot.FreezeReadGrowth, "stop must reopen the owner read gate")
	last := control.recordedDirectives()[len(control.recordedDirectives())-1]
	require.Zero(t, last.TrimActionID)
	require.False(t, last.FreezeReadGrowth)
}

// TestTUNMemoryDirectorBindingPressureGateReleaseIsGenerationSafe: leaving a generation reopens
// that generation's gate, and a late release naming the retired generation is refused without
// touching the successor's engine or its frozen flag.
func TestTUNMemoryDirectorBindingPressureGateReleaseIsGenerationSafe(t *testing.T) {
	controlA := newUnfrozenTUNGateTestControl()
	controlB := newUnfrozenTUNGateTestControl()
	ownerA := adapter.NewTUNMemoryOwnerHandle(controlA)
	ownerB := adapter.NewTUNMemoryOwnerHandle(controlB)
	current := adapter.TUNMemoryOwner(ownerA)
	binding := newTUNMemoryDirectorBinding(func() adapter.TUNMemoryOwner { return current })

	observationA := binding.Observation()
	permitA := adapter.TUNMemoryExecutionPermit{
		Instance: 1, PermissionVersion: 811, Level: 2, AuthorityVersion: 1, Generation: observationA.Generation,
	}
	binding.Publish(permitA)
	trimmed := binding.Trim(permitA.PermissionVersion, permitA)
	require.True(t, trimmed.Receipt.Executed)
	require.True(t, ownerA.TUNMemoryObservation().Snapshot.FreezeReadGrowth)

	current = ownerB
	observationB := binding.Observation()
	require.NotEqual(t, observationA.Generation, observationB.Generation)
	require.False(t, ownerA.TUNMemoryObservation().Snapshot.FreezeReadGrowth,
		"retiring a generation reopens that owner's gate")
	require.Empty(t, controlB.recordedDirectives())
	require.False(t, ownerB.TUNMemoryObservation().Snapshot.FreezeReadGrowth)

	require.False(t, binding.ReleasePressureGate(observationA.Generation),
		"a late release for the retired generation is refused")
	require.Empty(t, controlB.recordedDirectives(), "the late release must not touch the successor TUN")
	require.Error(t, ownerA.SetTUNMemoryPressureGate(false, observationB.Generation))
	require.True(t, binding.ReleasePressureGate(observationB.Generation), "a gate-less successor is a safe no-op")
	require.Empty(t, controlB.recordedDirectives())
}
