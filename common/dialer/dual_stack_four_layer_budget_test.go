package dialer

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/netcap"
	C "github.com/sagernet/sing-box/constant"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// The four-layer case, with each layer actually reaching the transport.
//
// # Why the earlier cases were not enough
//
// R26 said it plainly: the three budget cases cover candidate scheduling and one call's budget, but the
// fixture never armed recovery, never carried an interface fallback down to an attempt, and never ran a
// group-level failover. A budget asserted on a schedule whose layers never fired is a budget for one layer.
//
// So this file builds the combination:
//
//	candidate scheduling   the sniffed flow's literal plus its other family
//	recovery lookup        the resolver answers the sniffed domain, and those candidates join the schedule
//	interface fallback     the caller passes a fallback interface list and the attempt must carry it down
//	failover retry         asserted where it lives, `protocol/group`, and referenced rather than copied
//
// # What the count can and cannot prove
//
// The transport is the only place a dial becomes an attempt, so every attempt a layer adds appears in
// `tried()`. What it cannot show is WHICH layer added a given attempt - the layers are not labelled at
// that boundary. The assertions are therefore the invariants a misbehaving layer breaks: the total stays
// inside the number of distinct candidates, no candidate is dialled twice, and the interface lists the
// caller supplied arrive at the attempt unchanged.

// TestARecoveredCandidateJoinsTheScheduleWithoutMultiplyingIt arms the recovery layer for real.
//
// The flow arrives with a literal the application chose and a sniffed domain. The resolver knows that
// domain and answers with another address. The dial must visit the literal's family first, then the
// recovered candidate, and it must not visit either twice - which is what a recovery path that re-planned
// the schedule would do.
func TestARecoveredCandidateJoinsTheScheduleWithoutMultiplyingIt(t *testing.T) {
	chain := newParallelProductionChain(t, netcap.StateProvisioned, netcap.StateProvisioned,
		C.DomainStrategyAsIS)
	originalIPv4 := netip.MustParseAddr("192.0.2.92")
	recoveredIPv4 := netip.MustParseAddr("192.0.2.99")
	// The resolver answers for the sniffed name. This is the recovery layer's input.
	chain.router.addressesA = []netip.Addr{recoveredIPv4}
	chain.router.addressesAAAA = nil
	// The original refuses, so recovery is not optional: the call can only succeed through it.
	chain.inner.access.Lock()
	if chain.inner.stall == nil {
		chain.inner.stall = make(map[netip.Addr]bool, 2)
	}
	chain.inner.stall[originalIPv4] = true
	chain.inner.access.Unlock()

	candidates := []netip.Addr{originalIPv4}
	ctx, cancel := context.WithTimeout(wechatFlow(originalIPv4, 80, "szminorshort.weixin.qq.com"), 3*time.Second)
	defer cancel()

	before := len(chain.tried())
	conn, err := chain.dialSerialNetwork(ctx, "tcp", M.SocksaddrFrom(originalIPv4, 80), candidates)
	attempts := dialsFor(chain, before)
	t.Logf("recovery armed: %d attempt(s) %v, lookup calls %d", len(attempts), attempts, chain.lookupCalls())
	require.NoError(t, err, "the recovered candidate is dialable, so recovery must carry the call")
	conn.Close()

	require.NotZero(t, chain.lookupCalls(), "the recovery layer has to run for this case to be about it")
	require.Contains(t, attempts, originalIPv4, "the application's own endpoint is tried first")
	if len(attempts) > 1 {
		require.Contains(t, attempts, recoveredIPv4,
			"more than one attempt means the schedule went on to the recovered candidate")
	}
	require.LessOrEqual(t, len(attempts), 2,
		"one literal plus one recovered candidate cannot justify %d attempts: recovery multiplied the "+
			"schedule instead of extending it", len(attempts))
	requireNoDuplicateCandidate(t, attempts, "recovery")
}

// TestTheCallerInterfaceListsReachTheAttempt is the interface-fallback layer as this package can see it.
//
// The bind happens inside the transport, so a fallback interface is not a second attempt here - it is a
// field the attempt carries. If the dialer dropped the lists on the way down, no fallback could ever happen
// in production, and no attempt-count assertion would notice.
func TestTheCallerInterfaceListsReachTheAttempt(t *testing.T) {
	chain := newParallelProductionChain(t, netcap.StateProvisioned, netcap.StateProvisioned,
		C.DomainStrategyAsIS)
	ipv4 := netip.MustParseAddr("192.0.2.92")
	chain.router.addressesA = nil
	chain.router.addressesAAAA = nil

	primary := []C.InterfaceType{C.InterfaceTypeWIFI}
	fallback := []C.InterfaceType{C.InterfaceTypeCellular}
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()

	before := chain.stored.attemptCalls()
	_, _ = DialSerialNetwork(ctx, chain.resolver, "tcp", M.SocksaddrFrom(ipv4, 80),
		[]netip.Addr{ipv4}, nil, primary, fallback, 10*time.Millisecond)
	require.NotZero(t, chain.stored.attemptCalls()-before,
		"the schedule must reach the transport for the interface lists to be judged")

	recorded := chain.stored.lastAttemptInterface()
	require.Equal(t, primary, recorded.primary,
		"the primary interface list the caller supplied must reach the attempt")
	require.Equal(t, fallback, recorded.fallback,
		"the FALLBACK interface list must reach the attempt too: if the dialer drops it, a network with "+
			"no usable route on the primary can never fall back, and no dial-count assertion would see it")
	require.Equal(t, 10*time.Millisecond, recorded.delay,
		"the caller's fallback delay is part of the same decision")
}
