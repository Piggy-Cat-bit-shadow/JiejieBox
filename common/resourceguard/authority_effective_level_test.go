package resourceguard

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// TestBudgetAuthorityEffectiveLevelMatchesAcceptedSnapshot pins the fast read-only projection
// used by the OOMKiller's TUN MemoryPressure callback. It follows exactly Snapshot().Level
// through a valid publication, a non-tightening invalid one, an invalid tightening one, Stop,
// and the diagnostic publication allowed after Stop; it never opens on unavailable or stopped
// state just because Valid/GenerationActive is false.
func TestBudgetAuthorityEffectiveLevelMatchesAcceptedSnapshot(t *testing.T) {
	authority := NewBudgetAuthorityWithGeneration(7)
	require.Equal(t, LevelNormal, authority.EffectiveLevel())
	require.Equal(t, authority.Snapshot().Level, authority.EffectiveLevel())

	armed, err := authority.Publish(BudgetPublication{Level: LevelArmed, Valid: true, Generation: 7})
	require.NoError(t, err)
	require.Equal(t, LevelArmed, armed.Level)
	require.Equal(t, armed.Level, authority.EffectiveLevel())
	require.Equal(t, authority.Snapshot().Level, authority.EffectiveLevel())

	// Invalid cannot relax: Armed remains the effective/last-safe level even though Valid is false.
	nonTighteningMiss, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: false, Generation: 7})
	require.NoError(t, err)
	require.False(t, nonTighteningMiss.Valid)
	require.Equal(t, LevelArmed, nonTighteningMiss.Level)
	require.Equal(t, LevelArmed, authority.EffectiveLevel())
	require.Equal(t, authority.Snapshot().Level, authority.EffectiveLevel())

	// Invalid may tighten and that new Level is immediately the same snapshot both readers see.
	tighteningMiss, err := authority.Publish(BudgetPublication{Level: LevelCritical, Valid: false, Generation: 7})
	require.NoError(t, err)
	require.False(t, tighteningMiss.Valid)
	require.Equal(t, LevelCritical, tighteningMiss.Level)
	require.Equal(t, LevelCritical, authority.EffectiveLevel())
	require.Equal(t, authority.Snapshot().Level, authority.EffectiveLevel())

	// Stop closes admission without reopening the last-safe band. EffectiveLevel keeps projecting
	// that band and does not use GenerationActive as a substitute for it.
	stopped := authority.Stop()
	require.False(t, stopped.GenerationActive)
	require.Equal(t, LevelCritical, stopped.Level)
	require.Equal(t, stopped.Level, authority.EffectiveLevel())
	require.Equal(t, authority.Snapshot().Level, authority.EffectiveLevel())

	// Publish after Stop records only diagnostics and cannot move Level or reopen the authority.
	afterStop, err := authority.Publish(BudgetPublication{Level: LevelNormal, Valid: true, Generation: 7})
	require.NoError(t, err)
	require.False(t, afterStop.GenerationActive)
	require.Equal(t, LevelCritical, afterStop.Level)
	require.Equal(t, LevelCritical, authority.EffectiveLevel())
	require.Equal(t, afterStop.Version, stopped.Version)
}
