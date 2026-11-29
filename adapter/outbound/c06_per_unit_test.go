package outbound

// C-06 second half: a device-scale expansion and an ordinary outbound must not compete inside one
// MaxExpanded. The byte budget cannot express that either - the estimates differ by two orders of
// magnitude and the point is the COUNT of heavy objects.
//
// These tests pin the two halves that matter: a configured per-unit cap evicts the heavy unit even when the
// global count is inside its budget, and a nil map (the default) keeps exactly the previous behaviour.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/service"
)

func heavyCapPolicy(global, heavy int) DeferredReclaimPolicy {
	policy := DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = global
	// Large, not zero: a zero here means "no byte budget" to the sweep, but the point of this fixture is
	// that the BYTE budget must not be the thing that decides - only the per-unit count.
	policy.MaxBytes = 1 << 40
	policy.MaxExpandedPerUnit = map[ResidencyUnit]int{ResidencyUnitHeavy: heavy}
	return policy
}

// TestAPerUnitCapEvictsTheHeavyUnitInsideTheGlobalBudget is the C-06 regression.
func TestAPerUnitCapEvictsTheHeavyUnitInsideTheGlobalBudget(t *testing.T) {
	fixture := newDeferredFixture(t)

	// Two ordinary expansions and one heavy one, all idle and expanded.
	ordinary := createExpanded(t, fixture, 2)
	if len(ordinary) != 2 {
		t.Fatalf("fixture built %d ordinary expansions", len(ordinary))
	}
	// Set the policy last: the expansion path re-arms the deferred seam, so a policy installed before it
	// is not the one the sweep reads.
	fixture.manager.SetDeferredReclaimPolicy(heavyCapPolicy(100, 0))
	heavy := &countingEndpoint{tag: "heavy", unit: ResidencyUnitHeavy}
	ctx := contextWithEndpoint(t, []adapter.Endpoint{heavy})

	result := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)

	if heavy.evicted == 0 {
		t.Fatalf("a heavy unit over its own cap must be evicted even inside the global budget: %+v", result)
	}
	for i, lazy := range ordinary {
		if lazy.ExpansionObservation().State != LazyStateReady {
			t.Fatalf("ordinary expansion %d was evicted although its cap is 100: result=%+v evictedByUnit=%v",
				i, result, result.EvictedByUnit)
		}
	}
}

// TestANilPerUnitMapKeepsTheSingleCap pins the default: no map means the old arithmetic, unchanged.
func TestANilPerUnitMapKeepsTheSingleCap(t *testing.T) {
	fixture := newDeferredFixture(t)
	policy := DefaultDeferredReclaimPolicy()
	policy.MaxExpanded = 2
	policy.MaxBytes = 0
	policy.MaxExpandedPerUnit = nil
	createExpanded(t, fixture, 3)
	fixture.manager.SetDeferredReclaimPolicy(policy)
	heavy := &countingEndpoint{tag: "heavy", unit: ResidencyUnitHeavy}
	ctx := contextWithEndpoint(t, []adapter.Endpoint{heavy})

	result := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)

	if result.EvictedByUnit != nil {
		t.Fatalf("without per-unit accounting the breakdown must stay nil, got %v", result.EvictedByUnit)
	}
	if result.Evicted == 0 {
		t.Fatalf("the global cap of 2 with 4 expanded objects must evict: %+v", result)
	}
}

// TestAUnitWithoutItsOwnEntryFallsBackToTheGlobalCap documents the fallback the helper implements.
func TestAUnitWithoutItsOwnEntryFallsBackToTheGlobalCap(t *testing.T) {
	policy := heavyCapPolicy(7, 1)

	if cap, hasCap := policy.unitCap(ResidencyUnitHeavy); !hasCap || cap != 1 {
		t.Fatalf("heavy cap: %d %v", cap, hasCap)
	}
	if cap, hasCap := policy.unitCap(ResidencyUnitDefault); !hasCap || cap != 7 {
		t.Fatalf("default unit must fall back to the global cap, got %d %v", cap, hasCap)
	}
	policy.MaxExpandedPerUnit = nil
	if _, hasCap := policy.unitCap(ResidencyUnitHeavy); hasCap {
		t.Fatal("a nil map must disable per-unit accounting entirely")
	}
}

// contextWithEndpoint builds a context whose endpoint manager publishes these endpoints, which is what
// the sweep reads to include that namespace.
func contextWithEndpoint(t *testing.T, endpoints []adapter.Endpoint) context.Context {
	t.Helper()
	return service.ContextWith[adapter.EndpointManager](context.Background(), &fakeEndpointManager{endpoints: endpoints})
}
