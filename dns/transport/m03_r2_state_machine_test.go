package transport

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
)

// Disabling idle retention must not turn an actively shared, healthy socket
// into a retiring one. Only the final return makes it idle and closes it.
func TestM03R2KeepIdleFalseStillSharesActiveConnection(t *testing.T) {
	var dials, closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{
		Mode:    ConnPoolSingle,
		IsAlive: func(conn *m03PoolConn) bool { return conn != nil },
		Close: func(conn *m03PoolConn, _ error) {
			if conn != nil {
				closes.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })
	dial := func(context.Context) (*m03PoolConn, error) {
		return &m03PoolConn{id: int(dials.Add(1))}, nil
	}
	first, _, _, err := pool.AcquireShared(context.Background(), dial)
	if err != nil {
		t.Fatal(err)
	}
	pool.SetKeepIdle(false)
	second, _, created, err := pool.AcquireShared(context.Background(), dial)
	if err != nil || created || second != first {
		t.Fatalf("shared acquire after keepIdle=false: conn=%p created=%v err=%v", second, created, err)
	}
	pool.Release(first, true)
	third, _, created, err := pool.AcquireShared(context.Background(), dial)
	if err != nil || created || third != first {
		t.Fatalf("fresh demand was fenced while active sibling held healthy socket: conn=%p created=%v err=%v", third, created, err)
	}
	if got := dials.Load(); got != 1 {
		t.Fatalf("healthy active sharing dialled extra connections: dials=%d", got)
	}
	pool.Release(second, true)
	if got := closes.Load(); got != 0 {
		t.Fatalf("socket closed while final active holder remained: closes=%d", got)
	}
	pool.Release(third, true)
	if got := closes.Load(); got != 1 {
		t.Fatalf("last return with keepIdle=false: closes=%d, want 1", got)
	}
	pool.access.Lock()
	hasShared, users, tracked := pool.state.hasShared, pool.state.sharedUsers, len(pool.state.all)
	pool.access.Unlock()
	if hasShared || users != 0 || tracked != 0 {
		t.Fatalf("idle socket still tracked: hasShared=%v users=%d tracked=%d", hasShared, users, tracked)
	}
}

// Explicit non-reuse keeps new demands waiting without counting them as dial
// waiters. They cannot extend the old socket's life; once the existing last
// holder returns, one fresh socket is dialled and shared. Cancellation while
// waiting is prompt and leaves the draining socket's counters untouched.
func TestM03R2HardRetirementDrainsDespiteNewArrivalsAndCancellation(t *testing.T) {
	var dials, closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{
		Mode:    ConnPoolSingle,
		IsAlive: func(conn *m03PoolConn) bool { return conn != nil },
		Close: func(conn *m03PoolConn, _ error) {
			if conn != nil {
				closes.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })
	dial := func(context.Context) (*m03PoolConn, error) {
		return &m03PoolConn{id: int(dials.Add(1))}, nil
	}
	first, _, _, err := pool.AcquireShared(context.Background(), dial)
	if err != nil {
		t.Fatal(err)
	}
	second, _, _, err := pool.AcquireShared(context.Background(), dial)
	if err != nil || second != first {
		t.Fatalf("positive shared lease: conn=%p err=%v", second, err)
	}
	pool.Release(first, false)

	const arrivals = 8
	type outcome struct {
		conn *m03PoolConn
		err  error
	}
	results := make(chan outcome, arrivals)
	cancelCtx, cancel := context.WithCancel(context.Background())
	var entered atomic.Int32
	go func() {
		entered.Add(1)
		conn, _, _, acquireErr := pool.AcquireShared(cancelCtx, dial)
		results <- outcome{conn: conn, err: acquireErr}
	}()
	for i := 0; i < arrivals-1; i++ {
		go func() {
			entered.Add(1)
			conn, _, _, acquireErr := pool.AcquireShared(context.Background(), dial)
			results <- outcome{conn: conn, err: acquireErr}
		}()
	}
	deadline := time.Now().Add(2 * time.Second)
	for entered.Load() != arrivals && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if entered.Load() != arrivals {
		t.Fatalf("only %d/%d new demands started", entered.Load(), arrivals)
	}
	// Let every arrival reach the retired-connection wait. None may acquire a
	// lease or dial while the original second holder is still active.
	time.Sleep(40 * time.Millisecond)
	pool.access.Lock()
	retiring, hard := pool.state.sharedRetiring, pool.state.sharedRetireHard
	users, waiters, tracked := pool.state.sharedUsers, pool.state.sharedWaiters, len(pool.state.all)
	pool.access.Unlock()
	if !retiring || !hard || users != 1 || waiters != 0 || tracked != 1 || dials.Load() != 1 {
		t.Fatalf("new arrivals kept retiring socket leased: retiring=%v hard=%v users=%d waiters=%d tracked=%d dials=%d",
			retiring, hard, users, waiters, tracked, dials.Load())
	}
	cancel()
	select {
	case result := <-results:
		if result.conn != nil || !errors.Is(result.err, context.Canceled) {
			t.Fatalf("cancelled retired-wait acquire: conn=%p err=%v", result.conn, result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled acquire waiting for hard retirement did not return")
	}
	pool.access.Lock()
	usersAfterCancel, waitersAfterCancel := pool.state.sharedUsers, pool.state.sharedWaiters
	pool.access.Unlock()
	if usersAfterCancel != 1 || waitersAfterCancel != 0 {
		t.Fatalf("cancel touched draining owners: users=%d waiters=%d", usersAfterCancel, waitersAfterCancel)
	}

	pool.Release(second, true)
	if got := closes.Load(); got != 1 {
		t.Fatalf("drained hard-retired socket closes=%d, want 1", got)
	}
	next := make([]*m03PoolConn, 0, arrivals-1)
	for i := 0; i < arrivals-1; i++ {
		select {
		case result := <-results:
			if result.err != nil {
				t.Fatalf("fresh demand failed after old socket drained: %v", result.err)
			}
			if result.conn == first {
				t.Fatal("fresh demand received the hard-retired socket")
			}
			next = append(next, result.conn)
		case <-time.After(2 * time.Second):
			t.Fatal("fresh demand did not resume after old socket drained")
		}
	}
	for _, conn := range next[1:] {
		if conn != next[0] {
			t.Fatal("fresh demands did not share the single replacement socket")
		}
	}
	if got := dials.Load(); got != 2 {
		t.Fatalf("dials after draining and serving %d fresh demands=%d, want 2", len(next), got)
	}
	for _, conn := range next {
		pool.Release(conn, true)
	}
	pool.access.Lock()
	hasShared, users, waiters, retiring, hard, tracked := pool.state.hasShared, pool.state.sharedUsers, pool.state.sharedWaiters,
		pool.state.sharedRetiring, pool.state.sharedRetireHard, len(pool.state.all)
	pool.access.Unlock()
	if !hasShared || users != 0 || waiters != 0 || retiring || hard || tracked != 1 || closes.Load() != 1 {
		t.Fatalf("final state after fresh leases returned: hasShared=%v users=%d waiters=%d retiring=%v hard=%v tracked=%d closes=%d",
			hasShared, users, waiters, retiring, hard, tracked, closes.Load())
	}
	if err := pool.Close(); err != nil {
		t.Fatal(err)
	}
	if got := closes.Load(); got != 2 {
		t.Fatalf("Close of the retained replacement: closes=%d, want 2", got)
	}
}

// Only a matching response for an outstanding query on the same connection
// may consume the query and withdraw a soft timeout retirement. Empty reads,
// an unknown ID, a mismatched question, and a response observed for a
// different connection must leave both the query and retirement untouched.
func TestM03R2SoftRetirementRequiresMatchingPendingResponse(t *testing.T) {
	h := newM03Harness(t)
	conn, _, created, err := h.mux.connection.AcquireShared(context.Background(), h.mux.dialConn)
	if err != nil || !created {
		t.Fatalf("shared connection: created=%v err=%v", created, err)
	}
	const queryID uint16 = 0x1234
	query := m03Query("soft-r2.m03.example.")
	query.Id = queryID
	h.mux.queryAccess.Lock()
	h.mux.queries[queryID] = &pendingQuery{
		conn:        conn,
		message:     query,
		readEpoch:   conn.readEpoch.Load(),
		callback:    func(*mDNS.Msg, error) {},
		stopContext: func() bool { return true },
		stopConn:    func() bool { return true },
	}
	h.mux.queryAccess.Unlock()
	generation := conn.readEpoch.Load()
	h.mux.connection.retireSharedWhenIdleAt(conn, context.DeadlineExceeded, generation)

	if h.mux.acceptSharedResponse(conn, nil) {
		t.Fatal("empty read was accepted")
	}
	unknown := new(mDNS.Msg)
	unknown.SetReply(query)
	unknown.Id = queryID + 1
	if h.mux.acceptSharedResponse(conn, unknown) {
		t.Fatal("unknown transaction ID was accepted")
	}
	wrongQuestion := new(mDNS.Msg)
	wrongQuestion.SetReply(query)
	wrongQuestion.Question[0].Name = "wrong-question.m03.example."
	if h.mux.acceptSharedResponse(conn, wrongQuestion) {
		t.Fatal("mismatched question was accepted")
	}
	valid := new(mDNS.Msg)
	valid.SetReply(query)
	otherConn := &multiplexConn{Conn: newM03Conn(), dialPath: nil}
	if h.mux.acceptSharedResponse(otherConn, valid) {
		t.Fatal("response for an outstanding ID was accepted through a different connection")
	}
	if h.mux.connection.resumeSharedAt(conn, generation+1) {
		t.Fatal("a different accepted-read generation withdrew the soft retirement")
	}
	h.mux.queryAccess.Lock()
	pendingStillPresent := h.mux.queries[queryID] != nil
	h.mux.queryAccess.Unlock()
	pool := h.mux.connection
	pool.access.Lock()
	retiring, hard, users, tracked := pool.state.sharedRetiring, pool.state.sharedRetireHard,
		pool.state.sharedUsers, len(pool.state.all)
	pool.access.Unlock()
	if !pendingStillPresent || !retiring || hard || users != 1 || tracked != 1 ||
		conn.readEpoch.Load() != generation || h.conn(0).closeCalls.Load() != 0 {
		t.Fatalf("invalid reads changed progress state: pending=%v retiring=%v hard=%v users=%d tracked=%d epoch=%d closes=%d",
			pendingStillPresent, retiring, hard, users, tracked, conn.readEpoch.Load(), h.conn(0).closeCalls.Load())
	}
	if !h.mux.acceptSharedResponse(conn, valid) {
		t.Fatal("valid matching response for the existing sibling was rejected")
	}
	pool.access.Lock()
	retiring, hard, users, tracked = pool.state.sharedRetiring, pool.state.sharedRetireHard,
		pool.state.sharedUsers, len(pool.state.all)
	pool.access.Unlock()
	h.mux.queryAccess.Lock()
	pendingAfter := len(h.mux.queries)
	h.mux.queryAccess.Unlock()
	if retiring || hard || users != 0 || tracked != 1 || pendingAfter != 0 ||
		conn.readEpoch.Load() != generation+1 || h.conn(0).closeCalls.Load() != 0 {
		t.Fatalf("valid progress did not preserve the recovered idle socket: retiring=%v hard=%v users=%d tracked=%d queries=%d epoch=%d closes=%d",
			retiring, hard, users, tracked, pendingAfter, conn.readEpoch.Load(), h.conn(0).closeCalls.Load())
	}
}

func TestM03R2HardRetirementIsNotDowngradedBySoftOrProgress(t *testing.T) {
	var closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{
		Mode:    ConnPoolSingle,
		IsAlive: func(conn *m03PoolConn) bool { return conn != nil },
		Close: func(conn *m03PoolConn, _ error) {
			if conn != nil {
				closes.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })
	dial := func(context.Context) (*m03PoolConn, error) { return &m03PoolConn{id: 1}, nil }
	first, _, _, err := pool.AcquireShared(context.Background(), dial)
	if err != nil {
		t.Fatal(err)
	}
	second, _, _, err := pool.AcquireShared(context.Background(), dial)
	if err != nil || second != first {
		t.Fatalf("shared positive control: conn=%p err=%v", second, err)
	}
	pool.Release(first, false)
	pool.retireSharedWhenIdle(second, context.DeadlineExceeded)
	if pool.resumeSharedAt(second, 0) || pool.resumeSharedAt(second, 1<<32) {
		t.Fatal("a different generation withdrew an explicit non-reuse request")
	}
	pool.access.Lock()
	retiring, hard, users := pool.state.sharedRetiring, pool.state.sharedRetireHard, pool.state.sharedUsers
	pool.access.Unlock()
	if !retiring || !hard || users != 1 {
		t.Fatalf("hard retirement was downgraded: retiring=%v hard=%v users=%d", retiring, hard, users)
	}
	pool.Release(second, true)
	if got := closes.Load(); got != 1 {
		t.Fatalf("hard-retired final return closes=%d, want 1", got)
	}
}

// Close, Reset, and Invalidate own the physical close while removing a
// connection. A late holder returning that same connection must be a no-op:
// it must neither revive it nor invoke Close a second time.
func TestM03R2CloseResetInvalidateLateReturnDoesNotCloseTwice(t *testing.T) {
	newPool := func(t *testing.T, dials, closes *atomic.Int32) *ConnPool[*m03PoolConn] {
		t.Helper()
		return NewConnPool(ConnPoolOptions[*m03PoolConn]{
			Mode:    ConnPoolSingle,
			IsAlive: func(conn *m03PoolConn) bool { return conn != nil },
			Close: func(conn *m03PoolConn, _ error) {
				if conn != nil {
					closes.Add(1)
				}
			},
		})
	}
	dialFor := func(dials *atomic.Int32) func(context.Context) (*m03PoolConn, error) {
		return func(context.Context) (*m03PoolConn, error) { return &m03PoolConn{id: int(dials.Add(1))}, nil }
	}

	t.Run("close", func(t *testing.T) {
		var dials, closes atomic.Int32
		pool := newPool(t, &dials, &closes)
		conn, _, _, err := pool.AcquireShared(context.Background(), dialFor(&dials))
		if err != nil {
			t.Fatal(err)
		}
		if err = pool.Close(); err != nil {
			t.Fatal(err)
		}
		if got := closes.Load(); got != 1 {
			t.Fatalf("Close with outstanding lease: closes=%d, want 1", got)
		}
		pool.Release(conn, true)
		if got := closes.Load(); got != 1 {
			t.Fatalf("late Release after Close closed again: closes=%d", got)
		}
		if next, _, _, err := pool.AcquireShared(context.Background(), dialFor(&dials)); !errors.Is(err, net.ErrClosed) || next != nil {
			t.Fatalf("AcquireShared after Close: conn=%p err=%v", next, err)
		}
	})
	t.Run("reset", func(t *testing.T) {
		var dials, closes atomic.Int32
		pool := newPool(t, &dials, &closes)
		t.Cleanup(func() { _ = pool.Close() })
		old, _, _, err := pool.AcquireShared(context.Background(), dialFor(&dials))
		if err != nil {
			t.Fatal(err)
		}
		pool.Reset()
		if got := closes.Load(); got != 1 {
			t.Fatalf("Reset with outstanding lease: closes=%d, want 1", got)
		}
		pool.Release(old, true)
		if got := closes.Load(); got != 1 {
			t.Fatalf("late Release after Reset closed again: closes=%d", got)
		}
		next, _, created, err := pool.AcquireShared(context.Background(), dialFor(&dials))
		if err != nil || !created || next == old {
			t.Fatalf("post-Reset acquire: conn=%p old=%p created=%v err=%v", next, old, created, err)
		}
		pool.Release(next, true)
		pool.Reset()
		if got := closes.Load(); got != 2 {
			t.Fatalf("Reset of the new idle connection: closes=%d, want 2", got)
		}
	})
	t.Run("invalidate", func(t *testing.T) {
		var dials, closes atomic.Int32
		pool := newPool(t, &dials, &closes)
		t.Cleanup(func() { _ = pool.Close() })
		first, _, _, err := pool.AcquireShared(context.Background(), dialFor(&dials))
		if err != nil {
			t.Fatal(err)
		}
		second, _, _, err := pool.AcquireShared(context.Background(), dialFor(&dials))
		if err != nil || second != first {
			t.Fatalf("shared positive control: conn=%p err=%v", second, err)
		}
		pool.Invalidate(first, net.ErrClosed)
		if got := closes.Load(); got != 1 {
			t.Fatalf("Invalidate with two leases: closes=%d, want 1", got)
		}
		pool.Release(second, true)
		if got := closes.Load(); got != 1 {
			t.Fatalf("late Release after Invalidate closed again: closes=%d", got)
		}
		pool.access.Lock()
		hasShared, users, tracked := pool.state.hasShared, pool.state.sharedUsers, len(pool.state.all)
		pool.access.Unlock()
		if hasShared || users != 0 || tracked != 0 {
			t.Fatalf("invalidated connection still tracked: hasShared=%v users=%d tracked=%d", hasShared, users, tracked)
		}
	})
}
