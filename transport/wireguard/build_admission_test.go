package wireguard

// R3-B67 / R2-27: heavy lazy builds are admitted against the residency budget, not only the
// published sweep. These transport-level tests pin the hook's behaviour on every build site:
// eleven concurrent first builds/rebuilds reach the gate with at most four inside buildDevice,
// failures release, a queued caller's cancel releases, and Close unblocks a queued build.

import (
	"context"
	"errors"
	"fmt"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

type heavyBuildGate struct {
	slots    chan struct{}
	acquired atomic.Int32
	released atomic.Int32
	peak     atomic.Int32
	waiters  atomic.Int32
}

func newHeavyBuildGate(limit int) *heavyBuildGate {
	return &heavyBuildGate{slots: make(chan struct{}, limit)}
}

func (g *heavyBuildGate) Acquire(ctx context.Context) (func(), error) {
	g.waiters.Add(1)
	defer g.waiters.Add(-1)
	select {
	case g.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	g.acquired.Add(1)
	for {
		current := int32(len(g.slots))
		peak := g.peak.Load()
		if current <= peak || g.peak.CompareAndSwap(peak, current) {
			break
		}
	}
	var once sync.Once
	return func() {
		once.Do(func() {
			g.released.Add(1)
			<-g.slots
		})
	}, nil
}

func (g *heavyBuildGate) inUse() int { return len(g.slots) }

type admissionBuildRig struct {
	gate      *heavyBuildGate
	entered   chan struct{}
	allow     chan struct{}
	inBuild   atomic.Int32
	peakBuild atomic.Int32
}

func newAdmissionBuildRig(limit, endpoints int) *admissionBuildRig {
	return &admissionBuildRig{
		gate:    newHeavyBuildGate(limit),
		entered: make(chan struct{}, endpoints),
		allow:   make(chan struct{}, endpoints),
	}
}

func (r *admissionBuildRig) hook() error {
	current := r.inBuild.Add(1)
	for {
		peak := r.peakBuild.Load()
		if current <= peak || r.peakBuild.CompareAndSwap(peak, current) {
			break
		}
	}
	r.entered <- struct{}{}
	<-r.allow
	r.inBuild.Add(-1)
	return nil
}

func (r *admissionBuildRig) install(endpoints []*Endpoint) {
	for _, endpoint := range endpoints {
		endpoint.buildDeviceHook = r.hook
		endpoint.SetBuildAdmission(r.gate.Acquire)
	}
}

func (r *admissionBuildRig) runAll(t *testing.T, endpoints []*Endpoint) {
	t.Helper()
	type result struct {
		release func()
		err     error
	}
	results := make(chan result, len(endpoints))
	for _, endpoint := range endpoints {
		go func(endpoint *Endpoint) {
			release, err := endpoint.beginUse(context.Background())
			results <- result{release: release, err: err}
		}(endpoint)
	}
	remaining := len(endpoints)
	limit := cap(r.gate.slots)
	for remaining > 0 {
		wave := min(limit, remaining)
		for i := 0; i < wave; i++ {
			select {
			case <-r.entered:
			case <-time.After(5 * time.Second):
				t.Fatalf("only %d/%d builds entered the %d-slot gate", i, wave, limit)
			}
		}
		select {
		case <-r.entered:
			t.Fatalf("more than the %d-slot cap entered buildDevice", limit)
		case <-time.After(80 * time.Millisecond):
		}
		for i := 0; i < wave; i++ {
			r.allow <- struct{}{}
		}
		for i := 0; i < wave; i++ {
			select {
			case completed := <-results:
				require.NoError(t, completed.err)
				require.NotNil(t, completed.release)
				completed.release()
			case <-time.After(5 * time.Second):
				t.Fatal("an admitted build did not complete")
			}
		}
		remaining -= wave
	}
}

func TestAHeavyBuildAdmissionCapsElevenColdLazyFirstBuilds(t *testing.T) {
	const endpointCount = 11
	const limit = 4
	rig := newAdmissionBuildRig(limit, endpointCount)
	endpoints := make([]*Endpoint, endpointCount)
	for index := range endpoints {
		endpoint := lazySinglePeerEndpoint(t, fmt.Sprintf("wg-admitted-cold-%02d", index))
		require.NoError(t, endpoint.Start(false))
		require.True(t, endpoint.HeavyChainState().Released)
		require.False(t, endpoint.HeavyChainState().Published)
		endpoints[index] = endpoint
	}
	rig.install(endpoints)
	rig.runAll(t, endpoints)

	require.Equal(t, limit, int(rig.peakBuild.Load()), "buildDevice must never contain more than the cap")
	require.Equal(t, limit, int(rig.gate.peak.Load()))
	require.EqualValues(t, endpointCount, rig.gate.acquired.Load())
	require.EqualValues(t, endpointCount, rig.gate.released.Load())
	require.Zero(t, rig.gate.inUse())
	for index, endpoint := range endpoints {
		state := endpoint.HeavyChainState()
		require.True(t, state.Published, "endpoint %d was not published", index)
		require.False(t, state.Released)
		require.Equal(t, 0, state.ActiveUses)
	}
}

func TestAHeavyBuildAdmissionCapsElevenReleasedChainRebuilds(t *testing.T) {
	const endpointCount = 11
	const limit = 4
	endpoints := make([]*Endpoint, endpointCount)
	for index := range endpoints {
		endpoint := lazySinglePeerEndpoint(t, fmt.Sprintf("wg-admitted-rebuild-%02d", index))
		require.NoError(t, endpoint.Start(false))
		release, err := endpoint.beginUse(context.Background())
		require.NoError(t, err)
		release()
		require.True(t, endpoint.HeavyChainState().Published)
		require.True(t, endpoint.EvictHeavyChain(), "the idle chain must be releasable")
		state := endpoint.HeavyChainState()
		require.False(t, state.Published)
		require.True(t, state.Released)
		endpoints[index] = endpoint
	}
	rig := newAdmissionBuildRig(limit, endpointCount)
	rig.install(endpoints)
	rig.runAll(t, endpoints)
	require.Equal(t, limit, int(rig.peakBuild.Load()), "rebuildDevice must never contain more than the cap")
	require.EqualValues(t, endpointCount, rig.gate.acquired.Load())
	require.Zero(t, rig.gate.inUse())
	for index, endpoint := range endpoints {
		require.True(t, endpoint.HeavyChainState().Published, "endpoint %d was not rebuilt", index)
	}
}

func TestAHeavyBuildAdmissionReleasesOnFailureAndCancelWithoutLeak(t *testing.T) {
	holder := lazySinglePeerEndpoint(t, "wg-admitted-holder")
	queued := lazySinglePeerEndpoint(t, "wg-admitted-queued")
	require.NoError(t, holder.Start(false))
	require.NoError(t, queued.Start(false))
	gate := newHeavyBuildGate(1)
	holder.SetBuildAdmission(gate.Acquire)
	queued.SetBuildAdmission(gate.Acquire)

	// A failed build returns its rung; the next demand is admitted and builds.
	injected := errors.New("injected heavy build failure")
	var failures atomic.Int32
	holder.buildDeviceHook = func() error {
		if failures.Add(1) == 1 {
			return injected
		}
		return nil
	}
	_, err := holder.beginUse(context.Background())
	require.ErrorIs(t, err, injected)
	require.Equal(t, 0, gate.inUse(), "failed build leaked its admission")
	release, err := holder.beginUse(context.Background())
	require.NoError(t, err)
	release()
	require.Equal(t, 0, gate.inUse())
	require.True(t, holder.HeavyChainState().Published)

	// A second endpoint is queued behind a live build. Its caller cancels: it must return the
	// cancellation, never enter buildDevice, and never hold the slot.
	entered := make(chan struct{}, 1)
	unblock := make(chan struct{})
	holder.buildDeviceHook = func() error {
		entered <- struct{}{}
		<-unblock
		return nil
	}
	var queuedBuilds atomic.Int32
	queued.buildDeviceHook = func() error {
		queuedBuilds.Add(1)
		return nil
	}
	// Evict the holder so it rebuilds through the admitted path and parks inside buildDevice.
	require.True(t, holder.EvictHeavyChain())
	holderDone := make(chan error, 1)
	go func() {
		release, acquireErr := holder.beginUse(context.Background())
		if acquireErr == nil {
			release()
		}
		holderDone <- acquireErr
	}()
	select {
	case <-entered:
	case <-time.After(3 * time.Second):
		t.Fatal("holder did not enter its admitted build")
	}
	require.Equal(t, 1, gate.inUse())

	cancelCtx, cancel := context.WithCancel(context.Background())
	queuedDone := make(chan error, 1)
	go func() {
		_, acquireErr := queued.beginUse(cancelCtx)
		queuedDone <- acquireErr
	}()
	require.Eventually(t, func() bool { return gate.waiters.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
	cancel()
	select {
	case cancelErr := <-queuedDone:
		require.ErrorIs(t, cancelErr, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("cancel did not unblock the queued build")
	}
	require.Zero(t, queuedBuilds.Load(), "cancelled queued demand must not enter buildDevice")
	require.False(t, queued.HeavyChainState().Published)
	require.Equal(t, 1, gate.inUse(), "the holder alone keeps the single slot")

	// Close of a different queued endpoint must unblock it with os.ErrClosed and no build.
	require.Eventually(t, func() bool { return gate.waiters.Load() == 0 }, 2*time.Second, 5*time.Millisecond)
	closeIdle := lazySinglePeerEndpoint(t, "wg-admitted-close")
	require.NoError(t, closeIdle.Start(false))
	closeIdle.SetBuildAdmission(gate.Acquire)
	var closeBuilds atomic.Int32
	closeIdle.buildDeviceHook = func() error {
		closeBuilds.Add(1)
		return nil
	}
	closeDone := make(chan error, 1)
	go func() {
		_, acquireErr := closeIdle.beginUse(context.Background())
		closeDone <- acquireErr
	}()
	require.Eventually(t, func() bool { return gate.waiters.Load() == 1 }, 2*time.Second, 5*time.Millisecond)
	require.NoError(t, closeIdle.Close())
	select {
	case closeErr := <-closeDone:
		require.ErrorIs(t, closeErr, os.ErrClosed)
	case <-time.After(3 * time.Second):
		t.Fatal("Close did not unblock the queued build")
	}
	require.Zero(t, closeBuilds.Load(), "closed queued demand must not enter buildDevice")
	require.Equal(t, 1, gate.inUse())
	require.EqualValues(t, 0, gate.waiters.Load())

	close(unblock)
	select {
	case holderErr := <-holderDone:
		require.NoError(t, holderErr)
	case <-time.After(3 * time.Second):
		t.Fatal("holder did not finish after unblocking")
	}
	require.Equal(t, 0, gate.inUse(), "every admitted build released exactly once")
	require.EqualValues(t, gate.acquired.Load(), gate.released.Load())
}
