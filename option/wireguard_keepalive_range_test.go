package option_test

import (
	"testing"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json"

	"github.com/stretchr/testify/require"
)

// AWG 3.x lets the per-peer persistent_keepalive_interval be a "min-max"
// range: the device re-picks the interval from it at every arming. The field
// is an AWGRange like every other AWG "number or range" knob, so the config
// layer has to accept the string form - and keep reading the plain number every
// existing WireGuard config carries.
func TestWireGuardPeerKeepaliveAcceptsTheAWG3Range(t *testing.T) {
	t.Parallel()

	var peer option.WireGuardPeer
	require.NoError(t, json.Unmarshal([]byte(`{"persistent_keepalive_interval":"25-35"}`), &peer),
		`"25-35" must decode: the device's uapi parses an inclusive range for this field`)
	require.Equal(t, option.AWGRange("25-35"), peer.PersistentKeepaliveInterval)

	peer = option.WireGuardPeer{}
	require.NoError(t, json.Unmarshal([]byte(`{"persistent_keepalive_interval":25}`), &peer),
		"a plain number is the upstream WireGuard form and must keep working")
	require.Equal(t, option.AWGRange("25"), peer.PersistentKeepaliveInterval)
}

// The range has to reach the peer section of a real endpoint option tree, not
// just the peer struct, because that is the shape the config decoder sees.
func TestWireGuardEndpointOptionsKeepaliveRange(t *testing.T) {
	t.Parallel()

	var options option.WireGuardEndpointOptions
	require.NoError(t, json.Unmarshal([]byte(`{
		"private_key": "AAECAwQFBgcICQoLDA0ODxAREhMUFRYXGBkaGxwdHh8=",
		"peers": [{"public_key": "yMfGxcTDwsHAv769vLu6ubi3trW0s7KxsK+urayrqqk=", "persistent_keepalive_interval": "25-35"}]
	}`), &options))
	require.Len(t, options.Peers, 1)
	require.Equal(t, option.AWGRange("25-35"), options.Peers[0].PersistentKeepaliveInterval)
}

// Existing configs hold a plain number here. It must re-marshal as a number,
// not as the string "25" - the field's JSON type is what every client and every
// generated config depends on.
func TestWireGuardPeerKeepaliveKeepsTypeFidelity(t *testing.T) {
	t.Parallel()

	var peer option.WireGuardPeer
	require.NoError(t, json.Unmarshal([]byte(`{"persistent_keepalive_interval":25}`), &peer))
	content, err := json.Marshal(peer)
	require.NoError(t, err)
	require.Contains(t, string(content), `"persistent_keepalive_interval":25`)
	require.NotContains(t, string(content), `"persistent_keepalive_interval":"25"`)

	peer = option.WireGuardPeer{}
	require.NoError(t, json.Unmarshal([]byte(`{"persistent_keepalive_interval":"25-35"}`), &peer))
	content, err = json.Marshal(peer)
	require.NoError(t, err)
	require.Contains(t, string(content), `"persistent_keepalive_interval":"25-35"`)
}

// The range form is AWG-only. Programmatic construction (SDK callers bypass
// JSON) must still be validated by the endpoint layer rather than written to
// the device verbatim, so a garbage value must fail there - this pins the
// contract the transport layer relies on.
func TestWireGuardPeerKeepaliveRangeRejectsGarbage(t *testing.T) {
	t.Parallel()

	for _, value := range []string{"100-50", "junk", "1-2-3", "-5"} {
		var peer option.WireGuardPeer
		err := json.Unmarshal([]byte(`{"persistent_keepalive_interval":"`+value+`"}`), &peer)
		require.Error(t, err, "%q must be rejected at decode time", value)
	}
}
