//go:build with_quic

package masque

import (
	"context"
	"runtime"
	"testing"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

// The lifecycle scope is cancelled while the build admission waits; the scope cleanup then
// releases the occupied heavy-build permit and waits for the inbound demand to finish. The
// lifecycle cancellation reaches the owner ctx only through an asynchronous AfterFunc. A permit
// granted in that window must be returned exactly once at the device's direct handoff check;
// the device must NOT build. Single-processor loop makes the race window reproducible.
func TestLifecycleCancelAtRealGrantHandoffZeroBuilds(t *testing.T) {
	defer runtime.GOMAXPROCS(runtime.GOMAXPROCS(1))
	late := 0
	for i := 0; i < 100; i++ {
		endpoint, scope := newCostEndpoint(t, baseCostOptions())
		facade := deferredOf(t, endpoint)
		manager := outbound.NewManager(nil, nil, "")
		manager.SetDeferredReclaimPolicy(outbound.DeferredReclaimPolicy{
			MaxExpandedPerUnit: map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1},
		})
		hold, err := manager.AcquireHeavyExpansionBuild(context.Background())
		require.NoError(t, err)
		done := make(chan struct{})
		closed := make(chan error, 1)
		scope.Add(func() error {
			hold()
			<-done
			return nil
		})
		facade.(interface {
			SetBuildAdmission(func(context.Context) (func(), error))
		}).SetBuildAdmission(func(ctx context.Context) (func(), error) {
			go func() { closed <- scope.Close() }()
			return manager.AcquireHeavyExpansionBuild(ctx)
		})
		packet := buf.NewSize(20)
		_ = facade.WriteInboundBuffers([]*buf.Buffer{packet})
		packet.Release()
		close(done)
		require.NoError(t, <-closed)
		if facade.Diagnostics().Builds != 0 {
			late++
		}
	}
	require.Zero(t, late, "a lifecycle-cancelled endpoint built a device after a racing grant")
}
