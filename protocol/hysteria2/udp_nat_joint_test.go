package hysteria2

// The NAT entry is where a first datagram actually waits: the forward dispatcher hands the NAT one
// packet per new flow, and the NAT holds it while the outbound creation runs. This case feeds marked
// datagrams through that entry - not through ListenPacket directly - so the attribution is observed at
// the boundary that matters.
//
// What each phase proves:
//   - Normal: the NAT's handler is admitted, and the marker it read is the one that was fed in.
//   - Critical with a creation in flight: the handler's ListenPacket is refused, so the held datagram
//     is dropped and no marker is recorded; the refusal is the gate's own error.
//   - After the in-flight creation returns: the next flow is admitted and its marker is recorded.
//
// The echo/round-trip half is covered by udp_roundtrip_test.go; this case is about which flow the
// first datagram belongs to, so the handler records it and stops.

import (
	"context"
	"errors"
	"net"
	"net/netip"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-tun"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// natFirstPacketHandler runs the guarded outbound creation the way the product does, then reads the
// datagram the NAT held for this flow.
type natFirstPacketHandler struct {
	t     *testing.T
	port  uint16
	guard *resourceguard.Guard

	access   sync.Mutex
	markers  []string
	refusals []error
	created  int
}

func (h *natFirstPacketHandler) records() []string {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]string(nil), h.markers...)
}

func (h *natFirstPacketHandler) refusalRecords() []error {
	h.access.Lock()
	defer h.access.Unlock()
	return append([]error(nil), h.refusals...)
}

func (h *natFirstPacketHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	defer conn.Close()
	if onClose != nil {
		defer onClose(nil)
	}
	// A fresh outbound per flow: a shared carrier would serve the new flow without asking the gate
	// again, which is the reuse path, not the creation path this case is about.
	h.access.Lock()
	h.created++
	h.access.Unlock()
	outbound := newAdmittedHysteriaOutbound(h.t, h.port, h.guard)
	packetConn, err := outbound.ListenPacket(ctx, destination)
	if err != nil {
		h.access.Lock()
		h.refusals = append(h.refusals, err)
		h.access.Unlock()
		return
	}
	_ = packetConn.Close()

	held := buf.NewSize(2048)
	defer held.Release()
	if _, readErr := conn.ReadPacket(held); readErr != nil {
		return
	}
	h.access.Lock()
	h.markers = append(h.markers, string(held.Bytes()))
	h.access.Unlock()
}

type natTestWriter struct {
	access  sync.Mutex
	replies []string
}

func (w *natTestWriter) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	w.access.Lock()
	w.replies = append(w.replies, string(buffer.Bytes()))
	w.access.Unlock()
	buffer.Release()
	return nil
}

func TestNATFirstDatagramFollowsTheAdmissionVerdict(t *testing.T) {
	var level atomic.Int32
	level.Store(int32(resourceguard.LevelNormal))
	guard := newPressureHysteriaGuard(&level)
	ctx := resourceguard.NewContext(context.Background(), guard)

	echoHandler := &echoUDPHandler{hysteriaCarrierHandler: &hysteriaCarrierHandler{}}
	port := startHysteriaUDPCarrierServer(t, echoHandler)
	handler := &natFirstPacketHandler{t: t, port: port, guard: guard}
	writer := &natTestWriter{}
	nat := tun.NewUDPNat(tun.UDPNatOptions{
		Handler: handler,
		Prepare: func(source, destination M.Socksaddr, userData any) (bool, context.Context, N.PacketWriter, N.CloseHandlerFunc) {
			return true, ctx, writer, nil
		},
		Timeout: time.Minute,
		MaxSize: 32,
	})
	require.NoError(t, nat.Start())
	t.Cleanup(func() { _ = nat.Close() })

	destination := M.SocksaddrFrom(netip.MustParseAddr("203.0.113.9"), 53)
	feed := func(sourcePort uint16, marker string) {
		source := M.SocksaddrFrom(netip.MustParseAddr("10.0.0.2"), sourcePort)
		nat.NewPacket([][]byte{[]byte(marker)}, source, destination, nil)
	}

	// Normal: the first datagram is admitted and its marker is the one that was fed in.
	feed(42001, "marker-normal")
	require.Eventually(t, func() bool { return len(handler.records()) == 1 }, 5*time.Second, 20*time.Millisecond,
		"the NAT did not deliver a first datagram on the admitted path")
	require.Equal(t, []string{"marker-normal"}, handler.records())

	// A creation is in flight (blackhole), and the level goes Critical: the next flow is refused, so
	// its held datagram is dropped.
	blackholeAddress, blackholeDatagrams, stopBlackhole := startBlackholeUDP4(t)
	t.Cleanup(stopBlackhole)
	inFlight := newAdmittedHysteriaOutbound(t, portOf(t, blackholeAddress), guard)
	inFlightCtx, cancelInFlight := context.WithCancel(resourceguard.NewContext(context.Background(), guard))
	inFlightResult := make(chan error, 1)
	go func() {
		_, err := inFlight.ListenPacket(inFlightCtx, destination)
		inFlightResult <- err
	}()
	require.Eventually(t, func() bool { return blackholeDatagrams.Load() >= 1 }, 5*time.Second, 10*time.Millisecond,
		"the in-flight creation never started")

	level.Store(int32(resourceguard.LevelCritical))
	feed(42002, "marker-refused")
	require.Eventually(t, func() bool { return len(handler.refusalRecords()) == 1 }, 5*time.Second, 20*time.Millisecond,
		"the NAT handler was never refused, so the pressure never reached it")
	refusal := handler.refusalRecords()[0]
	require.True(t, errors.Is(refusal, resourceguard.ErrQueueFull) || errors.Is(refusal, resourceguard.ErrWaitTimeout),
		"the refusal must be the gate's own error: %v", refusal)
	require.Equal(t, []string{"marker-normal"}, handler.records(),
		"a refused flow's first datagram must not be attributed to anything")

	// The creation returns; the next flow is admitted and its marker recorded.
	cancelInFlight()
	select {
	case <-inFlightResult:
	case <-time.After(5 * time.Second):
		t.Fatal("the in-flight creation did not return after cancellation")
	}
	level.Store(int32(resourceguard.LevelNormal))
	feed(42003, "marker-recovered")
	require.Eventually(t, func() bool { return len(handler.records()) == 2 }, 5*time.Second, 20*time.Millisecond,
		"the recovered flow's first datagram never reached the handler")
	require.Equal(t, []string{"marker-normal", "marker-recovered"}, handler.records())

	_ = net.IPv4len
}
