package wireguard

// Regression for the independent verification blocker: the first waiter owns buildAccess while
// it waits in Manager admission, so a second public DialContext to the SAME endpoint must still
// observe its own cancelled context. Cancelling it must not disturb the first waiter, consume an
// admission reservation or leak a use.

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

func TestAHeavyBuildAdmissionCancelSecondSameEndpointDialPromptly(t *testing.T) {
	holder := lazySinglePeerEndpoint(t, "r227-same-endpoint-holder")
	queued := lazySinglePeerEndpoint(t, "r227-same-endpoint-queued")
	require.NoError(t, holder.Start(false))
	require.NoError(t, queued.Start(false))
	partition := &admittedEndpointManager{endpoints: []adapter.Endpoint{
		&admittedEndpoint{Endpoint: holder, tag: "r227-same-endpoint-holder"},
		&admittedEndpoint{Endpoint: queued, tag: "r227-same-endpoint-queued"},
	}}
	manager := outbound.NewManager(nil, partition, "")
	policy := outbound.ProductionDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}
	manager.SetDeferredReclaimPolicy(policy)
	holder.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)

	var queuedAdmissions atomic.Int32
	firstEntered := make(chan struct{})
	var enteredOnce sync.Once
	queued.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		queuedAdmissions.Add(1)
		enteredOnce.Do(func() { close(firstEntered) })
		return manager.AcquireHeavyExpansionBuild(ctx)
	})

	holderRelease, err := holder.beginUse(context.Background())
	require.NoError(t, err)
	require.True(t, holder.HeavyChainState().Published)
	require.Equal(t, 1, holder.HeavyChainState().ActiveUses)
	holderReleased := false
	releaseHolder := func() {
		if !holderReleased {
			holderReleased = true
			holderRelease()
		}
	}
	t.Cleanup(releaseHolder)

	firstCtx, cancelFirst := context.WithCancel(context.Background())
	defer cancelFirst()
	firstDone := make(chan error, 1)
	go func() {
		release, acquireErr := queued.beginUse(firstCtx)
		if acquireErr == nil {
			release()
		}
		firstDone <- acquireErr
	}()
	select {
	case <-firstEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("first queued dial did not enter the Manager")
	}
	require.EqualValues(t, 1, queuedAdmissions.Load())
	select {
	case firstErr := <-firstDone:
		t.Fatalf("first queued dial returned while the cap was held: %v", firstErr)
	case <-time.After(50 * time.Millisecond):
	}
	require.Zero(t, manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit).Building)

	// The second public DialContext of the SAME endpoint has an already cancelled context. It
	// must return promptly while the first waiter still owns buildAccess inside admission.
	canceledCtx, cancelSecond := context.WithCancel(context.Background())
	cancelSecond()
	secondDone := make(chan error, 1)
	go func() {
		conn, dialErr := queued.DialContext(canceledCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("10.0.0.9", 80))
		if dialErr == nil {
			_ = conn.Close()
		}
		secondDone <- dialErr
	}()
	select {
	case secondErr := <-secondDone:
		require.ErrorIs(t, secondErr, context.Canceled)
	case <-time.After(300 * time.Millisecond):
		t.Fatal("cancelled second DialContext blocked behind the first waiter's buildAccess/admission")
	}
	require.EqualValues(t, 1, queuedAdmissions.Load(), "cancelled second caller must not reach admission")
	require.False(t, queued.HeavyChainState().Published)

	// The same must hold when the second caller starts waiting live and is cancelled after it has
	// already blocked on buildAccess (the verifier's original 30 ms cancel timing).
	liveCtx, cancelLive := context.WithCancel(context.Background())
	liveDone := make(chan error, 1)
	go func() {
		conn, dialErr := queued.DialContext(liveCtx, N.NetworkTCP, M.ParseSocksaddrHostPort("10.0.0.9", 80))
		if dialErr == nil {
			_ = conn.Close()
		}
		liveDone <- dialErr
	}()
	time.Sleep(30 * time.Millisecond)
	cancelLive()
	select {
	case liveErr := <-liveDone:
		require.ErrorIs(t, liveErr, context.Canceled)
	case <-time.After(300 * time.Millisecond):
		t.Fatal("a live second DialContext did not react to its cancellation while buildAccess was held")
	}
	require.EqualValues(t, 1, queuedAdmissions.Load(), "live-cancelled second caller must not reach admission")
	require.False(t, queued.HeavyChainState().Published)

	// The second caller did not disturb the first: it is still the sole waiter, no reservation
	// leaked and freeing the real holder lets exactly that first build proceed and publish.
	select {
	case firstErr := <-firstDone:
		t.Fatalf("cancelling the second caller disturbed the first queued build: %v", firstErr)
	case <-time.After(50 * time.Millisecond):
	}
	releaseHolder()
	select {
	case firstErr := <-firstDone:
		require.NoError(t, firstErr)
	case <-time.After(3 * time.Second):
		t.Fatal("first queued build did not proceed after the active holder became idle")
	}
	state := queued.HeavyChainState()
	require.True(t, state.Published)
	require.False(t, state.Released)
	require.Equal(t, 0, state.ActiveUses)
	require.False(t, holder.HeavyChainState().Published, "the idle holder must be the evicted resident")
	result := manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit)
	require.Zero(t, result.Building)
	require.LessOrEqual(t, result.Expanded, 1)
	require.EqualValues(t, 1, queuedAdmissions.Load())
}
