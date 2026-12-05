//go:build with_tailscale && !windows

package tailscale

// B3-01: the tailscale tun adapter half of the wireguard-go slab migration.
//
// tun_device_unix.go ports the old Read(bufs, sizes, offset) shape onto the
// pinned Read(slab, []ReadPacket): every packet must be placed one
// ReadPacketSpacing past its own slot boundary, the reported size is the packet
// length, and sing-tun's virtual header (singTun.PacketOffset, non-zero only on
// Darwin) stays inside the spacing. The file is !windows, so this test runs on
// Linux (and Darwin); on Windows the same role is played by
// tun_device_windows.go, which cannot be constructed without a real wintun
// adapter and is therefore not host-testable - recorded as an evidence boundary
// in the batch handoff.
//
// The fake below is a fake sing-tun LinuxTUN: it models the real BatchRead
// contract (write at buffers[i][offset:], report the payload length) and records
// what the adapter asked for.

import (
	"bytes"
	"testing"

	singTun "github.com/sagernet/sing-tun"
	wgDevice "github.com/sagernet/wireguard-go/device"
	wgTun "github.com/sagernet/wireguard-go/tun"

	"github.com/stretchr/testify/require"
)

var _ singTun.LinuxTUN = (*b31TailscaleSlabTun)(nil)

type b31TailscaleSlabTun struct {
	payloads [][]byte

	readOffset     int
	readBufferLens []int

	writeOffset  int
	writePayload [][]byte

	plainReadLen int
	plainWrite   [][]byte
}

func (f *b31TailscaleSlabTun) FrontHeadroom() int { return 0 }

func (f *b31TailscaleSlabTun) BatchSize() int { return len(f.payloads) }

func (f *b31TailscaleSlabTun) BatchRead(buffers [][]byte, offset int, readN []int) (int, error) {
	f.readOffset = offset
	f.readBufferLens = f.readBufferLens[:0]
	for _, buffer := range buffers {
		f.readBufferLens = append(f.readBufferLens, len(buffer))
	}
	count := min(len(buffers), len(f.payloads))
	for index := 0; index < count; index++ {
		copy(buffers[index][offset:], f.payloads[index])
		readN[index] = len(f.payloads[index])
	}
	return count, nil
}

func (f *b31TailscaleSlabTun) BatchWrite(buffers [][]byte, offset int) (int, error) {
	f.writeOffset = offset
	f.writePayload = f.writePayload[:0]
	for _, buffer := range buffers {
		f.writePayload = append(f.writePayload, bytes.Clone(buffer[offset:]))
	}
	return len(buffers), nil
}

func (f *b31TailscaleSlabTun) Read(p []byte) (int, error) {
	f.plainReadLen = len(p)
	if len(f.payloads) == 0 {
		return 0, nil
	}
	// sing-tun prepends tun.PacketOffset bytes of address-family header on
	// Darwin (0 elsewhere) and counts them in the return value; the fake has to
	// do the same or the Darwin half of the contract is never exercised.
	if singTun.PacketOffset > 0 {
		singTun.PacketFillHeader(p[:singTun.PacketOffset], singTun.PacketIPVersion(f.payloads[0]))
		return copy(p[singTun.PacketOffset:], f.payloads[0]) + singTun.PacketOffset, nil
	}
	return copy(p, f.payloads[0]), nil
}

func (f *b31TailscaleSlabTun) Write(p []byte) (int, error) {
	f.plainWrite = append(f.plainWrite, bytes.Clone(p))
	return len(p), nil
}

func (f *b31TailscaleSlabTun) Name() (string, error) { return "b31-tailscale", nil }

func (f *b31TailscaleSlabTun) Start() error { return nil }

func (f *b31TailscaleSlabTun) Close() error { return nil }

func (f *b31TailscaleSlabTun) UpdateRouteOptions(singTun.Options) error { return nil }

func (f *b31TailscaleSlabTun) TXChecksumOffload() bool { return false }

func (f *b31TailscaleSlabTun) FlushDNSCache() {}

func b31TailscalePayload(index, size int) []byte {
	payload := make([]byte, size)
	for offset := range payload {
		payload[offset] = byte((index*53 + offset*7 + 29) & 0xff)
	}
	return payload
}

func b31TailscaleAdapter(mtu int, fake *b31TailscaleSlabTun) *tunDeviceAdapter {
	return &tunDeviceAdapter{
		tun:      fake,
		linuxTUN: fake,
		mtu:      mtu,
		events:   make(chan wgTun.Event, 1),
	}
}

// TestTheTailscaleBatchReadFollowsTheSlabSpacing is the same spacing/size/alias
// proof as the WireGuard systemDevice one, applied to the tailscale adapter that
// carries the tailscale tunnel's plaintext.
func TestTheTailscaleBatchReadFollowsTheSlabSpacing(t *testing.T) {
	const mtu = 1280
	stride := wgTun.ReadPacketSpacing + mtu
	sizes := []int{mtu, 1, 640, 17}
	payloads := make([][]byte, len(sizes))
	for index, size := range sizes {
		payloads[index] = b31TailscalePayload(index, size)
	}
	fake := &b31TailscaleSlabTun{payloads: payloads}
	adapter := b31TailscaleAdapter(mtu, fake)

	slab := make([]byte, wgTun.ReadPacketSpacing+len(payloads)*stride)
	for index := range slab {
		slab[index] = 0xEE
	}
	packets := make([]wgTun.ReadPacket, len(payloads))
	count, err := adapter.Read(slab, packets)
	require.NoError(t, err)
	require.Equal(t, len(payloads), count)
	require.Equal(t, wgTun.ReadPacketSpacing, fake.readOffset,
		"BatchRead's offset is the slot's payload write point and must equal the "+
			"reported Offset's slot-relative position; tun.PacketOffset belongs only "+
			"to the non-batch Tun.Read virtual header and must not be subtracted")
	require.Equal(t, len(payloads), adapter.BatchSize())

	for index := range payloads {
		require.Equal(t, stride, fake.readBufferLens[index],
			"slot %d must be one stride, not the whole remaining slab", index)
		require.Equal(t, index*stride+wgTun.ReadPacketSpacing, packets[index].Offset,
			"packet %d must start one ReadPacketSpacing past its slot boundary", index)
		require.Equal(t, len(payloads[index]), packets[index].Size)
		require.Equal(t, payloads[index],
			slab[packets[index].Offset:packets[index].Offset+packets[index].Size],
			"packet %d must be byte-exact at the reported offset/size", index)
		end := packets[index].Offset + packets[index].Size
		require.LessOrEqual(t, end, (index+1)*stride, "packet %d runs past its own slot", index)
		if packets[index].Offset > index*stride {
			require.Equal(t, byte(0xEE), slab[packets[index].Offset-1],
				"the spacing byte before packet %d was written", index)
		}
	}
	for first := range packets {
		firstEnd := packets[first].Offset + packets[first].Size
		for second := first + 1; second < len(packets); second++ {
			secondEnd := packets[second].Offset + packets[second].Size
			require.False(t, packets[first].Offset < secondEnd && packets[second].Offset < firstEnd,
				"packets %d and %d alias", first, second)
		}
	}
}

// TestTheTailscaleSinglePacketReadKeepsTheVirtualHeaderOut covers the !linuxTUN
// branch of the same adapter: the tun is pointed past the leading spacing and
// stopped before the trailing one.
func TestTheTailscaleSinglePacketReadKeepsTheVirtualHeaderOut(t *testing.T) {
	const mtu = 1280
	payload := b31TailscalePayload(3, 512)
	// A real IPv4 version nibble, so the address-family header the Darwin device
	// prepends is a meaningful value and not a degenerate zero one.
	payload[0] = 0x45
	fake := &b31TailscaleSlabTun{payloads: [][]byte{payload}}
	adapter := &tunDeviceAdapter{
		tun:    fake,
		mtu:    mtu,
		events: make(chan wgTun.Event, 1),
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
				"the module parses")
	}
}

// TestTheTailscaleWritePathKeepsTheOffset covers both write branches.
func TestTheTailscaleWritePathKeepsTheOffset(t *testing.T) {
	const mtu = 1280
	const offset = wgDevice.MessageTransportOffsetContent
	payload := b31TailscalePayload(1, 300)
	buffer := make([]byte, offset+len(payload))
	copy(buffer[offset:], payload)

	batchFake := &b31TailscaleSlabTun{}
	batchAdapter := b31TailscaleAdapter(mtu, batchFake)
	_, err := batchAdapter.Write([][]byte{buffer}, offset)
	require.NoError(t, err)
	require.Equal(t, offset, batchFake.writeOffset)
	require.Equal(t, [][]byte{payload}, batchFake.writePayload)

	plainFake := &b31TailscaleSlabTun{}
	plainAdapter := &tunDeviceAdapter{
		tun:    plainFake,
		mtu:    mtu,
		events: make(chan wgTun.Event, 1),
	}
	_, err = plainAdapter.Write([][]byte{buffer}, offset)
	require.NoError(t, err)
	require.Equal(t, [][]byte{buffer[offset-singTun.PacketOffset:]}, plainFake.plainWrite,
		"the non-batched device must start at offset-PacketOffset")
}
