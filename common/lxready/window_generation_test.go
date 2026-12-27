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
