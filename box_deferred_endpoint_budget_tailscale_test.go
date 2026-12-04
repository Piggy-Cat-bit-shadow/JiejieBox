//go:build with_tailscale

package box_test

// The Box assembly publishes the Tailscale endpoint as a residency-budget candidate. See
// box_deferred_endpoint_budget_test.go for why the assertion is at the assembly and why the object is
// not expanded here. Tagged because the general Box has no Tailscale constructor to exercise; the
// default root profile (release/DEFAULT_BUILD_TAGS_OTHERS) includes with_tailscale.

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

const tailscaleEndpointBoxConfig = `{
  "log": {"disabled": true},
  "endpoints": [
    {
      "type": "tailscale",
      "tag": "tailscale",
      "state_directory": "box-test-tailscale-state"
    }
  ],
  "outbounds": [{"type": "direct", "tag": "direct"}]
}`

func TestTheBoxPublishesTheTailscaleEndpointAsAResidencyCandidate(t *testing.T) {
	ctx := include.Context(context.Background())
	options, decodeErr := json.UnmarshalExtendedContext[option.Options](ctx, []byte(tailscaleEndpointBoxConfig))
	require.NoError(t, decodeErr, "the fixture must decode through the real option decoder")

	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })

	endpoint, found := instance.Endpoint().Get("tailscale")
	require.True(t, found, "the Box must publish the configured endpoint")

	deferred, isDeferred := endpoint.(outbound.DeferredExpansion)
	require.True(t, isDeferred,
		"the object the Box publishes for tailscale must be a DeferredExpansion, got %T", endpoint)
	observation := deferred.ExpansionObservation()
	require.Equal(t, outbound.ResidencyUnitHeavy, observation.Unit,
		"the tsnet server and its netstack are a device-scale unit")
	require.False(t, observation.Expanded,
		"Box.New does not start the endpoint, so no server or engine exists yet")
}
