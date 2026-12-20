package adapter

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/log"
	"github.com/stretchr/testify/require"
)

// TestLifecycleGroupCloseReleasesLockBeforeReverseDrain pins the close contract needed by a cleanup
// that retires another member of the same group: Close owns a snapshot outside the membership lock,
// a re-entrant Remove is a no-op rather than a deadlock, the later-started member drains first, and
// a concurrent Close waits for that exact drain and returns its result.
func TestLifecycleGroupCloseReleasesLockBeforeReverseDrain(t *testing.T) {
	logger := log.NewNOPFactory().NewLogger("reentrant-close")
	parent := NewScope(context.Background(), logger)
	t.Cleanup(func() { _ = parent.Close() })
	group := NewLifecycleGroup(parent)

	var (
		orderAccess sync.Mutex
		order       []string
		firstClean  int
		secondClean int
	)
	first := &shapedLifecycle{name: "first"}
	first.body = func(c *shapedLifecycle, stage StartStage, scope *Scope) error {
		scope.Add(func() error {
			orderAccess.Lock()
			order = append(order, "first")
			firstClean++
			orderAccess.Unlock()
			return nil
		})
		return nil
	}
	second := &shapedLifecycle{name: "second"}
	entered := make(chan struct{})
	release := make(chan struct{})
	reentrantRemove := make(chan error, 1)
	second.body = func(c *shapedLifecycle, stage StartStage, scope *Scope) error {
		scope.Add(func() error {
			orderAccess.Lock()
			order = append(order, "second-enter")
			orderAccess.Unlock()
			// This is the deadlock shape at the group layer: a cleanup retires a sibling in the
			// same group while Close is still draining.
			reentrantRemove <- group.Remove(first)
			close(entered)
			<-release
			orderAccess.Lock()
			order = append(order, "second-leave")
			secondClean++
			orderAccess.Unlock()
			return nil
		})
		return nil
	}
	require.NoError(t, group.Start(first.name, first, StartStateStart))
	require.NoError(t, group.Start(second.name, second, StartStateStart))

	firstClose := make(chan error, 1)
	go func() { firstClose <- group.Close() }()
	<-entered
	require.NoError(t, <-reentrantRemove)
	secondClose := make(chan error, 1)
	go func() { secondClose <- group.Close() }()
	select {
	case <-secondClose:
		t.Fatal("a concurrent Close returned before the first Close finished draining")
	case <-time.After(20 * time.Millisecond):
	}
	orderAccess.Lock()
	require.Equal(t, []string{"second-enter"}, order, "the earlier member must wait for the later one")
	orderAccess.Unlock()
	close(release)
	require.NoError(t, <-firstClose)
	require.NoError(t, <-secondClose)
	orderAccess.Lock()
	require.Equal(t, []string{"second-enter", "second-leave", "first"}, order,
		"members must drain in reverse start order")
	require.Equal(t, 1, firstClean)
	require.Equal(t, 1, secondClean)
	orderAccess.Unlock()

	require.NoError(t, group.Close(), "a repeated Close returns the completed drain result")
	orderAccess.Lock()
	require.Equal(t, 1, firstClean)
	require.Equal(t, 1, secondClean)
	orderAccess.Unlock()
}
