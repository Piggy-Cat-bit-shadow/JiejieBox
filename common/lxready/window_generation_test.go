package lxready

import (
	"context"
	"testing"
	"testing/synctest"
	"time"

	"github.com/stretchr/testify/require"
)

type windowProbeWaiter func(context.Context) error

func (f windowProbeWaiter) WaitEndpointReady(ctx context.Context) error { return f(ctx) }

// A waiter that observed ready in an older window may complete after a newer
// window has opened. Its late success must not clear/reset the newer window.
func TestOldReadyCompletionCannotResetNewWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &Window{}
		entered := make(chan struct{})
		release := make(chan struct{})
		done := make(chan error, 1)
		// The earlier readiness waiter has observed ready, but is descheduled before
		// returning to the window. A newer dial may observe ready and then down.
		go func() {
			done <- w.Wait(t.Context(), windowProbeWaiter(func(ctx context.Context) error {
				close(entered)
				<-release
				return nil
			}))
		}()
		<-entered
		time.Sleep(time.Second)
		w.Ready()
		ctx, cancel := context.WithTimeout(t.Context(), time.Second)
		defer cancel()
		wait := windowProbeWaiter(func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		})
		require.ErrorIs(t, w.Wait(ctx, wait), context.DeadlineExceeded)
		w.access.Lock()
		end := w.end
		w.access.Unlock()
		close(release)
		require.NoError(t, <-done)
		// This is still the same newer not-ready period. The next dial must not
		// receive a new full window from the late old waiter.
		now := time.Now()
		require.NoError(t, w.Wait(t.Context(), wait))
		require.Equal(t, end.Sub(now), time.Since(now), "late completion extended the newer window")
	})
}

// An already-cancelled caller must get its own error even after the window
// has expired; an earlier caller deadline always wins.
func TestExpiredWindowStillHonorsCallerCancellation(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &Window{}
		wait := windowProbeWaiter(func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		})
		require.NoError(t, w.Wait(t.Context(), wait))
		canceled, cancel := context.WithCancel(t.Context())
		cancel()
		require.ErrorIs(t, w.Wait(canceled, wait), context.Canceled)
	})
}

func TestAlreadyCanceledCallerDoesNotOpenWindow(t *testing.T) {
	w := &Window{}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	require.ErrorIs(t, w.Wait(ctx, windowProbeWaiter(func(context.Context) error { return nil })), context.Canceled)
	require.False(t, w.down.Load())
}

// A fast-path readiness check can be descheduled after it observed ready. By
// the time its notification arrives, a newer window may have opened; the old
// observation must not clear it. A readiness from the same generation still
// clears it, and the next not-ready period opens a full fresh window.
func TestStaleReadyNotificationCannotClearNewWindow(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		w := &Window{}
		wait := windowProbeWaiter(func(ctx context.Context) error {
			<-ctx.Done()
			return ctx.Err()
		})
		firstCtx, firstCancel := context.WithTimeout(t.Context(), time.Second)
		require.ErrorIs(t, w.Wait(firstCtx, wait), context.DeadlineExceeded)
		firstCancel()
		oldGeneration := w.Generation()
		require.Equal(t, uint64(1), oldGeneration)

		// The old precheck saw ready here; meanwhile a fresh observation clears
		// that generation and the next not-ready dial opens generation 2.
		w.ReadySince(w.Generation())
		secondCtx, secondCancel := context.WithTimeout(t.Context(), time.Second)
		require.ErrorIs(t, w.Wait(secondCtx, wait), context.DeadlineExceeded)
		secondCancel()
		w.access.Lock()
		secondEnd := w.end
		w.access.Unlock()
		require.Equal(t, uint64(2), w.Generation())
		require.True(t, w.down.Load())

		// The stale precheck's notification arrives now: it must not clear the
		// newer window or move its end.
		w.ReadySince(oldGeneration)
		require.True(t, w.down.Load())
		w.access.Lock()
		require.Equal(t, secondEnd, w.end)
		w.access.Unlock()

		// The next dial still waits only until generation 2's existing end.
		now := time.Now()
		require.NoError(t, w.Wait(t.Context(), wait))
		require.Equal(t, secondEnd.Sub(now), time.Since(now), "stale ready notification reset the newer window")

		// A same-generation readiness clears it; the next not-ready period opens
		// a full fresh window.
		w.ReadySince(w.Generation())
		require.False(t, w.down.Load())
		freshCtx, freshCancel := context.WithTimeout(t.Context(), 2*time.Second)
		start := time.Now()
		require.ErrorIs(t, w.Wait(freshCtx, wait), context.DeadlineExceeded)
		freshCancel()
		require.Equal(t, 2*time.Second, time.Since(start))
		require.Equal(t, uint64(3), w.Generation())
	})
}
