package transport

import (
	"context"
	"errors"
	"runtime"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

// TestM03ScheduledWaiterRetirementNoLeak tries to realize the state-machine
// interleaving with real goroutines and AcquireShared calls. A watcher spins on
// pool.access and cancels the second waiter in the window after connectSingle
// installs the shared conn but before it closes state.done. It then occupies
// the other P until the first holder has released, so the canceled waiter may
// observe both select arms ready only after the retirement request was set.
// Scheduling-dependent: this test reports how many trials hit the leak.
func TestM03ScheduledWaiterRetirementNoLeak(t *testing.T) {
	oldProcs := runtime.GOMAXPROCS(2)
	defer runtime.GOMAXPROCS(oldProcs)
	const trials = 5000
	var leaked, wCanceled, sErrors int
	for trial := 0; trial < trials; trial++ {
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
		pool.SetKeepIdle(false)
		ctxS, cancelS := context.WithCancel(context.Background())
		ctxW, cancelW := context.WithCancel(context.Background())
		dialStarted := make(chan struct{})
		dialReturned := make(chan struct{})
		releaseDial := make(chan struct{})
		var dialOnce sync.Once
		dial := func(context.Context) (*m03PoolConn, error) {
			dialOnce.Do(func() { close(dialStarted) })
			<-releaseDial
			close(dialReturned)
			return &m03PoolConn{id: trial}, nil
		}
		stopWatcher := make(chan struct{})
		watcherFinished := make(chan struct{})
		go func() {
			defer close(watcherFinished)
			<-dialReturned
		detect:
			for {
				pool.access.Lock()
				if pool.closed || pool.state == nil {
					pool.access.Unlock()
					break
				}
				installed := pool.state.hasShared
				if installed {
					cancelW()
					pool.access.Unlock()
					break
				}
				pool.access.Unlock()
				select {
				case <-stopWatcher:
					break detect
				default:
					runtime.Gosched()
				}
			}
			// Occupy the second P until both caller goroutines have returned,
			// so the canceled waiter cannot run before the holder's Release.
			for {
				select {
				case <-stopWatcher:
					return
				default:
				}
			}
		}()
		type result struct {
			conn *m03PoolConn
			err  error
		}
		sResult := make(chan result, 1)
		wResult := make(chan result, 1)
		var callers sync.WaitGroup
		callers.Add(2)
		go func() {
			defer callers.Done()
			conn, _, _, err := pool.AcquireShared(ctxS, dial)
			sResult <- result{conn: conn, err: err}
			if err == nil {
				pool.Release(conn, true)
			}
		}()
		<-dialStarted
		go func() {
			defer callers.Done()
			conn, _, _, err := pool.AcquireShared(ctxW, dial)
			wResult <- result{conn: conn, err: err}
			if err == nil {
				pool.Release(conn, true)
			}
		}()
		deadline := time.Now().Add(2 * time.Second)
		for {
			pool.access.Lock()
			waiters := pool.state.sharedWaiters
			pool.access.Unlock()
			if waiters == 2 {
				break
			}
			if time.Now().After(deadline) {
				pool.Close()
				t.Fatalf("trial %d: waiters never reached two: %d", trial, waiters)
			}
			runtime.Gosched()
		}
		close(releaseDial)
		receive := func(ch <-chan result) result {
			t.Helper()
			select {
			case r := <-ch:
				return r
			case <-time.After(2 * time.Second):
				t.Fatal("AcquireShared stuck")
				return result{}
			}
		}
		s := receive(sResult)
		w := receive(wResult)
		callers.Wait()
		close(stopWatcher)
		<-watcherFinished
		if s.err != nil {
			sErrors++
		}
		if errors.Is(w.err, context.Canceled) {
			wCanceled++
		}
		pool.access.Lock()
		hasShared := pool.state.hasShared
		users := pool.state.sharedUsers
		waiters := pool.state.sharedWaiters
		retiring := pool.state.sharedRetiring
		tracked := len(pool.state.all)
		pool.access.Unlock()
		closesBeforeCleanup := closes.Load()
		pool.Close()
		cancelS()
		cancelW()
		if hasShared || users != 0 || waiters != 0 || retiring || tracked != 0 || closesBeforeCleanup != 1 {
			leaked++
			if leaked <= 3 {
				t.Logf("scheduled leak trial %d: hasShared=%v users=%d waiters=%d retiring=%v tracked=%d closes=%d s=%+v w=%+v",
					trial, hasShared, users, waiters, retiring, tracked, closesBeforeCleanup, s, w)
			}
		}
	}
	t.Logf("trials=%d wCanceled=%d sErrors=%d leaked=%d", trials, wCanceled, sErrors, leaked)
	if leaked > 0 {
		t.Fatalf("%d/%d scheduled trials stranded retirement", leaked, trials)
	}
}

// TestM03WaiterLeaveFinishesPendingRetirement exercises the exact helper used
// by acquireShared's ctx.Done/current.ctx.Done arms after the last holder has
// already returned and requested retirement.
func TestM03WaiterLeaveFinishesPendingRetirement(t *testing.T) {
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
	pool.SetKeepIdle(false)
	conn, _, created, err := pool.AcquireShared(context.Background(), func(context.Context) (*m03PoolConn, error) {
		return &m03PoolConn{id: 1}, nil
	})
	if err != nil || !created {
		t.Fatalf("AcquireShared: created=%v err=%v", created, err)
	}
	pool.access.Lock()
	pool.state.sharedWaiters++
	pool.access.Unlock()
	pool.Release(conn, true)
	if closes.Load() != 0 {
		t.Fatalf("closed with waiter still counted: %d", closes.Load())
	}
	pool.access.Lock()
	retiredConn, cause, shouldRetire := pool.releaseSharedWaiterLocked(pool.state)
	merged := pool.state.hasShared || pool.state.sharedUsers != 0 || pool.state.sharedWaiters != 0 || len(pool.state.all) != 0
	pool.access.Unlock()
	if shouldRetire {
		pool.options.Close(retiredConn, cause)
	}
	if !shouldRetire || merged || closes.Load() != 1 {
		t.Fatalf("waiter leave: shouldRetire=%v merged=%v closes=%d; want true/false/1", shouldRetire, merged, closes.Load())
	}
}
