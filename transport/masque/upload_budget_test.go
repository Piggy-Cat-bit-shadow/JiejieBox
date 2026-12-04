package masque

// M06: the MASQUE DATAGRAM upload path must draw on ONE Box-scoped byte budget, so two streams of
// two sessions cannot each hold a whole TUN read burst while the QUIC DATAGRAM queue is slow.
//
// # What these tests do and do not claim
//
// They claim the accounting: the same budget object is charged by every session that shares the
// construction context, a second send WAITS while the first holds the capacity, and the charge is
// released when the send returns. They do not claim anything about bytes inside quic-go, which this
// layer cannot observe; the per-connection DATAGRAM queue remains the library's own bound.
//
// The TUN device's queue is a DIFFERENT bound, and deliberately not the same one: it holds bytes
// the stack has not dequeued yet (sing-tun DefaultMemoryTunMaxQueuedBytes = 8 MiB per device), while
// this budget holds what has been dequeued and handed to the tunnel. Charging here therefore cannot
// double-count bytes the device is still storing.

import (
	"context"
	"io"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/uploadbudget"
	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

// blockingDatagramStream is a datagram-capable stream whose send parks until released, which is the
// shape of a stream waiting behind the QUIC DATAGRAM queue.
//
// It deliberately implements ONLY transportHTTP.DatagramStream (no owned sender), so the copying
// path is used and the session releases the payload itself - the ownership stays in the code under
// test rather than in this fixture.
type blockingDatagramStream struct {
	entered  chan struct{}
	release  chan struct{}
	enterOne sync.Once
	sent     chan struct{}
	sendOne  sync.Once
}

func newBlockingDatagramStream() *blockingDatagramStream {
	return &blockingDatagramStream{
		entered: make(chan struct{}),
		release: make(chan struct{}),
		sent:    make(chan struct{}),
	}
}

func (s *blockingDatagramStream) DatagramsEnabled() bool      { return true }
func (s *blockingDatagramStream) Read([]byte) (int, error)    { return 0, io.EOF }
func (s *blockingDatagramStream) Write(p []byte) (int, error) { return len(p), nil }
func (s *blockingDatagramStream) Close() error                { return nil }

func (s *blockingDatagramStream) ReceiveDatagram(ctx context.Context) ([]byte, error) {
	<-ctx.Done()
	return nil, ctx.Err()
}

func (s *blockingDatagramStream) SendDatagram(payload []byte) error {
	s.enterOne.Do(func() { close(s.entered) })
	<-s.release
	s.sendOne.Do(func() { close(s.sent) })
	return nil
}

// datagramBudgetPayload is the payload size each session writes. Two of them exceed the budget
// below on purpose: the test is about the SUM, not about one stream's own bound.
const datagramBudgetPayload = 3000

func datagramBudgetTestPacket(t *testing.T) *buf.Buffer {
	t.Helper()
	packet := buf.NewSize(PacketHeadroom + datagramBudgetPayload)
	packet.Resize(PacketHeadroom, datagramBudgetPayload)
	return packet
}

// TestMasqueDatagramUploadDrawsOnTheBoxSharedBudget is the cross-stream assertion.
func TestMasqueDatagramUploadDrawsOnTheBoxSharedBudget(t *testing.T) {
	budget := uploadbudget.New(4096)
	require.NotNil(t, budget)
	ctx := uploadbudget.WithContext(context.Background(), budget)

	firstStream := newBlockingDatagramStream()
	secondStream := newBlockingDatagramStream()
	first := newSession(ctx, firstStream, nil, func() int { return PacketHeadroom })
	second := newSession(ctx, secondStream, nil, func() int { return PacketHeadroom })
	require.Same(t, budget, first.uploadBudget,
		"the budget is read from the session's construction context, which is what makes every "+
			"session of a Box share one ledger")
	require.Same(t, budget, second.uploadBudget)

	firstDone := make(chan error, 1)
	go func() { firstDone <- first.writePackets([]*buf.Buffer{datagramBudgetTestPacket(t)}) }()
	select {
	case <-firstStream.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the first send never reached the transport")
	}
	require.Equal(t, datagramBudgetPayload, budget.Snapshot().Used,
		"a send that is holding payload must charge the shared budget")

	secondDone := make(chan error, 1)
	go func() { secondDone <- second.writePackets([]*buf.Buffer{datagramBudgetTestPacket(t)}) }()

	// 3000 + 3000 > 4096, so the second stream must be waiting rather than inside the transport.
	select {
	case <-secondStream.entered:
		t.Fatal("the second stream was admitted while the first held the whole budget: the " +
			"budget is not being enforced across streams")
	case <-time.After(150 * time.Millisecond):
	}
	snapshot := budget.Snapshot()
	require.Equal(t, datagramBudgetPayload, snapshot.Used)
	require.Equal(t, 1, snapshot.Waiting,
		"the second send must be WAITING on the shared budget, which is the cross-stream bound")
	require.Equal(t, datagramBudgetPayload, snapshot.WaitingBytes)

	// Releasing the first send admits the second, and both charges end at zero.
	close(firstStream.release)
	require.NoError(t, <-firstDone)
	select {
	case <-secondStream.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting send was not admitted after the budget was released")
	}
	require.Equal(t, datagramBudgetPayload, budget.Snapshot().Used,
		"the admitted send charges the ledger itself rather than inheriting the first stream's charge")

	close(secondStream.release)
	require.NoError(t, <-secondDone)
	require.Zero(t, budget.Snapshot().Used,
		"every charge must be released when its send returns, or the budget leaks capacity")
}

// TestMasqueDatagramUploadWithoutABudgetKeepsThePreviousBehaviour is the compatibility half: an
// embedder (or a server side) with no Box budget must not acquire anything.
func TestMasqueDatagramUploadWithoutABudgetKeepsThePreviousBehaviour(t *testing.T) {
	stream := newBlockingDatagramStream()
	current := newSession(context.Background(), stream, nil, func() int { return PacketHeadroom })
	require.Nil(t, current.uploadBudget)

	done := make(chan error, 1)
	go func() { done <- current.writePackets([]*buf.Buffer{datagramBudgetTestPacket(t)}) }()
	select {
	case <-stream.entered:
	case <-time.After(5 * time.Second):
		t.Fatal("a send with no budget must reach the transport immediately")
	}
	close(stream.release)
	require.NoError(t, <-done)
}

// TestMasqueDatagramUploadCancelsWhileWaiting proves a cancelled session does not leave a charge
// behind: the waiter is removed and the budget returns to its previous accounting.
func TestMasqueDatagramUploadCancelsWhileWaiting(t *testing.T) {
	budget := uploadbudget.New(4096)
	holderStream := newBlockingDatagramStream()
	holder := newSession(uploadbudget.WithContext(context.Background(), budget), holderStream, nil,
		func() int { return PacketHeadroom })
	holderDone := make(chan error, 1)
	go func() { holderDone <- holder.writePackets([]*buf.Buffer{datagramBudgetTestPacket(t)}) }()
	<-holderStream.entered

	waitCtx, cancelWait := context.WithCancel(uploadbudget.WithContext(context.Background(), budget))
	waiterStream := newBlockingDatagramStream()
	waiter := newSession(waitCtx, waiterStream, nil, func() int { return PacketHeadroom })
	waiterDone := make(chan error, 1)
	go func() { waiterDone <- waiter.writePackets([]*buf.Buffer{datagramBudgetTestPacket(t)}) }()
	require.Eventually(t, func() bool { return budget.Snapshot().Waiting == 1 },
		5*time.Second, 5*time.Millisecond, "the second send must be waiting before it is cancelled")

	cancelWait()
	select {
	case err := <-waiterDone:
		require.Error(t, err, "a cancelled session must not send")
	case <-time.After(5 * time.Second):
		t.Fatal("the waiting send did not return after its session was cancelled")
	}
	snapshot := budget.Snapshot()
	require.Zero(t, snapshot.Waiting, "a cancelled waiter must remove itself")
	require.Equal(t, datagramBudgetPayload, snapshot.Used,
		"and it must not leave a charge behind: only the first send is still holding bytes")

	close(holderStream.release)
	require.NoError(t, <-holderDone)
	require.Zero(t, budget.Snapshot().Used)
}
