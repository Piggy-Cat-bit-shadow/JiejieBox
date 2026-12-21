package listener

import (
	"net"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPost066RunningTCPEndpointOfStartedListener(t *testing.T) {
	tcpListener, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer tcpListener.Close()
	wrapped := &Listener{tcpListener: tcpListener}

	listen, addresses, port, ok := wrapped.RunningTCPEndpoint()
	require.True(t, ok)
	require.Equal(t, "127.0.0.1", listen)
	require.Equal(t, []string{"127.0.0.1"}, addresses)
	require.Equal(t, uint16(tcpListener.Addr().(*net.TCPAddr).Port), port)
	require.Greater(t, port, uint16(0))
}

func TestPost066RunningTCPEndpointWildcardAndNotStarted(t *testing.T) {
	notStarted := &Listener{}
	_, _, _, ok := notStarted.RunningTCPEndpoint()
	require.False(t, ok, "a listener that was never started has no runtime endpoint")
	var nilListener *Listener
	_, _, _, ok = nilListener.RunningTCPEndpoint()
	require.False(t, ok, "a nil listener has no runtime endpoint")

	wildcard, err := net.Listen("tcp4", "0.0.0.0:0")
	require.NoError(t, err)
	defer wildcard.Close()
	listen, addresses, port, ok := (&Listener{tcpListener: wildcard}).RunningTCPEndpoint()
	require.True(t, ok)
	require.Equal(t, "0.0.0.0", listen, "the real wildcard bind stays visible")
	require.Equal(t, []string{"127.0.0.1"}, addresses, "a local client gets a loopback address to dial")
	require.Greater(t, port, uint16(0))

	// A listener that is closed (or whose accept loop ended) must stop being advertised
	// even though the tcpListener field is still populated.
	closedSocket, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	closed := &Listener{tcpListener: closedSocket}
	_, _, _, ok = closed.RunningTCPEndpoint()
	require.True(t, ok)
	require.NoError(t, closed.Close())
	_, _, _, ok = closed.RunningTCPEndpoint()
	require.False(t, ok, "a closed listener has no runtime endpoint")

	acceptSocket, err := net.Listen("tcp4", "127.0.0.1:0")
	require.NoError(t, err)
	defer acceptSocket.Close()
	acceptStopped := &Listener{tcpListener: acceptSocket}
	acceptStopped.tcpAcceptDone.Store(true)
	_, _, _, ok = acceptStopped.RunningTCPEndpoint()
	require.False(t, ok, "a listener whose accept loop exited has no runtime endpoint")

	// IPv6 may be disabled on the host; only assert when the listener could be made.
	ipv6, err := net.Listen("tcp6", "[::]:0")
	if err == nil {
		defer ipv6.Close()
		listen, addresses, port, ok := (&Listener{tcpListener: ipv6}).RunningTCPEndpoint()
		require.True(t, ok)
		require.Equal(t, "::", listen)
		require.Equal(t, []string{"::1"}, addresses,
			":: is bound as tcp6 (IPv6-only); 127.0.0.1 is not a valid dial target")
		require.Greater(t, port, uint16(0))
	}
}
