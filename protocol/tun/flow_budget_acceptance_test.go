package tun

// A-01 host acceptance on the product path: the Go TUN stack's per-flow budget, a burst that
// exceeds it, and the return of both the flow table and the goroutines to zero.
//
// # What the budget is
//
// The budget is a live-flow COUNT, not a byte budget and not a separate goroutine limiter:
// goEngine.flowCapacity bounds len(engine.flows). handleTCPSyn inserts a flow into that map and
// goDispatch runs the handler call in its own goroutine, so the capacity is the only bound on the
// dispatcher goroutines a burst of flows can create. At capacity evictFlow drops a dead or
// SYN_RECEIVED flow; established flows are never evicted, and a SYN with nothing evictable is
// dropped. Every terminal path removes the flow key (immediately, or at the FIN/abort linger).
//
// # Why this test is shaped this way
//
// flowCapacity is a build-profile constant in sing-tun (16384 on the default profile, 1024 on
// iOS), not a StackOptions field. There is no product knob to lower it, so this test runs at the
// REAL default capacity: it submits capacity+1 SYNs, of which the last one must evict a half-open
// flow - the only way all of them can be accepted - and then proves that only capacity flows can
// be established and that nothing survives the teardown. The exact constant is asserted on purpose:
// if the pinned sing-tun changes the profile, this acceptance must be re-read rather than silently
// drifting.
//
// The path is the product one: singtun.NewStack("go", ...) - the same constructor
// protocol/tun/inbound.go uses - over the in-memory device, raw IPv4/TCP frames as the device side,
// the real engine, the real TCP state machine and a real Handler. No kernel TUN device, no
// privilege and no external network are involved, so it runs on the Windows host. The SYN/ACK
// numbers come from the stack's own SYN-ACK frames, because the main repository consumes sing-tun
// as a pinned module and cannot read the unexported GoConn fields.
//
// # Why the burst is paced, not written in one go
//
// sing-tun's flow-judgement stage (ForwardStage.dispatch) parks a copy of every packet whose flow
// verdict is still being computed and holds at most flowHoldCapacity (512) packets across all
// in-flight judgements; beyond that it DROPS the packet on purpose - "a slow JudgeFlow must not be
// able to grow the stage without bound" (sing-tun flow_dispatch.go). judge() runs on a fresh
// goroutine and its verdict is applied by the engine's resume pump, so the burst may not outrun
// that handoff. On one P it does: a single unpaced 16,385-frame write is read whole by the engine,
// consumed whole by the stage, but thousands of SYN judgements never get a hold slot, the SYNs are
// shed and handler.accepted stalls far below the burst with the engine parked in goMemoryIO.wait
// and the device ring empty - which reads exactly like a lost wakeup but is bounded shedding. On a
// multi-core runner the judge goroutines keep up and the same unpaced write lands whole, which is
// why this only showed up under GOMAXPROCS=1. A real peer recovers from a shed SYN by retransmitting
// it after its RTO; this acceptance instead paces the write (see submitBurst) so every SYN reaches
// the flow table on any number of Ps, which is the property the capacity assertion actually needs.

import (
	"context"
	"net"
	"net/netip"
	"runtime"
	"sync/atomic"
	"testing"
	"time"

	singtun "github.com/sagernet/sing-tun"
	chksum "github.com/sagernet/sing-tun/gtcpip/checksum"
	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

const (
	// flowBudgetCapacity is goFlowCapacity for the default (non-iOS) sing-tun profile, which is
	// what this host build uses: max(goFlowCapacity/engineCount, 1024) with one MemoryTun queue.
	flowBudgetCapacity = 16384
	// flowBudgetBurst is one flow past the budget: the smallest burst that must evict.
	flowBudgetBurst = flowBudgetCapacity + 1

	flowBudgetClient      = "172.19.0.2"
	flowBudgetDestination = "203.0.113.7:443"
	flowBudgetClientISN   = uint32(1000)
	flowBudgetBasePort    = uint16(22000)

	// flowBudgetChunk is both the device write chunk and the pacing unit of the burst. It must stay
	// well below sing-tun's flowHoldCapacity (512): that is the stage's packet hold budget for
	// verdicts in flight, and exceeding it sheds SYNs (see the header).
	flowBudgetChunk = 128
)

// flowBudgetHandler is the product consumer's shape: complete the handshake, close immediately.
// That is a short flow - established and finished at once - and it is what makes the per-flow
// dispatcher goroutine a measurable, finite thing.
type flowBudgetHandler struct {
	accepted        atomic.Int64
	established     atomic.Int64
	handshakeFailed atomic.Int64
	returned        atomic.Int64
	// establishedPorts is indexed by client port minus the base; the test retries the ACK only
	// for flows that have not reported establishment yet.
	establishedPorts []atomic.Bool
}

func (h *flowBudgetHandler) JudgeFlow(uint8, netip.AddrPort, netip.AddrPort, []byte) singtun.FlowVerdict {
	return singtun.FlowVerdict{Action: singtun.ActionAccept}
}

func (h *flowBudgetHandler) NewDNSPacket([]byte, M.Socksaddr, M.Socksaddr, N.PacketWriter) {}

func (h *flowBudgetHandler) NewConnectionEx(_ context.Context, conn net.Conn, source M.Socksaddr, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	h.accepted.Add(1)
	goConn, isGoConn := conn.(*singtun.GoConn)
	if isGoConn {
		if err := goConn.HandshakeSuccess(); err == nil {
			h.established.Add(1)
			if index := int(source.Port) - int(flowBudgetBasePort); index >= 0 && index < len(h.establishedPorts) {
				h.establishedPorts[index].Store(true)
			}
		} else {
			// The flow was detached before it completed: for this test that is the one flow the
			// budget had to evict to accept the burst.
			h.handshakeFailed.Add(1)
		}
		_ = goConn.Close()
	}
	h.returned.Add(1)
}

func (h *flowBudgetHandler) NewPacketConnectionEx(_ context.Context, conn N.PacketConn, _ M.Socksaddr, _ M.Socksaddr, _ N.CloseHandlerFunc) {
	_ = conn.Close()
}

type flowBudgetFixture struct {
	device  *singtun.MemoryTun
	goStack *singtun.Go
	handler *flowBudgetHandler
	// synAckSequence[index] is the stack's SYN-ACK sequence + 1 for the flow whose client port is
	// flowBudgetBasePort+index; zero until that frame has been emitted.
	synAckSequence []atomic.Uint32
}

func newFlowBudgetFixture(t *testing.T, handler *flowBudgetHandler) *flowBudgetFixture {
	t.Helper()
	fixture := &flowBudgetFixture{
		handler:        handler,
		synAckSequence: make([]atomic.Uint32, flowBudgetBurst),
	}
	destinationPort := netip.MustParseAddrPort(flowBudgetDestination).Port()
	fixture.device = singtun.NewMemoryTun(singtun.MemoryTunOptions{
		MTU: 1500,
		Outbound: func(packets []*buf.Buffer) {
			for _, packet := range packets {
				frame := packet.Bytes()
				if len(frame) < header.IPv4MinimumSize+header.TCPMinimumSize {
					continue
				}
				ipHdr := header.IPv4(frame)
				if !ipHdr.IsValid(len(frame)) || ipHdr.TransportProtocol() != header.TCPProtocolNumber {
					continue
				}
				tcpHdr := header.TCP(ipHdr.Payload())
				if tcpHdr.SourcePort() != destinationPort {
					continue
				}
				index := int(tcpHdr.DestinationPort()) - int(flowBudgetBasePort)
				if index < 0 || index >= len(fixture.synAckSequence) {
					continue
				}
				flags := tcpHdr.Flags()
				if flags&(header.TCPFlagSyn|header.TCPFlagAck) == header.TCPFlagSyn|header.TCPFlagAck {
					fixture.synAckSequence[index].Store(tcpHdr.SequenceNumber() + 1)
				}
			}
			buf.ReleaseMulti(packets)
		},
	})
	stack, err := singtun.NewStack("go", singtun.StackOptions{
		Context: context.Background(),
		Tun:     fixture.device,
		TunOptions: singtun.Options{
			Name:                      "flow-budget",
			MTU:                       1500,
			Inet4Address:              []netip.Prefix{netip.MustParsePrefix("172.19.0.1/30")},
			EXP_ExternalConfiguration: true,
			Logger:                    logger.NOP(),
		},
		Handler:     handler,
		Logger:      logger.NOP(),
		UDPTimeout:  time.Minute,
		ICMPTimeout: time.Minute,
	})
	require.NoError(t, err)
	require.NoError(t, stack.Start())
	goStack, isGoStack := stack.(*singtun.Go)
	require.True(t, isGoStack, "the go stack constructor must publish a *singtun.Go")
	fixture.goStack = goStack
	t.Cleanup(func() {
		_ = stack.Close()
		_ = fixture.device.Close()
	})
	return fixture
}

func (f *flowBudgetFixture) writeAll(t *testing.T, packets [][]byte) {
	t.Helper()
	for len(packets) > 0 {
		chunk := packets[:min(len(packets), flowBudgetChunk)]
		err := f.device.WaitWritePackets(chunk)
		require.NoError(t, err, "inject the burst")
		packets = packets[len(chunk):]
	}
}

// submitBurst writes the SYN burst so that every SYN reaches the flow table, on any number of Ps.
//
// The barrier is the handler's own count: the next chunk is only written after every SYN of the
// previous one has been dispatched, so the judgement stage's hold budget is drained between chunks
// instead of accumulating a whole burst of pending verdicts. Without the barrier the write outruns
// the judge/resume handoff on a single P and the stage sheds the excess by design (see the header),
// which would leave handler.accepted permanently below the burst and turn the capacity acceptance
// into a scheduling race. The failure mode is still bounded: a chunk that is not dispatched within
// 30 s fails with the counts instead of hanging into the test timeout.
func (f *flowBudgetFixture) submitBurst(t *testing.T, packets [][]byte) {
	t.Helper()
	for start := 0; start < len(packets); start += flowBudgetChunk {
		end := min(start+flowBudgetChunk, len(packets))
		err := f.device.WaitWritePackets(packets[start:end])
		require.NoError(t, err, "inject the burst")
		require.Eventually(t, func() bool {
			return f.handler.accepted.Load() >= int64(end)
		}, 30*time.Second, time.Millisecond,
			"only %d of the first %d SYN frames were dispatched; sing-tun's flow-judgement stage "+
				"sheds a burst that outruns its verdict handoff, so a paced chunk must not stall",
			f.handler.accepted.Load(), end)
	}
}

func flowBudgetTCPPacket(clientPort uint16, seq, ack uint32, flags header.TCPFlags) []byte {
	source := netip.MustParseAddr(flowBudgetClient)
	destination := netip.MustParseAddrPort(flowBudgetDestination)
	packet := make([]byte, header.IPv4MinimumSize+header.TCPMinimumSize)
	ipHdr := header.IPv4(packet)
	ipHdr.Encode(&header.IPv4Fields{
		TotalLength: uint16(len(packet)),
		TTL:         64,
		Protocol:    uint8(header.TCPProtocolNumber),
		SrcAddr:     source,
		DstAddr:     destination.Addr(),
	})
	ipHdr.SetChecksum(0)
	ipHdr.SetChecksum(^ipHdr.CalculateChecksum())
	tcpHdr := header.TCP(ipHdr.Payload())
	tcpHdr.Encode(&header.TCPFields{
		SrcPort:    clientPort,
		DstPort:    destination.Port(),
		SeqNum:     seq,
		AckNum:     ack,
		DataOffset: header.TCPMinimumSize,
		Flags:      flags,
		WindowSize: 65535,
	})
	pseudo := header.PseudoHeaderChecksum(header.TCPProtocolNumber, ipHdr.SourceAddressSlice(), ipHdr.DestinationAddressSlice(), header.TCPMinimumSize)
	tcpHdr.SetChecksum(0)
	tcpHdr.SetChecksum(^chksum.Checksum(tcpHdr, pseudo))
	return packet
}

func (f *flowBudgetFixture) reservedPort(i int) uint16 {
	return flowBudgetBasePort + uint16(i)
}

func (f *flowBudgetFixture) endpointAlive(clientPort uint16) bool {
	return f.goStack.HasEndpoint(
		uint8(header.TCPProtocolNumber),
		netip.MustParseAddrPort(flowBudgetDestination),
		netip.AddrPortFrom(netip.MustParseAddr(flowBudgetClient), clientPort),
	)
}

// TestTUNFlowBudgetBurstBeyondCapacityReturnsToZero is the A-01 acceptance: submit one flow more
// than the budget can hold, prove every SYN was accepted (so the extra one was made room for by
// eviction), establish as many flows as the budget allows, close them all, and require the flow
// table, the dispatcher calls and the goroutines to be back at zero.
func TestTUNFlowBudgetBurstBeyondCapacityReturnsToZero(t *testing.T) {
	handler := &flowBudgetHandler{establishedPorts: make([]atomic.Bool, flowBudgetBurst)}
	fixture := newFlowBudgetFixture(t, handler)

	baselineDispatched := singtun.TCPDispatcherStats().TCPAccepted
	runtime.GC()
	runtime.Gosched()
	baselineGoroutines := runtime.NumGoroutine()

	syns := make([][]byte, 0, flowBudgetBurst)
	for index := range flowBudgetBurst {
		syns = append(syns, flowBudgetTCPPacket(fixture.reservedPort(index), flowBudgetClientISN, 0, header.TCPFlagSyn))
	}
	start := time.Now()
	fixture.submitBurst(t, syns)

	// Every SYN of the burst must be accepted. With the table already at capacity the only way the
	// last one can be is evictFlow freeing a half-open flow, which is exactly the budget's job.
	require.Eventually(t, func() bool {
		return handler.accepted.Load() == flowBudgetBurst
	}, 10*time.Second, time.Millisecond,
		"the whole burst must be accepted; the capacity+1th SYN needs an eviction to make room")
	acceptedElapsed := time.Since(start)

	// The handlers are parked in HandshakeSuccess, one dispatcher goroutine per live flow. The
	// active counter is the measured peak of that per-flow goroutine population: capacity flows,
	// with the one evicted flow already returned.
	require.Eventually(t, func() bool {
		return singtun.TCPDispatcherStats().TCPActive == int64(flowBudgetCapacity)
	}, 10*time.Second, time.Millisecond,
		"%d dispatcher calls in flight, want the %d-flow capacity", singtun.TCPDispatcherStats().TCPActive, flowBudgetCapacity)
	peakDispatchers := singtun.TCPDispatcherStats().TCPActive

	// Wait until the surviving flows have reported their SYN-ACK: that frame carries the sequence
	// number the device must acknowledge. Exactly one flow was evicted, so capacity SYN-ACKs must
	// exist even if the evicted flow's handler never ran.
	require.Eventually(t, func() bool {
		announced := 0
		for index := range flowBudgetBurst {
			if fixture.synAckSequence[index].Load() != 0 {
				announced++
			}
		}
		return announced >= flowBudgetCapacity
	}, 10*time.Second, time.Millisecond, "the surviving flows never announced a SYN-ACK")

	// Complete the handshakes. The engine drops an ACK that arrives before the handler reports the
	// handshake (processAck returns false while the flow is not engaged), so the device retries,
	// which is what a real peer does when it receives a SYN-ACK retransmission.
	ackDeadline := time.Now().Add(15 * time.Second)
	for handler.established.Load() < flowBudgetCapacity {
		require.True(t, time.Now().Before(ackDeadline),
			"only %d of %d flow budget slots established", handler.established.Load(), flowBudgetCapacity)
		acks := make([][]byte, 0, flowBudgetCapacity)
		for index := range flowBudgetBurst {
			ack := fixture.synAckSequence[index].Load()
			if ack == 0 || handler.establishedPorts[index].Load() {
				continue
			}
			acks = append(acks, flowBudgetTCPPacket(fixture.reservedPort(index), flowBudgetClientISN+1, ack, header.TCPFlagAck))
		}
		fixture.writeAll(t, acks)
		time.Sleep(2 * time.Millisecond)
	}
	establishedElapsed := time.Since(start)

	require.Equal(t, int64(flowBudgetCapacity), handler.established.Load(),
		"as many flows as the budget allows must establish")
	require.Equal(t, int64(flowBudgetBurst-flowBudgetCapacity), handler.handshakeFailed.Load(),
		"exactly one accepted flow must have been evicted before it could establish")

	// The consumer-visible flow table, measured after every handshake completed and before any
	// reset: exactly the capacity, not the burst. This also proves the after-reset assertion below
	// is not vacuous - HasEndpoint does resolve a live or FIN-linger flow.
	alive := 0
	for index := range flowBudgetBurst {
		if fixture.endpointAlive(fixture.reservedPort(index)) {
			alive++
		}
	}
	require.Equal(t, flowBudgetCapacity, alive,
		"the flow directory resolves %d endpoints after the burst, want the capacity %d", alive, flowBudgetCapacity)

	// Every handler closes its connection as soon as it is established, so every dispatcher call
	// must return; no flow may be left holding a goroutine.
	require.Eventually(t, func() bool {
		return handler.returned.Load() == flowBudgetBurst
	}, 15*time.Second, time.Millisecond, "%d of %d handler calls returned", handler.returned.Load(), flowBudgetBurst)

	// Abort every flow from the device side. A RST on a live flow and a RST on a FIN-linger
	// tombstone both remove the key, so this is the terminal release for both shapes.
	resets := make([][]byte, 0, flowBudgetBurst)
	for index := range flowBudgetBurst {
		resets = append(resets, flowBudgetTCPPacket(fixture.reservedPort(index), flowBudgetClientISN+1, 0, header.TCPFlagRst))
	}
	fixture.writeAll(t, resets)

	require.Eventually(t, func() bool {
		for index := range flowBudgetBurst {
			if fixture.endpointAlive(fixture.reservedPort(index)) {
				return false
			}
		}
		return true
	}, 10*time.Second, 2*time.Millisecond,
		"the flow directory still resolves at least one endpoint after every flow was reset")
	releasedElapsed := time.Since(start)

	require.Equal(t, int64(0), singtun.TCPDispatcherStats().TCPActive,
		"a dispatcher call is still in flight after every flow closed")
	remaining := 0
	for index := range flowBudgetBurst {
		if fixture.endpointAlive(fixture.reservedPort(index)) {
			remaining++
		}
	}
	require.Zero(t, remaining, "the flow directory still holds entries after the burst")
	require.Equal(t, int64(flowBudgetBurst), handler.accepted.Load())
	require.Equal(t, int64(flowBudgetBurst), handler.returned.Load())
	if got := singtun.TCPDispatcherStats().TCPAccepted - baselineDispatched; got != flowBudgetBurst {
		t.Fatalf("the dispatcher accepted %d logical flows, want %d", got, flowBudgetBurst)
	}

	require.Eventually(t, func() bool {
		return runtime.NumGoroutine() <= baselineGoroutines+8
	}, 5*time.Second, 2*time.Millisecond,
		"goroutines did not fall back: %d before the burst, %d after it", baselineGoroutines, runtime.NumGoroutine())

	t.Logf("A-01 product-path acceptance: capacity=%d injected=%d accepted=%d established=%d evicted-before-handshake=%d peak-dispatchers=%d flow-table-before-release=%d end-flows=%d end-dispatchers=%d goroutines=%d->%d; burst=%v establish=%v release=%v",
		flowBudgetCapacity, flowBudgetBurst, handler.accepted.Load(), handler.established.Load(),
		handler.handshakeFailed.Load(), peakDispatchers, alive, remaining, singtun.TCPDispatcherStats().TCPActive,
		baselineGoroutines, runtime.NumGoroutine(),
		acceptedElapsed.Round(time.Millisecond), establishedElapsed.Round(time.Millisecond), releasedElapsed.Round(time.Millisecond))
}
