package wireguard

// B3-01 (1/3): the slab/batch tun contract after the wireguard-go pin lift.
//
// The pinned wireguard-go replaced
//
//	Read(bufs [][]byte, sizes []int, offset int) (int, error)
//
// with
//
//	Read(slab []byte, packets []ReadPacket) (int, error)
//
// where the CALLER owns one slab and the callee must place packet i at
//
//	i*(ReadPacketSpacing+MTU) + ReadPacketSpacing
//
// and report only Offset/Size. sing-tun's own virtual-header reservation
// (tun.PacketOffset) lives INSIDE that spacing, which is why the port has to
// point the device past it and trim the reported size by the same amount.
//
// A port that keeps the pre-lift shape still compiles against the new interface
// and still passes "the package builds": give every packet offset 0, or forget
// the spacing, and wireguard-go parses whichever bytes happen to sit in the
// reserved region. On a live tunnel that is a garbage header or a duplicated
// datagram, and it cannot be seen from any test that only checks a handshake.
//
// These tests drive the real adapters (systemDevice for the system stack, and
// the tailscale adapter in its own package) with a fake sing-tun device, and
// assert the three things the migration changed: the reported offsets follow
// the spacing, the sizes are the packet lengths and not the buffer or header
// lengths, and no two packets alias.

import (
	"bytes"
	"io"
	"testing"

	singTun "github.com/sagernet/sing-tun"
	wgDevice "github.com/sagernet/wireguard-go/device"
	wgTun "github.com/sagernet/wireguard-go/tun"

	"github.com/stretchr/testify/require"
)

var _ singTun.LinuxTUN = (*b31SlabTun)(nil)

// b31SlabTun is a fake sing-tun device that models the real BatchRead/BatchWrite
// contract: the callee writes packet i at buffers[i][offset:] and reports the
// payload length in readN[i]. It also records exactly what the adapter asked
// for, which is what the assertions below are about.
type b31SlabTun struct {
	payloads [][]byte
	readErr  error

	readCalls      int
	readOffset     int
	readBufferLens []int

	writeCalls   int
	writeOffset  int
	writePayload [][]byte

	plainReadLen int
	plainWrite   [][]byte
}

func (f *b31SlabTun) FrontHeadroom() int { return 0 }

func (f *b31SlabTun) BatchSize() int { return len(f.payloads) }

func (f *b31SlabTun) BatchRead(buffers [][]byte, offset int, readN []int) (int, error) {
	f.readCalls++
	f.readOffset = offset
	f.readBufferLens = f.readBufferLens[:0]
	for _, buffer := range buffers {
		f.readBufferLens = append(f.readBufferLens, len(buffer))
	}
	if f.readErr != nil {
		return 0, f.readErr
	}
	count := min(len(buffers), len(f.payloads))
	for i := 0; i < count; i++ {
		copy(buffers[i][offset:], f.payloads[i])
		readN[i] = len(f.payloads[i])
	}
	return count, nil
}

func (f *b31SlabTun) BatchWrite(buffers [][]byte, offset int) (int, error) {
	f.writeCalls++
	f.writeOffset = offset
	f.writePayload = f.writePayload[:0]
	for _, buffer := range buffers {
		f.writePayload = append(f.writePayload, bytes.Clone(buffer[offset:]))
	}
	return len(buffers), nil
}

func (f *b31SlabTun) Read(p []byte) (int, error) {
	f.plainReadLen = len(p)
	if f.readErr != nil {
		return 0, f.readErr
	}
	if len(f.payloads) == 0 {
		return 0, io.EOF
	}
	// A real sing-tun device prepends tun.PacketOffset bytes of address-family
	// header on Darwin (0 on every other platform) and counts those bytes in its
	// return value. A fake that returns the bare payload models only the
	// non-Darwin contract, and an adapter checked against it looks correct on
	// Linux while losing the header on macOS.
	if singTun.PacketOffset > 0 {
		singTun.PacketFillHeader(p[:singTun.PacketOffset], singTun.PacketIPVersion(f.payloads[0]))
		return copy(p[singTun.PacketOffset:], f.payloads[0]) + singTun.PacketOffset, nil
	}
	return copy(p, f.payloads[0]), nil
}

func (f *b31SlabTun) Write(p []byte) (int, error) {
	f.plainWrite = append(f.plainWrite, bytes.Clone(p))
	return len(p), nil
}

func (f *b31SlabTun) Name() (string, error) { return "b31-slab", nil }

func (f *b31SlabTun) Start() error { return nil }

func (f *b31SlabTun) Close() error { return nil }

func (f *b31SlabTun) UpdateRouteOptions(singTun.Options) error { return nil }

func (f *b31SlabTun) TXChecksumOffload() bool { return false }

func (f *b31SlabTun) FlushDNSCache() {}

// b31BatchPayload builds a payload whose content depends on its index, so a
// packet delivered from the wrong offset cannot compare equal by accident.
func b31BatchPayload(index, size int) []byte {
	payload := make([]byte, size)
	for offset := range payload {
		payload[offset] = byte((index*37 + offset*11 + 13) & 0xff)
	}
	return payload
}

func b31BatchDevice(mtu uint32, fake *b31SlabTun) *systemDevice {
	return &systemDevice{
		options:     DeviceOptions{MTU: mtu},
		batchDevice: fake,
		events:      make(chan wgTun.Event, 1),
	}
}

// TestTheBatchReadPlacesEachPacketInItsOwnSpacingSlot is the spacing/size/alias
// proof: every reported offset is exactly one ReadPacketSpacing past its slot
// boundary, every size is the payload length, the payload bytes are exact, and
// no two packet ranges overlap.
func TestTheBatchReadPlacesEachPacketInItsOwnSpacingSlot(t *testing.T) {
	const mtu = 1400
	stride := wgTun.ReadPacketSpacing + mtu
	sizes := []int{mtu, 1, 777, 33}
	payloads := make([][]byte, len(sizes))
	for index, size := range sizes {
		payloads[index] = b31BatchPayload(index, size)
	}
	fake := &b31SlabTun{payloads: payloads}
	adapter := b31BatchDevice(mtu, fake)

	slab := make([]byte, wgTun.ReadPacketSpacing+len(payloads)*stride)
	// A marker everywhere: any byte the read is not allowed to touch stays 0xEE,
	// so the assertions below can also see a write that escaped the slot.
	for index := range slab {
		slab[index] = 0xEE
	}
	packets := make([]wgTun.ReadPacket, len(payloads))
	count, err := adapter.Read(slab, packets)
	require.NoError(t, err)
	require.Equal(t, len(payloads), count)

	require.Equal(t, wgTun.ReadPacketSpacing, fake.readOffset,
		"BatchRead's offset is the slot's payload write point, so it must equal the "+
			"reported Offset's slot-relative position. It must NOT subtract "+
			"tun.PacketOffset: BatchRead copies the bare IP packet, and the virtual "+
			"header is a non-batch Tun.Read concept. Subtracting it here is what made "+
			"the payload land 4 bytes before the reported Offset on Darwin.")
	require.Equal(t, len(payloads), len(fake.readBufferLens),
		"one buffer per packet must be offered in this call")
	for index := range payloads {
		require.Equal(t, stride, fake.readBufferLens[index],
			"slot %d must be handed to the device as exactly one stride, not as the whole "+
				"remaining slab and not as a single packet buffer", index)
		require.Equal(t, index*stride+wgTun.ReadPacketSpacing, packets[index].Offset,
			"packet %d must start one ReadPacketSpacing past its slot boundary; an offset of 0 "+
				"(or index*stride) hands wireguard-go the reserved bytes as the packet header", index)
		require.Equal(t, len(payloads[index]), packets[index].Size,
			"packet %d must report its payload length, not the slot length", index)
		require.Equal(t, payloads[index],
			slab[packets[index].Offset:packets[index].Offset+packets[index].Size],
			"packet %d must be byte-exact at the reported offset/size", index)
		if packets[index].Offset > index*stride {
			require.Equal(t, byte(0xEE), slab[packets[index].Offset-1],
				"the last spacing byte before packet %d was overwritten, so the packet was "+
					"placed inside the reserved region", index)
		}
		end := packets[index].Offset + packets[index].Size
		require.LessOrEqual(t, end, (index+1)*stride,
			"packet %d runs past its own slot", index)
	}

	// No aliasing: the packet ranges are pairwise disjoint, and each starts at its
	// own slot. Two packets sharing a byte is the failure the old per-packet
	// buffer API made impossible and the slab API makes possible.
	for first := range packets {
		firstStart := packets[first].Offset
		firstEnd := firstStart + packets[first].Size
		for second := first + 1; second < len(packets); second++ {
			secondStart := packets[second].Offset
			secondEnd := secondStart + packets[second].Size
			require.False(t, firstStart < secondEnd && secondStart < firstEnd,
				"packets %d and %d alias: [%d,%d) and [%d,%d)",
				first, second, firstStart, firstEnd, secondStart, secondEnd)
		}
	}

	// Mutating one packet must not change another one. This is the observable
	// consequence of the disjointness above, kept as its own assertion because a
	// future change that reuses a slot for two entries would still pass a
	// size-only check.
	original := bytes.Clone(slab[packets[1].Offset : packets[1].Offset+packets[1].Size])
	for index := packets[0].Offset; index < packets[0].Offset+packets[0].Size; index++ {
		slab[index] = 0x00
	}
	require.Equal(t, original, slab[packets[1].Offset:packets[1].Offset+packets[1].Size],
		"packet 1 changed when packet 0 was overwritten")
}

// TestTheBatchReadClampsToWhatTheSlabCanHold proves the batch size is derived
// from the slab the caller actually lent, and that the adapter's buffer cache
// grows with a later, larger batch instead of truncating the read.
func TestTheBatchReadClampsToWhatTheSlabCanHold(t *testing.T) {
	const mtu = 1400
	stride := wgTun.ReadPacketSpacing + mtu
	fake := &b31SlabTun{payloads: [][]byte{
		b31BatchPayload(0, 100), b31BatchPayload(1, 200),
		b31BatchPayload(2, 300), b31BatchPayload(3, 400),
	}}
	adapter := b31BatchDevice(mtu, fake)

	smallSlab := make([]byte, wgTun.ReadPacketSpacing+2*stride)
	packets := make([]wgTun.ReadPacket, 4)
	count, err := adapter.Read(smallSlab, packets)
	require.NoError(t, err)
	require.Equal(t, 2, count, "a slab with room for two slots must yield two packets")
	require.Equal(t, 2, len(fake.readBufferLens))

	fullSlab := make([]byte, wgTun.ReadPacketSpacing+4*stride)
	count, err = adapter.Read(fullSlab, packets)
	require.NoError(t, err)
	require.Equal(t, 4, count,
		"the second call has room for four slots; a buffer cache that did not grow would "+
			"silently clamp the session to the first batch size")
	require.Equal(t, 4, len(fake.readBufferLens))
	for index := range 4 {
		require.Equal(t, stride, fake.readBufferLens[index])
	}
}

// TestTheBatchReadRefusesASlabWithoutRoomForOnePacket pins the error a too-small
// slab produces: io.ErrShortBuffer, not a panic and not a zero-packet success
// (which wireguard-go would read as a spurious wakeup).
func TestTheBatchReadRefusesASlabWithoutRoomForOnePacket(t *testing.T) {
	const mtu = 1400
	stride := wgTun.ReadPacketSpacing + mtu
	fake := &b31SlabTun{payloads: [][]byte{b31BatchPayload(0, 100)}}
	adapter := b31BatchDevice(mtu, fake)

	slab := make([]byte, wgTun.ReadPacketSpacing+stride-1)
	_, err := adapter.Read(slab, make([]wgTun.ReadPacket, 4))
	require.ErrorIs(t, err, io.ErrShortBuffer)
	require.Zero(t, fake.readCalls, "no device call may be made when the slab cannot hold one packet")
}

// TestTheSinglePacketReadKeepsTheReservedHeaderOutOfThePacket covers the
// non-batch half of the same migration: the adapter must point the device past
// the leading spacing and stop before the trailing one, then report only the
// payload. A port that passes the whole slab lets sing-tun write its header
// where wireguard-go expects the IP version.
func TestTheSinglePacketReadKeepsTheReservedHeaderOutOfThePacket(t *testing.T) {
	const mtu = 1400
	payload := b31BatchPayload(7, 300)
	// A real IPv4 version nibble, so the address-family header the Darwin device
	// prepends is a meaningful value and not a degenerate zero one.
	payload[0] = 0x45
	fake := &b31SlabTun{payloads: [][]byte{payload}}
	adapter := &systemDevice{
		options: DeviceOptions{MTU: mtu},
		device:  fake,
		events:  make(chan wgTun.Event, 1),
	}

	slab := make([]byte, 4096)
	packets := make([]wgTun.ReadPacket, 4)
	count, err := adapter.Read(slab, packets)
	require.NoError(t, err)
	require.Equal(t, 1, count)
	require.Equal(t, len(slab)-2*wgTun.ReadPacketSpacing+singTun.PacketOffset, fake.plainReadLen,
		"the device must be given exactly the region between the two spacing reservations, "+
			"widened by tun.PacketOffset at the front on platforms whose device prepends a "+
			"virtual header (Darwin: 4 bytes)")
	require.Equal(t, wgTun.ReadPacketSpacing, packets[0].Offset)
	require.Equal(t, len(payload), packets[0].Size,
		"the reported size must exclude the virtual header the device prepended")
	require.Equal(t, payload, slab[packets[0].Offset:packets[0].Offset+packets[0].Size])
	if singTun.PacketOffset > 0 {
		expectedHeader := make([]byte, singTun.PacketOffset)
		singTun.PacketFillHeader(expectedHeader, singTun.PacketIPVersion(payload))
		require.Equal(t, expectedHeader,
			slab[wgTun.ReadPacketSpacing-singTun.PacketOffset:wgTun.ReadPacketSpacing],
			"the virtual header must land inside the reserved spacing, never inside the packet "+
				"wireguard-go parses")
	}
}

// TestTheWritePathHandsTheTunThePayloadWithoutItsHeader is the send half: the
// batched TUN gets the module's buffer and offset unchanged (it owns the
// PacketOffset reservation), and the non-batched TUN gets the payload starting
// at offset-PacketOffset, never the transport-message prefix.
func TestTheWritePathHandsTheTunThePayloadWithoutItsHeader(t *testing.T) {
	const mtu = 1400
	const offset = wgDevice.MessageTransportOffsetContent
	payload := b31BatchPayload(9, 1000)
	buffer := make([]byte, offset+len(payload))
	copy(buffer[offset:], payload)

	batchFake := &b31SlabTun{}
	batchAdapter := b31BatchDevice(mtu, batchFake)
	_, err := batchAdapter.Write([][]byte{buffer}, offset)
	require.NoError(t, err)
	require.Equal(t, offset, batchFake.writeOffset)
	require.Equal(t, [][]byte{payload}, batchFake.writePayload,
		"the batched device must receive the buffer at the module's offset")

	plainFake := &b31SlabTun{}
	plainAdapter := &systemDevice{
		options: DeviceOptions{MTU: mtu},
		device:  plainFake,
		events:  make(chan wgTun.Event, 1),
	}
	_, err = plainAdapter.Write([][]byte{buffer}, offset)
	require.NoError(t, err)
	require.Equal(t, [][]byte{buffer[offset-singTun.PacketOffset:]}, plainFake.plainWrite,
		"the non-batched device must start at offset-PacketOffset: the virtual header, "+
			"when the platform has one, is inside that reservation")
}
