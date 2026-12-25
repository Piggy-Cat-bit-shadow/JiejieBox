package oomkiller

// Cost follow-up from the authority-transfer review: the timer must not pay the detailed
// owner snapshots on every poll before asking whether the Director can act. Armed/Warning and
// legacy-executor-busy polls should read neither the DNS ledger nor the TUN owner; only the
// first-poll generation baseline and a real gate/obligation path may do so.

import (
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func TestDirectorDNSStatsAreNotReadOnArmedPolls(t *testing.T) {
	host := newMemoryDirectorHostFixture(t, 120)
	timer := host.adaptiveTimer
	original := timer.memoryDirectorDNSStats
	require.NotNil(t, original)
	var calls atomic.Int64
	timer.memoryDirectorDNSStats = func() adapter.MemoryCacheStats {
		calls.Add(1)
		return original()
	}

	timer.access.Lock()
	timer.lastUsage = 38 << 20
	timer.access.Unlock()
	host.setUsage(38)
	host.pollStable()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	for index := 0; index < 4; index++ {
		host.pollStable()
	}
	require.Equal(t, int64(1), calls.Load(),
		"the only Armed DNS read is the first-poll generation baseline; Armed/Warning polls must not take the DNS ledger")

	host.setUsage(45)
	host.pollStable()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.pollStable()
	require.Greater(t, calls.Load(), int64(1),
		"a sustained Triggered poll with a structurally open gate samples the DNS ledger again")
}

func TestDirectorTUNObservationIsNotReadOnArmedPolls(t *testing.T) {
	host := newZeroIdleFixture(t, 38)
	timer := host.adaptiveTimer
	control := newUnfrozenTUNGateTestControl()
	owner := adapter.NewTUNMemoryOwnerHandle(control)
	wireMemoryDirectorTUN(timer, owner)
	original := timer.memoryDirectorTUNObservation
	require.NotNil(t, original)
	var calls atomic.Int64
	timer.memoryDirectorTUNObservation = func() adapter.TUNMemoryObservation {
		calls.Add(1)
		return original()
	}
	host.poll()
	require.Equal(t, pressureStateArmed, memoryDirectorTimerState(t, timer))
	for index := 0; index < 4; index++ {
		host.poll()
	}
	require.Zero(t, calls.Load(), "Armed polls must not lock the TUN owner for observation")

	host.setUsage(45)
	host.poll()
	waitForReclaimActions(t, timer, host.observer, host.clock, 1)
	host.advance(31 * time.Second)
	host.setUsage(46)
	host.poll()
	require.Greater(t, calls.Load(), int64(0),
		"the sustained Triggered poll must sample the TUN owner when the gate can open")
}
