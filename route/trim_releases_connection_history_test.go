package route

// AM08: the progressive memory pass must be able to release the closed-connection history that the
// traffic manager retains.
//
// The test drives the production pressure entry point (NetworkManager.TrimMemory) against the
// production wiring (the traffic manager appended to the router as a connection tracker, box.go:723).
// It is the red half of the red/green pair: on the baseline the pass walks reusable pools only, so
// the closed window is unreachable and the count does not move.
//
// The fixture builds MORE closed records than the manager's cap so that the retained window is full -
// the state a long-running process actually reaches - and keeps live connections beside them, because
// "the trim freed memory" and "the trim disconnected a user" look identical in a record count alone.

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/common/trafficcontrol"

	"github.com/stretchr/testify/require"
)

const (
	// historyTrimClosedConnections is over the manager's cap by construction: it closes far more
	// connections than manager.go's closedConnectionsLimit (1000) keeps.
	historyTrimClosedConnections = 1200
	historyTrimClosedLimit       = 1000
	historyTrimLiveConnections   = 3
)

type historyTrimAddr struct{}

func (historyTrimAddr) Network() string { return "test" }
func (historyTrimAddr) String() string  { return "test" }

type historyTrimConn struct{}

func (historyTrimConn) Read([]byte) (int, error)         { return 0, io.EOF }
func (historyTrimConn) Write(buffer []byte) (int, error) { return len(buffer), nil }
func (historyTrimConn) Close() error                     { return nil }
func (historyTrimConn) LocalAddr() net.Addr              { return historyTrimAddr{} }
func (historyTrimConn) RemoteAddr() net.Addr             { return historyTrimAddr{} }
func (historyTrimConn) SetDeadline(time.Time) error      { return nil }
func (historyTrimConn) SetReadDeadline(time.Time) error  { return nil }
func (historyTrimConn) SetWriteDeadline(time.Time) error { return nil }

type historyTrimOutbound struct {
	adapter.Outbound
}

func (*historyTrimOutbound) Tag() string  { return "direct" }
func (*historyTrimOutbound) Type() string { return "direct" }

func TestTrimMemoryReleasesClosedConnectionHistory(t *testing.T) {
	manager := trafficcontrol.NewManager()
	outbound := &historyTrimOutbound{}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}

	for range historyTrimClosedConnections {
		tracked := manager.RoutedConnection(context.Background(), historyTrimConn{}, metadata, nil, outbound)
		_, err := tracked.Write([]byte("payload"))
		require.NoError(t, err)
		require.NoError(t, tracked.Close())
	}
	live := make([]net.Conn, 0, historyTrimLiveConnections)
	for range historyTrimLiveConnections {
		live = append(live, manager.RoutedConnection(context.Background(), historyTrimConn{}, metadata, nil, outbound))
	}
	// The fixture really is in the full-window state, not merely "some history exists".
	require.Len(t, manager.ClosedConnections(), historyTrimClosedLimit,
		"the fixture did not fill the closed-connection window")
	uploadBefore, downloadBefore := manager.Total()

	router := &Router{}
	router.AppendTracker(manager)
	network := &NetworkManager{router: router}

	network.TrimMemory(context.Background())

	require.Zero(t, len(manager.ClosedConnections()),
		"the memory pass did not release the closed-connection history")
	require.Equal(t, historyTrimLiveConnections, manager.ConnectionsLen(),
		"the memory pass dropped a live connection")
	for _, connection := range manager.Connections() {
		require.Zero(t, connection.ClosedAt, "a live connection was marked closed")
	}
	// The counters are a cumulative account, not a property of the retained window: the history may
	// go, the traffic total may not.
	uploadAfter, downloadAfter := manager.Total()
	require.Equal(t, uploadBefore, uploadAfter, "the trim lost upload accounting")
	require.Equal(t, downloadBefore, downloadAfter, "the trim lost download accounting")

	for _, connection := range live {
		_ = connection.Close()
	}
}
