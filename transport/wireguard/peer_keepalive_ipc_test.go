package wireguard

import (
	"context"
	"net/netip"
	"strings"
	"testing"

	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// newKeepaliveTestEndpoint builds a private-userspace endpoint whose single
// peer carries the given persistent_keepalive_interval. NewEndpoint is enough:
// the peer IpcSet lines are rendered from the constructed peerConfig before any
// Device exists.
func newKeepaliveTestEndpoint(t *testing.T, keepalive option.AWGRange) (*Endpoint, error) {
	t.Helper()
	privateKey, _ := lazyKeyPair(t)
	_, peerPublicKey := lazyKeyPair(t)
	return NewEndpoint(EndpointOptions{
		Context:    context.Background(),
		Logger:     log.NewNOPFactory().Logger(),
		Dialer:     lazyDialer(t),
		Tag:        "wg-keepalive",
		PrivateKey: privateKey,
		MTU:        1408,
		Address:    []netip.Prefix{netip.MustParsePrefix("10.0.0.1/24")},
		Peers: []PeerOptions{{
			Endpoint:                    M.ParseSocksaddrHostPort("192.0.2.1", 51820),
			PublicKey:                   peerPublicKey,
			AllowedIPs:                  []netip.Prefix{netip.MustParsePrefix("0.0.0.0/0")},
			PersistentKeepaliveInterval: keepalive,
		}},
	})
}

// The plain WireGuard number must produce the same IpcSet line the uint16 field
// produced, and an unset value must produce no line at all.
func TestPeerKeepalivePlainNumberIpcLineIsUnchanged(t *testing.T) {
	t.Parallel()

	endpoint, err := newKeepaliveTestEndpoint(t, "25")
	require.NoError(t, err)
	t.Cleanup(func() { _ = endpoint.Close() })
	require.Len(t, endpoint.peers, 1)
	require.Equal(t, "\npersistent_keepalive_interval=25", trailingKeepaliveLine(endpoint.peers[0]))

	unset, err := newKeepaliveTestEndpoint(t, "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = unset.Close() })
	require.Len(t, unset.peers, 1)
	require.NotContains(t, unset.peers[0].GenerateIpcLines(), "persistent_keepalive_interval")
}

// Programmatically constructed garbage (an SDK caller bypassing JSON) has to be
// refused while the endpoint is built, not written to the device verbatim.
func TestPeerKeepaliveGarbageIsRejectedAtConstruction(t *testing.T) {
	t.Parallel()

	for _, value := range []option.AWGRange{"junk", "100-50", "1-2-3"} {
		endpoint, err := newKeepaliveTestEndpoint(t, value)
		require.Error(t, err, "%q must be refused", value)
		require.Nil(t, endpoint)
	}
}

// trailingKeepaliveLine returns the keepalive line of one peer's IpcSet block,
// which is always the LAST line when set (GenerateIpcLines writes it after
// public_key/endpoint/preshared_key/allowed_ip and no trailing newline).
func trailingKeepaliveLine(peer peerConfig) string {
	lines := peer.GenerateIpcLines()
	index := strings.LastIndex(lines, "\npersistent_keepalive_interval=")
	if index < 0 {
		return ""
	}
	return lines[index:]
}
