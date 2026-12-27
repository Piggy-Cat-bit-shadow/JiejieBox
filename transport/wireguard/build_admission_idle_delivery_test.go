package wireguard

// Regression for the fixed-Codex batch34 liveness finding: a previously published, released and
// resumed endpoint queues for a traffic rebuild while holding buildAccess in admission. Idle
// delivery must cancel only that admission wait and return promptly, without waiting for unrelated
// capacity, and the aborted rebuild must not later publish stale.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/stretchr/testify/require"
)

func TestAHeavyBuildAdmissionIdleDeliveryDuringQueuedTrafficRebuild(t *testing.T) {
	holder := lazySinglePeerEndpoint(t, "r227-idle-holder")
	queued := lazySinglePeerEndpoint(t, "r227-idle-queued")
	require.NoError(t, holder.Start(false))
	require.NoError(t, queued.Start(false))
	manager := outbound.NewManager(nil, &admittedEndpointManager{endpoints: []adapter.Endpoint{
		&admittedEndpoint{Endpoint: holder, tag: "r227-idle-holder"},
		&admittedEndpoint{Endpoint: queued, tag: "r227-idle-queued"},
	}}, "")
	policy := outbound.ProductionDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}
	manager.SetDeferredReclaimPolicy(policy)

	// queued is the previously published, released and resumed endpoint from the reported probe.
	releaseQueued, err := queued.beginUse(context.Background())
	require.NoError(t, err)
	releaseQueued()
	require.True(t, queued.HeavyChainState().Published)
	require.True(t, queued.EvictHeavyChain())
	state := queued.HeavyChainState()
	require.False(t, state.Published)
	require.True(t, state.Released)
	queued.SetIdle(false)
	require.False(t, queued.suspended.Load())

	// The live holder owns the whole heavy capacity.
	holder.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)
	releaseHolder, err := holder.beginUse(context.Background())
	require.NoError(t, err)
	defer releaseHolder()
	require.True(t, holder.HeavyChainState().Published)
	require.Equal(t, 1, holder.HeavyChainState().ActiveUses)

	entered := make(chan struct{})
	queued.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		close(entered)
		return manager.AcquireHeavyExpansionBuild(ctx)
	})
	buildDone := make(chan struct{})
	go func() {
		queued.rebuildOnTrafficDemand()
		close(buildDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("traffic build did not enter admission")
	}

	idleDone := make(chan struct{})
	go func() {
		queued.SetIdle(true)
		close(idleDone)
	}()
	select {
	case <-idleDone:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("SetIdle(true) blocked behind an outstanding admission wait")
	}
	// The queued rebuild observed the interrupt and returned on its own; it must neither wait for
	// capacity nor publish after idle won.
	select {
	case <-buildDone:
	case <-time.After(time.Second):
		t.Fatal("interrupted queued rebuild did not stop after idle delivery")
	}
	require.True(t, queued.suspended.Load())
	state = queued.HeavyChainState()
	require.False(t, state.Published, "an interrupted rebuild must not publish stale")
	require.True(t, state.Released)
	require.Equal(t, 0, state.ActiveUses)
	require.Zero(t, manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit).Building)
	require.NoError(t, queued.Close())
}

func TestAHeavyBuildAdmissionIdleDeliveryInterruptsQueuedDial(t *testing.T) {
	holder := lazySinglePeerEndpoint(t, "r227-idle-dial-holder")
	queued := lazySinglePeerEndpoint(t, "r227-idle-dial-queued")
	require.NoError(t, holder.Start(false))
	require.NoError(t, queued.Start(false))
	manager := outbound.NewManager(nil, &admittedEndpointManager{endpoints: []adapter.Endpoint{
		&admittedEndpoint{Endpoint: holder, tag: "r227-idle-dial-holder"},
		&admittedEndpoint{Endpoint: queued, tag: "r227-idle-dial-queued"},
	}}, "")
	policy := outbound.ProductionDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}
	manager.SetDeferredReclaimPolicy(policy)
	holder.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)
	releaseHolder, err := holder.beginUse(context.Background())
	require.NoError(t, err)
	defer releaseHolder()

	entered := make(chan struct{})
	queued.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		close(entered)
		return manager.AcquireHeavyExpansionBuild(ctx)
	})
	buildDone := make(chan error, 1)
	go func() {
		release, acquireErr := queued.beginUse(context.Background())
		if acquireErr == nil {
			release()
		}
		buildDone <- acquireErr
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("queued dial did not enter admission")
	}
	idleDone := make(chan struct{})
	go func() {
		queued.SetIdle(true)
		close(idleDone)
	}()
	select {
	case <-idleDone:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("SetIdle(true) blocked behind a queued dial's admission wait")
	}
	select {
	case acquireErr := <-buildDone:
		require.ErrorIs(t, acquireErr, context.Canceled)
	case <-time.After(time.Second):
		t.Fatal("queued dial did not stop after idle interrupted its admission wait")
	}
	require.True(t, queued.suspended.Load())
	require.False(t, queued.HeavyChainState().Published, "cancelled queued dial must not publish stale")
	require.Equal(t, 0, queued.HeavyChainState().ActiveUses)
	require.Zero(t, manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit).Building)
}
