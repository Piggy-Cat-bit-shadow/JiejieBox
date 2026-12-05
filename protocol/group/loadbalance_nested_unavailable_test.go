package group

// The second half of the nested-exhaustion defect: an exhausted nested group must stop being the
// outer group's PRIMARY, not only be replaceable after it has spent the flow's only alternate.
//
// The fixed topology is the NEW-DS-01 residual graph:
//
//	outer: [inner, proxy-healthy]          failover: true
//	inner: [proxy-dead-a, proxy-dead-b]    failover: true, both first hops refuse
//
// The reclaim (a33aad142) already makes every flow CARRYABLE - the outer group replaces the
// exhausted chain once per flow. What it does not do is stop the outer group from choosing the
// exhausted chain FIRST on the next flow: the inner group is a single member of the outer list, it
// owns the dial, and it returns no dial site for the outer ledger to penalise. So the outer group
// has no node-side evidence against it and pays the whole nested retry on every flow, for as long
// as the outage lasts. Only after the inner group's own ledger reaches the demotion threshold on
// BOTH members does it publish the structured fact that lets the outer group start elsewhere.
//
// The assertions are dial counts, never internal state: the defect is "the flow paid the inner
// chain again", and the number of dials is its signature. The log line per flow is the A/B table.

import (
	"syscall"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestLoadBalanceFailoverSkipsAnExhaustedNestedGroup(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)
	ctx := failoverContext(t)

	const flows = 6
	// The window is the inner group's own demotion threshold: each member must reach three
	// failures, and one flow records one failure per member (inner primary + inner alternate).
	// Three flows are therefore the sustained-failure window this test pins; from the fourth the
	// outer group must start on its healthy member.
	const sustainedFailureWindow = loadBalancePenaltyThreshold

	type flowDials struct {
		total   int
		deadOne int
		deadTwo int
		healthy int
	}
	records := make([]flowDials, 0, flows)
	for flow := 0; flow < flows; flow++ {
		before := topology.dialCounts()
		conn, err := topology.outer.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.NoError(t, err, "flow %d must still be carried by the outer list: err=%v", flow, err)
		require.NotNil(t, conn)
		require.NoError(t, conn.Close())
		after := topology.dialCounts()
		records = append(records, flowDials{
			deadOne: after.deadOne - before.deadOne,
			deadTwo: after.deadTwo - before.deadTwo,
			healthy: after.healthy - before.healthy,
		})
		records[flow].total = records[flow].deadOne + records[flow].deadTwo + records[flow].healthy
		t.Logf("flow %d: %d dials (dead-a=%d dead-b=%d healthy=%d; healthy total=%d)",
			flow, records[flow].total, records[flow].deadOne, records[flow].deadTwo,
			records[flow].healthy, after.healthy)
	}

	// The table, stated as the contract: the inner chain is paid only until its own ledger says it
	// has nothing left, and from that flow on the outer group starts on the healthy member.
	for flow, record := range records {
		wantTotal := 1
		wantDeadOne, wantDeadTwo := 0, 0
		if flow < sustainedFailureWindow {
			wantTotal, wantDeadOne, wantDeadTwo = 3, 1, 1
		}
		require.Equal(t, wantTotal, record.total,
			"flow %d dialled dead-a=%d dead-b=%d healthy=%d; after the inner window the outer group must not re-enter the exhausted nested list",
			flow, record.deadOne, record.deadTwo, record.healthy)
		require.Equal(t, wantDeadOne, record.deadOne, "flow %d: inner primary", flow)
		require.Equal(t, wantDeadTwo, record.deadTwo, "flow %d: inner alternate", flow)
		require.Equal(t, 1, record.healthy, "flow %d: exactly one outer member carried the flow", flow)
	}

	counts := topology.dialCounts()
	require.Equal(t, sustainedFailureWindow, counts.deadOne,
		"the inner primary is dialled only while it is inside its own failure window")
	require.Equal(t, sustainedFailureWindow, counts.deadTwo,
		"and the inner alternate the same")
	require.Equal(t, flows, counts.healthy, "every flow is carried by the healthy outer member")
	require.Equal(t, 2*sustainedFailureWindow+flows, counts.total(),
		"3 dials for each window flow, 1 for each flow after it: %d, not %d",
		2*sustainedFailureWindow+flows, 3*flows)

	require.Equal(t, loadBalancePenaltyThreshold, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"each inner primary attempt is recorded once against the member that made it")
	require.Equal(t, loadBalancePenaltyThreshold, penaltyCountOf(topology.inner, "proxy-dead-b"),
		"each inner alternate attempt is recorded once against the member that made it")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"),
		"the outer group must not double-count the nested group's member failures on the wrapper")
	require.Equal(t, 0, penaltyCountOf(topology.outer, "proxy-healthy"))

	require.Equal(t, uint64(2*sustainedFailureWindow+(flows-sustainedFailureWindow)), topology.outer.CommittedSelections(),
		"the outer group commits a primary and a replacement inside the window, and only a primary after it")
	require.Equal(t, uint64(2*sustainedFailureWindow), topology.inner.CommittedSelections())
}

// dialCounts snapshots the three stubs' dial counters together, so a per-flow delta is read
// without three separate lock acquisitions racing a concurrent dial (there is none, but the
// intent is a consistent snapshot).
type nestedDialCounts struct {
	deadOne int
	deadTwo int
	healthy int
}

func (c nestedDialCounts) total() int { return c.deadOne + c.deadTwo + c.healthy }

func (topology doubleDeadNestedTopology) dialCounts() nestedDialCounts {
	return nestedDialCounts{
		deadOne: topology.deadOne.dialCount(),
		deadTwo: topology.deadTwo.dialCount(),
		healthy: topology.healthy.dialCount(),
	}
}

// --- the structured fact: publication, lifecycle and the protective controls -----------------

// driveInnerFlows sends complete flows straight at the inner group. It is how the fixed topology
// reaches this group's own sustained-failure window without depending on the outer group's
// selection: every flow pays the inner primary and the inner alternate, and both refuse.
func driveInnerFlows(t *testing.T, inner *LoadBalance, flows int) {
	t.Helper()
	for flow := 0; flow < flows; flow++ {
		conn, err := inner.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.Error(t, err, "flow %d: both inner members refuse their own first hop", flow)
		require.Nil(t, conn)
	}
}

// TestNestedGroupUnavailableFactTracksTheInnerLedger pins when the fact appears and when it stops
// holding, in the same fixed topology as the reproduction.
//
// The fact must be derived from the ledger the inner group already keeps - below the demotion
// threshold it must NOT claim the group is unavailable, at the threshold it must, and one success
// must clear it. A fact that appeared earlier would be built from weaker evidence than the
// member-level demotion it is supposed to mirror; a fact that survived a success would be a
// blacklist.
func TestNestedGroupUnavailableFactTracksTheInnerLedger(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)

	driveInnerFlows(t, topology.inner, loadBalancePenaltyThreshold-1)
	_, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
	require.False(t, unavailable,
		"two failures per member are below the demotion threshold; the inner group still has a member its own filter prefers")

	driveInnerFlows(t, topology.inner, 1)
	fact, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable,
		"every inner member is at the demotion threshold, so the group has no member it would prefer any more")
	require.Equal(t, 2, fact.Members, "both members can carry TCP and both are in the failure window")
	require.Equal(t, loadBalancePenaltyThreshold, fact.Failures,
		"the weakest live record in the set is reported, never a stronger claim than the ledger can defend")
	require.False(t, fact.Until.IsZero(), "the fact must name the instant at which it may lapse")
	require.True(t, fact.Until.After(time.Now()),
		"the earliest record expiry is in the future while the records are live")

	// A successful dial is the ledger's own recovery, so the fact must stop holding on the spot.
	topology.deadOne.setDialError(nil)
	conn, err := topology.inner.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.NoError(t, err, "the member that recovered must carry the flow")
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())
	require.Equal(t, 0, penaltyCountOf(topology.inner, "proxy-dead-a"),
		"a successful dial clears that member's record")
	_, unavailable = topology.inner.GroupUnavailable(N.NetworkTCP)
	require.False(t, unavailable,
		"one recovered member is enough for the group to have a preference again")

	selected := topology.outer.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
	require.NotNil(t, selected)
	require.Equal(t, "inner", selected.Tag(),
		"a parent preview must see the recovered group as its primary again")
}

// TestNestedGroupUnavailableFactExpiresWithThePenaltyWindow pins the second recovery condition: the
// fact is a window, not a lockout. Moving the group's clock past the penalty TTL must withdraw it,
// and doing so must not destroy the records - expiry is evaluated lazily wherever the count is read,
// which is the same rule the demotion itself follows.
func TestNestedGroupUnavailableFactExpiresWithThePenaltyWindow(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)
	driveInnerFlows(t, topology.inner, loadBalancePenaltyThreshold)
	_, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable)

	realNow := topology.inner.now
	topology.inner.now = func() time.Time { return time.Now().Add(loadBalancePenaltyTTL + time.Second) }
	t.Cleanup(func() { topology.inner.now = realNow })

	_, unavailable = topology.inner.GroupUnavailable(N.NetworkTCP)
	require.False(t, unavailable,
		"the records behind the fact expired, so the group is available to its parent again")
	selected := topology.outer.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
	require.NotNil(t, selected)
	require.Equal(t, "inner", selected.Tag(), "the parent returns to the group by itself, without any sweeper")

	topology.inner.now = realNow
	_, unavailable = topology.inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable,
		"the window is evaluated lazily: expiry ignores the records, it does not delete them")
}

// TestGroupUnavailableFactNeverFormsFromTargetRefusals is the target-side control at the FACT
// level. Both inner members are DIRECT, so their ECONNREFUSED is the destination answering:
// RetryThisFlow allows the retry, but PenalizeMemberGlobally refuses to blame the member and
// DialsDestination is the structural veto. With no member record there is no fact, and the parent
// must keep choosing the nested list - a target that happened to be closed must not take a whole
// group out of the primary rotation.
func TestGroupUnavailableFactNeverFormsFromTargetRefusals(t *testing.T) {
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

	for flow := 0; flow < loadBalancePenaltyThreshold; flow++ {
		conn, err := outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.NoError(t, err, "flow %d: a destination that refuses is retried, never blamed", flow)
		require.NotNil(t, conn)
		require.NoError(t, conn.Close())
	}

	_, unavailable := inner.GroupUnavailable(N.NetworkTCP)
	require.False(t, unavailable,
		"a direct leaf dials the destination, so its refusal is not a member record and cannot form the group fact")
	require.Equal(t, 0, penaltyCountOf(inner, "direct-target-a"))
	require.Equal(t, 0, penaltyCountOf(inner, "direct-target-b"))
	selected := outer.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
	require.NotNil(t, selected)
	require.Equal(t, "inner", selected.Tag(),
		"the outer group keeps choosing the nested list first: nothing demoted it")
}

// TestGroupUnavailableFactDoesNotStarveTheLastCandidate pins the fail-open rule at its smallest
// shape: the unavailable group is the ONLY member. The fact may express a preference, but it must
// never turn into "no outbound supports this network" - the flow must still be attempted, and the
// nested group must still be dialled so it can earn the success that clears its ledger.
func TestGroupUnavailableFactDoesNotStarveTheLastCandidate(t *testing.T) {
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(deadOne, deadTwo)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner"},
	})

	driveInnerFlows(t, inner, loadBalancePenaltyThreshold)
	_, unavailable := inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable)

	conn, err := outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.Error(t, err, "the only candidate is dead, so the flow fails")
	require.Nil(t, conn)
	require.Equal(t, loadBalancePenaltyThreshold+1, deadOne.dialCount(),
		"the fact is not an exclusion: the only member is still dialled")
	require.Equal(t, loadBalancePenaltyThreshold+1, deadTwo.dialCount())
}

// TestGroupUnavailableFactYieldsToTheOuterLedger is the stacked-filter control. The nested group is
// unavailable, and the parent's only other member is at the parent's own demotion threshold. Each
// filter finds an alternative inside its own frame; together they leave nobody. The parent must
// still name a member and dial: the unavailability fact yields first, because it is the preference,
// while the pre-existing ledger keeps its own fail-open rule for the retry.
func TestGroupUnavailableFactYieldsToTheOuterLedger(t *testing.T) {
	harness := newFailoverHarness(t)
	deadOne := &stubOutbound{tag: "proxy-dead-a", typeName: C.TypeVLESS}
	deadTwo := &stubOutbound{tag: "proxy-dead-b", typeName: C.TypeVLESS}
	demoted := &stubOutbound{tag: "proxy-demoted", typeName: C.TypeVLESS}
	deadOne.setDialError(syscall.ECONNREFUSED)
	deadTwo.setDialError(syscall.ECONNREFUSED)
	harness.add(deadOne, deadTwo, demoted)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"proxy-dead-a", "proxy-dead-b"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "proxy-demoted"},
	})

	driveInnerFlows(t, inner, loadBalancePenaltyThreshold)
	_, unavailable := inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable)
	// The demotion is written directly because no dial can fail a member of the OUTER list while
	// the inner group is chosen first on every flow; this is the same test-only ledger setup the
	// TTL tests use, and the selection path reads it exactly as it would read a dial-earned one.
	for count := 1; count <= loadBalancePenaltyThreshold; count++ {
		require.Equal(t, count, outer.recordPenalty(demoted))
	}
	before := failoverDialTotal(deadOne, deadTwo, demoted)

	selected := outer.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
	require.NotNil(t, selected,
		"with the nested group unavailable and the other member demoted, the combination must still name a member")
	conn, err := outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
	require.NoError(t, err, "the outer ledger's own alternate must carry the flow")
	require.NotNil(t, conn)
	require.NoError(t, conn.Close())
	require.Equal(t, before+3, failoverDialTotal(deadOne, deadTwo, demoted),
		"the nested primary and alternate plus exactly one outer alternate: the flow did not scan the list")
	require.Equal(t, 1, demoted.dialCount(), "the demoted member is still an alternate")
}

// TestUnoptedOuterGroupKeepsItsChoice is the opt-in control on the CONSUMER side. The fact is part
// of the failover behaviour, so a parent group whose configuration never asked for failover keeps
// its pre-capability selection: the nested group's ledger must not silently rewrite an existing
// configuration's first choice.
func TestUnoptedOuterGroupKeepsItsChoice(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)
	driveInnerFlows(t, topology.inner, loadBalancePenaltyThreshold)
	_, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable)

	plain := topology.harness.group(t, "outer-plain", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Outbounds: []string{"inner", "proxy-healthy"},
	})
	selected := plain.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
	require.NotNil(t, selected)
	require.Equal(t, "inner", selected.Tag(),
		"a group that did not opt into failover must not be moved by another group's ledger")
}

// TestSelectorKeepsItsManualChoice is the Selector control: a selector's decision is the
// configuration's, not a measurement and not a ledger. The fact must not change which member it
// names, and a dial through it must go to that member.
func TestSelectorKeepsItsManualChoice(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)
	driveInnerFlows(t, topology.inner, loadBalancePenaltyThreshold)
	_, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable)

	selector := selectorOver(t, topology.harness, "outer-selector", "inner", "proxy-healthy")
	selected := selector.Selected(N.NetworkTCP)
	require.NotNil(t, selected)
	require.Equal(t, "inner", selected.Tag(), "a selector names the configured member regardless of any ledger")

	beforeDead := topology.deadOne.dialCount()
	beforeHealthy := topology.healthy.dialCount()
	conn, err := selector.DialContext(failoverContext(t), N.NetworkTCP, failoverDestination())
	require.ErrorIs(t, err, syscall.ECONNREFUSED, "the manual choice's member is dead, and the selector does not retry")
	require.Nil(t, conn)
	require.Equal(t, beforeDead+1, topology.deadOne.dialCount(), "the selector dialled the member it named")
	require.Equal(t, beforeHealthy, topology.healthy.dialCount(), "it did not move the flow to its other member")
}

// TestURLTestSelectionIsNotMovedByTheFact is the URLTest control: URLTest chooses by measurement,
// and the fact only means "this group's own members are all in its failure window". It must not
// crash, must not skip a healthy member, and must not prefer a group merely because another group
// is unavailable - the measurement stays the whole decision.
func TestURLTestSelectionIsNotMovedByTheFact(t *testing.T) {
	topology := newDoubleDeadNestedTopology(t)
	driveInnerFlows(t, topology.inner, loadBalancePenaltyThreshold)
	_, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
	require.True(t, unavailable)

	group, storage := newGroupFixture(t, "https://a.example/generate_204", topology.inner, topology.healthy)
	measuredAt := time.Now()
	// URLTest keys its evidence by the LEAF a member resolves to, which is the round-robin leaf of
	// the nested group - the fact does not change that resolution.
	storage.StoreURLTestHistoryFor("proxy-dead-a", group.scope, &adapter.URLTestHistory{Time: measuredAt, Delay: 900})
	storage.StoreURLTestHistoryFor("proxy-healthy", group.scope, &adapter.URLTestHistory{Time: measuredAt, Delay: 5})

	selected, measured := group.Select(N.NetworkTCP)
	require.True(t, measured)
	require.NotNil(t, selected)
	require.Equal(t, "proxy-healthy", selected.Tag(), "the healthiest measured member still wins")

	storage.StoreURLTestHistoryFor("proxy-dead-a", group.scope, &adapter.URLTestHistory{Time: measuredAt, Delay: 1})
	selected, measured = group.Select(N.NetworkTCP)
	require.True(t, measured)
	require.NotNil(t, selected)
	require.Equal(t, "inner", selected.Tag(),
		"URLTest's decision is its measurement: another group's ledger must not veto a member it measured as best")
}
