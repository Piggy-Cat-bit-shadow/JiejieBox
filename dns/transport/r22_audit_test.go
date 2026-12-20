package transport

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	"github.com/stretchr/testify/require"
)

// Round 22 audit: a dial that was in flight when the network reset replaced the pool state can
// still return a connection (a dialer may complete in the cancellation window or ignore its
// context). The pool rejects and closes it, but the dial-path attribution was recorded by
// trackingDial before that decision and was never removed. The rejected connection then stayed as
// a key in the NEW state's dialPaths map, retaining the socket and its step slice until the next
// reset or close.
func TestR22ResetDuringDialForgetsTheRejectedDialPath(t *testing.T) {
	var closed atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*pooledTestConn]{
		Mode:    ConnPoolOrdered,
		IsAlive: func(conn *pooledTestConn) bool { return conn != nil },
		Close: func(conn *pooledTestConn, _ error) {
			if conn != nil {
				closed.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })

	entered := make(chan struct{})
	release := make(chan struct{})
	dial := func(ctx context.Context) (*pooledTestConn, error) {
		adapter.DialPathFromContext(ctx).RecordStep("", "node-old", 1, true)
		close(entered)
		<-release
		return &pooledTestConn{identifier: 1}, nil
	}

	path := adapter.NewDialPath()
	path.BeginDial()
	ctx := adapter.WithDialPath(context.Background(), path)
	acquireDone := make(chan error, 1)
	go func() {
		_, _, err := pool.Acquire(ctx, dial)
		acquireDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("dial never started")
	}

	pool.Reset()
	close(release)
	select {
	case err := <-acquireDone:
		require.Error(t, err, "a connection dialled against the replaced state must be rejected")
	case <-time.After(5 * time.Second):
		t.Fatal("Acquire did not return after the dial was released")
	}
	require.GreaterOrEqual(t, closed.Load(), int32(1), "the rejected connection must be closed")

	pool.access.Lock()
	retained := len(pool.dialPaths)
	pool.access.Unlock()
	require.Zero(t, retained, "the rejected connection's dial path must not survive in the new state")

	// Positive control: a connection the pool actually accepts still gets its attribution.
	dialAccepted := func(ctx context.Context) (*pooledTestConn, error) {
		adapter.DialPathFromContext(ctx).RecordStep("", "node-new", 1, true)
		return &pooledTestConn{identifier: 2}, nil
	}
	acceptedPath := adapter.NewDialPath()
	acceptedPath.BeginDial()
	acceptedCtx := adapter.WithDialPath(context.Background(), acceptedPath)
	accepted, created, err := pool.Acquire(acceptedCtx, dialAccepted)
	require.NoError(t, err)
	require.True(t, created)
	pool.access.Lock()
	retained = len(pool.dialPaths)
	pool.access.Unlock()
	require.Equal(t, 1, retained)
	pool.Release(accepted, true)
}

type r22OwnedConn struct {
	closed atomic.Int32
}

func (c *r22OwnedConn) Close() error {
	c.closed.Add(1)
	return nil
}

// Round 22 audit: a dial function that returns a non-nil connection together with an error still
// hands pool ownership a live socket. Acquire/Ordered, AcquireShared and AcquireFresh all used to
// drop that connection without closing it. The pool never tracked it (trackingDial records only
// successful dials), so no later eviction/Reset/Close could ever release it.
func TestR22PoolClosesAConnectionReturnedAlongsideADialError(t *testing.T) {
	partialDial := func() (*r22OwnedConn, error) {
		return &r22OwnedConn{}, errors.New("dial failed after opening the socket")
	}
	newPool := func(t *testing.T) (*ConnPool[*r22OwnedConn], *atomic.Int32) {
		t.Helper()
		var closes atomic.Int32
		pool := NewConnPool(ConnPoolOptions[*r22OwnedConn]{
			Mode:    ConnPoolOrdered,
			IsAlive: func(conn *r22OwnedConn) bool { return conn != nil },
			Close: func(conn *r22OwnedConn, _ error) {
				if conn != nil {
					closes.Add(1)
				}
			},
		})
		t.Cleanup(func() { _ = pool.Close() })
		return pool, &closes
	}

	t.Run("ordered", func(t *testing.T) {
		pool, closes := newPool(t)
		conn, created, err := pool.Acquire(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			return partialDial()
		})
		require.Error(t, err)
		require.Nil(t, conn)
		require.False(t, created)
		require.EqualValues(t, 1, closes.Load(), "the partial connection must be closed exactly once")
	})

	t.Run("shared", func(t *testing.T) {
		var closes atomic.Int32
		pool := NewConnPool(ConnPoolOptions[*r22OwnedConn]{
			Mode:    ConnPoolSingle,
			IsAlive: func(conn *r22OwnedConn) bool { return conn != nil },
			Close: func(conn *r22OwnedConn, _ error) {
				if conn != nil {
					closes.Add(1)
				}
			},
		})
		t.Cleanup(func() { _ = pool.Close() })
		conn, _, _, err := pool.AcquireShared(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			return partialDial()
		})
		require.Error(t, err)
		require.Nil(t, conn)
		require.EqualValues(t, 1, closes.Load(), "the shared dial's partial connection must be closed exactly once")
	})

	t.Run("fresh", func(t *testing.T) {
		pool, closes := newPool(t)
		conn, err := pool.AcquireFresh(context.Background(), func(context.Context) (*r22OwnedConn, error) {
			return partialDial()
		})
		require.Error(t, err)
		require.Nil(t, conn)
		require.EqualValues(t, 1, closes.Load(), "AcquireFresh must close the partial connection it cannot return")
	})
}
