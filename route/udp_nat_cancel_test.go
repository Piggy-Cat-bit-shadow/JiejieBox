package route

// WP-UDP-NAT-CANCEL (NEW-F-01) - the consumer end of the pin's UDP NAT cancel patch.
//
// The dependency (sing-tun udp_nat.go) derives the packet handler's context from the NAT entry and
// cancels it on every close path. That is only worth anything to the product if an outbound creation
// that is STILL BLOCKED ends with it: the dial was launched for an entry nobody is waiting for any
// more, and a node that answers nothing would otherwise hold a goroutine and a socket per dead
// destination until the process exits.
//
// These three cases drive the real NAT - the same tun.NewUDPNat a TProxy or TUN inbound builds - with
// an outbound whose ListenPacket blocks exactly like a black-holed node, and assert that the creation
// returns context.Canceled on each of the three close paths: the service teardown, capacity eviction,
// and the idle timeout sweep. A SKIP is not a pass here: every case waits for the blocked creation to
// be observably in flight before it acts, so a NAT that never launched the dial fails instead of
// passing vacuously.

import (
	"context"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// natCancelDialer is an outbound whose packet creation never gets an answer. It blocks until the
// context it was handed ends, records that cause, and returns it - the shape a dead node produces.
type natCancelDialer struct {
	entered atomic.Int32
	// enteredChan is closed by the first creation that reaches the blocking wait, so a test can
	// prove the creation was in flight before it closes the entry.
	enteredChan chan struct{}
	enteredOnce sync.Once

	access     sync.Mutex
	lastErr    error
	lastTarget M.Socksaddr
}

func newNatCancelDialer() *natCancelDialer {
	return &natCancelDialer{enteredChan: make(chan struct{})}
}

func (d *natCancelDialer) ListenPacket(ctx context.Context, destination M.Socksaddr) (net.PacketConn, error) {
	d.entered.Add(1)
	d.enteredOnce.Do(func() { close(d.enteredChan) })
	d.access.Lock()
	d.lastTarget = destination
	d.access.Unlock()
	<-ctx.Done()
	d.access.Lock()
	d.lastErr = ctx.Err()
	d.access.Unlock()
	return nil, ctx.Err()
}

func (d *natCancelDialer) errorForCreation() error {
	d.access.Lock()
	defer d.access.Unlock()
	return d.lastErr
}

// natCancelWriter is the entry's upstream writer. Nothing is ever written in these cases: the
// creation under test never returns a connection.
type natCancelWriter struct{}

func (natCancelWriter) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	buffer.Release()
	return nil
}

// natCancelHandler is the packet handler the NAT launches per entry. It runs the outbound creation
// with the context the NAT handed it and records the outcome, indexed by arrival order so the
// eviction case can tell the evicted entry from the one that replaced it.
type natCancelHandler struct {
	dialer     *natCancelDialer
	index      atomic.Int32
	started    chan struct{}
	startedOne sync.Once
	dones      []chan struct{}
	errs       []error
}

func newNatCancelHandler(dialer *natCancelDialer, entries int) *natCancelHandler {
	handler := &natCancelHandler{dialer: dialer, started: make(chan struct{})}
	for index := 0; index < entries; index++ {
		handler.dones = append(handler.dones, make(chan struct{}))
		handler.errs = append(handler.errs, nil)
	}
	return handler
}

func (h *natCancelHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	index := int(h.index.Add(1)) - 1
	h.startedOne.Do(func() { close(h.started) })
	_, err := h.dialer.ListenPacket(ctx, destination)
	if index < len(h.errs) {
		h.errs[index] = err
	}
	_ = conn.Close()
	if index < len(h.dones) {
		close(h.dones[index])
	}
}

// waitCreationEnded blocks until the handler's creation returned, and fails the test when it never
// does: "the dial is still blocked" is the defect these cases exist for, so it cannot be a timeout
// that the test tolerates.
func (h *natCancelHandler) waitCreationEnded(t *testing.T, index int, message string) error {
	t.Helper()
	select {
	case <-h.dones[index]:
		return h.errs[index]
	case <-time.After(5 * time.Second):
		t.Fatal(message)
		return nil
	}
}

// assertStillBlocked fails when the creation already returned before the close path ran, which would
// make the cancellation assertion below meaningless.
func (h *natCancelHandler) assertStillBlocked(t *testing.T, index int) {
	t.Helper()
	select {
	case <-h.dones[index]:
		t.Fatalf("the outbound creation returned before the entry was closed: err=%v", h.errs[index])
	default:
	}
}

func newNatCancelService(t *testing.T, handler *natCancelHandler, timeout time.Duration, maxSize uint32) *tun.UDPNat {
	t.Helper()
	nat := tun.NewUDPNat(tun.UDPNatOptions{
		Handler: handler,
		Prepare: func(source M.Socksaddr, destination M.Socksaddr, userData any) (bool, context.Context, N.PacketWriter, N.CloseHandlerFunc) {
			return true, context.Background(), natCancelWriter{}, nil
		},
		Timeout: timeout,
		MaxSize: maxSize,
	})
	require.NoError(t, nat.Start())
	t.Cleanup(func() { _ = nat.Close() })
	return nat
}

func natCancelFlow(sourcePort uint16) (M.Socksaddr, M.Socksaddr) {
	return M.SocksaddrFrom(netip.MustParseAddr("10.0.0.2"), sourcePort),
		M.SocksaddrFrom(netip.MustParseAddr("203.0.113.9"), 443)
}

// TestClosingTheNATCancelTheOutboundCreationBlockedOnADeadNode is the teardown path: the service
// closes the NAT (TProxy/TUN register exactly this with their Scope) while an entry's outbound
// creation is still waiting for a node that will not answer.
func TestClosingTheNATCancelTheOutboundCreationBlockedOnADeadNode(t *testing.T) {
	dialer := newNatCancelDialer()
	handler := newNatCancelHandler(dialer, 1)
	nat := newNatCancelService(t, handler, time.Hour, 8)

	source, destination := natCancelFlow(12345)
	nat.NewPacket([][]byte{[]byte("payload")}, source, destination, nil)
	<-dialer.enteredChan
	handler.assertStillBlocked(t, 0)

	require.NoError(t, nat.Close())

	err := handler.waitCreationEnded(t, 0, "closing the NAT left the outbound creation blocked on the dead node")
	require.ErrorIs(t, err, context.Canceled, "the creation must end with the entry's cancellation, not with a transport error")
}

// TestEvictingAnEntryCancelsTheOutboundCreationBlockedOnADeadNode is the capacity path: a full cache
// evicts the oldest entry, and the dial that entry launched has nobody left to serve.
func TestEvictingAnEntryCancelsTheOutboundCreationBlockedOnADeadNode(t *testing.T) {
	dialer := newNatCancelDialer()
	handler := newNatCancelHandler(dialer, 2)
	nat := newNatCancelService(t, handler, time.Hour, 1)

	firstSource, firstDestination := natCancelFlow(12346)
	nat.NewPacket([][]byte{[]byte("first")}, firstSource, firstDestination, nil)
	<-dialer.enteredChan
	handler.assertStillBlocked(t, 0)

	// MaxSize is one, so a second five-tuple evicts the first entry.
	secondSource, secondDestination := natCancelFlow(12347)
	nat.NewPacket([][]byte{[]byte("second")}, secondSource, secondDestination, nil)

	err := handler.waitCreationEnded(t, 0, "the capacity eviction left the evicted entry's outbound creation blocked")
	require.ErrorIs(t, err, context.Canceled, "the evicted entry's creation must end with cancellation")
}

// TestTheIdleTimeoutCancelsTheOutboundCreationBlockedOnADeadNode is the timer path: the entry expires
// with no answer, so the creation it launched must not outlive it.
func TestTheIdleTimeoutCancelsTheOutboundCreationBlockedOnADeadNode(t *testing.T) {
	dialer := newNatCancelDialer()
	handler := newNatCancelHandler(dialer, 1)
	nat := newNatCancelService(t, handler, 50*time.Millisecond, 8)

	source, destination := natCancelFlow(12348)
	nat.NewPacket([][]byte{[]byte("payload")}, source, destination, nil)
	<-dialer.enteredChan
	handler.assertStillBlocked(t, 0)

	time.Sleep(200 * time.Millisecond)
	nat.PurgeExpired()

	err := handler.waitCreationEnded(t, 0, "the idle timeout left the outbound creation blocked on the dead node")
	require.ErrorIs(t, err, context.Canceled, "the expired entry's creation must end with cancellation")
}
