package physicalpath

// R2-53 regression probes for the status snapshot under concurrent cross-group
// switch and same-tag replacement: ControlNode.Decision must describe the path
// returned in the SAME PathStatus, never a later group state.

import (
	"sync"
	"sync/atomic"
	"testing"

	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestR253SnapshotStatusConsistentUnderConcurrentSwitch(t *testing.T) {
	fixture := newR253Fixture()
	resolver := fixture.registry.resolver()
	view := NewStatusView()

	stop := make(chan struct{})
	go func() {
		for index := 0; ; index++ {
			select {
			case <-stop:
				return
			default:
			}
			if index%2 == 0 {
				fixture.outer.switchTo(fixture.groupB)
			} else {
				fixture.outer.switchTo(fixture.groupA)
			}
		}
	}()

	var group sync.WaitGroup
	var checks, mismatches atomic.Int64
	for worker := 0; worker < 4; worker++ {
		group.Add(1)
		go func() {
			defer group.Done()
			for iteration := 0; iteration < 1000; iteration++ {
				status := view.SnapshotStatus(resolver, TagOrOutbound{Outbound: fixture.outer}, Options{Network: N.NetworkTCP})
				checks.Add(1)
				if len(status.Hops) != 2 || len(status.ControlPath) != 2 || len(status.Controls) != 2 {
					mismatches.Add(1)
					t.Errorf("incomplete status: hops=%v control=%v controls=%v unknowns=%v", status.Hops, status.ControlPath, status.Controls, status.Unknowns)
					continue
				}
				var want string
				switch status.Hops[1].Tag {
				case "exitA":
					want = "groupA"
				case "exitB":
					want = "groupB"
				default:
					mismatches.Add(1)
					t.Errorf("unexpected exit: %+v", status.Hops)
					continue
				}
				if status.ControlPath[1] != want {
					mismatches.Add(1)
					t.Errorf("hops %v with control path %v", status.Hops, status.ControlPath)
				}
				if status.Controls[0].Decision != want {
					mismatches.Add(1)
					t.Errorf("hops ended at %s but outer decision is %q", status.Hops[1].Tag, status.Controls[0].Decision)
				}
				if status.Controls[1].Decision != status.Hops[1].Tag {
					mismatches.Add(1)
					t.Errorf("hops ended at %s but inner decision is %q", status.Hops[1].Tag, status.Controls[1].Decision)
				}
				if status.Hops[0].Position != 0 || status.Hops[1].Position != 1 {
					mismatches.Add(1)
					t.Errorf("stale positions: %+v", status.Hops)
				}
			}
		}()
	}
	group.Wait()
	close(stop)
	require.Greater(t, checks.Load(), int64(0))
	require.Zero(t, mismatches.Load(), "the same PathStatus disagreed with its own Control decisions")
}

func TestR253SameTagReplacementStatusUsesWalkedGroup(t *testing.T) {
	oldLeaf := tcpLeaf("m")
	newLeaf := tcpLeaf("n")
	oldGroup := newR253SwitchGroup("sel", []string{"m", "n"}, oldLeaf)
	newGroup := newR253SwitchGroup("sel", []string{"m", "n"}, newLeaf)
	// newRegistry is keyed by tag: the live registry now answers "sel" with newGroup.
	registry := newRegistry(oldGroup, newGroup, oldLeaf, newLeaf)
	resolver := registry.resolver()

	built, err := Build(resolver, TagOrOutbound{Outbound: oldGroup}, Options{Network: N.NetworkTCP})
	require.NoError(t, err)
	require.Equal(t, []string{"m"}, hopTags(built))
	status := NewStatusView().SnapshotStatus(resolver, TagOrOutbound{Outbound: oldGroup}, Options{Network: N.NetworkTCP})
	require.Equal(t, "m", status.Exit)
	require.Len(t, status.Controls, 1)
	require.Equal(t, "sel", status.Controls[0].Tag)
	require.True(t, status.Controls[0].Committed)
	require.Equal(t, "m", status.Controls[0].Decision,
		"the control node must describe the group object the walk entered, not the same-tag replacement in the registry")
}
