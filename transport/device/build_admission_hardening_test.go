package device

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// Release during an admission wait must be refused (a build is already counted in-flight),
// must not consume somebody else's permit, and the wait must still publish with exactly one
// admission release.
func TestDeferredBuildAdmissionReleaseDuringWaitIsRefusedThenPublishes(t *testing.T) {
	var builds, acquires, releases, outstanding atomic.Int32
	entered := make(chan struct{})
	gate := make(chan struct{})
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		acquires.Add(1)
		outstanding.Add(1)
		close(entered)
		select {
		case <-gate:
		case <-ctx.Done():
			outstanding.Add(-1)
			return nil, ctx.Err()
		}
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})
	done := make(chan error, 1)
	go func() {
		conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
		if err == nil {
			_ = conn.Close()
		}
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext never entered admission")
	}

	releaseErr := instance.Release()
	require.Error(t, releaseErr)
	require.ErrorContains(t, releaseErr, "a build is still running")
	require.EqualValues(t, 0, releases.Load(), "a refused Release must not release the in-flight permit")
	require.EqualValues(t, 0, builds.Load())

	close(gate)
	select {
	case err := <-done:
		require.NoError(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext did not finish after admission granted")
	}
	require.EqualValues(t, 1, builds.Load())
	require.EqualValues(t, 1, acquires.Load())
	require.EqualValues(t, 1, releases.Load(), "the permit is released exactly once on publish")
	require.Zero(t, outstanding.Load())
	require.True(t, instance.Built())

	require.NoError(t, instance.Release())
	require.False(t, instance.Built())
	require.EqualValues(t, 1, releases.Load(), "a later Release must not release the already returned permit")
	require.NoError(t, instance.Close())
	require.EqualValues(t, 1, releases.Load(), "Close must not release the already returned permit")
}

// A permit granted after the caller cancelled must be returned at the synchronous handoff
// check, and no factory build may start. A later live demand must work normally.
func TestDeferredBuildAdmissionCancelAtGrantHandoffReleasesWithoutBuild(t *testing.T) {
	var builds, acquires, releases, outstanding atomic.Int32
	entered := make(chan struct{}, 1)
	allow := make(chan struct{})
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		acquires.Add(1)
		outstanding.Add(1)
		if acquires.Load() == 1 {
			entered <- struct{}{}
			<-allow
		}
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})
	dialCtx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, err := instance.DialContext(dialCtx, N.NetworkTCP, deferredAdmissionAddress())
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("admission never started")
	}

	cancel()
	close(allow)
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext did not return after grant/cancel handoff")
	}
	require.Zero(t, builds.Load(), "a permit granted after cancel must not reach the factory")
	require.EqualValues(t, 1, acquires.Load())
	require.EqualValues(t, 1, releases.Load(), "the late grant must be returned exactly once")
	require.Zero(t, outstanding.Load())
	require.False(t, instance.Built())

	conn, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.EqualValues(t, 1, builds.Load())
	require.EqualValues(t, 2, acquires.Load())
	require.EqualValues(t, 2, releases.Load())
	require.Zero(t, outstanding.Load())
}

// Close winning the grant handoff must also return the granted permit with errDeviceClosed,
// without running the factory or publishing.
func TestDeferredBuildAdmissionCloseAtGrantHandoffReleasesWithoutBuild(t *testing.T) {
	var builds, releases, outstanding atomic.Int32
	entered := make(chan struct{}, 1)
	allow := make(chan struct{})
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		entered <- struct{}{}
		<-allow
		outstanding.Add(1)
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("admission never started")
	}

	require.NoError(t, instance.Close())
	close(allow)
	select {
	case err := <-done:
		require.ErrorIs(t, err, errDeviceClosed)
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext did not return after Close/grant handoff")
	}
	require.Zero(t, builds.Load(), "a permit granted after Close must not reach the factory")
	require.EqualValues(t, 1, releases.Load(), "the late grant must be returned exactly once on Close")
	require.Zero(t, outstanding.Load())
	require.Zero(t, instance.Diagnostics().Builds)
}

// Close during the factory build: the late generation must be discarded (closed, not published)
// and the admission permit must be released exactly once.
func TestDeferredBuildAdmissionCloseDuringFactoryDiscardsLatePublish(t *testing.T) {
	var builds, releases, outstanding atomic.Int32
	enteredFactory := make(chan struct{})
	allowFactory := make(chan struct{})
	var built *fakeDevice
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		close(enteredFactory)
		<-allowFactory
		built = &fakeDevice{}
		return built, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		outstanding.Add(1)
		var once atomic.Bool
		return func() {
			if once.CompareAndSwap(false, true) {
				releases.Add(1)
				outstanding.Add(-1)
			}
		}, nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := instance.DialContext(context.Background(), N.NetworkTCP, deferredAdmissionAddress())
		done <- err
	}()
	select {
	case <-enteredFactory:
	case <-time.After(2 * time.Second):
		t.Fatal("factory never started")
	}

	require.NoError(t, instance.Close())
	close(allowFactory)
	select {
	case err := <-done:
		require.ErrorIs(t, err, errDeviceClosed)
	case <-time.After(2 * time.Second):
		t.Fatal("DialContext did not return after Close during factory build")
	}
	require.EqualValues(t, 1, builds.Load())
	require.EqualValues(t, 1, releases.Load(), "the permit is released exactly once after the late publish is discarded")
	require.Zero(t, outstanding.Load())
	require.False(t, instance.Built(), "a generation completed after Close must not be published")
	require.Zero(t, instance.Diagnostics().Builds)
	require.NotNil(t, built)
	require.EqualValues(t, 1, built.closed.Load(), "the late generation must be closed, not leaked")
}

// A second same-device demand queued behind the first caller's admission wait must be able to
// stop waiting on its own ctx cancel; it must not reach admission or the factory.
func TestDeferredBuildAdmissionQueuedDialCancelWhileFirstWaits(t *testing.T) {
	var acquires, builds atomic.Int32
	entered := make(chan struct{})
	instance := newTestDeferred(t, func(Options) (Device, error) {
		builds.Add(1)
		return &fakeDevice{}, nil
	})
	instance.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		acquires.Add(1)
		close(entered)
		<-ctx.Done()
		return nil, ctx.Err()
	})
	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()
	firstDone := make(chan error, 1)
	go func() {
		_, err := instance.DialContext(firstCtx, N.NetworkTCP, deferredAdmissionAddress())
		firstDone <- err
	}()
	select {
	case <-entered:
	case <-time.After(2 * time.Second):
		t.Fatal("first dial never entered admission")
	}

	secondCtx, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()
	secondDone := make(chan error, 1)
	go func() {
		_, err := instance.DialContext(secondCtx, N.NetworkTCP, deferredAdmissionAddress())
		secondDone <- err
	}()
	time.Sleep(30 * time.Millisecond) // let the second dial reach buildAccess
	cancelSecond()
	select {
	case err := <-secondDone:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(500 * time.Millisecond):
		cancelFirst()
		t.Fatal("queued second dial with canceled ctx stayed blocked behind the first admission wait")
	}
	require.EqualValues(t, 1, acquires.Load(), "the queued canceled caller must not reach admission")
	require.Zero(t, builds.Load())

	cancelFirst()
	select {
	case err := <-firstDone:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("first canceled dial did not return")
	}
	require.EqualValues(t, 1, acquires.Load())
	require.Zero(t, builds.Load())
}
