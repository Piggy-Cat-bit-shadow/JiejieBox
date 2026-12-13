package naive

// Packet fixtures have to size their buffers the way production does.
//
// The pinned sing rewrote UoT writes to prepend the address/length header IN PLACE
// (`buffer.ExtendHeader`, "uot: Add packet batch writes", sing 46da633) and to declare the
// requirement through `N.FrontHeadroom` instead of hiding it behind an allocation. `ExtendHeader`
// panics when the buffer's `Start()` is smaller than the header, so a writer called with a
// zero-headroom buffer is a caller bug - not a product defect.
//
// Every production caller already sizes from the writer: the read path allocates through
// `network.ReadWaitOptions.NewPacketBuffer`, whose `FrontHeadroom` is
// `CalculateFrontHeadroom(destination)`, and `sing-tun`'s `stagePortBuffer` allocates through
// `PacketHeadroom()` for the TUN inbound. `CopyPacketWithCounters` does the copy for the UDP NAT
// dequeue. These tests bypass those adapters and talk to the writer directly, so they must ask the
// writer for the same number.

import (
	"testing"

	"github.com/sagernet/sing/common/buf"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// newPacketForWriter allocates a packet buffer carrying `payload` with the front headroom the
// writer declares. Use it wherever a test hands a packet to a packet writer directly.
func newPacketForWriter(writer any, payload []byte) *buf.Buffer {
	headroom := N.CalculateFrontHeadroom(writer)
	buffer := buf.NewSize(headroom + len(payload))
	if headroom > 0 {
		buffer.Resize(headroom, 0)
	}
	_, _ = buffer.Write(payload)
	return buffer
}

// headroomWriter is the smallest writer that declares a headroom requirement, so this test pins the
// fixture helper without needing the native archive.
type headroomWriter struct {
	headroom int
}

func (w headroomWriter) FrontHeadroom() int { return w.headroom }

// TestAFixtureBufferCarriesTheWriterHeadroom is the regression for the two native fixtures that used
// `buf.As`: the pinned UoT writer prepends its header in place, so a buffer with Start()==0 panics.
// The fixture helper must leave exactly the declared headroom and must keep the payload.
func TestAFixtureBufferCarriesTheWriterHeadroom(t *testing.T) {
	writer := headroomWriter{headroom: 19}
	buffer := newPacketForWriter(writer, []byte("uot-fixture-payload"))
	defer buffer.Release()
	require.EqualValues(t, 19, buffer.Start(), "the fixture must leave the writer's declared headroom")
	require.Equal(t, "uot-fixture-payload", string(buffer.Bytes()))
	require.EqualValues(t, 19+19, buffer.Cap(), "the payload must fit after the headroom")
}
