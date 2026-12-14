package device

import (
	"testing"

	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

func inboundTestPacket() *buf.Buffer {
	packet := buf.NewSize(20)
	_, _ = packet.Write(make([]byte, 20))
	return packet
}

func (f *fakeDevice) recordedInboundUsers() []string {
	f.access.Lock()
	defer f.access.Unlock()
	return append([]string(nil), f.inboundUsers...)
}

func (f *fakeRawDevice) recordedRawUsers() []string {
	f.access.Lock()
	defer f.access.Unlock()
	return append([]string(nil), f.rawUsers...)
}

func TestDeferredDeviceForwardsInboundUserToItsGeneration(t *testing.T) {
	inner := &fakeDevice{}
	instance := newTestDeferred(t, func(Options) (Device, error) { return inner, nil })

	require.NoError(t, instance.WriteInboundBuffersWithUser([]*buf.Buffer{inboundTestPacket()}, "alice"))
	require.NoError(t, instance.WaitWriteInboundBuffersWithUser([]*buf.Buffer{inboundTestPacket()}, "bob"))
	require.NoError(t, instance.WriteInboundBuffers([]*buf.Buffer{inboundTestPacket()}))

	require.Equal(t, []string{"alice", "bob", ""}, inner.recordedInboundUsers())
	require.EqualValues(t, 3, inner.writeCalls.Load())
}

func TestDeferredDeviceForwardsInboundUserThroughTheRawPath(t *testing.T) {
	inner := &fakeRawDevice{}
	instance := newTestDeferred(t, func(Options) (Device, error) { return inner, nil })

	require.NoError(t, instance.WriteInboundBuffersWithUser([]*buf.Buffer{inboundTestPacket()}, "alice"))
	require.NoError(t, instance.WaitWriteInboundBuffersWithUser([]*buf.Buffer{inboundTestPacket()}, "bob"))
	require.NoError(t, instance.WriteInboundBuffers([]*buf.Buffer{inboundTestPacket()}))

	require.Equal(t, []string{"alice", "bob", ""}, inner.recordedRawUsers())
	require.EqualValues(t, 3, inner.rawWrites.Load())
	require.Zero(t, inner.writeCalls.Load(), "the raw path must not fall back to the non-raw write")
}
