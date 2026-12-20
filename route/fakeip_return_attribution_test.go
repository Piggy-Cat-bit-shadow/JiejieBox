package route

import (
	"net"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

func TestFakeIPNATReturnMapBoundedTTLAndCloseReclaims(t *testing.T) {
	const origin = "198.18.0.5:443"
	newPeerWrapper := func(t *testing.T) (*fakeIPNATPacketConn, *fakePacketPeer) {
		peer := &fakePacketPeer{}
		wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer),
			M.ParseSocksaddr(origin), M.ParseSocksaddr("bounded.example:443"))
		return wrapper, peer
	}

	t.Run("capacity evicts oldest and rejects its now-unknown reply", func(t *testing.T) {
		wrapper, peer := newPeerWrapper(t)
		const count = fakeIPNATReturnMappingCapacity + 64
		destinations := make([]M.Socksaddr, count)
		for index := 0; index < count; index++ {
			destination := M.SocksaddrFrom(
				netip.AddrFrom4([4]byte{203, 0, byte(index >> 8), byte(index)}),
				uint16(2000+index%1000),
			)
			destinations[index] = destination
			peer.reads = append(peer.reads, fakeRead{payload: []byte("x"), destination: destination})
			buffer := buf.NewSize(4)
			_, err := wrapper.ReadPacket(buffer)
			require.NoError(t, err)
			buffer.Release()
		}
		require.LessOrEqual(t, wrapper.returnMappingCount(), fakeIPNATReturnMappingCapacity)
		require.Equal(t, fakeIPNATReturnMappingCapacity, wrapper.returnMappingCount())
		require.Error(t, wrapper.WritePacket(buf.As([]byte("late")), destinations[0]),
			"an evicted direct endpoint must not be guessed back to the FakeIP origin")
		require.Empty(t, peer.writes)
		require.NoError(t, wrapper.WritePacket(buf.As([]byte("recent")), destinations[count-1]))
		require.Len(t, peer.writes, 1)
		require.Equal(t, destinations[count-1], peer.writes[0].destination)
	})

	t.Run("expiry and Close reclaim mappings", func(t *testing.T) {
		wrapper, peer := newPeerWrapper(t)
		clock := time.Unix(1700000000, 0)
		wrapper.now = func() time.Time { return clock }
		wrapper.returnTTL = 30 * time.Second
		endpoint := M.ParseSocksaddr("203.0.113.30:3478")
		peer.reads = []fakeRead{{payload: []byte("q"), destination: endpoint}}
		buffer := buf.NewSize(2)
		_, err := wrapper.ReadPacket(buffer)
		require.NoError(t, err)
		buffer.Release()
		require.Equal(t, 1, wrapper.returnMappingCount())
		clock = clock.Add(wrapper.returnTTL + time.Second)
		require.Error(t, wrapper.WritePacket(buf.As([]byte("expired")), endpoint))
		require.Zero(t, wrapper.returnMappingCount())

		peer.reads = []fakeRead{{payload: []byte("q2"), destination: endpoint}}
		buffer = buf.NewSize(3)
		_, err = wrapper.ReadPacket(buffer)
		require.NoError(t, err)
		buffer.Release()
		require.Equal(t, 1, wrapper.returnMappingCount())
		require.NoError(t, wrapper.Close())
		require.Zero(t, wrapper.returnMappingCount())
	})
}

func TestFakeIPNATUpdateDestinationRekeysOriginAndRejectsEndpointAlias(t *testing.T) {
	origin := M.ParseSocksaddr("198.18.0.5:443")
	peer := &fakePacketPeer{}
	wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin,
		M.ParseSocksaddr("rekey.example:443"))
	resolved := M.ParseSocksaddr("127.0.0.1:443")
	peer.reads = []fakeRead{
		{payload: []byte("domain-upload"), destination: origin},
		{payload: []byte("direct-alias"), destination: resolved},
	}
	buffer := buf.NewSize(16)
	destination, err := wrapper.ReadPacket(buffer)
	require.NoError(t, err)
	require.Equal(t, "rekey.example", destination.Fqdn)
	buffer.Release()

	wrapper.UpdateDestination(netip.MustParseAddr("127.0.0.1"))
	buffer = buf.NewSize(16)
	_, err = wrapper.ReadPacket(buffer)
	require.Error(t, err, "a direct request to the resolved endpoint must conflict with the FakeIP origin")
	buffer.Release()
	require.Equal(t, 1, wrapper.returnMappingCount())
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("reply")), resolved))
	require.Len(t, peer.writes, 1)
	require.Equal(t, origin, peer.writes[0].destination,
		"the original FakeIP identity must still own the endpoint after the conflict")
}

// fakeIPNATWaitPeer exposes the real waiter and batch-writer interfaces so the
// wrapper's wait paths (not only ReadPacket) are exercised.
type fakeIPNATWaitPeer struct {
	*fakePacketPeer
}

func (p *fakeIPNATWaitPeer) InitializeReadWaiter(N.ReadWaitOptions) bool { return false }

func (p *fakeIPNATWaitPeer) WaitReadPacket() (*buf.Buffer, M.Socksaddr, error) {
	if len(p.reads) == 0 {
		return nil, M.Socksaddr{}, net.ErrClosed
	}
	next := p.reads[0]
	p.reads = p.reads[1:]
	buffer := buf.NewSize(len(next.payload))
	_, _ = buffer.Write(next.payload)
	return buffer, next.destination, nil
}

func (p *fakeIPNATWaitPeer) WaitReadPackets() ([]*buf.Buffer, []M.Socksaddr, error) {
	if len(p.reads) == 0 {
		return nil, nil, net.ErrClosed
	}
	reads := p.reads
	p.reads = nil
	buffers := make([]*buf.Buffer, len(reads))
	destinations := make([]M.Socksaddr, len(reads))
	for index, read := range reads {
		buffer := buf.NewSize(len(read.payload))
		_, _ = buffer.Write(read.payload)
		buffers[index] = buffer
		destinations[index] = read.destination
	}
	return buffers, destinations, nil
}

func (p *fakeIPNATWaitPeer) WritePacketBatch(buffers []*buf.Buffer, destinations []M.Socksaddr) error {
	for index, buffer := range buffers {
		if err := p.WritePacket(buffer, destinations[index]); err != nil {
			return err
		}
	}
	return nil
}

func TestFakeIPNATSingleTargetWaiterAndBatchPaths(t *testing.T) {
	origin := M.ParseSocksaddr("198.18.0.5:443")
	domain := M.ParseSocksaddr("waiter.example:443")
	resolved := netip.MustParseAddr("127.0.0.1")
	direct := M.ParseSocksaddr("203.0.113.9:3478")

	t.Run("single-target WaitReadPacket", func(t *testing.T) {
		peer := &fakeIPNATWaitPeer{fakePacketPeer: &fakePacketPeer{
			reads: []fakeRead{{payload: []byte("waiter-query"), destination: origin}},
		}}
		wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin, domain)
		wrapper.UpdateDestination(resolved)
		waiter, ok := wrapper.CreateReadWaiter()
		require.True(t, ok)
		require.False(t, waiter.InitializeReadWaiter(N.ReadWaitOptions{}))
		buffer, destination, err := waiter.WaitReadPacket()
		require.NoError(t, err)
		require.Equal(t, M.SocksaddrFrom(resolved, 443), destination)
		require.Equal(t, "waiter-query", string(buffer.Bytes()))
		buffer.Release()
		require.NoError(t, wrapper.WritePacket(buf.As([]byte("waiter-reply")), destination))
		require.Len(t, peer.writes, 1)
		require.Equal(t, origin, peer.writes[0].destination)
	})

	t.Run("batch WaitReadPackets and WritePacketBatch", func(t *testing.T) {
		peer := &fakeIPNATWaitPeer{fakePacketPeer: &fakePacketPeer{
			reads: []fakeRead{
				{payload: []byte("batch-domain"), destination: origin},
				{payload: []byte("batch-direct"), destination: direct},
			},
		}}
		wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin, domain)
		wrapper.UpdateDestination(resolved)
		waiter, ok := wrapper.CreatePacketBatchReadWaiter()
		require.True(t, ok)
		require.False(t, waiter.InitializeReadWaiter(N.ReadWaitOptions{}))
		buffers, destinations, err := waiter.WaitReadPackets()
		require.NoError(t, err)
		require.Equal(t, []M.Socksaddr{M.SocksaddrFrom(resolved, 443), direct}, destinations)
		buffers[0].Release()
		buffers[1].Release()

		batchWriter, ok := wrapper.CreatePacketBatchWriter()
		require.True(t, ok)
		replies := []*buf.Buffer{buf.As([]byte("reply-domain")), buf.As([]byte("reply-direct"))}
		require.NoError(t, batchWriter.WritePacketBatch(replies,
			[]M.Socksaddr{M.SocksaddrFrom(resolved, 443), direct}))
		require.Len(t, peer.writes, 2)
		require.Equal(t, origin, peer.writes[0].destination)
		require.Equal(t, direct, peer.writes[1].destination)
	})
}

var _ N.NetPacketConn = (*fakeIPNATWaitPeer)(nil)
