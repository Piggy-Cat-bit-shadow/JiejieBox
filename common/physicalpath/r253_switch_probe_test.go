package physicalpath

// R2-53 independent probes: a concurrent cross-group switch must not produce a
// mixed physical/control path; selections are asked once per walk, positions
// are recomputed for the path actually reported, and the References/Leaves
// "current" view agrees with Build after each switch.

import (
	"slices"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type r253SwitchGroup struct {
	testGroup
	mu      sync.RWMutex
	current adapter.Outbound
}

func newR253SwitchGroup(tag string, members []string, initial adapter.Outbound) *r253SwitchGroup {
	return &r253SwitchGroup{
		testGroup: testGroup{
			tag:       tag,
			groupType: "selector",
			members:   members,
			networks:  []string{N.NetworkTCP},
		},
		current: initial,
	}
}

func (g *r253SwitchGroup) Selected(string) adapter.Outbound {
	atomic.AddInt64(&g.selections, 1)
	g.mu.RLock()
	defer g.mu.RUnlock()
	return g.current
}

func (g *r253SwitchGroup) References() []string {
	g.mu.RLock()
	defer g.mu.RUnlock()
	if g.current == nil {
		return nil
	}
	return []string{g.current.Tag()}
}

func (g *r253SwitchGroup) switchTo(node adapter.Outbound) {
	g.mu.Lock()
	g.current = node
	g.mu.Unlock()
}

type r253Fixture struct {
	outer          *r253SwitchGroup
	groupA, groupB *r253SwitchGroup
	entryA, exitA  *testLeaf
	entryB, exitB  *testLeaf
	registry       *testRegistry
}

func newR253Fixture() *r253Fixture {
	entryA := tcpLeaf("entryA")
	exitA := tcpLeaf("exitA", "entryA")
	entryB := tcpLeaf("entryB")
	exitB := tcpLeaf("exitB", "entryB")
	groupA := newR253SwitchGroup("groupA", []string{"exitA"}, exitA)
	groupB := newR253SwitchGroup("groupB", []string{"exitB"}, exitB)
	outer := newR253SwitchGroup("outer", []string{"groupA", "groupB"}, groupA)
	return &r253Fixture{
		outer: outer, groupA: groupA, groupB: groupB,
		entryA: entryA, exitA: exitA, entryB: entryB, exitB: exitB,
		registry: newRegistry(entryA, exitA, entryB, exitB, groupA, groupB, outer),
	}
}

// While outer flips between groupA and groupB on another goroutine every Build
// must report one complete topology: no mixed Hops/ControlPath, contiguous
// positions, and the hop's attributing group matching the topology.
func TestR253ConcurrentCrossGroupSwitchKeepsWholePath(t *testing.T) {
	fixture := newR253Fixture()
	resolver := fixture.registry.resolver()

	stop := make(chan struct{})
	var switchCount atomic.Int64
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
			switchCount.Add(1)
		}
	}()

	var builders sync.WaitGroup
	var seenA, seenB atomic.Int64
	for worker := 0; worker < 4; worker++ {
		builders.Add(1)
		go func() {
			defer builders.Done()
			for iteration := 0; iteration < 1000; iteration++ {
				path, err := Build(resolver, TagOrOutbound{Outbound: fixture.outer}, Options{Network: N.NetworkTCP})
				if err != nil {
					t.Errorf("Build: %v", err)
					return
				}
				if len(path.Unknowns) != 0 {
					t.Errorf("unexpected unknowns: %+v", path.Unknowns)
					return
				}
				tags := hopTags(path)
				switch {
				case slices.Equal(tags, []string{"entryA", "exitA"}):
					seenA.Add(1)
					if !slices.Equal(path.ControlPath, []string{"outer", "groupA"}) {
						t.Errorf("A path with control %v", path.ControlPath)
					}
					if path.Hops[1].ControlOwner != "groupA" || path.Hops[0].ControlOwner != "exitA" {
						t.Errorf("A attribution: %+v", path.Hops)
					}
				case slices.Equal(tags, []string{"entryB", "exitB"}):
					seenB.Add(1)
					if !slices.Equal(path.ControlPath, []string{"outer", "groupB"}) {
						t.Errorf("B path with control %v", path.ControlPath)
					}
					if path.Hops[1].ControlOwner != "groupB" || path.Hops[0].ControlOwner != "exitB" {
						t.Errorf("B attribution: %+v", path.Hops)
					}
				default:
					t.Errorf("mixed or stale physical path %v (control %v)", tags, path.ControlPath)
					return
				}
				for position, hop := range path.Hops {
					if hop.Position != position {
						t.Errorf("stale position %d for hop at index %d: %+v", hop.Position, position, path.Hops)
						return
					}
				}
				exit, ok := path.Exit()
				if !ok || exit.Position != len(path.Hops)-1 {
					t.Errorf("exit %+v ok=%v with hops %v", exit, ok, tags)
					return
				}
			}
		}()
	}
	builders.Wait()
	close(stop)
	require.Greater(t, switchCount.Load(), int64(0))
	require.Greater(t, seenA.Load(), int64(0), "the switch never exposed topology A")
	require.Greater(t, seenB.Load(), int64(0), "the switch never exposed topology B")
}

// After a sequential switch, References(), Leaves().IsCurrent, and Build must
// all name the same complete route; the superseded route stays enumerated but
// not current and never keeps a stale exported position.
func TestR253SwitchRefsLeavesAndBuildAgree(t *testing.T) {
	fixture := newR253Fixture()
	resolver := fixture.registry.resolver()
	check := func(currentGroup, currentExit, oldExit string) {
		t.Helper()
		require.Equal(t, []string{currentGroup}, fixture.outer.References())
		leaves, err := resolver.Leaves(fixture.outer)
		require.NoError(t, err)
		var currentExits, oldExits []string
		for _, node := range leaves {
			if !node.Exit || !node.Resolved {
				continue
			}
			if node.IsCurrent {
				currentExits = append(currentExits, node.Tag)
			} else if node.Tag == oldExit {
				oldExits = append(oldExits, node.Tag)
			}
		}
		require.Equal(t, []string{currentExit}, currentExits)
		require.Equal(t, []string{oldExit}, oldExits,
			"the superseded route stays enumerated as not current")
		built, err := Build(resolver, TagOrOutbound{Outbound: fixture.outer}, Options{Network: N.NetworkTCP})
		require.NoError(t, err)
		exit, ok := built.Exit()
		require.True(t, ok)
		require.Equal(t, currentExit, exit.DeclaredTag)
		require.Equal(t, len(built.Hops)-1, exit.Position)
		for index, hop := range built.Hops {
			require.Equal(t, index, hop.Position)
		}
		require.Equal(t, []string{"outer", currentGroup}, built.ControlPath)
	}
	check("groupA", "exitA", "exitB")
	fixture.outer.switchTo(fixture.groupB)
	check("groupB", "exitB", "exitA")
	fixture.outer.switchTo(fixture.groupA)
	check("groupA", "exitA", "exitB")
}
