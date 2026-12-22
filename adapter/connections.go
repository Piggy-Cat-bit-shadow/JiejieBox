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

// ConnectionActivityCounter is the optional capability a ConnectionManager implements
// when it can report new inbound business without waiting for a sample.
//
// # Why an optional capability and not a ConnectionManager method
//
// Count() is an instantaneous number, so a light session that opens and closes between
// two timer samples is invisible to it. The sustained-empty idle trigger must not treat
// that as the same empty episode (and must not consume its one-shot latch for traffic
// that has really come back). A sequence is the smallest thing that answers "did any
// new business arrive since the last sample" without coupling the timer to a concrete
// manager. Test doubles and alternative managers that cannot answer stay unknown: they
// leave the trigger out of the decision instead of guessing.
//
// It is an activity signal, not a connection count or a traffic counter. The value only
// has to strictly change for a new inbound stream or packet flow; consumers compare it
// for change and must not derive a rate from it.
//
// ConnectionActivityBusy reports that the manager is still establishing a new inbound
// flow, or that a copy owner it started has not returned yet. It lets a sustained-empty
// evaluation refuse to call the process empty while a dial is pending even though Count()
// is zero (a dialling flow is only added to the tracked list after it is established).
type ConnectionActivityCounter interface {
	ConnectionActivitySequence() uint64
	ConnectionActivityBusy() bool
}
