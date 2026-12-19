package option_test

// P3-T03: the health_check configuration surface. The option is a plain bool on the TrustTunnel
// outbound; these cases pin that the JSON key decodes for every spelling an operator uses (true,
// explicit false, absent) and stays off unless explicitly enabled. The behavior it selects is
// pinned in transport/trusttunnel/client_health_check_test.go; the option -> Client wiring is
// pinned in protocol/trusttunnel/outbound_health_check_test.go.

import (
	"context"
	"encoding/json"
	"reflect"
	"testing"

	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing-box/schema"

	singjson "github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

const trustTunnelHealthCheckProfile = `{
  "outbounds": [
    {
      "type": "trusttunnel",
      "tag": "health-on",
      "server": "vpn.example.com",
      "server_port": 443,
      "username": "user",
      "password": "secret",
      "quic": true,
      "health_check": true,
      "tls": {"enabled": true, "server_name": "vpn.example.com"}
    },
    {
      "type": "trusttunnel",
      "tag": "health-off",
      "server": "vpn.example.com",
      "server_port": 443,
      "username": "user",
      "password": "secret",
      "quic": true,
      "health_check": false,
      "tls": {"enabled": true, "server_name": "vpn.example.com"}
    },
    {
      "type": "trusttunnel",
      "tag": "health-absent",
      "server": "vpn.example.com",
      "server_port": 443,
      "username": "user",
      "password": "secret",
      "tls": {"enabled": true, "server_name": "vpn.example.com"}
    }
  ]
}`

func TestTrustTunnelHealthCheckDecodesAndStaysOffByDefault(t *testing.T) {
	options, err := decodeOptions(t, trustTunnelHealthCheckProfile)
	require.NoError(t, err)
	require.Len(t, options.Outbounds, 3)

	enabled := options.Outbounds[0].Options.(*option.TrustTunnelOutboundOptions)
	require.True(t, enabled.HealthCheck, "health_check: true must reach the option the outbound reads")

	explicitOff := options.Outbounds[1].Options.(*option.TrustTunnelOutboundOptions)
	require.False(t, explicitOff.HealthCheck, "health_check: false must stay false")

	absent := options.Outbounds[2].Options.(*option.TrustTunnelOutboundOptions)
	require.False(t, absent.HealthCheck, "the default must be off when the key is absent")

	// `omitempty`: disabled is the absence of the key, enabled is written explicitly.
	content, err := singjson.MarshalContext(context.Background(), options)
	require.NoError(t, err)
	var document map[string]any
	require.NoError(t, json.Unmarshal(content, &document))
	outbounds := document["outbounds"].([]any)
	enabledRaw, _ := json.Marshal(outbounds[0])
	explicitOffRaw, _ := json.Marshal(outbounds[1])
	absentRaw, _ := json.Marshal(outbounds[2])
	require.Contains(t, string(enabledRaw), `"health_check":true`)
	require.NotContains(t, string(explicitOffRaw), "health_check")
	require.NotContains(t, string(absentRaw), "health_check")
}

// TestTheGeneratedSchemaOffersHealthCheckOnTrustTunnel pins the generated document: the schema an
// editor consumes must expose health_check as a boolean on the trusttunnel variant.
func TestTheGeneratedSchemaOffersHealthCheckOnTrustTunnel(t *testing.T) {
	generated, err := schema.Generate(include.Context(context.Background()), reflect.TypeFor[option.Options]())
	require.NoError(t, err)

	var document any
	require.NoError(t, json.Unmarshal(generated, &document))

	found, declared := findVariantProperty(t, document, "trusttunnel", "health_check")
	require.True(t, found, "the generated schema has no trusttunnel variant carrying health_check")
	require.Equal(t, "boolean", declared)
}
