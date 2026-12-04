package box

// M01 at the assembly: the Box installs the production residency budget, which is the only
// direction in which the per-unit count cap becomes reachable in a shipped process.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/adapter/outbound/catalog"

	"github.com/stretchr/testify/require"
)

func TestTheBoxAssemblyInstallsTheProductionResidencyBudget(t *testing.T) {
	manager := outbound.NewManager(nil, nil, "")
	withDeferredOutbounds(manager, catalog.NewStore())

	policy, armed := manager.DeferredReclaimPolicy()
	require.True(t, armed, "installing the deferred seam must also arm reclamation")
	require.Equal(t, 64, policy.MaxExpanded, "the global count budget is unchanged")
	heavyCap, hasHeavyCap := policy.MaxExpandedPerUnit[outbound.ResidencyUnitHeavy]
	require.True(t, hasHeavyCap,
		"the assembly must install the per-unit cap; without it MaxExpandedPerUnit has no "+
			"production setter, which is the M01 debt")
	require.Equal(t, 4, heavyCap)

	// The query returns a COPY: mutating the answer must not change the live policy.
	policy.MaxExpandedPerUnit[outbound.ResidencyUnitHeavy] = 99
	again, _ := manager.DeferredReclaimPolicy()
	require.Equal(t, 4, again.MaxExpandedPerUnit[outbound.ResidencyUnitHeavy],
		"a diagnostic must not be able to mutate the live budget")
}
