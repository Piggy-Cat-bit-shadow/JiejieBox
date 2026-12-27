package wireguard

// Regression for the fixed-Codex cross-endpoint admission stall: a sweep observed idle victim B,
// then B was released and began its own rebuild (holding B.buildAccess while waiting admission).
// The original waiter A's sweep must skip B without blocking, so A's own cancellation returns
// promptly instead of waiting for B's unrelated admission/build lifetime.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/stretchr/testify/require"
)

type admissionStaleVictim struct {
	*admittedEndpoint
	observed chan struct{}
	proceed  chan struct{}
	once     sync.Once
}

func (w *admissionStaleVictim) Evict() bool {
	w.once.Do(func() {
		close(w.observed)
		<-w.proceed
	})
	return w.Endpoint.EvictHeavyChain()
}

func TestAHeavyBuildAdmissionCancelDuringStaleVictimEvictStaysResponsive(t *testing.T) {
	holder := lazySinglePeerEndpoint(t, "r227-cross-active")
	victim := lazySinglePeerEndpoint(t, "r227-cross-idle")
	queued := lazySinglePeerEndpoint(t, "r227-cross-queued")
	for _, endpoint := range []*Endpoint{holder, victim, queued} {
		require.NoError(t, endpoint.Start(false))
	}
	v := &admissionStaleVictim{
		admittedEndpoint: &admittedEndpoint{Endpoint: victim, tag: "r227-cross-victim"},
		observed:         make(chan struct{}),
		proceed:          make(chan struct{}),
	}
	partition := &admittedEndpointManager{endpoints: []adapter.Endpoint{
		&admittedEndpoint{Endpoint: holder, tag: "r227-cross-holder"},
		v,
		&admittedEndpoint{Endpoint: queued, tag: "r227-cross-queued"},
	}}
	manager := outbound.NewManager(nil, partition, "")
	activeRelease, err := holder.beginUse(context.Background())
	require.NoError(t, err)
	defer activeRelease()
	idleRelease, err := victim.beginUse(context.Background())
	require.NoError(t, err)
	idleRelease()
	policy := outbound.ProductionDeferredReclaimPolicy()
	policy.MaxExpandedPerUnit = map[outbound.ResidencyUnit]int{outbound.ResidencyUnitHeavy: 1}
	manager.SetDeferredReclaimPolicy(policy)
	require.True(t, holder.HeavyChainState().Published)
	require.Equal(t, 1, holder.HeavyChainState().ActiveUses)
	require.True(t, victim.HeavyChainState().Published)

	victimEntered := make(chan struct{})
	var enteredOnce sync.Once
	victim.SetBuildAdmission(func(ctx context.Context) (func(), error) {
		enteredOnce.Do(func() { close(victimEntered) })
		return manager.AcquireHeavyExpansionBuild(ctx)
	})
	queued.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)
	aCtx, aCancel := context.WithCancel(context.Background())
	defer aCancel()
	bCtx, bCancel := context.WithCancel(context.Background())
	defer bCancel()
	var allowOnce sync.Once
	allow := func() { allowOnce.Do(func() { close(v.proceed) }) }
	defer allow()
	start := func(endpoint *Endpoint, ctx context.Context) chan error {
		done := make(chan error, 1)
		go func() {
			release, acquireErr := endpoint.beginUse(ctx)
			if acquireErr == nil {
				release()
			}
			done <- acquireErr
		}()
		return done
	}

	aDone := start(queued, aCtx)
	select {
	case <-v.observed:
	case <-time.After(3 * time.Second):
		t.Fatal("no stale eviction candidate observed")
	}
	// While A's sweep is between observation and Evict, the idle path releases B and a new demand
	// to B holds B's buildAccess while waiting for the live holder's capacity.
	require.True(t, victim.EvictHeavyChain())
	bDone := start(victim, bCtx)
	select {
	case <-victimEntered:
	case <-time.After(3 * time.Second):
		t.Fatal("victim did not enter admission")
	}
	allow()
	aCancel()
	var early bool
	select {
	case err := <-aDone:
		early = true
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(400 * time.Millisecond):
		t.Log("A remains blocked on victim's non-contextual build gate after cancel")
	}
	// Only the independent victim B's cancellation may release B; A's prompt return must not
	// depend on it.
	bCancel()
	select {
	case err := <-bDone:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(3 * time.Second):
		t.Fatal("B did not leave admission")
	}
	if !early {
		select {
		case err := <-aDone:
			require.ErrorIs(t, err, context.Canceled)
		case <-time.After(3 * time.Second):
			t.Fatal("A did not return even after B cancelled")
		}
	}
	require.True(t, early, "A's cancellation must not depend on B's unrelated admission lifetime")
}
