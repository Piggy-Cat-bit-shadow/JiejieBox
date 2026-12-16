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
	t      *testing.T
	port   uint16
	guard  *resourceguard.Guard
	server *echoUDPHandler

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
	held := buf.NewSize(2048)
	defer held.Release()
	if _, readErr := conn.ReadPacket(held); readErr != nil {
		_ = packetConn.Close()
		return
	}
	marker := string(held.Bytes())
	// Forward the first datagram the NAT held into the admitted carrier, so the server sees it: the
	// attribution this case claims is the server's record, not the local read.
	_, writeErr := packetConn.WriteTo(held.Bytes(), destination)
	h.access.Lock()
	if writeErr == nil {
		h.markers = append(h.markers, marker)
	}
	h.access.Unlock()
	if writeErr == nil && h.server != nil {
		deadline := time.Now().Add(2 * time.Second)
		for time.Now().Before(deadline) {
			seen := false
			for _, recorded := range h.server.records() {
				if recorded == marker {
					seen = true
					break
				}
			}
			if seen {
				break
			}
			time.Sleep(10 * time.Millisecond)
		}
	}
	_ = packetConn.Close()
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
	handler := &natFirstPacketHandler{t: t, port: port, guard: guard, server: echoHandler}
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
	// The NAT records the marker when WriteTo returns; the echo server records it on its own
	// receive path. Wait for the server-side observation before comparing it.
	require.Eventually(t, func() bool { return len(echoHandler.records()) == 1 }, 5*time.Second, 20*time.Millisecond,
		"the admitted flow's first datagram never reached the server")
	require.Equal(t, []string{"marker-normal"}, echoHandler.records(),
		"the first datagram must reach the server from the NAT entry, not only be read locally")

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
	require.Eventually(t, func() bool { return len(echoHandler.records()) == 2 }, 5*time.Second, 20*time.Millisecond,
		"the recovered flow's first datagram never reached the server")
	require.Equal(t, []string{"marker-normal", "marker-recovered"}, echoHandler.records(),
		"the refused flow's marker must never reach the server, and the recovered flow's must")

	_ = net.IPv4len
}

// TestUDPCarrierReuseNeedsNoNewPermit is the control the joint case needs on the other side: while the
// gate has no room at all, a new UDP session on an ESTABLISHED carrier must still work, and a cold
// outbound must still be refused. Without both halves, "reuse does not re-charge" would be untested.
func TestUDPCarrierReuseNeedsNoNewPermit(t *testing.T) {
	var level atomic.Int32
	level.Store(int32(resourceguard.LevelNormal))
	guard := newPressureHysteriaGuard(&level)
	ctx := resourceguard.NewContext(context.Background(), guard)

	handler := &echoUDPHandler{hysteriaCarrierHandler: &hysteriaCarrierHandler{}}
	port := startHysteriaUDPCarrierServer(t, handler)
	established := newAdmittedHysteriaOutbound(t, port, guard)
	destination := M.ParseSocksaddr("echo.test:53")

	// First session: builds the carrier and proves the round trip works before any pressure exists.
	first, err := established.ListenPacket(ctx, destination)
	require.NoError(t, err)
	_, err = first.WriteTo([]byte("marker-first"), destination)
	require.NoError(t, err)
	require.NoError(t, first.SetReadDeadline(time.Now().Add(5*time.Second)))
	reply := make([]byte, 64)
	count, _, err := first.ReadFrom(reply)
	require.NoError(t, err)
	require.Equal(t, "marker-first", string(reply[:count]))

	// Exhaust the gate with a creation that stays in flight.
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
		"the in-flight creation never started, so the gate is not exhausted")
	level.Store(int32(resourceguard.LevelCritical))

	// Reuse: a second UDP session on the established carrier, while the gate has no room.
	reused, err := established.ListenPacket(ctx, destination)
	require.NoError(t, err, "a new session on an established carrier must not need a permit")
	_, err = reused.WriteTo([]byte("marker-reused"), destination)
	require.NoError(t, err)
	require.NoError(t, reused.SetReadDeadline(time.Now().Add(5*time.Second)))
	count, _, err = reused.ReadFrom(reply)
	require.NoError(t, err)
	require.Equal(t, "marker-reused", string(reply[:count]))
	_ = reused.Close()

	// Control: a cold outbound is still refused at the same moment.
	cold := newAdmittedHysteriaOutbound(t, port, guard)
	_, err = cold.ListenPacket(ctx, destination)
	require.Error(t, err, "with the gate exhausted a cold outbound must be refused")
	require.True(t, errors.Is(err, resourceguard.ErrQueueFull) || errors.Is(err, resourceguard.ErrWaitTimeout),
		"the refusal must be the gate's own error: %v", err)

	cancelInFlight()
	select {
	case <-inFlightResult:
	case <-time.After(5 * time.Second):
		t.Fatal("the in-flight creation did not return after cancellation")
	}
	require.Equal(t, []string{"marker-first", "marker-reused"}, handler.records())
	_ = first.Close()
}
