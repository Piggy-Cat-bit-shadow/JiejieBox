package adapter

import (
	"context"
	"net"

	N "github.com/sagernet/sing/common/network"
)

type ConnectionManager interface {
	Lifecycle
	Count() int
	CloseAll()
	TrackConn(conn net.Conn) net.Conn
	TrackPacketConn(conn net.PacketConn) net.PacketConn
	NewConnection(ctx context.Context, this N.Dialer, conn net.Conn, metadata InboundContext, onClose N.CloseHandlerFunc)
	NewPacketConnection(ctx context.Context, this N.Dialer, conn N.PacketConn, metadata InboundContext, onClose N.CloseHandlerFunc)
}

// ConnectionHistoryReleaser is the optional capability of a connection tracker that retains a
// bounded window of CLOSED connections for its consumers (the Clash API connection list, the Native
// API snapshot stream and the OOM report).
//
// # Why this is a capability and not a method on ConnectionTracker
//
// Every tracker routes connections; only a tracker that keeps a history has something a memory pass
// can release. A method on ConnectionTracker would force every stats service to implement an empty
// body, and an empty body is indistinguishable from "nothing is retained" - the silent-no-op shape
// that kept the HTTP client pool out of the retirement walk (see IdleConnectionReleaser).
//
// # The contract
//
// A releaser may only drop records of connections that have ALREADY closed. It must not close,
// drain or otherwise disturb a live connection, must not publish a closed event (that event was
// published when the connection left), must not dial or schedule a rebuild, and must not change the
// traffic totals it reports: the counters of a dropped record are folded into the cumulative
// totals, so Total() reads the same before and after the call. This is a memory action, not a
// lifecycle edge.
type ConnectionHistoryReleaser interface {
	// TrimConnectionHistory drops the retained closed-connection window.
	TrimConnectionHistory()
}
