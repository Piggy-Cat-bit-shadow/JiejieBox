package group

// R2-53 Codex-fix regression: a real URLTest with only one per-network committed slot must not
// report the other network's preview/fallback Selected answer as a committed control decision.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/physicalpath"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func r253URLTestStatus(world *chainAssocWorld, root adapter.Outbound, network string) physicalpath.PathStatus {
	resolver := physicalpath.NewResolver(world.manager.Outbound, physicalpath.Snapshot{})
	return physicalpath.NewStatusView().SnapshotStatus(
		resolver,
		physicalpath.TagOrOutbound{Outbound: root},
		physicalpath.Options{Network: network},
	)
}

func TestR253URLTestControlDecisionSeparatesPreviewFromCommitted(t *testing.T) {
	world := newChainAssocWorld(t)
	tcpMember := newEdgeLeaf("tcp-member", N.NetworkTCP)
	udpMember := newEdgeLeaf("udp-member", N.NetworkUDP)
	world.manager.add(tcpMember)
	world.manager.add(udpMember)
	urlTest := world.urlTest("ut", "tcp-member", "udp-member")
	group := urlTest.currentGroup()
	require.NotNil(t, group)

	// Only the UDP slot is committed. Selected("tcp") still answers, but with a preview/fallback
	// (the first TCP-capable member), not with a committed member.
	group.selected.Store(&selectedState{udp: udpMember})
	require.Equal(t, []string{"udp-member"}, urlTest.References())
	require.Same(t, tcpMember, urlTest.Selected(N.NetworkTCP),
		"the URLTest preview for an uncommitted TCP slot must still answer the first capable member")
	require.Same(t, udpMember, urlTest.Selected(N.NetworkUDP))

	tcpStatus := r253URLTestStatus(world, urlTest, N.NetworkTCP)
	require.Len(t, tcpStatus.Hops, 1)
	require.Equal(t, "tcp-member", tcpStatus.Hops[0].Tag,
		"the walk still reports the preview hop the status actually took")
	require.Len(t, tcpStatus.Controls, 1)
	require.Equal(t, "ut", tcpStatus.Controls[0].Tag)
	require.False(t, tcpStatus.Controls[0].Committed,
		"an uncommitted TCP preview must not be reported as a committed selection")
	require.Empty(t, tcpStatus.Controls[0].Decision)
	require.NotEmpty(t, tcpStatus.Controls[0].Reason)

	udpStatus := r253URLTestStatus(world, urlTest, N.NetworkUDP)
	require.Len(t, udpStatus.Hops, 1)
	require.Equal(t, "udp-member", udpStatus.Hops[0].Tag)
	require.Len(t, udpStatus.Controls, 1)
	require.True(t, udpStatus.Controls[0].Committed)
	require.Equal(t, "udp-member", udpStatus.Controls[0].Decision)

	// The inverse partial state: only TCP committed, UDP preview uncommitted.
	group.selected.Store(&selectedState{tcp: tcpMember})
	udpPreviewStatus := r253URLTestStatus(world, urlTest, N.NetworkUDP)
	require.Len(t, udpPreviewStatus.Hops, 1)
	require.Equal(t, "udp-member", udpPreviewStatus.Hops[0].Tag)
	require.False(t, udpPreviewStatus.Controls[0].Committed,
		"an uncommitted UDP preview must not be reported as a committed selection")
	require.Empty(t, udpPreviewStatus.Controls[0].Decision)
	tcpCommittedStatus := r253URLTestStatus(world, urlTest, N.NetworkTCP)
	require.True(t, tcpCommittedStatus.Controls[0].Committed)
	require.Equal(t, "tcp-member", tcpCommittedStatus.Controls[0].Decision)

	// Both per-network slots committed to different members: each walk reports its own
	// committed decision, not a per-flow refusal.
	group.selected.Store(&selectedState{tcp: tcpMember, udp: udpMember})
	tcpBoth := r253URLTestStatus(world, urlTest, N.NetworkTCP)
	require.True(t, tcpBoth.Controls[0].Committed)
	require.Equal(t, "tcp-member", tcpBoth.Controls[0].Decision)
	udpBoth := r253URLTestStatus(world, urlTest, N.NetworkUDP)
	require.True(t, udpBoth.Controls[0].Committed)
	require.Equal(t, "udp-member", udpBoth.Controls[0].Decision)
}
