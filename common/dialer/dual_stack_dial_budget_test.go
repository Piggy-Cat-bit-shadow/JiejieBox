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

// The dial budget under STACKED layers, and the no-duplicate-candidate rule underneath it.
//
// # What the ledger row asks for, and what this can see
//
// g11-dsrt/DS05 states the pass condition as: stack four layers - candidate scheduling, interface
// fallback, failover retry, recovery lookup - and then require that the total dial count stays inside a
// budget and that no candidate is dialled twice.
//
// This file can see two of the four layers as separate objects:
//
//	candidate scheduling   the two-address list the network entry point schedules
//	recovery lookup        the resolver's extra candidates, published as late candidates
//
// Two cannot be separated by this harness and are therefore NOT claimed here:
//
//	interface fallback     lives inside the leaf's transport (the double accepts the interface lists and
//	                      ignores them), so a fallback attempt would be indistinguishable from a first one
//	failover retry         is the group's `failoverAttemptState`, a different package; here a retry is
//	                      simply a second call, which is what the caller-level retry looks like
//
// So the budget asserted below is the one these two layers can break: per call, the number of attempts
// must not exceed the number of distinct candidates, and no address may be attempted twice. A layer that
// re-dials a candidate it already tried - the failure mode this row exists for - breaks both.
//
// # Why the total, not the outcome
//
// The transport answers, so every one of these flows SUCCEEDS. A test that only asserted success would
// pass on a revision that dialled each candidate three times, which is exactly the amplification the
// budget is about. The numbers are the assertion; the success is the setup.

// dialsFor returns the attempts recorded after index `from`, so a test can attribute attempts to one call
// even when several calls share a chain.
func dialsFor(chain *parallelProductionChain, from int) []netip.Addr {
	all := chain.tried()
	if from >= len(all) {
		return nil
	}
	out := make([]netip.Addr, len(all)-from)
	copy(out, all[from:])
	return out
}

func attemptsOrEmpty(chain *parallelProductionChain, from int) []netip.Addr {
	return dialsFor(chain, from)
}

func requireNoDuplicateCandidate(t *testing.T, attempts []netip.Addr, call string) {
	t.Helper()
	seen := make(map[netip.Addr]int, len(attempts))
	for _, address := range attempts {
		seen[address]++
	}
	for address, count := range seen {
		require.Equalf(t, 1, count,
			"%s dialled %s %d times: a stacked layer re-tried a candidate another layer already tried",
			call, address, count)
	}
}

// TestTheStackedLayersStayInsideOneDialPerCandidate is the budget half of DS05.
func TestTheStackedLayersStayInsideOneDialPerCandidate(t *testing.T) {
	chain := newParallelProductionChain(t, netcap.StateProvisioned, netcap.StateProvisioned,
		C.DomainStrategyAsIS)
	ipv4 := netip.MustParseAddr("192.0.2.92")
	ipv6 := netip.MustParseAddr("2001:db8::15")
	// The resolver knows the sniffed name, so the recovery layer has something to offer: these are the
	// candidates a late lookup would add. They must join the schedule, not multiply it.
	recoveredIPv4 := netip.MustParseAddr("192.0.2.99")
	recoveredIPv6 := netip.MustParseAddr("2001:db8::99")
	chain.router.addressesA = []netip.Addr{recoveredIPv4}
	chain.router.addressesAAAA = []netip.Addr{recoveredIPv6}

	// The application's own endpoint is the first candidate and it refuses, so the schedule must reach the
	// second. Both being dialable would let the first attempt end the call, and a "no duplicate" assertion
	// that never sees a second attempt cannot fail.
	chain.inner.access.Lock()
	if chain.inner.stall == nil {
		chain.inner.stall = make(map[netip.Addr]bool, 2)
	}
	chain.inner.stall[ipv4] = true
	chain.inner.access.Unlock()
	candidates := []netip.Addr{ipv4, ipv6}
	budget := len(candidates)

	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	before := len(chain.tried())
	conn, err := chain.dialSerialNetwork(ctx, "tcp", M.SocksaddrFrom(ipv4, 80), candidates)
	require.NoError(t, err, "the second candidate answers, so the call must succeed")
	conn.Close()
	require.GreaterOrEqual(t, len(attemptsOrEmpty(chain, before)), 2,
		"the first candidate refuses, so the schedule has to reach the second: fewer attempts would mean "+
			"this case never exercised the schedule at all")
	attempts := dialsFor(chain, before)
	t.Logf("one call, %d candidate(s): %d attempt(s) %v", len(candidates), len(attempts), attempts)

	require.LessOrEqual(t, len(attempts), budget,
		"the call made %d attempts for %d candidates: a stacked layer amplified the budget",
		len(attempts), len(candidates))
	requireNoDuplicateCandidate(t, attempts, "one call")
}

// TestACallerRetryDoesNotAmplifyTheBudget is the second half: the caller-level retry the group performs
// when a member fails. Two calls are allowed two budgets; they are not allowed each other's.
func TestACallerRetryDoesNotAmplifyTheBudget(t *testing.T) {
	chain := newParallelProductionChain(t, netcap.StateProvisioned, netcap.StateProvisioned,
		C.DomainStrategyAsIS)
	ipv4 := netip.MustParseAddr("192.0.2.92")
	ipv6 := netip.MustParseAddr("2001:db8::15")
	chain.router.addressesA = []netip.Addr{netip.MustParseAddr("192.0.2.99")}
	chain.router.addressesAAAA = nil

	candidates := []netip.Addr{ipv4, ipv6}
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()

	var perCall [][]netip.Addr
	for call := 0; call < 2; call++ {
		before := len(chain.tried())
		conn, err := chain.dialSerialNetwork(ctx, "tcp", M.SocksaddrFrom(ipv4, 80), candidates)
		require.NoError(t, err, "call %d: the transport answers", call)
		conn.Close()
		perCall = append(perCall, dialsFor(chain, before))
	}
	for call, attempts := range perCall {
		t.Logf("call %d: %d attempt(s) %v", call, len(attempts), attempts)
		require.LessOrEqual(t, len(attempts), len(candidates),
			"call %d made %d attempts for %d candidates", call, len(attempts), len(candidates))
		requireNoDuplicateCandidate(t, attempts, "a retry")
	}
	total := len(perCall[0]) + len(perCall[1])
	require.LessOrEqual(t, total, 2*len(candidates),
		"two calls made %d attempts for %d candidates each: the retry shared state with the first call",
		total, len(candidates))
}

// TestADeadPathIsNotRetriedByAnInnerLayer is the negative control: when every candidate fails, the
// attempts must still respect the budget. A revision that answered "no path" by re-walking the
// candidates per layer would show up here and nowhere else, because the caller only sees the error.
func TestADeadPathIsNotRetriedByAnInnerLayer(t *testing.T) {
	chain := newParallelProductionChain(t, netcap.StateProvisioned, netcap.StateProvisioned,
		C.DomainStrategyAsIS)
	ipv4 := netip.MustParseAddr("192.0.2.92")
	ipv6 := netip.MustParseAddr("2001:db8::15")
	chain.router.addressesA = nil
	chain.router.addressesAAAA = nil
	// Both candidates refuse, so the call has to visit both and then stop.
	chain.inner.access.Lock()
	if chain.inner.stall == nil {
		chain.inner.stall = make(map[netip.Addr]bool, 2)
	}
	chain.inner.stall[ipv4] = true
	chain.inner.stall[ipv6] = true
	chain.inner.access.Unlock()

	candidates := []netip.Addr{ipv4, ipv6}
	ctx, cancel := context.WithTimeout(context.Background(), 600*time.Millisecond)
	defer cancel()

	before := len(chain.tried())
	_, err := chain.dialSerialNetwork(ctx, "tcp", M.SocksaddrFrom(ipv4, 80), candidates)
	require.Error(t, err, "every candidate refuses, so the call must fail")
	attempts := dialsFor(chain, before)
	t.Logf("dead path, %d candidate(s): %d attempt(s) %v", len(candidates), len(attempts), attempts)

	require.LessOrEqual(t, len(attempts), len(candidates),
		"a dead path made %d attempts for %d candidates: the failure path is not inside the budget",
		len(attempts), len(candidates))
	requireNoDuplicateCandidate(t, attempts, "a dead path")
}
