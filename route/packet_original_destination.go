package route

import (
	"io"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
)

// originalDestinationPacketWriter decorates the UPLOAD writer of a per-datagram-guarded flow so
// the outbound gets the provenance of the datagram the guard just read.
//
// # Why this exists
//
// packetDestinationGuard resolves a domain destination to an authorised concrete address and
// returns that address from ReadPacket: the outbound must send exactly the address the rule
// walk admitted. The guard also remembers the destination the application actually named
// (LastReadOriginalDestination). Without this decorator the outbound sees only the authorised
// literal and cannot tell "the guard turned my name into this address" from "the client itself
// sent this literal address". Those are different owners for reply attribution: the first must
// keep the name, the second conflicts with it.
//
// The upload copy is single-reader/single-writer on one goroutine (the guard does not expose a
// batch read waiter), so reading lastOriginal here, after ReadPacket and before WritePacket,
// returns the provenance of exactly this datagram. The wire destination is passed through
// unchanged. Writers that do not implement adapter.PacketOriginalDestinationWriter get the plain
// call. The download direction keeps the original packet connection (and its read-waiter
// capabilities); only the upload writer is decorated.
type originalDestinationPacketWriter struct {
	writer       N.PacketWriter
	closer       io.Closer
	lastOriginal func() (M.Socksaddr, bool)
}

func newOriginalDestinationPacketWriter(writer N.PacketWriter, lastOriginal func() (M.Socksaddr, bool)) *originalDestinationPacketWriter {
	decorated := &originalDestinationPacketWriter{writer: writer, lastOriginal: lastOriginal}
	if closer, isCloser := writer.(io.Closer); isCloser {
		decorated.closer = closer
	}
	return decorated
}

func (w *originalDestinationPacketWriter) WritePacket(buffer *buf.Buffer, destination M.Socksaddr) error {
	if w.lastOriginal != nil {
		if original, loaded := w.lastOriginal(); loaded && original.IsValid() {
			if attributed, isAttributed := w.writer.(adapter.PacketOriginalDestinationWriter); isAttributed {
				return attributed.WritePacketWithOriginal(buffer, destination, original)
			}
		}
	}
	return w.writer.WritePacket(buffer, destination)
}

// Close forwards to the decorated connection so the upload copy's teardown still closes it.
func (w *originalDestinationPacketWriter) Close() error {
	if w.closer != nil {
		return w.closer.Close()
	}
	return nil
}

// Upstream keeps the explicit inspection walks (managed connection state, headroom and MTU
// calculation) able to reach the wrapped writer. This is NOT WriterWithUpstream/WriterReplaceable:
// the copy engine must not unwrap past the provenance call to the plain WritePacket.
func (w *originalDestinationPacketWriter) Upstream() any {
	return w.writer
}

var _ N.PacketWriter = (*originalDestinationPacketWriter)(nil)
