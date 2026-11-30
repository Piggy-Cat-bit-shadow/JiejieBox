//go:build with_naive_outbound

package naive

import (
	"context"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/cronet-go"
	"github.com/stretchr/testify/require"
)

// Codex round 4 (R4-NAIVE-01/02) found two defects in the first version of the engine lease:
//
//   - the lease was a value whose release closure was copied with it, so releasing a copy returned a
//     second admission - and the admission it returned could belong to a DIFFERENT live tunnel,
//     letting the idle walk detach an engine that tunnel was still using. Releasing the same handle
//     from two goroutines was also a plain data race on the field.
//   - the start log re-queried Engine().Version() AFTER acquire returned, i.e. on a handle a
//     concurrent teardown may already have destroyed.
//
// These tests pin both fixes on the lease machinery itself (ensureEngineLease), which is why they can
// run against the fake engine: every handle of one lease shares a single release, that release returns
// exactly one admission, and the version is read once inside the publish section.

func useCount(outbound *Outbound) int {
	outbound.useAccess.Lock()
	defer outbound.useAccess.Unlock()
	return outbound.inUse
}

// leaseHandle builds the public handle around a shared state the test already owns, which is exactly
// what copying an EngineLease produces.
func leaseHandle(state *engineLeaseState) *EngineLease {
	return &EngineLease{state: state}
}

func TestAuditLeaseCopyReleasesExactlyOnce(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	_, state, _, _, leaseError := outbound.ensureEngineLease(context.Background())
	require.NoError(t, leaseError)
	require.Equal(t, 1, useCount(outbound), "the lease holds one dial admission")
	require.NotNil(t, state)

	tunnel, dialError := dialTestTunnel(t, outbound)
	require.NoError(t, dialError)
	require.Equal(t, 2, useCount(outbound), "the lease and the tunnel each hold one")

	// The audit's counterexample: release a COPY of the handle while the tunnel is open. A copied
	// release must not return the tunnel's admission.
	original := leaseHandle(state)
	duplicate := leaseHandle(state)
	original.Release()
	require.Equal(t, 1, useCount(outbound),
		"releasing one handle returned the live tunnel's admission as well")

	// With the tunnel still open, the idle walk must not be able to detach the engine.
	outbound.CloseIdleConnections()
	// Client() is the concrete *cronet.NaiveClient accessor and the fake is not one, so residency is
	// read from the holder counters here.
	require.True(t, outbound.primary.stats().resident, "the idle walk closed the engine with a live tunnel")
	require.Zero(t, lifecycleCloseCount(factory.engineAt(0)), "the engine was closed with a live tunnel")

	duplicate.Release()
	require.Equal(t, 1, useCount(outbound),
		"a copied handle released twice stole the tunnel's admission")
	require.Zero(t, lifecycleCloseCount(factory.engineAt(0)))

	require.NoError(t, tunnel.Close())
	require.Equal(t, 0, useCount(outbound))
	outbound.CloseIdleConnections()
	require.False(t, outbound.primary.stats().resident)
	require.Equal(t, 1, lifecycleCloseCount(factory.engineAt(0)), "the idle walk must release it once")
}

func TestAuditLeaseParallelRelease(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	_, state, _, _, leaseError := outbound.ensureEngineLease(context.Background())
	require.NoError(t, leaseError)
	require.Equal(t, 1, useCount(outbound))
	lease := leaseHandle(state)

	const callers = 16
	var waitGroup sync.WaitGroup
	for index := 0; index < callers; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			lease.Release()
		}()
	}
	waitGroup.Wait()

	require.Equal(t, 0, useCount(outbound), "concurrent releases must return exactly one admission")
	// The shared release performs the retired close, so the engine goes away exactly once.
	require.NoError(t, outbound.shutdown())
	require.Equal(t, 1, lifecycleCloseCount(factory.engineAt(0)))
}

func TestAuditLeaseFailureBalancesAdmission(t *testing.T) {
	factory := newLifecycleFactory()
	factory.failures = 1
	outbound := newEngineTestOutbound(factory)

	_, _, _, _, failureError := outbound.ensureEngineLease(context.Background())
	require.Error(t, failureError)
	require.Equal(t, 0, useCount(outbound), "a failed lease left its admission behind")

	_, state, _, _, leaseError := outbound.ensureEngineLease(context.Background())
	require.NoError(t, leaseError, "a failed start must be retried, not cached")
	require.Equal(t, 1, useCount(outbound))
	leaseHandle(state).Release()
	require.Equal(t, 0, useCount(outbound))

	// After the terminal close the outbound refuses before taking an admission.
	require.NoError(t, outbound.shutdown())
	_, _, _, _, closedError := outbound.ensureEngineLease(context.Background())
	require.ErrorIs(t, closedError, net.ErrClosed)
	require.Equal(t, 0, useCount(outbound), "a refused lease took an admission")
}

// countVersionReads installs a counting version seam for one test and returns the counter.
func countVersionReads(t *testing.T) *int {
	t.Helper()
	original := engineVersionOf
	calls := 0
	engineVersionOf = func(client naiveEngine) string {
		calls++
		return "audit-version"
	}
	t.Cleanup(func() { engineVersionOf = original })
	return &calls
}

// stubConcreteClient lets the diagnostic accessors run against the fake engine. The returned client is
// nil, which is fine: these tests assert the version reads, not the pointer.
func stubConcreteClient(t *testing.T) {
	t.Helper()
	original := asCronetClient
	asCronetClient = func(engine naiveEngine) (*cronet.NaiveClient, bool) { return nil, true }
	t.Cleanup(func() { asCronetClient = original })
}

// Every start log line prints the version snapshot acquireWithVersion took inside the publish section.
// Re-querying the engine there would be a native call on a handle a teardown may already have
// destroyed (R4-NAIVE-02), so each of the three logging paths is pinned to exactly one read, and none
// afterwards.
func TestAuditVersionSnapshotTakenOnce(t *testing.T) {
	t.Run("EnsureClientLease", func(t *testing.T) {
		calls := countVersionReads(t)
		stubConcreteClient(t)
		factory := newLifecycleFactory()
		outbound := newEngineTestOutbound(factory)

		lease, leaseError := outbound.EnsureClientLease(context.Background())
		require.NoError(t, leaseError)
		require.Equal(t, 1, *calls, "the lease start log re-queried the engine version")
		require.Equal(t, "audit-version", outbound.primary.stats().version)

		require.NoError(t, outbound.shutdown())
		require.Equal(t, 1, *calls, "the teardown path queried the engine version through the handle")
		lease.Release()
		require.Equal(t, 1, *calls, "the release path queried the engine version through the handle")
	})

	t.Run("EnsureClient", func(t *testing.T) {
		calls := countVersionReads(t)
		stubConcreteClient(t)
		factory := newLifecycleFactory()
		outbound := newEngineTestOutbound(factory)

		_, ensureError := outbound.EnsureClient(context.Background())
		require.NoError(t, ensureError)
		require.Equal(t, 1, *calls, "the EnsureClient start log re-queried the engine version")
		require.NoError(t, outbound.shutdown())
		require.Equal(t, 1, *calls, "teardown after EnsureClient queried the engine version")
	})

	t.Run("FirstDial", func(t *testing.T) {
		calls := countVersionReads(t)
		factory := newLifecycleFactory()
		outbound := newEngineTestOutbound(factory)

		tunnel, dialError := dialTestTunnel(t, outbound)
		require.NoError(t, dialError)
		require.Equal(t, 1, *calls, "the first-dial start log re-queried the engine version")
		require.NoError(t, tunnel.Close())
		require.Equal(t, 1, *calls)
	})
}

// Codex asked for the teardown barrier explicitly: park the version read (which happens inside the
// publish critical section), start a teardown, and prove the teardown cannot destroy the engine while
// that section is still running. The two orderings that follow are both legal - the lease either wins
// the lock (the close is then retired to its Release) or the teardown wins (the lease is refused) -
// and in both cases nothing may be destroyed under the section, the engine is closed exactly once,
// and the admission balances to zero.
func TestAuditVersionReadHoldsOffTeardown(t *testing.T) {
	entered := make(chan struct{})
	unblock := make(chan struct{})
	original := engineVersionOf
	engineVersionOf = func(client naiveEngine) string {
		close(entered)
		<-unblock
		return "audit-version"
	}
	defer func() { engineVersionOf = original }()
	stubConcreteClient(t)

	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	type leaseOutcome struct {
		lease *EngineLease
		err   error
	}
	leaseResult := make(chan leaseOutcome, 1)
	go func() {
		lease, leaseError := outbound.EnsureClientLease(context.Background())
		leaseResult <- leaseOutcome{lease: lease, err: leaseError}
	}()
	select {
	case <-entered:
	case <-time.After(10 * time.Second):
		t.Fatal("the version read never started")
	}

	shutdownDone := make(chan error, 1)
	go func() { shutdownDone <- outbound.shutdown() }()
	select {
	case <-shutdownDone:
		t.Fatal("teardown completed while the publish section still held the holder lock")
	case <-time.After(200 * time.Millisecond):
	}
	require.Zero(t, lifecycleCloseCount(factory.engineAt(0)),
		"the engine was destroyed while its publish section was still reading the version")

	close(unblock)
	require.NoError(t, <-shutdownDone)

	outcome := <-leaseResult
	if outcome.err != nil {
		require.ErrorIs(t, outcome.err, net.ErrClosed,
			"a lease that lost the race must be refused with net.ErrClosed")
	} else {
		require.NotNil(t, outcome.lease, "a successful lease must hand out a handle")
		require.Zero(t, lifecycleCloseCount(factory.engineAt(0)),
			"the retired close must wait for the lease release")
		outcome.lease.Release()
	}
	require.Equal(t, 0, useCount(outbound), "the admission must balance in both orderings")
	require.Equal(t, 1, lifecycleCloseCount(factory.engineAt(0)),
		"the engine the section started must be closed exactly once")
}

// A lease call whose client cannot be handed out (the concrete-client assertion fails) must release
// both the pin and the admission. Leaving either behind keeps an engine alive for a diagnostic call
// that could not succeed - Codex's round-5 probe caught exactly that residual pin when the cleanup was
// deleted and the suite still passed, so this assertion is now part of the committed regression.
func TestAuditLeaseTypeMismatchReleasesAdmission(t *testing.T) {
	original := asCronetClient
	asCronetClient = func(engine naiveEngine) (*cronet.NaiveClient, bool) { return nil, false }
	t.Cleanup(func() { asCronetClient = original })

	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	_, leaseError := outbound.EnsureClientLease(context.Background())
	require.Error(t, leaseError)
	require.Equal(t, 0, useCount(outbound), "a refused lease left its admission behind")

	// Nothing may still be pinned: the idle walk has to be able to release the engine the failed call
	// started. If the cleanup were skipped, inFlight would keep detachIdle refusing and this fails.
	outbound.CloseIdleConnections()
	require.False(t, outbound.primary.stats().resident,
		"the refused lease left the engine pinned so the idle walk could not release it")
	require.Equal(t, 1, lifecycleCloseCount(factory.engineAt(0)))
}
