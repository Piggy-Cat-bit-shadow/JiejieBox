//go:build !with_awg

package wireguard

import (
	"testing"

	"github.com/stretchr/testify/require"
)

// Without with_awg the plain-number keepalive still works (upstream
// behaviour), the AWG 3.x range form is rejected like every AWG field.
func TestAwgKeepaliveSpecStub(t *testing.T) {
	t.Parallel()
	got, err := awgKeepaliveSpec("25")
	require.NoError(t, err)
	require.Equal(t, "25", got)
	got, err = awgKeepaliveSpec("")
	require.NoError(t, err)
	require.Equal(t, "", got)
	_, err = awgKeepaliveSpec("25-35")
	require.Error(t, err)
	require.ErrorContains(t, err, "with_awg")
}

// The stub is not the production path: the endpoint builder must run the same
// check, so a range in a configuration fails where the configuration is built
// instead of being silently sent as a fixed interval.
func TestAwgKeepaliveRangeIsRejectedAtEndpointConstruction(t *testing.T) {
	t.Parallel()

	endpoint, err := newKeepaliveTestEndpoint(t, "25-35")
	require.Error(t, err)
	require.ErrorContains(t, err, "with_awg")
	require.Nil(t, endpoint)
}

// The refusal has to be about the range, not about the peer: the same peer with
// the plain number must build, or a range in one peer would make the whole
// endpoint look broken for unrelated reasons.
func TestAwgKeepalivePlainNumberStillBuildsWithoutTheTag(t *testing.T) {
	t.Parallel()

	endpoint, err := newKeepaliveTestEndpoint(t, "25")
	require.NoError(t, err)
	t.Cleanup(func() { _ = endpoint.Close() })
	require.Equal(t, "\npersistent_keepalive_interval=25", trailingKeepaliveLine(endpoint.peers[0]))
}
