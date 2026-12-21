package hysteria

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/trafficclass"

	"github.com/stretchr/testify/require"
)

// Hysteria1 uses the same Guard.AdmitCreation hook as hysteria2/TUIC; its shared
// offer copies the caller's lease pointer in newOfferContext. Pin that a stale
// lease cannot skip admission through this protocol's wrapper and that the copied
// interactive class is used for the fresh fallback.
func TestR16HysteriaStaleLeaseDoesNotSkipAdmission(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 0, Wait: 100 * time.Millisecond, InteractiveReserve: 1,
	}, nil)
	interactive := trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive)
	var stale context.Context
	require.NoError(t, guard.AdmitCreation(interactive, "outer", func(ctx context.Context) error {
		stale = ctx
		return nil
	}))
	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	defer held.Release()
	hook := admitCreation(guard, "hysteria/test")
	require.NotNil(t, hook)
	ran := false
	require.NoError(t, hook(stale, func(innerCtx context.Context) error {
		require.True(t, resourceguard.HasHeldPermit(innerCtx))
		ran = true
		return nil
	}))
	require.True(t, ran, "stale interactive lease must fresh-acquire through the reserve")
	require.Equal(t, 3, int(guard.Stats().Gate.Requested))
	require.Equal(t, 3, int(guard.Stats().Gate.Admitted))
	require.Equal(t, 1, guard.Stats().Gate.Inflight)
}
