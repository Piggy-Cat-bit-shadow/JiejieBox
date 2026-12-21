package resourceguard

import (
	"context"
	"errors"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/trafficclass"

	"github.com/stretchr/testify/require"
)

func leaseTestGuard(limit, queue int, reserve int) *Guard {
	return NewGuard(Config{
		Limit:              limit,
		Queue:              queue,
		Wait:               50 * time.Millisecond,
		InteractiveReserve: reserve,
	}, func() Level { return LevelNormal })
}

// Retain taken while the outer admission is live must keep the REAL Permit held
// after the outer create returns.
func TestPermitLeaseRetainSpansOuterRelease(t *testing.T) {
	guard := leaseTestGuard(1, 0, 0)
	innerEntered := make(chan struct{})
	releaseInner := make(chan struct{})
	innerDone := make(chan error, 1)
	err := guard.AdmitCreation(context.Background(), "outer", func(outerCtx context.Context) error {
		require.True(t, HasHeldPermit(outerCtx))
		go func() {
			innerDone <- guard.AdmitCreation(outerCtx, "inner", func(innerCtx context.Context) error {
				close(innerEntered)
				<-releaseInner
				return nil
			})
		}()
		<-innerEntered
		return nil
	})
	require.NoError(t, err)
	require.EqualValues(t, 1, guard.Stats().Gate.Inflight,
		"the inner retained reference must keep the permit held after the outer returns")

	ctrlRan := false
	ctrlErr := guard.AdmitCreation(context.Background(), "control", func(context.Context) error {
		ctrlRan = true
		return nil
	})
	require.ErrorIs(t, ctrlErr, ErrQueueFull)
	require.False(t, ctrlRan)

	close(releaseInner)
	require.NoError(t, <-innerDone)
	stats := guard.Stats().Gate
	require.EqualValues(t, 1, stats.Admitted)
	require.EqualValues(t, 1, stats.Released)
	require.Zero(t, stats.Inflight)
	require.EqualValues(t, 1, stats.Refused)
	require.EqualValues(t, 2, stats.Requested, "only the outer and the control asked the gate")
}

// Once the outer lease is released, a context copied with it must not skip a fresh
// admission. If the only normal slot is still occupied, a refused control proves it.
func TestPermitLeaseStaleContextCannotSkipAdmission(t *testing.T) {
	t.Run("fresh-refusal", func(t *testing.T) {
		guard := leaseTestGuard(1, 0, 0)
		var stale context.Context
		require.NoError(t, guard.AdmitCreation(context.Background(), "outer", func(ctx context.Context) error {
			stale = ctx
			return nil
		}))
		require.False(t, HasHeldPermit(stale), "the released lease must not look live")

		held, err := guard.Acquire(context.Background(), ClassNormal)
		require.NoError(t, err)
		defer held.Release()

		ran := false
		err = guard.AdmitCreation(stale, "stale-inner", func(context.Context) error {
			ran = true
			return nil
		})
		require.ErrorIs(t, err, ErrQueueFull)
		require.False(t, ran, "a stale held-permit value must not run an unbudgeted creation")
		stats := guard.Stats().Gate
		require.EqualValues(t, 3, stats.Requested, "outer, held normal slot, and stale fallback attempt")
		require.EqualValues(t, 2, stats.Admitted)
		require.EqualValues(t, 1, stats.Released)
		require.EqualValues(t, 1, stats.Refused)
	})

	t.Run("fresh-interactive-reserve", func(t *testing.T) {
		guard := leaseTestGuard(1, 0, 1)
		interactive := trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive)
		var stale context.Context
		require.NoError(t, guard.AdmitCreation(interactive, "outer", func(ctx context.Context) error {
			stale = ctx
			return nil
		}))

		normal, err := guard.Acquire(context.Background(), ClassNormal)
		require.NoError(t, err)
		defer normal.Release()

		ran := false
		err = guard.AdmitCreation(stale, "stale-inner", func(innerCtx context.Context) error {
			require.True(t, HasHeldPermit(innerCtx), "the fresh fallback must install its own live lease")
			ran = true
			return nil
		})
		require.NoError(t, err, "a stale interactive lease must fall back to a fresh interactive permit, using the copied class")
		require.True(t, ran)
		stats := guard.Stats().Gate
		require.EqualValues(t, 3, stats.Requested, "the stale fallback must really acquire, not skip")
		require.EqualValues(t, 3, stats.Admitted)
		require.EqualValues(t, 2, stats.Released)
		require.EqualValues(t, 1, stats.Inflight, "the explicitly held normal permit remains")
	})
}

func TestPermitLeaseReleasesOnceOnErrorPanicAndDoubleRelease(t *testing.T) {
	guard := leaseTestGuard(1, 0, 0)
	createErr := errors.New("creation error")
	err := guard.AdmitCreation(context.Background(), "error", func(ctx context.Context) error {
		require.True(t, HasHeldPermit(ctx))
		return createErr
	})
	require.ErrorIs(t, err, createErr)
	require.Zero(t, guard.Stats().Gate.Inflight)

	require.Panics(t, func() {
		_ = guard.AdmitCreation(context.Background(), "panic", func(ctx context.Context) error {
			panic("creation panic")
		})
	})
	require.Zero(t, guard.Stats().Gate.Inflight, "a panicking create must still release its lease and permit")

	permit, err := guard.Acquire(context.Background(), ClassNormal)
	require.NoError(t, err)
	leaseCtx, release := WithPermitLease(context.Background(), permit)
	require.True(t, HasHeldPermit(leaseCtx))
	release()
	release()
	_, _, retained := RetainPermitLease(leaseCtx)
	require.False(t, retained, "an expired lease must fail retain")
	stats := guard.Stats().Gate
	require.EqualValues(t, 3, stats.Requested)
	require.EqualValues(t, 3, stats.Admitted)
	require.EqualValues(t, 3, stats.Released)
	require.Zero(t, stats.Inflight)
}

func TestPermitLeaseConcurrentRetainRelease(t *testing.T) {
	guard := leaseTestGuard(1, 0, 0)
	const iterations = 200
	var retained atomic.Int32
	for iteration := 0; iteration < iterations; iteration++ {
		permit, err := guard.Acquire(context.Background(), ClassNormal)
		require.NoError(t, err)
		leaseCtx, release := WithPermitLease(context.Background(), permit)
		start := make(chan struct{})
		var wait sync.WaitGroup
		wait.Add(2)
		go func() {
			defer wait.Done()
			<-start
			if _, nested, ok := RetainPermitLease(leaseCtx); ok {
				retained.Add(1)
				nested()
			}
		}()
		go func() {
			defer wait.Done()
			<-start
			release()
		}()
		close(start)
		wait.Wait()
	}
	stats := guard.Stats().Gate
	require.EqualValues(t, iterations, stats.Admitted)
	require.EqualValues(t, iterations, stats.Released)
	require.Zero(t, stats.Inflight)
	require.LessOrEqual(t, retained.Load(), int32(iterations))
}
