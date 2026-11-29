package outbound

// C-06, second pass: the per-unit count must describe the PUBLISHED namespace.
//
// The first implementation counted only idle expansions, so an in-use heavy expansion never counted against
// the heavy cap. With cap=1 and one in-use + one idle heavy, the sweep saw count=1, decided nothing was over,
// and left the idle one alive - the cap was silently one higher than configured for every unit with a live
// member.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter"
)

// TestAUnitCapCountsInUseExpansions is the regression: the in-use heavy must occupy the cap and the idle
// heavy must be reclaimed.
func TestAUnitCapCountsInUseExpansions(t *testing.T) {
	fixture := newDeferredFixture(t)
	createExpanded(t, fixture, 0)

	inUse := &countingEndpoint{tag: "heavy-in-use", unit: ResidencyUnitHeavy}
	inUse.keepBusy = true // reports Leased=1, so Idle() is false
	idle := &countingEndpoint{tag: "heavy-idle", unit: ResidencyUnitHeavy}

	// The policy is installed after the expansions exist: the expansion path re-arms the deferred seam.
	fixture.manager.SetDeferredReclaimPolicy(heavyCapPolicy(100, 1))

	ctx := contextWithEndpoint(t, []adapter.Endpoint{inUse, idle})
	result := fixture.manager.ReclaimDeferredExpansions(ctx, ReclaimCauseExplicit)

	if inUse.evicted != 0 {
		t.Fatal("an in-use expansion must never be evicted")
	}
	if idle.evicted == 0 {
		t.Fatalf("with cap=1 and one in-use heavy, the idle heavy is over the cap and must be reclaimed: %+v",
			result)
	}
}
