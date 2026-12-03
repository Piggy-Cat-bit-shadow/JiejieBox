package wireguard

// B3-01 (3/3): peer removal must stop delivery, in both directions that the
// pin migration touched.
//
// Two delivery paths exist after the migration and they are tested separately:
//
//   - the stack path (peerRouter): a flow that stays in the gVisor stack writes
//     towards a peer through a per-peer outbound queue. The queues are rebuilt
//     from the live configuration (SetDevice -> setPeers); a peer that is no
//     longer in that configuration must have no queue, so nothing is handed to
//     it. clearPeers() is the same contract at detach time.
//
//   - the return path (port.go returnDeviceWrapper.Write): decrypted packets are
//     handed to an attached tun.Return first, and only the unconsumed remainder
//     falls back to the stack. After DetachReturn - the "this peer/return path
//     is gone" event - the same packets must go to the stack and never to the
//     detached return path.
//
// The device-level case is driven through the real ClientBind over a real
// loopback socket: a packet that crossed the tunnel before the peer was removed
// must not cross it afterwards, and the "before" delivery is the control that
// separates removal from a tunnel that simply died.
//
// The ReturnPackets contract itself is NOT changed or extended here: the
// partial-consumption/ownership semantics are B2-09's TD-D6, and only the
// all-consumed, none-consumed and detached cases are pinned.

import (
	"bytes"
	"context"
	"crypto/ecdh"
	"encoding/hex"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/wireguard-go/conn"
	wgDevice "github.com/sagernet/wireguard-go/device"
	wgTun "github.com/sagernet/wireguard-go/tun"

	"github.com/stretchr/testify/require"
)

// b31IPv4Packet builds a minimal IPv4/UDP packet with the given addresses, used
// as the inner packet for the peer-router lookups (which read the header).
func b31IPv4Packet(source string, destination string) []byte {
	packet := make([]byte, 40)
	packet[0] = 0x45 // IPv4, 20-byte header
	packet[2] = byte(len(packet) >> 8)
	packet[3] = byte(len(packet))
	packet[8] = 64 // TTL
	packet[9] = 17 // UDP
	sourceBytes := netip.MustParseAddr(source).As4()
	destinationBytes := netip.MustParseAddr(destination).As4()
	copy(packet[12:16], sourceBytes[:])
	copy(packet[16:20], destinationBytes[:])
	return packet
}

func b31NoiseKey(key *ecdh.PublicKey) wgDevice.NoisePublicKey {
	var noiseKey wgDevice.NoisePublicKey
	copy(noiseKey[:], key.Bytes())
	return noiseKey
}

// TestARemovedPeerKeepsNoOutboundRoute covers the stack path: the router is
// republished from the post-removal configuration exactly as
// Endpoint.publishLocked does, and the removed peer's address must no longer
// resolve to a queue while the surviving peer still does.
func TestARemovedPeerKeepsNoOutboundRoute(t *testing.T) {
	ctx := context.Background()
	logger := &wgDevice.Logger{
		Verbosef: func(format string, args ...any) {},
		Errorf:   func(format string, args ...any) { t.Logf("wireguard-go: "+format, args...) },
	}
	keptKey := mustGenerateKey(t)
	removedKey := mustGenerateKey(t)
	deviceKey := mustGenerateKey(t)

	config := "private_key=" + hex.EncodeToString(deviceKey.Bytes()) + "\nreplace_peers=true\n" +
		"public_key=" + hex.EncodeToString(keptKey.PublicKey().Bytes()) +
		"\nallowed_ip=10.1.0.2/32\n" +
		"public_key=" + hex.EncodeToString(removedKey.PublicKey().Bytes()) +
		"\nallowed_ip=10.1.0.3/32\n"
	wgDeviceInstance := wgDevice.NewDevice(ctx, newFramingTun(1400), conn.NewStdNetBind(nil), logger, 2)
	t.Cleanup(wgDeviceInstance.Close)
	require.NoError(t, wgDeviceInstance.IpcSet(config))
	require.NoError(t, wgDeviceInstance.Up())

	router := newPeerRouter(DeviceOptions{
		MTU:     1400,
		Address: []netip.Prefix{netip.MustParsePrefix("10.1.0.1/24")},
	})
	t.Cleanup(func() { _ = router.close() })

	keptPeer, keptLoaded := wgDeviceInstance.LookupActivePeer(b31NoiseKey(keptKey.PublicKey()))
	require.True(t, keptLoaded)
	removedPeer, removedLoaded := wgDeviceInstance.LookupActivePeer(b31NoiseKey(removedKey.PublicKey()))
	require.True(t, removedLoaded)
	router.setPeers(wgDeviceInstance.AllowedIPs(), []*wgDevice.Peer{keptPeer, removedPeer})

	toKept := b31IPv4Packet("10.1.0.1", "10.1.0.2")
	toRemoved := b31IPv4Packet("10.1.0.1", "10.1.0.3")
	require.NotNil(t, router.route(toKept), "the kept peer must have a route before the removal")
	require.NotNil(t, router.route(toRemoved), "the peer about to be removed must have a route before it")

	// Remove the peer from the device, then republish the routes the way the
	// endpoint does: the live peer list and the live allowed-IP set.
	require.NoError(t, wgDeviceInstance.IpcSet(
		"public_key="+hex.EncodeToString(removedKey.PublicKey().Bytes())+"\nremove=true\n"))
	_, stillLoaded := wgDeviceInstance.LookupActivePeer(b31NoiseKey(removedKey.PublicKey()))
	require.False(t, stillLoaded, "the device must have dropped the peer")
	router.setPeers(wgDeviceInstance.AllowedIPs(), []*wgDevice.Peer{keptPeer})

	require.Nil(t, router.route(toRemoved),
		"a removed peer must not keep an outbound route: a packet routed into a stale queue is "+
			"handed to a Peer that belongs to a configuration the operator has already withdrawn")
	require.NotNil(t, router.route(toKept), "removing one peer must not disturb the other")

	// Detach: this is the suspension path, where no Device is published at all.
	router.clearPeers()
	require.Nil(t, router.route(toKept),
		"after clearPeers (the release/detach event) no packet may be routed into the closed Device")
}

// TestARemovedPeerStopsInboundDeliveryThroughTheTunnel is the product-level
// case: a real handshake, a real decrypted packet, then the peer is removed and
// the same injection must stop arriving.
func TestARemovedPeerStopsInboundDeliveryThroughTheTunnel(t *testing.T) {
	pair := b31NewPair(t, "", "", false)
	expected := innerIPv4Packet(200)

	before := pair.deliver(t, 10*time.Second)
	require.NotNil(t, before, "the control delivery must arrive before the peer is removed")
	require.Equal(t, expected, before)

	removedPublicKey := hex.EncodeToString(pair.clientKey.PublicKey().Bytes())
	require.NoError(t, pair.server.IpcSet("public_key="+removedPublicKey+"\nremove=true\n"))
	_, stillLoaded := pair.server.LookupActivePeer(b31NoiseKey(pair.clientKey.PublicKey()))
	require.False(t, stillLoaded, "the server device must have dropped the client peer")

	require.Nil(t, pair.deliver(t, 4*time.Second),
		"after the peer was removed the server must not decrypt and deliver another packet; "+
			"delivery here means the peer list the data path uses was not rebuilt from the device")
}

// b31RecordingTun is the inner wgTun.Device behind the return-path wrapper. Only
// Write is ever reached; everything else is the embedded nil interface.
type b31RecordingTun struct {
	wgTun.Device
	writes  [][]byte
	offsets []int
}

func (d *b31RecordingTun) Write(bufs [][]byte, offset int) (int, error) {
	d.offsets = append(d.offsets, offset)
	for _, buffer := range bufs {
		d.writes = append(d.writes, bytes.Clone(buffer[offset:]))
	}
	return len(bufs), nil
}

// b31ReturnPath records what a tun.Return is handed. consume < 0 or consume >= batch means every
// packet is consumed; otherwise packets[:consume] are consumed. consumeMask, when set, takes
// precedence so a test can consume a non-prefix subset. copyOnReturn makes ReturnPackets hand back
// deep copies of the surviving packets, which is the shape pointer identity cannot reconstruct.
type b31ReturnPath struct {
	headroom     int
	consume      int
	consumeMask  []bool
	copyOnReturn bool
	packets      [][]byte
}

func (r *b31ReturnPath) ReturnHeadroom() int { return r.headroom }

func (r *b31ReturnPath) maskFor(packetCount int) []bool {
	mask := make([]bool, packetCount)
	if r.consumeMask != nil {
		copy(mask, r.consumeMask)
		return mask
	}
	if r.consume < 0 || r.consume >= packetCount {
		for index := range mask {
			mask[index] = true
		}
		return mask
	}
	for index := 0; index < r.consume; index++ {
		mask[index] = true
	}
	return mask
}

func (r *b31ReturnPath) ReturnPackets(packets [][]byte) [][]byte {
	r.packets = append(r.packets, packets...)
	mask := r.maskFor(len(packets))
	var unconsumed [][]byte
	for index, packet := range packets {
		if mask[index] {
			continue
		}
		if r.copyOnReturn {
			packet = bytes.Clone(packet)
		}
		unconsumed = append(unconsumed, packet)
	}
	return unconsumed
}

// ReturnPacketsMask is the positional extension this batch relies on. ReturnPackets still returns
// copies above, so a consumer that reconstructs consumption by pointer identity fails the copy
// case; one that reads the mask cannot.
func (r *b31ReturnPath) ReturnPacketsMask(packets [][]byte) []bool {
	r.packets = append(r.packets, packets...)
	return r.maskFor(len(packets))
}

// b31PacketInFrontOfPayload builds the buffer shape wireguard-go hands the
// wrapper: the packet at offset, with the given number of writable bytes in
// front of it.
func b31PacketInFrontOfPayload(offset int, payload []byte) []byte {
	buffer := make([]byte, offset+len(payload))
	copy(buffer[offset:], payload)
	return buffer
}

// TestTheReturnPathStopsReceivingOnceDetached pins the port.go consumption
// contract at the three states the peer/return-path lifecycle produces.
func TestTheReturnPathStopsReceivingOnceDetached(t *testing.T) {
	const offset = wgDevice.MessageTransportOffsetContent
	endpoint := &Endpoint{}
	inner := &b31RecordingTun{}
	wrapper := &returnDeviceWrapper{Device: inner, endpoint: endpoint}
	first := b31PacketInFrontOfPayload(offset, []byte("first decrypted packet"))
	second := b31PacketInFrontOfPayload(offset, []byte("second decrypted packet"))
	buffers := [][]byte{first, second}

	returnPath := &b31ReturnPath{consume: -1}
	require.NoError(t, endpoint.AttachReturn(returnPath))

	// All consumed: the packets belong to the return path and must NOT also be
	// injected into the stack - that would duplicate the flow's inbound traffic.
	count, err := wrapper.Write(buffers, offset)
	require.NoError(t, err)
	require.Zero(t, count)
	require.Empty(t, inner.writes, "a consumed packet must not reach the stack as well")
	require.Equal(t, [][]byte{first[offset:], second[offset:]}, returnPath.packets)

	// None consumed: the whole batch falls back to the stack, unchanged.
	require.NoError(t, endpoint.DetachReturn(returnPath))
	returnPath.packets = nil
	_, err = wrapper.Write(buffers, offset)
	require.NoError(t, err)
	require.Equal(t, [][]byte{first[offset:], second[offset:]}, inner.writes,
		"with no return path attached every decrypted packet must reach the stack")
	require.Empty(t, returnPath.packets, "a detached return path must not be handed anything")

	// Re-attached with a headroom: the return path is handed the packet with the
	// headroom in front of it, which is what lets it prepend its own header.
	inner.writes = nil
	headroom := &b31ReturnPath{headroom: 4, consume: -1}
	require.NoError(t, endpoint.AttachReturn(headroom))
	_, err = wrapper.Write([][]byte{first}, offset)
	require.NoError(t, err)
	require.Len(t, headroom.packets, 1)
	require.Equal(t, first[offset-4:], headroom.packets[0],
		"the return path must be handed 4 bytes of headroom in front of the packet")

	// A headroom larger than the transport prefix the module can reserve is
	// refused at attach time rather than corrupting the slice later.
	require.NoError(t, endpoint.DetachReturn(headroom))
	require.Error(t, endpoint.AttachReturn(&b31ReturnPath{headroom: wgDevice.MessageTransportOffsetContent + 1}),
		"a headroom larger than the transport prefix must be refused")
}

// TestTheReturnPathMaskSurvivesACopyingReturnPath is B2-09/TD-D6: the return path consumes a
// non-prefix subset and hands back DEEP COPIES of the surviving packet. The old consumer searched
// the returned slices by pointer identity, found nothing, and let the surviving packet disappear;
// with the positional mask the surviving original buffer reaches wireguard-go exactly once.
func TestTheReturnPathMaskSurvivesACopyingReturnPath(t *testing.T) {
	const offset = wgDevice.MessageTransportOffsetContent
	endpoint := &Endpoint{}
	inner := &b31RecordingTun{}
	wrapper := &returnDeviceWrapper{Device: inner, endpoint: endpoint}
	first := b31PacketInFrontOfPayload(offset, []byte("first decrypted packet"))
	second := b31PacketInFrontOfPayload(offset, []byte("second decrypted packet"))
	third := b31PacketInFrontOfPayload(offset, []byte("third decrypted packet"))
	buffers := [][]byte{first, second, third}

	returnPath := &b31ReturnPath{
		consumeMask:  []bool{true, false, true},
		copyOnReturn: true,
	}
	require.NoError(t, endpoint.AttachReturn(returnPath))

	count, err := wrapper.Write(buffers, offset)
	require.NoError(t, err)
	require.Equal(t, 1, count, "exactly the one unconsumed packet must reach the stack")
	require.Len(t, inner.writes, 1, "the surviving packet must be written exactly once")
	require.Equal(t, second[offset:], inner.writes[0], "the surviving packet must be the original buffer's payload")
	require.Equal(t, [][]byte{first[offset:], second[offset:], third[offset:]}, returnPath.packets,
		"the return path must be handed the whole batch with the port headroom")
}
