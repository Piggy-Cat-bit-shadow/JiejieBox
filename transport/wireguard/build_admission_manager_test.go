package wireguard

// End-to-end of the shared contract: the real outbound.Manager policy (production heavy cap 4)
// is installed on eleven real lazy transport endpoints; their DeferredExpansion wrappers are the
// endpoint namespace the manager counts. A waiter may evict only idle Published residents through
// the existing C-06 sweep; accepted builds release their reservation and stay under the same cap.

import (
	"context"
	"fmt"
	"testing"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/stretchr/testify/require"
)

type admittedEndpoint struct {
	*Endpoint
	tag  string
	unit outbound.ResidencyUnit
}

func (w *admittedEndpoint) Type() string                                   { return "wireguard-test-endpoint" }
func (w *admittedEndpoint) Tag() string                                    { return w.tag }
func (w *admittedEndpoint) Network() []string                              { return []string{"tcp", "udp"} }
func (w *admittedEndpoint) Dependencies() []string                         { return nil }
func (w *admittedEndpoint) Start(adapter.StartStage, *adapter.Scope) error { return nil }

func (w *admittedEndpoint) ExpansionObservation() outbound.ExpansionObservation {
	observation := outbound.ExpansionObservation{Unit: outbound.ResidencyUnitHeavy}
	state := w.Endpoint.HeavyChainState()
	observation.Expanded = state.Eligible && state.Published
	observation.Dialing = state.ActiveUses
	observation.Conns = state.UDPAssociations
	if state.ReturnPathAttached {
		observation.Leased = 1
	}
	return observation
}

func (w *admittedEndpoint) Evict() bool { return w.Endpoint.EvictHeavyChain() }

type admittedEndpointManager struct {
	adapter.EndpointManager
	endpoints []adapter.Endpoint
}

func (m *admittedEndpointManager) Endpoints() []adapter.Endpoint { return m.endpoints }

func TestARealManagerAdmissionCapsElevenColdBuildsAndEvictsOnlyIdle(t *testing.T) {
	const endpointCount = 11
	const limit = 4
	rig := newAdmissionBuildRig(limit, endpointCount)
	endpoints := make([]*Endpoint, endpointCount)
	wrapped := make([]adapter.Endpoint, endpointCount)
	for index := range endpoints {
		endpoint := lazySinglePeerEndpoint(t, fmt.Sprintf("wg-manager-admitted-%02d", index))
		require.NoError(t, endpoint.Start(false))
		endpoints[index] = endpoint
		wrapped[index] = &admittedEndpoint{Endpoint: endpoint, tag: fmt.Sprintf("wg-manager-%02d", index)}
	}
	partition := &admittedEndpointManager{endpoints: wrapped}
	manager := outbound.NewManager(nil, partition, "")
	manager.SetDeferredReclaimPolicy(outbound.ProductionDeferredReclaimPolicy())
	require.Equal(t, 4, outbound.ProductionDeferredReclaimPolicy().MaxExpandedPerUnit[outbound.ResidencyUnitHeavy])

	for _, endpoint := range endpoints {
		endpoint.buildDeviceHook = rig.hook
		endpoint.SetBuildAdmission(manager.AcquireHeavyExpansionBuild)
	}
	rig.runAll(t, endpoints)

	require.Equal(t, limit, int(rig.peakBuild.Load()), "at most the heavy cap may build concurrently")
	published := 0
	for index, endpoint := range endpoints {
		state := endpoint.HeavyChainState()
		require.Equal(t, 0, state.ActiveUses, "endpoint %d leaked a use", index)
		require.False(t, state.Published && state.Released)
		if state.Published {
			published++
		}
	}
	require.LessOrEqual(t, published, limit, "the same cap must also bound the published heavy residents")
	result := manager.ReclaimDeferredExpansions(context.Background(), outbound.ReclaimCauseExplicit)
	require.Zero(t, result.Building, "every build must have released its reservation")
	require.LessOrEqual(t, result.Expanded, limit)

}
