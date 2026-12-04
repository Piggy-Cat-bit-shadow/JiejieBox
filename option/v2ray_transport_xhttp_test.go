package option

import (
	"testing"

	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// XHTTP must be reachable from a config FILE, not merely from the code.
//
// # The defect this pins
//
// The transport was implemented, registered, build-tagged into every shipped profile, and given a
// MarshalJSON case and a schema entry - but the UnmarshalJSON switch was never extended, so its
// `default:` branch rejected the type:

//	outbounds[0].transport: unknown transport type: xhttp
//
// That switch is on the production load path (`cmd_run.go` goes through the extended JSON
// decoder), so the entire XHTTP client transport was unreachable by any user configuration: the
// code compiled, the tests passed, the binary contained it, and no config could select it.
//
// A round trip through the real decoder is the only thing that catches this. Asserting on the
// struct, the schema, or the registry all pass while the feature is dead.
//
// # Decodable is not constructible (HP2-C02)
//
// This fixture used to set BOTH `x_padding_bytes`-style ranges AND the mutually exclusive XMUX
// pair `max_concurrency` + `max_connections`. The decoder accepted that pair, so the test proved
// the discriminator was switched on while the configuration itself could never be built into a
// transport - `normalizeXmux` rejects the pair (`xmux.go`, "cannot be specified together with").
// A fixture no user could run is not evidence that a user's config loads.
//
// The fixtures below keep ONE dimension each, and the construction half lives in
// `transport/v2rayxhttp/xhttp_decoded_fixture_test.go`: that file is in the transport package and
// therefore may import the constructor this package must not (it would be an import cycle). It
// decodes the same bytes and asserts the result is constructible, that the ranges land on their
// exact bounds, and that the mutual-exclusion pair is refused at construction.

const xhttpTransportConfig = `{
	"type": "xhttp",
	"host": "example.com",
	"path": "/interop",
	"mode": "stream-one",
	"no_grpc_header": true,
	"session_placement": "header",
	"seq_placement": "query",
	"x_padding_bytes": "100-200",
	"uplink_chunk_size": "64-128",
	"xmux": {
		"max_concurrency": "8-16",
		"c_max_reuse_times": "100"
	}
}`

// xhttpMaxConnectionsConfig is the OTHER legal XMUX shape. `max_connections` and
// `max_concurrency` bound the same pool from opposite sides and are mutually exclusive, so a
// fixture must pick one; this one keeps the connection-count half decodable.
const xhttpMaxConnectionsConfig = `{
	"type": "xhttp",
	"path": "/interop",
	"mode": "packet-up",
	"xmux": {
		"max_connections": "1-2"
	}
}`

func TestXHTTPTransportSurvivesTheConfigDecoder(t *testing.T) {
	t.Parallel()
	var transport V2RayTransportOptions
	require.NoError(t, json.Unmarshal([]byte(xhttpTransportConfig), &transport),
		"a config selecting type xhttp must load; the unmarshal switch is on the production path")

	require.Equal(t, C.V2RayTransportTypeXHTTP, transport.Type)
	require.Equal(t, "example.com", transport.XHTTPOptions.Host)
	require.Equal(t, "/interop", transport.XHTTPOptions.Path)
	require.Equal(t, "stream-one", transport.XHTTPOptions.Mode)
	require.True(t, transport.XHTTPOptions.NoGRPCHeader)
	require.Equal(t, "header", transport.XHTTPOptions.SessionPlacement)
	require.Equal(t, "query", transport.XHTTPOptions.SeqPlacement)
	require.Equal(t, "100-200", transport.XHTTPOptions.XPaddingBytes)
	require.Equal(t, "64-128", transport.XHTTPOptions.UplinkChunkSize)
	require.NotNil(t, transport.XHTTPOptions.Xmux,
		"the whole nested option block must survive, not just the discriminator")
	require.Equal(t, "8-16", string(transport.XHTTPOptions.Xmux.MaxConcurrency))
	require.Empty(t, transport.XHTTPOptions.Xmux.MaxConnections,
		"the fixture must not request the mutually exclusive pair: this config has to be constructible")
}

func TestXHTTPMaxConnectionsFixtureSurvivesTheConfigDecoder(t *testing.T) {
	t.Parallel()
	var transport V2RayTransportOptions
	require.NoError(t, json.Unmarshal([]byte(xhttpMaxConnectionsConfig), &transport))
	require.Equal(t, C.V2RayTransportTypeXHTTP, transport.Type)
	require.Equal(t, "packet-up", transport.XHTTPOptions.Mode)
	require.NotNil(t, transport.XHTTPOptions.Xmux)
	require.Equal(t, "1-2", string(transport.XHTTPOptions.Xmux.MaxConnections))
	require.Empty(t, transport.XHTTPOptions.Xmux.MaxConcurrency,
		"the second fixture keeps only the connection-count dimension")
}

// And the discriminator must still reject a type that does not exist, so the fix did not turn the
// switch into a permissive one.
func TestUnknownTransportTypeIsStillRejected(t *testing.T) {
	t.Parallel()
	var transport V2RayTransportOptions
	err := json.Unmarshal([]byte(`{"type": "carrier-pigeon"}`), &transport)
	require.ErrorContains(t, err, "unknown transport type")
}

// Every declared type must be loadable. This is the general form of the bug above: adding a type
// to the enum, the marshal switch and the schema while forgetting the unmarshal switch is exactly
// how xhttp became unreachable, and this test fails for the next one.
func TestEveryDeclaredTransportTypeIsLoadable(t *testing.T) {
	t.Parallel()
	for _, transportType := range []string{
		C.V2RayTransportTypeHTTP,
		C.V2RayTransportTypeWebsocket,
		C.V2RayTransportTypeQUIC,
		C.V2RayTransportTypeGRPC,
		C.V2RayTransportTypeHTTPUpgrade,
		C.V2RayTransportTypeXHTTP,
	} {
		t.Run(transportType, func(t *testing.T) {
			t.Parallel()
			var transport V2RayTransportOptions
			require.NoError(t, json.Unmarshal([]byte(`{"type": "`+transportType+`"}`), &transport),
				"a declared transport type must be loadable, or the type is unreachable by config")
			require.Equal(t, transportType, transport.Type)
		})
	}
}
