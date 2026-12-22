package adapter

import (
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
)

// PacketOriginalDestinationWriter is the optional provenance-aware form of a packet writer.
//
// The route layer's per-datagram packet guard resolves a domain destination to an authorised
// concrete address before the outbound sees the write, so the outbound cannot re-resolve the
// name to another address. The guard still remembers the app-facing destination of the datagram
// it just authorised (LastReadOriginalDestination). The upload copy hands both to a writer that
// implements this interface: destination is the authorised WIRE target and must not be resolved
// again, while original is what the application actually named and is what reply attribution
// belongs to.
//
// Implementations must keep destination as the wire destination. They must not treat original as
// a new write target; it only describes provenance of this one packet.
type PacketOriginalDestinationWriter interface {
	WritePacketWithOriginal(buffer *buf.Buffer, destination M.Socksaddr, original M.Socksaddr) error
}

// PacketOriginalDestinationReader is implemented by a packet reader that remembers the app-facing
// destination of the last successfully read datagram before it was translated or authorised (for
// example the route layer's packet destination guard). The value is only valid until the next
// ReadPacket call and is consumed synchronously by the upload copy that issued that read.
type PacketOriginalDestinationReader interface {
	LastReadOriginalDestination() (M.Socksaddr, bool)
}
