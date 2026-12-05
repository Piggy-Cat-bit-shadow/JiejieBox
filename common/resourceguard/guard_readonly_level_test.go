package resourceguard

import (
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

// Reading the pressure state must not advance the policy, change the admitted plan, or run a shed
// hook. This is the resourceguard half of g3-dm/M09.
//
// # The defect this pins
//
// Level() and Stats() used to observe the source, complete a transition and run the retreat hooks.
// Two CONSUMERS of the process's one pressure fact read them on ordinary work paths - the build
// reservation (box_buildgate.go) and the deferred reclaim policy (adapter/outbound/reclaim.go) - so
// a build admission could call CloseIdle/CloseAll on outbound pools merely by asking how much
// pressure the process was under, and a reclaim policy could trigger the reclaim it was deciding
// about. The reader is not the policy owner: only Advance (and the admission path, which advances
// as part of deciding) may move the state machine.
func TestReadingTheLevelDoesNotAdvanceThePolicyOrRunShedHooks(t *testing.T) {
	var pressure atomic.Uint32
	guard := NewGuard(DefaultNetworkExtensionConfig(), func() Level { return Level(pressure.Load()) })
	var sheds atomic.Int32
	guard.RegisterShed(func() { sheds.Add(1) })

	require.Equal(t, LevelNormal, guard.Level())
	require.Equal(t, LevelNormal, guard.Stats().Level)

	// The source now says critical. A reader must report the PUBLISHED level, not the source's.
	pressure.Store(uint32(LevelCritical))
	for index := 0; index < 100; index++ {
		require.Equal(t, LevelNormal, guard.Level(),
			"a read reported the source's level as if it had been published")
		require.Equal(t, LevelNormal, guard.Stats().Level)
		require.Equal(t, uint64(0), guard.Stats().Transitions)
	}
	require.Zero(t, sheds.Load(),
		"reading the pressure state ran the reclaim hooks; a build admission or a reclaim policy "+
			"could then CloseIdle/CloseAll on outbound pools")
	require.Equal(t, DefaultNetworkExtensionConfig().planFor(LevelNormal).limit, guard.Stats().Gate.Limit,
		"a read changed the admitted plan")

	// The explicit advance is the only thing that moves it.
	require.Equal(t, LevelCritical, guard.Advance())
	require.Equal(t, int32(1), sheds.Load(), "the advance must run the transition's hooks exactly once")
	require.Equal(t, LevelCritical, guard.Level())
	require.Equal(t, uint64(1), guard.Stats().Transitions)
	require.Equal(t, DefaultNetworkExtensionConfig().planFor(LevelCritical).limit, guard.Stats().Gate.Limit,
		"the advance published the critical plan")

	// ...and reading after the advance does not run them again.
	for index := 0; index < 100; index++ {
		_ = guard.Level()
		_ = guard.Stats()
	}
	require.Equal(t, int32(1), sheds.Load(), "a read after the advance re-ran the reclaim hooks")
}
