package group

// DS-02: a nested alternate's TERMINAL result must decide the outer group's next move.
//
// The fixed topology is the NEW-DS-01 reclaim shape with one thing changed at a time:
//
//	outer: [inner, proxy-healthy]         failover: true
//	inner: [proxy-dead-a, proxy-outcome]  failover: true
//
// proxy-dead-a always refuses its own first hop, so the inner retry runs. The inner
// alternate is then the attempt that decides the flow:
//
//	target-side result   the destination behind the proxy answered -> terminal for the flow
//	first-hop result     a second path failure -> the flow may be worth one outer replacement
//	success              the nested group carries the flow -> nothing to reclaim
//
// The defect this file pins: failoverExhaustedError used to carry the FIRST failure no matter
// what the alternate said, so the outer group read the retryable first-hop refusal and spent its
// reclaim on a dial to proxy-healthy - after the decisive attempt had proved the destination
// answered and another member cannot fix it. The marker must carry the decisive attempt, and the
// two controls keep the pre-existing reclaim and no-reclaim shapes unchanged.

import (
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// nestedOutcomeTopology is the one fixed graph all three cases drive. Only the inner
// alternate's dial outcome differs between them.
type nestedOutcomeTopology struct {
	outer     *LoadBalance
	inner     *LoadBalance
	dead      *stubOutbound
	alternate *stubOutbound
	healthy   *stubOutbound
}

func newNestedOutcomeTopology(t *testing.T, alternateError error) nestedOutcomeTopology {
	t.Helper()
	harness := newFailoverHarness(t)
	dead := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	alternate := &stubOutbound{tag: "proxy-alternate", typeName: C.TypeVLESS}
	healthy := &stubOutbound{tag: "proxy-healthy", typeName: C.TypeVLESS}
	dead.setDialError(syscall.ECONNREFUSED)
	alternate.setDialError(alternateError)
	harness.add(dead, alternate, healthy)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-alternate"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "proxy-healthy"},
	})
	return nestedOutcomeTopology{outer: outer, inner: inner, dead: dead, alternate: alternate, healthy: healthy}
}

func (topology nestedOutcomeTopology) dialTotal() int {
	return failoverDialTotal(topology.dead, topology.alternate, topology.healthy)
}

// TestLoadBalanceFailoverNestedTargetSideResultStopsTheOuterGroup is the reproduction.
//
// The inner alternate's error carries adapter.TargetFailureFacts - the shape Mieru's fallback
// produces when the destination behind a working proxy path refuses. That result is terminal
// (RetryThisFlow refuses it and PenalizeMemberGlobally refuses to blame the member), so the
// outer group must make ZERO further dials and report the decisive result.
//
// Before the fix the marker carried the inner primary's retryable ECONNREFUSED instead: the
// outer reclaimed the alternate, dialled proxy-healthy, and the flow silently moved to a member
// that cannot fix a destination that already answered.
func TestLoadBalanceFailoverNestedTargetSideResultStopsTheOuterGroup(t *testing.T) {
	topology := newNestedOutcomeTopology(t,
		adapter.WrapFailure(syscall.ECONNREFUSED, adapter.TargetFailureFacts()))

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())

	// The dial counts are asserted FIRST: on the unfixed tree this call wrongly succeeds by
	// dialling the healthy sibling, and the count is the defect's signature.
	require.Equal(t, 1, topology.dead.dialCount(), "the inner primary was attempted once")
	require.Equal(t, 1, topology.alternate.dialCount(), "the inner alternate was attempted once")
	require.Equal(t, 0, topology.healthy.dialCount(),
		"the target answered, so the outer group must make ZERO further dials; got %d healthy dial(s), err=%v",
		topology.healthy.dialCount(), err)
	require.Equal(t, 2, topology.dialTotal(),
		"the whole flow is the two inner attempts: the terminal result is not retried above the group")
	require.Error(t, err, "a target-side result is a failure: the flow was not carried")
	require.Nil(t, conn)

	// The decisive result itself must reach the caller, and the exhausted marker must stay
	// transparent to the errno chain.
	facts, hasFacts := adapter.FailureFactsOf(err)
	require.True(t, hasFacts, "the decisive target-side fact must survive the nested error: %v", err)
	require.Equal(t, adapter.FailureOriginTarget, facts.Origin)
	require.Equal(t, adapter.FailureStageTarget, facts.Stage)
	require.ErrorIs(t, err, syscall.ECONNREFUSED, "the marker unwraps to the decisive attempt's errno")
	require.False(t, RetryThisFlow(err),
		"the flow classifier must read the decisive attempt, not the retryable first hop")

	require.Equal(t, uint64(1), topology.outer.CommittedSelections(),
		"the outer group committed only the nested member; the reclaim never ran")
	require.Equal(t, uint64(2), topology.inner.CommittedSelections(),
		"the inner group committed its primary and its alternate")
	require.Equal(t, 1, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"the inner primary's first-hop refusal is its own record")
	require.Equal(t, 0, penaltyCountOf(topology.inner, "proxy-alternate"),
		"a target-side result is not evidence that the member's path is broken")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"),
		"the nested group owns its members' verdicts; the outer must not count the failure twice")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "proxy-healthy"),
		"the healthy member was never dialled, so it has no failure record")
}

// TestLoadBalanceFailoverNestedFirstHopAlternateStillReclaims is the preserved NEW-DS-01 shape:
// BOTH inner attempts fail their own first hop, so both errors are retryable and the outer still
// spends exactly one replacement - three leaf dials for the flow, never a fourth.
func TestLoadBalanceFailoverNestedFirstHopAlternateStillReclaims(t *testing.T) {
	topology := newNestedOutcomeTopology(t, syscall.ECONNREFUSED)

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.NoError(t, err, "two first-hop failures leave a member of the outer list worth one replacement")
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())

	require.Equal(t, 1, topology.dead.dialCount(), "the inner primary was attempted once")
	require.Equal(t, 1, topology.alternate.dialCount(), "the inner alternate was attempted once")
	require.Equal(t, 1, topology.healthy.dialCount(), "the outer reclaim dialled exactly one replacement")
	require.Equal(t, 3, topology.dialTotal(),
		"the flow ceiling is three leaf dials: inner primary, inner alternate, outer replacement")

	require.Equal(t, 1, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"each inner attempt is recorded against the member that made it")
	require.Equal(t, 1, penaltyCountOf(topology.inner, "proxy-alternate"))
	require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"),
		"the outer member is the wrapper, not the dial site; it must not inherit the inner verdicts")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "proxy-healthy"),
		"the replacement produced proof of life")

	require.Equal(t, uint64(2), topology.outer.CommittedSelections(),
		"the outer group committed its primary choice and the reclaim's replacement")
	require.Equal(t, uint64(2), topology.inner.CommittedSelections(),
		"the inner group committed its primary and its alternate")
}

// TestLoadBalanceFailoverNestedAlternateSuccessNeedsNoReclaim is the other control: the inner
// alternate carries the flow, so the outer group has nothing to reclaim and makes one dial.
func TestLoadBalanceFailoverNestedAlternateSuccessNeedsNoReclaim(t *testing.T) {
	topology := newNestedOutcomeTopology(t, nil)

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.NoError(t, err, "the nested group's own retry carried the flow")
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())

	require.Equal(t, 1, topology.dead.dialCount(), "the inner primary failed its first hop once")
	require.Equal(t, 1, topology.alternate.dialCount(), "the inner alternate carried the flow")
	require.Equal(t, 0, topology.healthy.dialCount(),
		"the nested attempt succeeded, so no outer member may be dialled")
	require.Equal(t, 2, topology.dialTotal(),
		"one inner primary and one inner alternate, and nothing above the nested group")

	require.Equal(t, 1, penaltyCountOf(topology.inner, "proxy-dead-a"))
	require.Equal(t, 0, penaltyCountOf(topology.inner, "proxy-alternate"),
		"the successful alternate cleared any record of its own")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"))

	require.Equal(t, uint64(1), topology.outer.CommittedSelections(),
		"the outer group chose the nested group once and did not re-select")
	require.Equal(t, uint64(2), topology.inner.CommittedSelections(),
		"the nested group's own retry re-ran its selection")
}
