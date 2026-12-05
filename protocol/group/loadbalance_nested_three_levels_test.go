package group

// C-DS: the nested reclaim at THREE levels.
//
// The two-level shape (outer[inner[a,b], healthy]) is pinned by
// loadbalance_nested_exhaustion_test.go. The hand-off says the acceptance is the three-level
// topology, whose levels are all `failover: true`:
//
//	outer: [mid]                              failover: true
//	mid:   [inner, healthy]                   failover: true
//	inner: [proxy-dead-a, proxy-dead-b]        failover: true, both first hops refuse
//
// The flow is spent by the INNERMOST group: inner uses the flow's one alternate on its second
// member, that attempt fails, and inner reports the exhaustion in the error. The reclaim must then
// happen at MID, because mid is the nearest ancestor whose own member list still has somebody to
// try. OUTER must not reclaim as well: the shared per-flow budget carries `reclaimed` for exactly
// this reason, and a second reclaim would walk one more member list on an outage.
//
// # What each case locks
//
//   - ReclaimsAtTheMiddle: the healthy member of MID carries the flow. Three leaf dials, one
//     committed selection at outer, two at mid, two at inner - the reclaim is mid's decision and
//     outer never re-selects.
//   - OuterMustNotReclaim: the same shape with mid's healthy member also dead AND a spare member
//     added to OUTER. The budget rule says the flow stops after the mid replacement (three dials);
//     the spare outer member must stay untouched. This is the case that makes "outer did not
//     reclaim" observable as a dial count instead of as an internal flag: a second reclaim at outer
//     would spend the alternate on that spare member, which is the fourth dial the `<=4` ceiling
//     allows but the one-reclaim rule forbids.
//   - KeepsTheDecisiveAlternate: DS-02's rule - when the alternate that spent the flow's last
//     alternate is what DECIDES the flow (a target-side result, anything RetryThisFlow refuses),
//     the marker must carry that attempt rather than the retryable first hop. At three levels the
//     alternate that spent the budget belongs to MID, so mid is the group that must apply the rule.

import (
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// threeLevelTopology is the fixed graph. `spare` is only present in the OuterMustNotReclaim case;
// `midAlternate` is mid's own second member (the "healthy" in the hand-off's notation).
type threeLevelTopology struct {
	harness      *failoverHarness
	outer        *LoadBalance
	mid          *LoadBalance
	inner        *LoadBalance
	deadOne      *stubOutbound
	deadTwo      *stubOutbound
	midAlternate *stubOutbound
	spare        *stubOutbound
}

// newThreeLevelTopology builds outer[mid[inner[a,b], midAlternate]] with every level on
// `failover: true`. When spare is non-empty the outer list becomes [mid, spare].
func newThreeLevelTopology(t *testing.T, midAlternateError error, withSpare bool) threeLevelTopology {
	t.Helper()
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	midAlternate := &stubOutbound{tag: "mid-healthy", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	midAlternate.setDialError(midAlternateError)
	harness.add(deadOne, deadTwo, midAlternate)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	mid := harness.group(t, "mid", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "mid-healthy"},
	})
	outerMembers := []string{"mid"}
	var spare *stubOutbound
	if withSpare {
		spare = &stubOutbound{tag: "outer-spare", typeName: C.TypeVLESS}
		spare.setDialError(syscall.ECONNREFUSED)
		harness.add(spare)
		outerMembers = append(outerMembers, "outer-spare")
	}
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: outerMembers,
	})
	return threeLevelTopology{
		harness: harness, outer: outer, mid: mid, inner: inner,
		deadOne: deadOne, deadTwo: deadTwo, midAlternate: midAlternate, spare: spare,
	}
}

// dialTotal counts the leaf dials that are not conditional on the case's shape.
func (topology threeLevelTopology) dialTotal() int {
	return failoverDialTotal(topology.deadOne, topology.deadTwo, topology.midAlternate)
}

// TestLoadBalanceFailoverThreeLevelsReclaimsAtTheMiddle is the acceptance's own topology and its
// success path: inner spends the alternate, mid reclaims it and carries the flow, outer does not
// re-select. Three flows are run so the round-robin rotation cannot make a single lucky flow pass.
func TestLoadBalanceFailoverThreeLevelsReclaimsAtTheMiddle(t *testing.T) {
	topology := newThreeLevelTopology(t, nil, false)
	ctx := failoverContext(t)

	const flows = 3
	for flow := 0; flow < flows; flow++ {
		conn, err := topology.outer.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.NoError(t, err,
			"flow %d: inner dials=%d/%d, mid replacement dials=%d; mid still had a member to try",
			flow, topology.deadOne.dialCount(), topology.deadTwo.dialCount(), topology.midAlternate.dialCount())
		require.NotNil(t, conn)
		require.NoError(t, conn.Close())
	}

	require.Equal(t, flows, topology.deadOne.dialCount(), "every flow tried the inner primary once")
	require.Equal(t, flows, topology.deadTwo.dialCount(), "and the inner alternate once: inner's own retry is preserved")
	require.Equal(t, flows, topology.midAlternate.dialCount(), "mid spent its one reclaim on its own second member")
	require.Equal(t, 3*flows, topology.dialTotal(),
		"three leaf dials per flow: inner primary, inner alternate, mid replacement - never a fourth")

	require.Equal(t, uint64(2*flows), topology.inner.CommittedSelections(),
		"inner committed its primary and its alternate")
	require.Equal(t, uint64(2*flows), topology.mid.CommittedSelections(),
		"mid committed its primary (inner) and the reclaim's replacement")
	require.Equal(t, uint64(flows), topology.outer.CommittedSelections(),
		"outer committed its single member once per flow and never re-selected")

	require.Equal(t, flows, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"each inner attempt is recorded against the inner member that made it")
	require.Equal(t, flows, penaltyCountOf(topology.inner, "proxy-dead-b"))
	require.Equal(t, 0, penaltyCountOf(topology.mid, "inner"),
		"the nested group owns its members' verdicts; mid must not count the inner failures twice")
	require.Equal(t, 0, penaltyCountOf(topology.mid, "mid-healthy"),
		"the replacement produced proof of life, so it has no record")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "mid"),
		"mid is the wrapper, not the dial site; outer must not inherit the inner verdicts")
}

// TestLoadBalanceFailoverThreeLevelsOuterMustNotReclaim is the one-reclaim rule at three levels.
//
// mid's replacement fails too, so mid has spent both the flow's alternate and its own reclaim.
// outer is given a member of its own on purpose: if the shared `reclaimed` flag did not travel
// with the budget, outer would read the nested exhaustion (mid returns the marker unchanged when
// its primary error already carries one) and spend a second reclaim on outer-spare. The assertion
// is the dial count: three, with outer-spare untouched.
func TestLoadBalanceFailoverThreeLevelsOuterMustNotReclaim(t *testing.T) {
	topology := newThreeLevelTopology(t, syscall.ECONNREFUSED, true)
	require.NotNil(t, topology.spare)

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())

	require.Error(t, err, "every member of the flow's three lists refused its first hop")
	require.Nil(t, conn)
	require.ErrorIs(t, err, syscall.ECONNREFUSED)

	require.Equal(t, 1, topology.deadOne.dialCount(), "inner primary")
	require.Equal(t, 1, topology.deadTwo.dialCount(), "inner alternate - the flow's one alternate")
	require.Equal(t, 1, topology.midAlternate.dialCount(), "mid's replacement - the flow's one reclaim")
	require.Equal(t, 0, topology.spare.dialCount(),
		"outer must not reclaim after mid already did; a second reclaim is what this case forbids")
	require.Equal(t, 3, topology.dialTotal(),
		"the flow stops at three leaf dials; it does not walk outer's list")

	require.Equal(t, uint64(1), topology.outer.CommittedSelections(),
		"outer committed only its primary choice; the reclaim belongs to mid")
	require.Equal(t, uint64(2), topology.mid.CommittedSelections(),
		"mid committed its primary and its reclaim replacement")
	require.Equal(t, uint64(2), topology.inner.CommittedSelections())
}

// TestLoadBalanceFailoverThreeLevelsKeepsTheDecisiveAlternate carries DS-02's rule to three levels.
//
// mid's replacement is the attempt that spends the flow's last alternate AND decides the flow: its
// error carries adapter.TargetFailureFacts, the shape Mieru produces when the destination behind a
// working proxy path refuses. The caller must therefore receive that decisive result: the errno of
// that attempt, the target-side facts, and RetryThisFlow == false. Reporting inner's retryable
// first-hop refusal instead would tell the caller (and every ancestor above it) that another member
// could still help after the decisive attempt had proved it cannot.
func TestLoadBalanceFailoverThreeLevelsKeepsTheDecisiveAlternate(t *testing.T) {
	decisive := adapter.WrapFailure(syscall.ECONNREFUSED, adapter.TargetFailureFacts())
	topology := newThreeLevelTopology(t, decisive, false)

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())

	require.Error(t, err, "a target-side result is a failure: the flow was not carried")
	require.Nil(t, conn)
	require.Equal(t, 1, topology.deadOne.dialCount(), "inner primary")
	require.Equal(t, 1, topology.deadTwo.dialCount(), "inner alternate")
	require.Equal(t, 1, topology.midAlternate.dialCount(), "mid's replacement is the decisive attempt")
	require.Equal(t, 3, topology.dialTotal(),
		"the decisive attempt is not retried above mid: the terminal result ends the flow")

	facts, hasFacts := adapter.FailureFactsOf(err)
	require.True(t, hasFacts,
		"the decisive target-side fact must survive two levels of exhaustion markers: %v", err)
	require.Equal(t, adapter.FailureOriginTarget, facts.Origin)
	require.Equal(t, adapter.FailureStageTarget, facts.Stage)
	require.ErrorIs(t, err, syscall.ECONNREFUSED)
	require.False(t, RetryThisFlow(err),
		"the flow classifier must read the decisive attempt at mid, not inner's retryable first hop")

	require.Equal(t, uint64(1), topology.outer.CommittedSelections())
	require.Equal(t, uint64(2), topology.mid.CommittedSelections())
	require.Equal(t, uint64(2), topology.inner.CommittedSelections())
	require.Equal(t, 1, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"inner's first-hop refusal is its own record")
	require.Equal(t, 0, penaltyCountOf(topology.mid, "mid-healthy"),
		"a target-side result is not evidence that the member's path is broken")
}
