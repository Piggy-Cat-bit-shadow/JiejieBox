package wireguard

// Regression for the batch38 single-processor grant race: idle/Close cancellation via
// context.AfterFunc may not have reached the derived admission context when the Manager's
// pressure callback runs and the Manager proceeds to inventory and grant. The synchronous
// handoff checks the cancellation SOURCES (wait.ctx and buildStopCtx), releases the grant once,
// and returns without building or publishing.

import (
	"context"
	"os"
	"runtime"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/stretchr/testify/require"
)

func TestAHeavyBuildAdmissionCancelWaitBeforeManagerGrant(t *testing.T) {
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	queued := lazySinglePeerEndpoint(t, "r227-cancel-before-grant")
	require.NoError(t, queued.Start(false))
	manager := outbound.NewManager(nil, &admittedEndpointManager{endpoints: []adapter.Endpoint{
		&admittedEndpoint{Endpoint: queued, tag: "r227-cancel-before-grant"},
	}}, "")
	policy := outbound.ProductionDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}
	manager.SetDeferredReclaimPolicy(policy)
	// Interrupt at the same point as idle delivery, before inventory and the grant. The
	// AfterFunc derived admissionCtx cancellation may still be pending on one processor.
	var interrupts atomic.Int32
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		if interrupts.Add(1) == 1 {
			queued.cancelBuildAdmissionWait()
		}
		return resourceguard.LevelNormal
	})
	queued.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)
	builds := 0
	queued.buildDeviceHook = func() error {
		builds++
		return nil
	}
	release, err := queued.beginUse(context.Background())
	if release != nil {
		release()
	}
	t.Logf("err=%v builds=%d published=%t", err, builds, queued.HeavyChainState().Published)
	require.ErrorIs(t, err, context.Canceled)
	require.Zero(t, builds, "a wait cancelled before grant must never start buildDevice")
	require.False(t, queued.HeavyChainState().Published)
	require.Equal(t, 0, queued.HeavyChainState().ActiveUses)
	require.Zero(t, manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit).Building)
}

func TestAHeavyBuildAdmissionCloseBeforeManagerGrantReleasesReservation(t *testing.T) {
	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)
	queued := lazySinglePeerEndpoint(t, "r227-close-before-grant")
	require.NoError(t, queued.Start(false))
	manager := outbound.NewManager(nil, &admittedEndpointManager{endpoints: []adapter.Endpoint{
		&admittedEndpoint{Endpoint: queued, tag: "r227-close-before-grant"},
	}}, "")
	policy := outbound.ProductionDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}
	manager.SetDeferredReclaimPolicy(policy)
	var interrupts atomic.Int32
	manager.SetDeferredReclaimPressure(func(context.Context) resourceguard.Level {
		if interrupts.Add(1) == 1 {
			queued.buildStopCancel()
		}
		return resourceguard.LevelNormal
	})
	queued.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)
	builds := 0
	queued.buildDeviceHook = func() error {
		builds++
		return nil
	}
	release, err := queued.beginUse(context.Background())
	if release != nil {
		release()
	}
	t.Logf("err=%v builds=%d published=%t", err, builds, queued.HeavyChainState().Published)
	require.ErrorIs(t, err, os.ErrClosed)
	require.Zero(t, builds, "a Close cancelled before grant must never start buildDevice")
	require.False(t, queued.HeavyChainState().Published)
	require.Equal(t, 0, queued.HeavyChainState().ActiveUses)
	require.Zero(t, manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit).Building)
}
