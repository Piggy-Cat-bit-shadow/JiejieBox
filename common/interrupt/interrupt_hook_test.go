package interrupt

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestInterruptHookRunsOnlyWhenTheGroupClosesTheConnection(t *testing.T) {
	group := NewGroup()

	ordinary := &trackedConn{}
	dial, stale := group.BeginDial(context.Background(), group.Revision())
	require.False(t, stale)
	var ordinaryHooks atomic.Int32
	dial.SetInterruptHook(func() { ordinaryHooks.Add(1) })
	connected, err := dial.CompleteConn(ordinary, true)
	require.NoError(t, err)
	require.NoError(t, connected.Close(), "an ordinary owner Close is not a group interrupt")
	require.True(t, ordinary.closed.Load())
	require.Zero(t, ordinaryHooks.Load(), "normal Close must not mark the association interrupted")

	external := &trackedConn{}
	dial, stale = group.BeginDial(context.Background(), group.Revision())
	require.False(t, stale)
	var externalHooks atomic.Int32
	dial.SetInterruptHook(func() { externalHooks.Add(1) })
	_, err = dial.CompleteConn(external, true)
	require.NoError(t, err)
	group.InterruptSelection(false)
	require.False(t, external.closed.Load(), "the external connection is spared by interrupt_exist_connections=false")
	require.Zero(t, externalHooks.Load(), "a spared connection was not interrupted")

	interrupted := &trackedConn{}
	dial, stale = group.BeginDial(context.Background(), group.Revision())
	require.False(t, stale)
	var hookRanBeforeClose atomic.Bool
	hookRan := false
	dial.SetInterruptHook(func() {
		hookRan = true
		hookRanBeforeClose.Store(!interrupted.closed.Load())
	})
	_, err = dial.CompleteConn(interrupted, true)
	require.NoError(t, err)
	group.InterruptSelection(true)
	require.True(t, hookRan, "the group interrupt must invoke the established-connection hook")
	require.True(t, hookRanBeforeClose.Load(), "the hook must run before the socket Close unblocks the interrupted setup")
	require.True(t, interrupted.closed.Load())
}
