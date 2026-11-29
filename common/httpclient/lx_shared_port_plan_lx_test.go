package httpclient

// D10-40: the retry PLAN behind the shared-port fixture, replayed against a simulated allocator.
//
// The live fixtures cannot prove this on their own: whether the OS ephemeral allocator is parked
// inside a per-protocol exclusion block depends on what the rest of the suite did to it, which is
// exactly why the failure below was intermittent-looking but absolute for that run:
//
//	attempt 195: udp 127.0.0.1:54625: bind: An attempt was made to access a socket in a way forbidden
//	             by its access permissions.
//	attempt 199: udp 127.0.0.1:54629: ...
//
// replays the plan deterministically instead: a UDP-excluded block wider than the retry budget (this
// host measured 54405-55204, eight hundred contiguous ports) with the allocator parked at its start.
// The old plan - ask the OS for the next TCP ephemeral port - walks the block until the budget is
// gone. The plan used now alternates with a port from the registered range, which the ephemeral
// allocator never hands out, so it escapes on its first non-ephemeral attempt.

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

// lxObservedUDPExclusion is a block this host really excludes for UDP (netsh int ipv4 show
// excludedportrange protocol=udp). It is four times the 200-attempt budget the fixtures use.
const (
	lxObservedUDPExclusionStart = 54405
	lxObservedUDPExclusionEnd   = 55204
)

func lxInsideObservedUDPExclusion(port int) bool {
	return port >= lxObservedUDPExclusionStart && port <= lxObservedUDPExclusionEnd
}

// lxReplayEphemeralOnlyPlan is the plan the fixtures used before this fix: every attempt takes the
// next OS-assigned TCP port.
func lxReplayEphemeralOnlyPlan(attempts, parkedAt int) (escaped bool, lastPort int) {
	port := parkedAt
	for attempt := 0; attempt < attempts; attempt++ {
		if !lxInsideObservedUDPExclusion(port) {
			return true, port
		}
		lastPort = port
		port++
	}
	return false, lastPort
}

// lxReplayFixturePlan is the plan the fixtures use now, with the OS-assigned arm parked at the same
// place and the registered-range arm drawn the way lxRegisteredCandidate draws it.
func lxReplayFixturePlan(attempts, parkedAt int) (escaped bool, escapedAt int, lastPort int) {
	port := parkedAt
	for attempt := 0; attempt < attempts; attempt++ {
		switch lxSharedPortStrategy(attempt) {
		case 0:
			lastPort = port
			if !lxInsideObservedUDPExclusion(port) {
				return true, attempt, port
			}
			port++
		default:
			lastPort = lxRegisteredCandidate(attempt)
			if !lxInsideObservedUDPExclusion(lastPort) {
				return true, attempt, lastPort
			}
		}
	}
	return false, -1, lastPort
}

func TestD10TheOldEphemeralOnlyPlanIsTrappedByAWideExclusionBlock(t *testing.T) {
	escaped, lastPort := lxReplayEphemeralOnlyPlan(200, lxObservedUDPExclusionStart)
	t.Logf("ephemeral-only plan: escaped=%v lastPort=%d block=%d-%d",
		escaped, lastPort, lxObservedUDPExclusionStart, lxObservedUDPExclusionEnd)
	require.False(t, escaped,
		"a sequential ephemeral plan is expected to be trapped; if this fails the simulation no longer models the observed failure")
	require.True(t, lxInsideObservedUDPExclusion(lastPort))
}

func TestD10TheFixturePlanEscapesTheSameBlock(t *testing.T) {
	escaped, escapedAt, port := lxReplayFixturePlan(200, lxObservedUDPExclusionStart)
	t.Logf("fixture plan: escaped=%v atAttempt=%d port=%d", escaped, escapedAt, port)
	require.True(t, escaped, "the fixture plan must leave a UDP-excluded block wider than its budget")
	require.Equal(t, 1, escapedAt, "the registered-range arm must escape on its first use")
	require.False(t, lxInsideObservedUDPExclusion(port))
}

// TestD10RegisteredCandidatesAreInsideTheRegisteredRange pins the range the random arm draws from:
// below the Windows dynamic range, so it is not part of the pool the allocator walks.
func TestD10RegisteredCandidatesAreInsideTheRegisteredRange(t *testing.T) {
	for attempt := 0; attempt < 1000; attempt++ {
		port := lxRegisteredCandidate(attempt)
		require.GreaterOrEqual(t, port, lxRegisteredPortLow)
		require.Less(t, port, lxRegisteredPortHigh)
		require.False(t, lxInsideObservedUDPExclusion(port))
	}
	require.LessOrEqual(t, lxRegisteredPortHigh, 49152, "the registered range must stay below the dynamic range")
}

// TestD10SharedPortFixtureBindsRepeatedly is the live half: the helper really returns both sockets on
// one port, sixty-four times in a row, so the two arms of the plan are both exercised.
func TestD10SharedPortFixtureBindsRepeatedly(t *testing.T) {
	for iteration := 0; iteration < 64; iteration++ {
		listener, packetConn, failures := bindSharedLoopbackUDPAndTCP(200)
		require.NotNil(t, listener, "iteration %d: %v", iteration, failures)
		require.NotNil(t, packetConn, "iteration %d: %v", iteration, failures)
		tcpPort := listener.Addr().(*net.TCPAddr).Port
		udpPort := packetConn.LocalAddr().(*net.UDPAddr).Port
		require.Equal(t, tcpPort, udpPort, "the helper must return one shared port")
		require.NoError(t, packetConn.Close())
		require.NoError(t, listener.Close())
	}
}
