package route

import (
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/bufio"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

func TestFakeIPNATReturnMapBoundedOwnershipTTLAndClose(t *testing.T) {
	const origin = "198.18.0.5:443"
	newPeerWrapper := func(t *testing.T) (*fakeIPNATPacketConn, *fakePacketPeer) {
		peer := &fakePacketPeer{}
		wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer),
			M.ParseSocksaddr(origin), M.ParseSocksaddr("bounded.example:443"))
		return wrapper, peer
	}

	t.Run("capacity refuses new endpoints and never evicts an owner", func(t *testing.T) {
		wrapper, peer := newPeerWrapper(t)
		const count = fakeIPNATReturnMappingCapacity + 64
		destinations := make([]M.Socksaddr, fakeIPNATReturnMappingCapacity)
		for index := 0; index < count; index++ {
			destination := M.SocksaddrFrom(
				netip.AddrFrom4([4]byte{203, 0, byte(index >> 8), byte(index)}),
				uint16(2000+index%1000),
			)
			peer.reads = append(peer.reads, fakeRead{payload: []byte("x"), destination: destination})
			buffer := buf.NewSize(4)
			_, err := wrapper.ReadPacket(buffer)
			if index < fakeIPNATReturnMappingCapacity {
				destinations[index] = destination
				require.NoError(t, err)
			} else {
				require.Error(t, err, "a full ownership table must refuse a new endpoint, not evict")
			}
			buffer.Release()
		}
		require.LessOrEqual(t, wrapper.returnMappingCount(), fakeIPNATReturnMappingCapacity)
		require.Equal(t, fakeIPNATReturnMappingCapacity, wrapper.returnMappingCount())
		require.NoError(t, wrapper.WritePacket(buf.As([]byte("still-owned")), destinations[0]),
			"the first owner must survive capacity exhaustion")
		require.Len(t, peer.writes, 1)
		require.Equal(t, destinations[0], peer.writes[0].destination)
		require.NoError(t, wrapper.Close())
		require.Zero(t, wrapper.returnMappingCount())
	})

	t.Run("TTL expires only the active reply window; ownership survives until Close", func(t *testing.T) {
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
		require.Equal(t, 1, wrapper.returnMappingCount(),
			"expiry must not delete endpoint ownership")

		// The same original identity may re-open its active window even after
		// TTL expiry; ownership did not move.
		peer.reads = []fakeRead{{payload: []byte("q2"), destination: endpoint}}
		buffer = buf.NewSize(3)
		_, err = wrapper.ReadPacket(buffer)
		require.NoError(t, err)
		buffer.Release()
		require.Equal(t, 1, wrapper.returnMappingCount())
		require.NoError(t, wrapper.Close())
		require.Zero(t, wrapper.returnMappingCount())
		require.Error(t, wrapper.WritePacket(buf.As([]byte("after-close")), endpoint),
			"a closed wrapper must not fall back or revive attribution")
	})
}

func TestFakeIPNATOwnershipCannotBeReclaimedAfterTTLOrCapacity(t *testing.T) {
	const originText = "198.18.0.5:443"
	ownerA := M.ParseSocksaddr("198.18.0.8:5300")
	ownerB := M.ParseSocksaddr("198.18.0.9:5300")
	remote := M.ParseSocksaddr("203.0.113.50:3478")

	t.Run("capacity exhaustion cannot reclaim an earlier owner", func(t *testing.T) {
		wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(&fakePacketPeer{}),
			M.ParseSocksaddr(originText), M.ParseSocksaddr("capacity-owner.example:443"))
		wrapper.returnCapacity = 1
		require.NoError(t, wrapper.recordReturnMapping(remote, ownerA))
		other := M.ParseSocksaddr("203.0.113.51:3478")
		require.Error(t, wrapper.recordReturnMapping(other, ownerB))
		require.Error(t, wrapper.recordReturnMapping(remote, ownerB),
			"an owner from before capacity exhaustion must never be re-claimable by B")
		reply, err := wrapper.rewriteWriteDestination(remote)
		require.NoError(t, err)
		require.Equal(t, ownerA, reply)
	})

	t.Run("TTL expiry cannot be re-claimed by another identity", func(t *testing.T) {
		wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(&fakePacketPeer{}),
			M.ParseSocksaddr(originText), M.ParseSocksaddr("ttl-owner.example:443"))
		clock := time.Unix(1700000000, 0)
		wrapper.now = func() time.Time { return clock }
		wrapper.returnTTL = 30 * time.Second
		require.NoError(t, wrapper.recordReturnMapping(remote, ownerA))
		clock = clock.Add(wrapper.returnTTL + time.Second)
		require.Error(t, wrapper.recordReturnMapping(remote, ownerB),
			"a late B upload must not take over A's expired endpoint")
		_, err := wrapper.rewriteWriteDestination(remote)
		require.Error(t, err, "A's late response must not be rewritten to B")
		require.NoError(t, wrapper.recordReturnMapping(remote, ownerA),
			"the original owner may reopen its own active window")
		reply, err := wrapper.rewriteWriteDestination(remote)
		require.NoError(t, err)
		require.Equal(t, ownerA, reply)
	})
}

func TestFakeIPNATMultiTargetNeverFallsBackToOriginForUnknownOrExpiredEndpoint(t *testing.T) {
	origin := M.ParseSocksaddr("198.18.0.5:443")
	resolved := M.ParseSocksaddr("127.0.0.1:443")
	other := M.ParseSocksaddr("203.0.113.9:3478")
	peer := &fakePacketPeer{}
	wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin,
		M.ParseSocksaddr("multi-target.example:443"))
	clock := time.Unix(1700000000, 0)
	wrapper.now = func() time.Time { return clock }
	wrapper.returnTTL = 30 * time.Second
	wrapper.UpdateDestination(resolved.Addr)

	// One direct upload to a different endpoint moves this session into
	// multi-target mode. A completely unknown reply from the old initial
	// resolved endpoint must now be rejected, not guessed as the FakeIP origin.
	peer.reads = []fakeRead{{payload: []byte("other"), destination: other}}
	buffer := buf.NewSize(8)
	_, err := wrapper.ReadPacket(buffer)
	require.NoError(t, err)
	buffer.Release()
	require.Error(t, wrapper.WritePacket(buf.As([]byte("unknown")), resolved),
		"multi-target mode must never use the single-target origin fallback for the resolved endpoint")

	// A direct request to the resolved endpoint itself is legitimate and gets
	// its own direct identity; after its active window expires, the late reply
	// must still be refused rather than falling back to the FakeIP origin.
	peer.reads = []fakeRead{{payload: []byte("direct"), destination: resolved}}
	buffer = buf.NewSize(8)
	_, err = wrapper.ReadPacket(buffer)
	require.NoError(t, err)
	buffer.Release()
	clock = clock.Add(wrapper.returnTTL + time.Second)
	require.Error(t, wrapper.WritePacket(buf.As([]byte("expired-direct")), resolved))
}

func TestFakeIPNATSingleTargetFallbackRegistersOwnershipBeforeDelivery(t *testing.T) {
	origin := M.ParseSocksaddr("198.18.0.5:443")
	remote := M.ParseSocksaddr("203.0.113.77:3478")
	peer := &fakePacketPeer{}
	wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin,
		M.ParseSocksaddr("fallback-owner.example:443"))

	// A legitimate single-target STUN-style alternate reply is still shown as
	// the FakeIP origin, but delivering it must reserve ownership of its
	// actual remote endpoint first.
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("unsolicited")), remote))
	require.Len(t, peer.writes, 1)
	require.Equal(t, M.Socksaddr{Addr: origin.Addr, Port: remote.Port}, peer.writes[0].destination)
	require.Equal(t, 1, wrapper.returnMappingCount())

	// The app now sends directly to that same endpoint. It must be refused:
	// allowing it to become the owner would make the earlier delayed reply
	// appear to come from the direct endpoint instead of FakeIP A.
	peer.reads = []fakeRead{{payload: []byte("direct-after-fallback"), destination: remote}}
	buffer := buf.NewSize(32)
	_, err := wrapper.ReadPacket(buffer)
	require.Error(t, err, "a fallback-reply endpoint must already be owned and not reclaimable")
	buffer.Release()
	require.Equal(t, 1, wrapper.returnMappingCount())

	// The delayed reply still attributes to the original FakeIP identity.
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("late-reply")), remote))
	require.Len(t, peer.writes, 2)
	require.Equal(t, M.Socksaddr{Addr: origin.Addr, Port: remote.Port}, peer.writes[1].destination,
		"the delayed reply must not change to the direct IP identity")
}

func TestFakeIPNATFullTableRefusesUntrackedSingleTargetFallback(t *testing.T) {
	origin := M.ParseSocksaddr("198.18.0.5:443")
	peer := &fakePacketPeer{}
	wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer), origin,
		M.ParseSocksaddr("fallback-full.example:443"))
	wrapper.returnCapacity = 1
	owned := M.ParseSocksaddr("203.0.113.88:3478")
	require.NoError(t, wrapper.recordReturnMapping(owned, origin))
	unknown := M.ParseSocksaddr("203.0.113.89:3478")
	require.Error(t, wrapper.WritePacket(buf.As([]byte("untracked")), unknown),
		"a full ownership table must refuse a fallback reply rather than deliver it untracked")
	require.Empty(t, peer.writes)
	require.Equal(t, 1, wrapper.returnMappingCount())
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("tracked")), owned))
	require.Len(t, peer.writes, 1)
	require.Equal(t, origin, peer.writes[0].destination)
}

type fakeIPNATBlockingReadPeer struct {
	start      chan struct{}
	release    chan struct{}
	startOnce  sync.Once
	closeCalls atomic.Int32
	writeCalls atomic.Int32
}

func (p *fakeIPNATBlockingReadPeer) ReadPacket(buffer *buf.Buffer) (M.Socksaddr, error) {
	p.startOnce.Do(func() { close(p.start) })
	<-p.release
	_, _ = buffer.WriteString("late-read-after-close")
	return M.ParseSocksaddr("198.18.0.5:443"), nil
}
func (p *fakeIPNATBlockingReadPeer) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	p.writeCalls.Add(1)
	buffer.Release()
	return nil
}
func (p *fakeIPNATBlockingReadPeer) Close() error {
	p.closeCalls.Add(1)
	return nil
}
func (p *fakeIPNATBlockingReadPeer) LocalAddr() net.Addr              { return &net.UDPAddr{} }
func (p *fakeIPNATBlockingReadPeer) SetDeadline(time.Time) error      { return nil }
func (p *fakeIPNATBlockingReadPeer) SetReadDeadline(time.Time) error  { return nil }
func (p *fakeIPNATBlockingReadPeer) SetWriteDeadline(time.Time) error { return nil }

func TestFakeIPNATClosePreventsLateReadFromRebuildingAttribution(t *testing.T) {
	peer := &fakeIPNATBlockingReadPeer{
		start:   make(chan struct{}),
		release: make(chan struct{}),
	}
	wrapper := newFakeIPNATPacketConn(bufio.NewNetPacketConn(peer),
		M.ParseSocksaddr("198.18.0.5:443"), M.ParseSocksaddr("late-close.example:443"))
	result := make(chan error, 1)
	go func() {
		buffer := buf.NewSize(64)
		_, err := wrapper.ReadPacket(buffer)
		buffer.Release()
		result <- err
	}()
	<-peer.start
	require.NoError(t, wrapper.Close())
	require.Zero(t, wrapper.returnMappingCount())
	close(peer.release)
	select {
	case err := <-result:
		require.Error(t, err, "an in-flight read completing after Close must be refused")
	case <-time.After(5 * time.Second):
		t.Fatal("blocked late read did not return")
	}
	require.Zero(t, wrapper.returnMappingCount(),
		"the late read after Close must not rebuild the ownership table")
	require.Equal(t, int32(1), peer.closeCalls.Load())
	require.NoError(t, wrapper.Close(), "Close must be idempotent")
	require.Equal(t, int32(1), peer.closeCalls.Load(),
		"a repeated Close must not close the underlying conn twice")
	require.Error(t, wrapper.WritePacket(buf.As([]byte("late-write")),
		M.ParseSocksaddr("127.0.0.1:443")))
	require.Zero(t, peer.writeCalls.Load())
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
	require.Equal(t, 2, wrapper.returnMappingCount(),
		"both the old domain-key owner and the resolved endpoint owner must be retained")
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("reply")), resolved))
	require.Len(t, peer.writes, 1)
	require.Equal(t, origin, peer.writes[0].destination,
		"the original FakeIP identity must still own the endpoint after the conflict")

	// The old domain-key ownership is retained alongside the new endpoint. A
	// later direct upload to the old domain identity must conflict, and a
	// delayed reply addressed by that old identity must still attribute to the
	// original FakeIP, not to a new owner.
	oldDomain := M.ParseSocksaddr("rekey.example:443")
	peer.reads = []fakeRead{{payload: []byte("old-domain-direct"), destination: oldDomain}}
	buffer = buf.NewSize(16)
	_, err = wrapper.ReadPacket(buffer)
	require.Error(t, err, "the old domain-key identity must not be reclaimable after UpdateDestination")
	buffer.Release()
	require.Equal(t, 2, wrapper.returnMappingCount())
	require.NoError(t, wrapper.WritePacket(buf.As([]byte("old-domain-reply")), oldDomain))
	require.Len(t, peer.writes, 2)
	require.Equal(t, origin, peer.writes[1].destination,
		"the old domain-key identity must still attribute to the original FakeIP")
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
