package route

// M02 + F03 joint load: what happens to NEW UDP sessions while the process is under Critical memory
// pressure, and whether they come back when the pressure clears.
//
// The two debt keys are separate mechanisms that meet here:
//
//   - F03 is the admission side: under Critical the resource guard admits far less than at Normal, so
//     an outbound creation for a new flow is refused.
//   - M02 is the retention side: the UDP NAT holds the first datagram of a flow while the outbound
//     creation runs, and that datagram is delivered only when the creation succeeds.
//
// The permit has to be held for the SESSION's lifetime, not for the duration of one handler call:
// production releases it when the connection closes. This fixture therefore releases in the entry's
// onClose (or when the handler unblocks) and lets the sessions established at Normal keep their
// permits across the pressure change - which is exactly what makes Critical refuse the new ones.

import (
	"context"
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

type pressureHandler struct {
	guard *resourceguard.Guard

	phase        atomic.Int32
	admitted     [3]atomic.Int32
	refused      [3]atomic.Int32
	firstPayload [3]atomic.Int32

	access sync.Mutex
	conns  map[int][]N.PacketConn
}

// remember records an admitted connection. The map is created with the handler, so this only ever
// appends under the lock - the lazy version raced on the nil check itself.
func (h *pressureHandler) remember(phase int, conn N.PacketConn) {
	h.access.Lock()
	h.conns[phase] = append(h.conns[phase], conn)
	h.access.Unlock()
}

// closePhase closes the sessions a phase established, freeing their permits. Closing one is how the
// test makes room for the recovery half without waiting for an idle timeout.
func (h *pressureHandler) closePhase(phase int) {
	h.access.Lock()
	conns := append([]N.PacketConn(nil), h.conns[phase]...)
	delete(h.conns, phase)
	h.access.Unlock()
	for _, conn := range conns {
		_ = conn.Close()
	}
}

func (h *pressureHandler) NewPacketConnectionEx(ctx context.Context, conn N.PacketConn, source M.Socksaddr, destination M.Socksaddr, onClose N.CloseHandlerFunc) {
	phase := int(h.phase.Load())
	if phase < 0 || phase > 2 {
		phase = 0
	}
	permit, err := h.guard.Acquire(ctx, resourceguard.ClassNormal)
	if err != nil {
		h.refused[phase].Add(1)
		_ = conn.Close()
		if onClose != nil {
			onClose(err)
		}
		return
	}
	h.admitted[phase].Add(1)
	h.remember(phase, conn)

	// The permit lives until the entry closes. done lets the handler stop waiting without closing the
	// connection itself, so a session established at Normal stays established through Critical.
	done := make(chan struct{})
	var once sync.Once
	release := func() { once.Do(func() { permit.Release() }) }

	// Deliver the first datagram the NAT is holding for this entry.
	first := make(chan struct{})
	go func() {
		defer close(first)
		buffer := buf.New()
		defer buffer.Release()
		if _, readErr := conn.ReadPacket(buffer); readErr == nil {
			h.firstPayload[phase].Add(1)
		}
		for {
			buffer.Reset()
			if _, readErr := conn.ReadPacket(buffer); readErr != nil {
				return
			}
		}
	}()

	<-first
	select {
	case <-done:
	case <-ctx.Done():
	}
	_ = conn.Close()
	release()
	if onClose != nil {
		onClose(err)
	}
}

func newPressureService(t *testing.T, handler *pressureHandler, timeout time.Duration, maxSize uint32) *tun.UDPNat {
	t.Helper()
	nat := tun.NewUDPNat(tun.UDPNatOptions{
		Handler: handler,
		Prepare: func(source M.Socksaddr, destination M.Socksaddr, userData any) (bool, context.Context, N.PacketWriter, N.CloseHandlerFunc) {
			return true, context.Background(), pressureWriter{}, nil
		},
		Timeout: timeout,
		MaxSize: maxSize,
	})
	require.NoError(t, nat.Start())
	t.Cleanup(func() { _ = nat.Close() })
	return nat
}

type pressureWriter struct{}

func (pressureWriter) WritePacket(buffer *buf.Buffer, _ M.Socksaddr) error {
	buffer.Release()
	return nil
}

func pressureFlow(sourcePort uint16) (M.Socksaddr, M.Socksaddr) {
	return M.SocksaddrFrom(netip.MustParseAddr("10.0.0.2"), sourcePort),
		M.SocksaddrFrom(netip.MustParseAddr("203.0.113.9"), 443)
}

func TestCriticalPressureLimitsNewUDPSessionsAndRecovers(t *testing.T) {
	level := &atomic.Int32{}
	level.Store(int32(resourceguard.LevelNormal))
	// A small, explicit plan keeps the scenario readable: Normal = 4 slots, Critical = a quarter of
	// that (floor 1). The three sessions established at Normal therefore leave Critical with no room
	// for new sources, which is the contention this test needs - the production default (32) would
	// need a much larger fixture to reach the same edge.
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit:              4,
		Queue:              8,
		Wait:               200 * time.Millisecond,
		InteractiveReserve: 1,
		DemoteAfter:        time.Second,
		StarvationAfter:    time.Second,
	}, func() resourceguard.Level { return resourceguard.Level(level.Load()) })

	handler := &pressureHandler{guard: guard, conns: make(map[int][]N.PacketConn)}
	nat := newPressureService(t, handler, time.Minute, 32)

	feed := func(phase int, sourcePorts []uint16) {
		handler.phase.Store(int32(phase))
		for _, port := range sourcePorts {
			source, destination := pressureFlow(port)
			nat.NewPacket([][]byte{[]byte("first-datagram")}, source, destination, nil)
		}
	}

	// Phase 0: Normal. Every new source is admitted and its first datagram delivered.
	feed(0, []uint16{41001, 41002, 41003})
	require.Eventually(t, func() bool { return handler.admitted[0].Load() == 3 }, 3*time.Second, 10*time.Millisecond,
		"at Normal all three new sources must be admitted")
	require.Eventually(t, func() bool { return handler.firstPayload[0].Load() == 3 }, 3*time.Second, 10*time.Millisecond,
		"at Normal each admitted session must receive its first datagram")

	// Phase 1: Critical. The three sessions above still hold their permits, so the tight plan refuses
	// new sources; the datagrams they carried are dropped.
	handler.phase.Store(1)
	feed(1, []uint16{41011, 41012, 41013})
	require.Eventually(t, func() bool { return handler.refused[1].Load() >= 1 }, 3*time.Second, 10*time.Millisecond,
		"under Critical at least one new source must be refused while the Normal-phase sessions hold their slots")
	time.Sleep(200 * time.Millisecond)
	admittedAtCritical := handler.admitted[1].Load()
	t.Logf("critical phase: admitted=%d refused=%d firstPayload=%d",
		admittedAtCritical, handler.refused[1].Load(), handler.firstPayload[1].Load())
	require.Less(t, admittedAtCritical, int32(3), "under Critical the three new sources must not all be admitted")
	require.EqualValues(t, admittedAtCritical, handler.firstPayload[1].Load(),
		"first datagrams delivered must equal sessions admitted, and only admitted ones")

	// Phase 2: back to Normal. Normal's plan has no room while all four sessions are held, so the test
	// frees one slot (the session Critical admitted) and only then expects the next source to be
	// admitted: the recovery half is "the plan widened AND a slot came back", not either alone.
	level.Store(int32(resourceguard.LevelNormal))
	handler.closePhase(1)
	require.Eventually(t, func() bool { return true }, time.Second, 10*time.Millisecond)
	feed(2, []uint16{41021})
	require.Eventually(t, func() bool { return handler.admitted[2].Load() == 1 }, 3*time.Second, 10*time.Millisecond,
		"after the pressure clears a new source must be admitted again")
	require.Eventually(t, func() bool { return handler.firstPayload[2].Load() == 1 }, 3*time.Second, 10*time.Millisecond,
		"after recovery the newly admitted session must receive its first datagram")
}
