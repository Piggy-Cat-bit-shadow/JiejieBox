package wireguard

// M01: the WireGuard endpoint reports itself to the residency budget as a HEAVY unit and is
// reclaimable through the transport's own suspend path.
//
// The transport side (HeavyChainState / EvictHeavyChain) is pinned in transport/wireguard; this file
// pins the adapter half: the object the endpoint manager publishes is a DeferredExpansion whose unit
// is Heavy, so the sweep's per-unit cap has a real heavy object to hold.

import (
	"testing"

	"github.com/sagernet/sing-box/adapter/outbound"

	"github.com/stretchr/testify/require"
)

func TestTheWireGuardEndpointIsAHeavyResidencyCandidate(t *testing.T) {
	var endpoint *Endpoint
	require.Implements(t, (*outbound.DeferredExpansion)(nil), endpoint,
		"the endpoint manager's objects are visited by the sweep only through this interface; "+
			"without it the transport's release capability is unreachable from the budget")

	observation := endpoint.ExpansionObservation()
	require.Equal(t, outbound.ResidencyUnitHeavy, observation.Unit,
		"an endpoint with no transport (the zero value) must still classify itself: the unit is a "+
			"property of the KIND, not of a started device")
	require.False(t, observation.Expanded,
		"nothing is published on a zero endpoint, so it must not be an eviction candidate")
	require.False(t, endpoint.Evict(),
		"and an eviction must be refused rather than reported as a release that did not happen")
}
