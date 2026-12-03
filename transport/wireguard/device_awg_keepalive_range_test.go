//go:build with_awg

package wireguard

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// With with_awg the AWG 3.x inclusive range is a real option: it has to reach
// the per-peer IpcSet line as "min-max" (the device's UintRange form), which is
// what makes "re-pick the interval at every arming" reachable at all.
func TestPeerKeepaliveRangeReachesTheIpcSetLine(t *testing.T) {
	t.Parallel()

	endpoint, err := newKeepaliveTestEndpoint(t, "25-35")
	require.NoError(t, err)
	t.Cleanup(func() { _ = endpoint.Close() })
	require.Len(t, endpoint.peers, 1)
	require.Equal(t, "\npersistent_keepalive_interval=25-35", trailingKeepaliveLine(endpoint.peers[0]))
}

// A degenerate range normalizes to the single value, exactly as every other
// AWGRange field does, so a config cannot smuggle a range the device would
// re-pick into a field the reference WireGuard form expects.
func TestPeerKeepaliveDegenerateRangeNormalizes(t *testing.T) {
	t.Parallel()

	endpoint, err := newKeepaliveTestEndpoint(t, "25-25")
	require.NoError(t, err)
	t.Cleanup(func() { _ = endpoint.Close() })
	require.Equal(t, "\npersistent_keepalive_interval=25", trailingKeepaliveLine(endpoint.peers[0]))
}
