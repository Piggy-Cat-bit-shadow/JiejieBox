package v2rayxhttp

import (
	"context"
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// The XHTTP config fixture must not only DECODE - it must be CONSTRUCTIBLE.
//
// # The defect this pins (HP2-C02)
//
// `option/v2ray_transport_xhttp_test.go` used to decode a fixture that set BOTH
// `xmux.max_concurrency` and `xmux.max_connections`. The option decoder accepts that pair, but
// the XMUX normalizer rejects it ("cannot be specified together with"), so the repository's own
// fixture described a transport no configuration could ever build. The test proved the unmarshal
// switch was wired while the configuration it used was dead on arrival.
//
// # Why the construction half lives here
//
// The natural assertion - decode the bytes, then construct - cannot live in the option package:
// `transport/v2rayxhttp` imports `option`, so an option test importing the constructor would be an
// import cycle. This file is in the transport package, decodes the SAME byte fixture through the
// production JSON decoder, and then runs the real constructor.
//
// The bytes below are intentionally a copy of `xhttpTransportConfig` in
// `option/v2ray_transport_xhttp_test.go`; the tests assert on the same fields, so a change to one
// fixture without the other shows up as a failing construction or a missing range assertion.

var xhttpDecodedFixture = []byte(`{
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
}`)

var xhttpMutuallyExclusiveFixture = []byte(`{
	"type": "xhttp",
	"path": "/interop",
	"mode": "stream-one",
	"xmux": {
		"max_concurrency": "8-16",
		"max_connections": "1-2"
	}
}`)

// newDecodedXHTTPClient decodes the fixture bytes and constructs a client from them. A nil dialer
// and no TLS config select the cleartext HTTP/1.1 path, so construction opens no socket.
func newDecodedXHTTPClient(t *testing.T, fixture []byte) (*Client, error) {
	t.Helper()
	var transport option.V2RayTransportOptions
	require.NoError(t, json.Unmarshal(fixture, &transport),
		"the fixture must survive the production JSON decoder before construction is asked of it")
	require.Equal(t, "xhttp", transport.Type)
	client, err := NewClient(context.Background(), nil, M.ParseSocksaddr("203.0.113.7:443"), transport.XHTTPOptions, nil)
	if err != nil {
		return nil, err
	}
	xhttpClient, isXHTTPClient := client.(*Client)
	require.True(t, isXHTTPClient, "NewClient returned %T, which cannot be inspected", client)
	t.Cleanup(func() { _ = xhttpClient.Close() })
	return xhttpClient, nil
}

// TestTheDecodedXHTTPFixtureIsConstructible is the assertion the old decode-only fixture could
// not make: a config that decodes must also build.
func TestTheDecodedXHTTPFixtureIsConstructible(t *testing.T) {
	client, err := newDecodedXHTTPClient(t, xhttpDecodedFixture)
	require.NoError(t, err,
		"a decoded XHTTP config that cannot be constructed is not a usable fixture")

	// The range fields must land on their EXACT bounds. "8-16" is not "at most 16", and a
	// parser that kept only the maximum (or only the minimum) would still pass a weaker
	// assertion; the chunk range is clamped per end, so both ends are load-bearing.
	require.Equal(t, intRange{8, 16}, client.xmux.config.maxConcurrency,
		"xmux.max_concurrency must keep both bounds")
	require.Equal(t, intRange{}, client.xmux.config.maxConnections,
		"the fixture asks for the concurrency dimension only")
	require.Equal(t, intRange{100, 100}, client.xmux.config.cMaxReuseTimes,
		"a single-integer range is min == max")
	require.Equal(t, intRange{100, 200}, client.paddingRange,
		"x_padding_bytes is a random length in [min,max]")
	require.Equal(t, intRange{64, 128}, client.meta.uplinkChunkSize,
		"uplink_chunk_size is the chunking range for header/cookie payloads")
}

// TestXHTTPXMUXMutualExclusionIsRejectedAtConstruction pins the rule that made the old fixture
// unusable, as an independent negative case: the decoder accepts the pair, and the constructor
// refuses it. Keeping the refusal is deliberate (one knob bounds streams per connection, the
// other bounds connections; honouring both has no coherent meaning).
func TestXHTTPXMUXMutualExclusionIsRejectedAtConstruction(t *testing.T) {
	client, err := newDecodedXHTTPClient(t, xhttpMutuallyExclusiveFixture)
	require.Nil(t, client, "no transport may be returned for a rejected XMUX pair")
	require.Error(t, err)
	require.ErrorContains(t, err, "xmux.max_connections cannot be specified together with xmux.max_concurrency")
}
