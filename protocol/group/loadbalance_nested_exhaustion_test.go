package group

// NEW-DS-01 residual: an outer failover group must be able to leave a nested failover member
// that has spent the flow's only alternate.
//
// The nested group owns the dial for the member it was chosen as, so the outer group learns only
// that the attempt failed. When the nested group spends the flow's last alternate on a second
// member and that member fails too, the outer group's budget is gone by the time the error comes
// back - and the error alone used to say nothing about WHY, so the outer returned it while a
// healthy member of its OWN list sat untried. The fixed topology is:
//
//	outer: [inner, proxy-healthy]      failover: true
//	inner: [proxy-dead-a, proxy-dead-b] failover: true, both first hops refuse
//
// Every assertion below is about a dial that happened (or did not), not about internal state:
// the defect is "the flow was refused although the outer list could carry it", and the fix is a
// replacement attempt, so the attempt count is the contract.

import (
	"context"
	"syscall"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"
	"github.com/sagernet/sing/service"

	"github.com/stretchr/testify/require"
)

// doubleDeadNestedTopology is the fixed NEW-DS-01 residual graph. Every member is a PROXY, so a
// refusal is the member's own first hop refusing (the target-side case is covered separately in
// loadbalance_penalty_attribution_test.go and must stay unpenalised).
type doubleDeadNestedTopology struct {
	harness *failoverHarness
	outer   *LoadBalance
	inner   *LoadBalance
	deadOne *stubOutbound
	deadTwo *stubOutbound
	healthy *stubOutbound
}

func newDoubleDeadNestedTopology(t *testing.T) doubleDeadNestedTopology {
	t.Helper()
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	healthy := &stubOutbound{tag: "proxy-healthy", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(deadOne, deadTwo, healthy)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "proxy-healthy"},
	})
	return doubleDeadNestedTopology{harness: harness, outer: outer, inner: inner, deadOne: deadOne, deadTwo: deadTwo, healthy: healthy}
}

// selectorOver builds a real Selector over the harness manager, which is what a configuration
// does when a selector names the group. It is the non-capability wrapper the control cases use.
func selectorOver(t *testing.T, harness *failoverHarness, tag string, members ...string) *Selector {
	t.Helper()
	ctx := service.ContextWith[adapter.OutboundManager](harness.ctx, harness.manager)
	created, err := NewSelector(ctx, nil, log.NewNOPFactory().NewLogger(tag), tag, option.SelectorOutboundOptions{
		Outbounds: members,
		Default:   members[0],
	})
	require.NoError(t, err)
	selector, isSelector := created.(*Selector)
	require.True(t, isSelector)
	require.NoError(t, selector.Start(adapter.StartStateStart, &adapter.Scope{}))
	harness.manager.members[tag] = selector
	return selector
}

// TestFailoverExhaustedMarkerIsTransparent pins the marker's one obligation: it must be invisible
// to everything except the reclaim. The classifiers, errors.Is and the caller's message all have
// to read the original cause, or the fact would change behaviour on its way up.
func TestFailoverExhaustedMarkerIsTransparent(t *testing.T) {
	err := &failoverExhaustedError{cause: syscall.ECONNREFUSED}
	require.True(t, failoverExhausted(err))
	require.ErrorIs(t, err, syscall.ECONNREFUSED, "the original errno is still reachable")
	require.EqualError(t, err, syscall.ECONNREFUSED.Error(), "the caller's message is the cause's message")
	require.True(t, RetryThisFlow(err), "the flow classifier reads the cause, not the marker")
	require.False(t, failoverExhausted(syscall.ECONNREFUSED), "a bare failure is not a nested exhaustion")
	require.False(t, failoverExhausted(context.Canceled))
}

// TestLoadBalanceFailoverReclaimKeepsTargetRefusalsUnpenalised is the target-side control in the
// same shape: both inner members are DIRECT, so their refusals are the destination answering.
// The flow is still allowed a replacement (the refusal is retryable), but neither the inner nor
// the outer ledger may treat a destination that closed as a member that is down.
func TestLoadBalanceFailoverReclaimKeepsTargetRefusalsUnpenalised(t *testing.T) {
	harness := newFailoverHarness(t)
	targetOne := &stubOutbound{tag: "direct-target-a", typeName: C.TypeDirect}
	targetTwo := &stubOutbound{tag: "direct-target-b", typeName: C.TypeDirect}
	healthy := &stubOutbound{tag: "proxy-healthy", typeName: C.TypeVLESS}
	targetOne.setDialError(syscall.ECONNREFUSED)
	targetTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(targetOne, targetTwo, healthy)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"direct-target-a", "direct-target-b"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "proxy-healthy"},
	})

	conn, err := outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.NoError(t, err, "the replacement is still worth trying: a refusal is retryable")
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())
	require.Equal(t, 1, targetOne.dialCount())
	require.Equal(t, 1, targetTwo.dialCount())
	require.Equal(t, 1, healthy.dialCount(), "three attempts in total, the same bound as the proxy shape")

	for _, tag := range []string{"direct-target-a", "direct-target-b"} {
		require.Equal(t, 0, penaltyCountOf(inner, tag),
			"a direct leaf dials the destination, so %s's refusal is the target answering", tag)
	}
	require.Equal(t, 0, penaltyCountOf(outer, "inner"),
		"the outer member is not the dial site and must not inherit the target's failure")
}

// TestLoadBalanceFailoverMovesAFlowOffAnExhaustedNestedGroup is the reproduction.
//
// Before the fix the inner group spends the flow's only alternate on proxy-dead-b and returns the
// failure; the outer's budget is then zero, so it returns the error with its healthy member never
// dialled. After the fix the outer reclaims the alternate and replaces the exhausted nested
// group, so every flow is carried - and still makes exactly three attempts, not a member scan.
func TestLoadBalanceFailoverMovesAFlowOffAnExhaustedNestedGroup(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)
	ctx := failoverContext(t)
	const flows = 3
	for flow := 0; flow < flows; flow++ {
		conn, err := topology.outer.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.NoError(t, err,
			"flow %d: inner dials=%d/%d, healthy dials=%d; the outer group still has a healthy member",
			flow, topology.deadOne.dialCount(), topology.deadTwo.dialCount(), topology.healthy.dialCount())
		require.NotNil(t, conn)
		require.NoError(t, conn.Close())
	}

	require.Equal(t, flows, topology.deadOne.dialCount(), "every flow tried the inner primary once")
	require.Equal(t, flows, topology.deadTwo.dialCount(), "and the inner alternate once - the inner's own retry is preserved")
	require.Equal(t, flows, topology.healthy.dialCount(), "the outer replaced the exhausted member on every flow")
	require.Equal(t, 3*flows, failoverDialTotal(topology.deadOne, topology.deadTwo, topology.healthy),
		"three attempts per flow: inner primary, inner alternate, outer replacement")

	require.Equal(t, uint64(2*flows), topology.inner.CommittedSelections(),
		"the inner group committed its primary and its alternate for each flow")
	require.Equal(t, uint64(2*flows), topology.outer.CommittedSelections(),
		"the outer group committed its primary and its replacement for each flow")

	require.Equal(t, flows, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"each inner attempt is recorded against the inner member that made it")
	require.Equal(t, flows, penaltyCountOf(topology.inner, "proxy-dead-b"),
		"the inner alternate's failure is the inner alternate's own record")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"),
		"the nested group owns its members' verdicts; the outer must not count the same failures twice")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "proxy-healthy"))
}

// TestLoadBalanceFailoverReclaimsTheAlternateOnlyOnce pins the bound: when the replacement also
// fails, the flow reports the failure instead of scanning the rest of the outer list.
func TestLoadBalanceFailoverReclaimsTheAlternateOnlyOnce(t *testing.T) {
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	alsoDead := &stubOutbound{tag: "proxy-also-dead", typeName: C.TypeVLESS}
	for _, member := range []*stubOutbound{deadOne, deadTwo, alsoDead} {
		member.setDialError(syscall.ECONNREFUSED)
	}
	harness.add(deadOne, deadTwo, alsoDead)
	harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "proxy-also-dead"},
	})

	conn, err := outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.ErrorIs(t, err, syscall.ECONNREFUSED, "the first failure is still what the caller sees")
	require.Nil(t, conn)
	require.Equal(t, 1, deadOne.dialCount())
	require.Equal(t, 1, deadTwo.dialCount())
	require.Equal(t, 1, alsoDead.dialCount(), "the reclaimed alternate is spent exactly once")
	require.Equal(t, 3, failoverDialTotal(deadOne, deadTwo, alsoDead),
		"a failed replacement ends the flow; it does not walk the outer list")
	require.Equal(t, uint64(2), outer.CommittedSelections())
}

// TestLoadBalanceFailoverSingleCandidateStillReportsTheFailure is the honest-error control: an
// outer group with nowhere to go must report the nested failure rather than retrying forever.
func TestLoadBalanceFailoverSingleCandidateStillReportsTheFailure(t *testing.T) {
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(deadOne, deadTwo)
	harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner"},
	})

	ctx := failoverContext(t)
	const flows = 3
	for flow := 0; flow < flows; flow++ {
		conn, err := outer.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.Error(t, err, "flow %d: the only outer member has proved unusable", flow)
		require.ErrorIs(t, err, syscall.ECONNREFUSED)
		require.Nil(t, conn)
	}
	require.Equal(t, flows, deadOne.dialCount(), "two attempts per flow, never more")
	require.Equal(t, flows, deadTwo.dialCount())
	require.Equal(t, uint64(flows), outer.CommittedSelections(),
		"one committed selection per flow; the failed replacement names nobody and commits nobody")
}

// TestSelectorOverAnExhaustedNestedGroupStillMakesOneSelection is the same-shape control on a
// non-capability wrapper: a selector above the group chooses once, and a failure is reported
// instead of being retried. The replacement is a property of the failover capability, not of
// the chain shape.
func TestSelectorOverAnExhaustedNestedGroupStillMakesOneSelection(t *testing.T) {
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	healthy := &stubOutbound{tag: "proxy-healthy", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(deadOne, deadTwo, healthy)
	harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	selector := selectorOver(t, harness, "outer-selector", "inner", "proxy-healthy")

	conn, err := selector.DialContext(failoverContext(t), N.NetworkTCP, failoverDestination())
	require.ErrorIs(t, err, syscall.ECONNREFUSED, "a selector does not retry a member's failure")
	require.Nil(t, conn)
	require.Equal(t, 1, deadOne.dialCount(), "one selection, one dial")
	require.Equal(t, 0, deadTwo.dialCount(), "the failover below the selector is not consulted on this path")
	require.Equal(t, 0, healthy.dialCount(), "and the selector never moves the flow to its next member")
}

// TestLoadBalanceFailoverUnderASelectorWrappedMemberKeepsTheFlowBudget is the wrapper-in-the-middle
// control: when a non-capability group resolves the nested member, the inner retry never runs, so
// the outer's ordinary budget is intact and an ordinary alternate carries the flow - two dials,
// not the three the reclaim case needs.
func TestLoadBalanceFailoverUnderASelectorWrappedMemberKeepsTheFlowBudget(t *testing.T) {
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	healthy := &stubOutbound{tag: "proxy-healthy", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(deadOne, deadTwo, healthy)
	harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	selectorOver(t, harness, "middle-selector", "inner")
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"middle-selector", "proxy-healthy"},
	})

	conn, err := outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())
	require.Equal(t, 1, deadOne.dialCount(), "the selector committed one leaf and the outer dialled it")
	require.Equal(t, 0, deadTwo.dialCount(), "the inner group's own retry is not reached through a plain group")
	require.Equal(t, 1, healthy.dialCount(), "the outer's ordinary alternate carried the flow")
	require.Equal(t, 2, failoverDialTotal(deadOne, deadTwo, healthy))
}
