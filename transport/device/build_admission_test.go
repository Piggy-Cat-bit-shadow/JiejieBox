package device

// The deferred stack is a Heavy residency unit (MASQUE client). Its on-demand build must go
// through the same C-06 admission as WireGuard, exactly once per generation, and the permit
// must be returned on every exit (publish, failure, cancel, Release/Close).

import (
	"context"
	"errors"
	"net/netip"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

type deferredAdmissionMarker struct{}

func deferredAdmissionAddress() M.Socksaddr {
	return M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), 80)
}

func TestDeferredBuildAdmissionAcquiresPerGenerationAndReleasesOnce(t *testing.T) {
	var acquires, releases, outstanding atomic.Int32
	instance := newTestDeferred(t, nil)
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		acquires.Add(1)
		outstanding.Add(1)
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})
	require.NoError(t, instance.Start())

	for index := 0; index < 2; index++ {
		conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
		require.NoError(t, err)
		require.NoError(t, conn.Close())
	}
	require.EqualValues(t, 1, acquires.Load(), "one generation admits once, not once per demand")
	require.EqualValues(t, 1, releases.Load(), "the permit returns when the build publishes")
	require.Zero(t, outstanding.Load())
	require.EqualValues(t, 1, instance.Diagnostics().Builds)

	require.NoError(t, instance.Release())
	require.False(t, instance.Built())
	conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.EqualValues(t, 2, acquires.Load(), "a rebuild after Release is admitted again")
	require.EqualValues(t, 2, releases.Load())
	require.Zero(t, outstanding.Load())
	require.EqualValues(t, 2, instance.Diagnostics().Builds)
}

func TestDeferredBuildAdmissionFailureReleasesAndRebuilds(t *testing.T) {
	var builds, acquires, releases, outstanding atomic.Int32
	instance := newTestDeferred(t, func(Options) (Device, error) {
		if builds.Add(1) == 1 {
			return nil, errors.New("first deferred build fails")
		}
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		acquires.Add(1)
		outstanding.Add(1)
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})

	_, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
	require.ErrorContains(t, err, "first deferred build fails")
	require.EqualValues(t, 1, acquires.Load())
	require.EqualValues(t, 1, releases.Load(), "a failed factory must return the permit")
	require.Zero(t, outstanding.Load())
	require.False(t, instance.Built())

	conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.EqualValues(t, 2, builds.Load())
	require.EqualValues(t, 2, acquires.Load())
	require.EqualValues(t, 2, releases.Load())
	require.Zero(t, outstanding.Load())
}

func TestDeferredBuildAdmissionDialCancelReturnsBeforeBuild(t *testing.T) {
	var builds, acquires, releases, outstanding atomic.Int32
	var mode atomic.Int32 // 0: wait for cancellation, 1: grant immediately
	var markerSeen atomic.Bool
	entered := make(chan struct{})
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		acquires.Add(1)
		if _, ok := ctx.Value(deferredAdmissionMarker{}).(struct{}); ok {
			markerSeen.Store(true)
		}
		if mode.Load() == 0 {
			outstanding.Add(1)
			close(entered)
			<-ctx.Done()
			outstanding.Add(-1)
			return nil, ctx.Err()
		}
		outstanding.Add(1)
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})

	dialCtx, cancel := context.WithCancel(context.WithValue(context.Background(), deferredAdmissionMarker{}, struct{}{}))
	done := make(chan error, 1)
	go func() {
		_, dialErr := instance.DialContext(dialCtx, N.NetworkTCP, deferredAdmissionAddress())
		done <- dialErr
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext never entered admission")
	}
	require.True(t, markerSeen.Load(), "the dial context's values must reach admission")
	cancel()
	select {
	case dialErr := <-done:
		require.ErrorIs(t, dialErr, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext did not return when the admission context cancelled")
	}
	require.Zero(t, builds.Load(), "a cancelled admission must not build the stack")
	require.False(t, instance.Built())
	require.Zero(t, outstanding.Load())

	mode.Store(1)
	conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.EqualValues(t, 1, builds.Load(), "a later admitted demand builds normally")
	require.EqualValues(t, 2, acquires.Load())
	require.EqualValues(t, 1, releases.Load())
	require.Zero(t, outstanding.Load())
}

func TestDeferredBuildAdmissionCloseUnblocksBackgroundWait(t *testing.T) {
	var builds, outstanding atomic.Int32
	entered := make(chan struct{})
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		outstanding.Add(1)
		close(entered)
		<-ctx.Done()
		outstanding.Add(-1)
		return nil, ctx.Err()
	})

	done := make(chan error, 1)
	go func() {
		_, dialErr := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
		done <- dialErr
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext never entered admission")
	}
	require.NoError(t, instance.Close())
	select {
	case dialErr := <-done:
		require.ErrorIs(t, dialErr, errDeviceClosed)
	case <-time.After(2 * time.Second):
		t.Fatal("Close did not cancel the admission wait")
	}
	require.Zero(t, builds.Load(), "Close must not let a waiting admission build after teardown")
	require.Zero(t, outstanding.Load())
	require.Zero(t, instance.Diagnostics().Builds)
}

// A zero-value admission (no hook installed) must not change the standalone behavior.
func TestDeferredBuildAdmissionAbsentKeepsBuildBehavior(t *testing.T) {
	var builds atomic.Int32
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.EqualValues(t, 1, builds.Load())
	require.True(t, instance.Built())
}
