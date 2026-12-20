package mieru

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// TestSharedUnderlayReclaimKeepsLongFlowAndReleasesLastHolder is the real-consumer
// RES-01/R2-shared connection: two sessions share one physical TCP underlay. After the short
// session closes, the production Outbound.CloseIdleConnections walk must not disturb the long
// session on the still-held underlay. After the last client Session finalizes its close, the same
// walk releases the underlay completely (relay live connections zero), and the next demand builds
// a new underlay that carries bytes again.
func TestSharedUnderlayReclaimKeepsLongFlowAndReleasesLastHolder(t *testing.T) {
	serverPort := freePortForBothTransports(t)
	inboundInstance, _, _ := startTestInbound(t, inboundOptionsForPort(serverPort, "tcp"))
	proxy := startServerHoldProxy(t, serverPort)
	destination := M.ParseSocksaddr("192.0.2.74:443")

	const scenarios = 20
	shared := false
	for scenario := 0; scenario < scenarios && !shared; scenario++ {
		options := outboundOptionsForPort(proxy.port, "tcp", "alice", "alice-password")
		options.Multiplexing = "high"
		created, err := NewOutbound(context.Background(), nil, nopLogger(), "mieru-out", options)
		require.NoError(t, err)
		outboundInstance := created.(*Outbound)
		scope := adapter.NewScope(context.Background(), nopLogger())
		require.NoError(t, outboundInstance.Start(adapter.StartStateStart, scope))

		dial := func() net.Conn {
			ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
			defer cancel()
			conn, dialErr := outboundInstance.DialContext(ctx, N.NetworkTCP, destination)
			require.NoError(t, dialErr)
			return conn
		}
		// The server registry dropping a session is not the same event as the
		// client Session finalizing its close. A stream client queues the close
		// request, the output loop writes it and only then calls finalizeClose;
		// while that is in flight liveSessionCount still calls the session live,
		// so CloseIdleUnderlays correctly leaves the underlay alone. Keep
		// asking the production trim walk until the client has finalized and
		// the SDK can actually seal and close the last-holder underlay.
		reclaimLastHolder := func() {
			require.Eventually(t, func() bool {
				outboundInstance.CloseIdleConnections()
				return proxy.liveConnections() == 0
			}, 5*time.Second, 20*time.Millisecond,
				"CloseIdleConnections did not release the last-holder TCP underlay")
		}
		long := dial()
		readAndWriteEcho(t, long, "long-before")
		require.Equal(t, 1, proxy.liveConnections())

		short := dial()
		readAndWriteEcho(t, short, "short")
		shared = proxy.liveConnections() == 1
		if !shared {
			_ = short.Close()
			_ = long.Close()
			require.NoError(t, scope.Close())
			var waitErr error
			for i := 0; i < 200 && proxy.liveConnections() != 0; i++ {
				time.Sleep(10 * time.Millisecond)
			}
			require.Zero(t, proxy.liveConnections(), "scenario %d did not release its unshared attempts: %v", scenario, waitErr)
			continue
		}
		defer func() { _ = short.Close(); _ = long.Close(); _ = scope.Close() }()

		// Short holder goes away first. One session still holds the shared TCP underlay.
		require.NoError(t, short.Close())
		require.Eventually(t, func() bool { return inboundInstance.active.count() == 1 },
			5*time.Second, 20*time.Millisecond, "the short session did not retire while the long one remained")
		require.Equal(t, 1, proxy.liveConnections())
		outboundInstance.CloseIdleConnections()
		readAndWriteEcho(t, long, "long-survives-reclaim")
		require.Equal(t, 1, proxy.liveConnections(),
			"idle reclaim closed the underlay while its last long session still held it")

		// Last holder leaves, then the production idle walk releases the now-empty underlay.
		require.NoError(t, long.Close())
		require.Eventually(t, func() bool { return inboundInstance.active.count() == 0 },
			5*time.Second, 20*time.Millisecond, "the last session did not retire")
		reclaimLastHolder()

		// Next demand after the empty-pool release must establish a fresh underlay and carry data.
		next := dial()
		readAndWriteEcho(t, next, "next-demand-new-underlay")
		require.Equal(t, 1, proxy.liveConnections(),
			"the demand after last-holder reclaim did not establish a new underlay")
		require.NoError(t, next.Close())
		require.Eventually(t, func() bool { return inboundInstance.active.count() == 0 },
			5*time.Second, 20*time.Millisecond)
		reclaimLastHolder()
		require.NoError(t, scope.Close())
	}
	require.True(t, shared, "no attempt in %d scenarios placed both sessions on one physical underlay", scenarios)
}
