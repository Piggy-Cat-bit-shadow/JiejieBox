package group

// Live-dial penalty attribution through nested groups (NEW-DS-01).
//
// DialWithFailover selects a MEMBER of this group, but dialMember resolves a group member down to
// the leaf that actually dials. The failure belongs to that leaf: a direct leaf's refusal is the
// DESTINATION answering, and blaming the outer group for it demotes the group for every
// destination after three flows. A nested group that opted into failover owns both its retry and
// its failure ledger, so the outer group must not attribute that result to the member either.
//
// These tests drive the public capability - DialWithFailover - because the defect is in which
// outbound reaches the classifier at a real failure site, not in the classifier table itself.

import (
	"syscall"
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing-box/option"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// nestedPenaltyTopology builds outer -> inner -> leaf, with one healthy alternate on the outer
// list so a demotion is observable as the outer's next primary choice.
type nestedPenaltyTopology struct {
	outer *LoadBalance
	inner *LoadBalance
	leaf  *stubOutbound
}

func newNestedPenaltyTopology(t *testing.T, innerFailover bool, leafType string, leafErr error) nestedPenaltyTopology {
	t.Helper()
	harness := newFailoverHarness(t)
	leaf := &stubOutbound{tag: "leaf", typeName: leafType}
	alternate := &stubOutbound{tag: "alternate"}
	leaf.setDialError(leafErr)
	harness.add(leaf, alternate)
	inner := harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  innerFailover,
		Outbounds: []string{"leaf"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner", "alternate"},
	})
	return nestedPenaltyTopology{outer: outer, inner: inner, leaf: leaf}
}

// driveNestedFlows runs `flows` complete flows. Every flow is expected to be carried by the
// outer's alternate, so each one commits exactly two selections (primary + retry): after three
// flows the outer's cursor is 6, and a preview therefore lands on the first candidate.
func driveNestedFlows(t *testing.T, outer *LoadBalance, flows int) {
	t.Helper()
	ctx := failoverContext(t)
	for i := 0; i < flows; i++ {
		conn, err := outer.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.NoError(t, err, "flow %d: the alternate must carry it", i)
		require.NotNil(t, conn)
		require.NoError(t, conn.Close())
	}
}

// TestNestedDestinationDialFailureDoesNotPenaliseTheOuterMember is the NEW-DS-01 reproduction.
//
// The leaf is DIRECT: its dial IS the destination dial, so ECONNREFUSED is the target answering.
// The outer member (the inner group) must not collect a penalty for it. Before the fix the
// classifier was asked about the group wrapper, whose Type() is "loadbalance", so the refusal was
// read as the member's own endpoint refusing and three flows demoted inner for every destination.
func TestNestedDestinationDialFailureDoesNotPenaliseTheOuterMember(t *testing.T) {
	for _, testCase := range []struct {
		name          string
		innerFailover bool
	}{
		{name: "plain nested group", innerFailover: false},
		{name: "failover nested group", innerFailover: true},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			topology := newNestedPenaltyTopology(t, testCase.innerFailover, C.TypeDirect, syscall.ECONNREFUSED)
			driveNestedFlows(t, topology.outer, 3)

			require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"),
				"the refusal came from the destination the direct leaf dialled; the outer member must not be demoted for every destination")
			require.Equal(t, 0, penaltyCountOf(topology.inner, "leaf"),
				"a direct leaf dials the destination, so this is not a failing member endpoint")

			// The demotion would have taken inner out of the primary rotation, so the next
			// preview names it while the ledger is empty.
			for _, destination := range []string{"example.com", "example.org"} {
				selected := topology.outer.SelectForFlow(failoverMetadata(destination), N.NetworkTCP, false)
				require.NotNil(t, selected)
				require.Equal(t, "inner", selected.Tag(),
					"after three target-side refusals the outer group must still consider inner its primary for %s", destination)
			}
		})
	}
}

// TestNestedNodeSideFailureStillPenalisesTheMember is the negative control: a PROXY leaf's
// refusal is its own endpoint refusing, which is still genuine member-level evidence.
//
// For a plain nested group the outer classifier reads the resolved leaf and records on the
// rotation member it owns (inner), so the demotion still happens - exactly the behaviour that
// existed before the fix. For a failover-capable inner group the inner ledger owns that verdict;
// the outer must not count the same failure a second time.
func TestNestedNodeSideFailureStillPenalisesTheMember(t *testing.T) {
	t.Run("plain nested group demotes the outer member", func(t *testing.T) {
		topology := newNestedPenaltyTopology(t, false, "vless", syscall.ECONNREFUSED)
		driveNestedFlows(t, topology.outer, 3)

		require.Equal(t, loadBalancePenaltyThreshold, penaltyCountOf(topology.outer, "inner"),
			"the proxy leaf's own listener refused, so the outer member is genuinely failing")
		selected := topology.outer.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
		require.NotNil(t, selected)
		require.Equal(t, "alternate", selected.Tag(),
			"at the threshold the failing member leaves the primary rotation")
	})

	t.Run("failover nested group keeps its own verdict", func(t *testing.T) {
		topology := newNestedPenaltyTopology(t, true, "vless", syscall.ECONNREFUSED)
		driveNestedFlows(t, topology.outer, 3)

		require.Equal(t, loadBalancePenaltyThreshold, penaltyCountOf(topology.inner, "leaf"),
			"the nested group owns the failure of the leaf it dialled")
		require.Equal(t, 0, penaltyCountOf(topology.outer, "inner"),
			"the outer group must not count the same failure a second time")
		// The outer choice still moves, but for the reason the outer ledger cannot express: after
		// three flows the nested list has no member its own filter would prefer, and the nested
		// group PUBLISHES that fact (adapter.GroupUnavailability) instead of the outer group
		// inventing a penalty against a wrapper that never dialled. The penalty assertion above is
		// the part this control exists for, and it is unchanged: a real node-side failure is still
		// recorded, exactly once, by the group that owns the dial.
		fact, unavailable := topology.inner.GroupUnavailable(N.NetworkTCP)
		require.True(t, unavailable,
			"the nested group reports that every member is in its failure window")
		require.Equal(t, loadBalancePenaltyThreshold, fact.Failures,
			"the fact carries the ledger's own count; it is not a second, invented one")
		selected := topology.outer.SelectForFlow(failoverMetadata("example.com"), N.NetworkTCP, false)
		require.NotNil(t, selected)
		require.Equal(t, "alternate", selected.Tag(),
			"the outer group starts on its other member because of the published fact, not because of a penalty")
	})
}

// TestSingleMemberOuterGroupDoesNotPenaliseADestinationDial is the boundary case: a group with
// one member cannot demote it (there is no alternative), but the classifier must not become
// cardinality-dependent and start recording target-side failures into the ledger. A penalty that
// is inert today becomes live the moment the member list changes, so it must not be written.
func TestSingleMemberOuterGroupDoesNotPenaliseADestinationDial(t *testing.T) {
	harness := newFailoverHarness(t)
	leaf := &stubOutbound{tag: "leaf", typeName: C.TypeDirect}
	leaf.setDialError(syscall.ECONNREFUSED)
	harness.add(leaf)
	harness.group(t, "inner", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Outbounds: []string{"leaf"},
	})
	outer := harness.group(t, "outer", nil, option.LoadBalanceOutboundOptions{
		Strategy:  "round_robin",
		Failover:  true,
		Outbounds: []string{"inner"},
	})

	ctx := failoverContext(t)
	for i := 0; i < loadBalancePenaltyThreshold; i++ {
		conn, err := outer.DialWithFailover(ctx, failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())
		require.Error(t, err, "a single-member chain has nowhere else to go")
		require.Nil(t, conn)
	}

	require.Equal(t, 0, penaltyCountOf(outer, "inner"),
		"a target-side refusal is not member evidence even when the member has no replacement")
}
