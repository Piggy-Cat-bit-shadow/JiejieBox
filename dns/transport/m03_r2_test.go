package transport

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"
)

// A failed earlier dial's starter has not collected done yet. A newer dial
// succeeded and was leased before the failed dial's starter got scheduled.
// The last lease releases with keepIdle disabled, then the old dial starter
// collects its failed attempt. There is no further owner to finish retirement.
func TestM03R2FailedDialCollectorFinishesCurrentRetirement(t *testing.T) {
	var closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{
		Mode: ConnPoolSingle, IsAlive: func(c *m03PoolConn) bool { return c != nil },
		Close: func(c *m03PoolConn, _ error) { closes.Add(1) },
	})
	defer pool.Close()
	pool.SetKeepIdle(false)
	prevErr := errors.New("earlier dial failed")
	oldConnect := &connPoolConnect[*m03PoolConn]{done: make(chan struct{}), err: prevErr}
	close(oldConnect.done)
	pool.access.Lock()
	current := pool.state
	current.sharedWaiters++ // the old starter is scheduled later, after its dial failed
	pool.access.Unlock()
	conn, _, _, e := pool.AcquireShared(context.Background(), func(context.Context) (*m03PoolConn, error) { return &m03PoolConn{id: 2}, nil })
	if e != nil {
		t.Fatal(e)
	}
	pool.Release(conn, true)
	if closes.Load() != 0 {
		t.Fatal("unexpected close while older waiter counted")
	}
	_, _, _, retry, e := pool.collectShared(current, oldConnect, true)
	if retry || !errors.Is(e, prevErr) {
		t.Fatalf("collect result retry=%v err=%v", retry, e)
	}
	pool.access.Lock()
	has, users, waiters, retiring, tracked := pool.state.hasShared, pool.state.sharedUsers, pool.state.sharedWaiters, pool.state.sharedRetiring, len(pool.state.all)
	pool.access.Unlock()
	if has || users != 0 || waiters != 0 || retiring || tracked != 0 || closes.Load() != 1 {
		t.Fatalf("stranded retirement after old failed collector: hasShared=%v users=%d waiters=%d retiring=%v tracked=%d closes=%d", has, users, waiters, retiring, tracked, closes.Load())
	}
}

// A physical non-reuse request is not an idle-retention policy. New arrivals
// must not keep a retired socket perpetually leased.
func TestM03R2ExplicitNonReuseDoesNotAdmitFreshLease(t *testing.T) {
	var next atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{
		Mode: ConnPoolSingle, IsAlive: func(c *m03PoolConn) bool { return c != nil }, Close: func(*m03PoolConn, error) {},
	})
	defer pool.Close()
	dial := func(context.Context) (*m03PoolConn, error) { return &m03PoolConn{id: int(next.Add(1))}, nil }
	a, _, _, e := pool.AcquireShared(context.Background(), dial)
	if e != nil {
		t.Fatal(e)
	}
	b, _, _, e := pool.AcquireShared(context.Background(), dial)
	if e != nil {
		t.Fatal(e)
	}
	if a != b {
		t.Fatal("positive control: not sharing")
	}
	pool.Release(a, false)
	type outcome struct {
		conn *m03PoolConn
		err  error
	}
	ch := make(chan outcome, 1)
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	go func() { c, _, _, e := pool.AcquireShared(ctx, dial); ch <- outcome{c, e} }()
	select {
	case r := <-ch:
		pool.Release(b, true)
		if r.err != nil {
			t.Fatal(r.err)
		}
		pool.Release(r.conn, true)
		if r.conn == a {
			t.Fatal("fresh lease admitted to socket marked explicitly non-reusable")
		}
	case <-time.After(150 * time.Millisecond):
		pool.Release(b, true)
		select {
		case r := <-ch:
			if r.err != nil {
				t.Fatal(r.err)
			}
			pool.Release(r.conn, true)
			if r.conn == a {
				t.Fatal("retired socket reused after drain")
			}
		case <-ctx.Done():
			t.Fatal("fresh demand not released after draining old socket")
		}
	}
}

func TestM03R2ProgressCannotWithdrawExplicitNonReuse(t *testing.T) {
	var closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{Mode: ConnPoolSingle, IsAlive: func(c *m03PoolConn) bool { return c != nil }, Close: func(*m03PoolConn, error) { closes.Add(1) }})
	defer pool.Close()
	dial := func(context.Context) (*m03PoolConn, error) { return &m03PoolConn{id: 1}, nil }
	a, _, _, e := pool.AcquireShared(context.Background(), dial)
	if e != nil {
		t.Fatal(e)
	}
	b, _, _, e := pool.AcquireShared(context.Background(), dial)
	if e != nil {
		t.Fatal(e)
	}
	pool.Release(a, false)
	pool.resumeShared(b)
	pool.Release(b, true)
	if closes.Load() != 1 {
		t.Fatalf("progress withdrew explicit non-reuse, closes=%d", closes.Load())
	}
}
