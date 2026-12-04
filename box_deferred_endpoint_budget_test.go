package box_test

// The Box assembly publishes the MASQUE client endpoint as a residency-budget candidate.
//
// # Why this assertion lives at the assembly
//
// The budget's victim list is built from adapter/outbound.Manager.Outbounds() PLUS the endpoint
// manager's Endpoints() (adapter/outbound/reclaim.go deferredExpansionCandidates). Whether an object
// is a candidate is therefore decided by what the Box publishes, not by the protocol package alone:
// an endpoint that implements the capability but is never registered, or is registered under a type
// that Box does not construct, would still be invisible. This test builds a real Box from a real
// configuration and asserts the published object implements the capability and classifies itself.
//
// The object is NOT expanded here, and that is the honest state: Box.New constructs the endpoint, the
// deferred userspace stack is built on the first demand, and this test starts nothing. The sweep's
// pressure arithmetic and the release itself are exercised against the real endpoint object and the
// real Manager in protocol/masque/residency_budget_test.go.

import (
	"context"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

const masqueEndpointBoxConfig = `{
  "log": {"disabled": true},
  "endpoints": [
    {
      "type": "masque-client",
      "tag": "masque",
      "server": "127.0.0.1",
      "server_port": 443,
      "tls": {"enabled": true}
    }
  ],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`

func TestTheBoxPublishesTheMASQUEEndpointAsAResidencyCandidate(t *testing.T) {
	ctx := include.Context(context.Background())
	options, decodeErr := json.UnmarshalExtendedContext[option.Options](ctx, []byte(masqueEndpointBoxConfig))
	require.NoError(t, decodeErr, "the fixture must decode through the real option decoder")

	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })

	endpoint, found := instance.Endpoint().Get("masque")
	require.True(t, found, "the Box must publish the configured endpoint")

	deferred, isDeferred := endpoint.(outbound.DeferredExpansion)
	require.True(t, isDeferred,
		"the object the Box publishes for masque-client must be a DeferredExpansion, got %T", endpoint)
	observation := deferred.ExpansionObservation()
	require.Equal(t, outbound.ResidencyUnitHeavy, observation.Unit,
		"a userspace tunnel stack is a heavy unit, so the per-unit cap can hold it")
	require.False(t, observation.Expanded,
		"Box.New does not start the endpoint, and the stack is deferred until its first demand")

	var published bool
	for _, listed := range instance.Endpoint().Endpoints() {
		if listed.Tag() == "masque" {
			published = true
			_, isDeferred = listed.(outbound.DeferredExpansion)
			require.True(t, isDeferred, "every published endpoint is what the sweep sees")
		}
	}
	require.True(t, published, "the endpoint manager's namespace is what deferredExpansionCandidates reads")
}
