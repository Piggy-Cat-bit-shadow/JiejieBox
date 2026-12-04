package outbound

// M01: the per-unit residency budget's OBJECT side.
//
// The policy side (MaxExpandedPerUnit, pressure scaling, per-unit sweep accounting) already existed,
// but nothing in production ever wrote `Unit`, so every object counted as ResidencyUnitDefault and
// the cap could never hold a heavy unit apart from the 64 light ones. This file pins the two facts
// that close that direction: the default budget actually arms a heavy-unit cap, and a deferred node
// reports the unit it was given.

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	"github.com/stretchr/testify/require"
)

func TestTheProductionBudgetArmsAPerUnitHeavyCap(t *testing.T) {
	policy := ProductionDeferredReclaimPolicy()

	heavyCap, hasHeavyCap := policy.unitCap(ResidencyUnitHeavy)
	require.True(t, hasHeavyCap,
		"a production policy with no per-unit entry leaves the per-unit machinery unreachable, "+
			"which is the debt this closes")
	require.Equal(t, 4, heavyCap,
		"the heavy cap is the guardrail for device-scale expansions")

	lightCap, hasLightCap := policy.unitCap(ResidencyUnitDefault)
	require.True(t, hasLightCap)
	require.Equal(t, 64, lightCap,
		"a unit with no entry of its own still falls back to the global count cap")

	// The library default is deliberately UNCHANGED: it is what an embedder and the sweep's own
	// arithmetic tests construct, and it must keep meaning "one global count".
	require.Nil(t, DefaultDeferredReclaimPolicy().MaxExpandedPerUnit,
		"the per-unit cap belongs to the production assembly, not to the library default: adding "+
			"it to the default would silently add a second cap to every caller's own policy")
}

func TestALazyOutboundReportsTheResidencyUnitItWasGiven(t *testing.T) {
	lazy := NewLazyOutbound[string](
		NewAdapter("lazy-unit", "lazy-unit", []string{"tcp"}, nil),
		log.NewNOPFactory().NewLogger("lazy-unit"),
		context.Background(),
		"recipe",
		func(context.Context, string) (adapter.Outbound, error) {
			return &stubOutbound{tag: "lazy-unit-runtime"}, nil
		},
	)
	require.Equal(t, ResidencyUnitDefault, lazy.ExpansionObservation().Unit,
		"a deferred protocol runtime costs kilobytes, so the zero value is its correct unit")

	lazy.SetExpansionUnit(ResidencyUnitHeavy)
	require.Equal(t, ResidencyUnitHeavy, lazy.ExpansionObservation().Unit,
		"the setter must be what the sweep reads; otherwise a protocol that classifies itself is "+
			"still counted as light")
}
