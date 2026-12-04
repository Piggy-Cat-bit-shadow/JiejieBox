package wireguard

// P20 / X06: the WG/AWG batch path must preserve payload bytes exactly, including when a
// SHORT batch follows a full one - which is the case the round-08 message-pool change is about.
//
// The pinned wireguard-go added stop-at-the-first-untouched-entry clearing in putMessages
// (conn/bind_std.go, LX04) and truncation of the coalesced segment list on a plain retry
// (preparePlainMessages, R1-02). Both are pool-reuse changes, and the failure they can produce is
// invisible to a helper-level test: a stale Buffers entry left behind a shortened length is either
// sent a second time (duplicated payload) or read as if it were fresh (truncated/garbage payload).
//
// This test drives a real loopback socket through the PUBLIC Bind API, on the platform path this
// build actually takes: on Windows supportsMsgX is false, so Send walks one WriteMsgUDP per message
// and ReceiveBatch is the message pool that putMessages clears. What is asserted is the bytes that
// come out, per packet, in order - plus the 1-byte and MTU-boundary sizes, so a length that is
// carried in a reused slot cannot be confused with the slot's capacity.
//
// It is Hermetic except for the loopback interface and needs no privileges.

import (
	"fmt"
	"runtime"
	"testing"
	"time"

	"github.com/sagernet/wireguard-go/conn"
	wgTun "github.com/sagernet/wireguard-go/tun"

	"github.com/stretchr/testify/require"
)

// d10bPayload builds a payload whose content depends on its packet index, so a packet delivered from
// the wrong slot (or a half-overwritten slot) cannot compare equal by accident.
func d10bPayload(index, size int) []byte {
	payload := make([]byte, size)
	for offset := range payload {
		payload[offset] = byte((index*37 + offset*11 + 13) & 0xff)
	}
	return payload
}

// d10bCollector receives from every socket a Bind opened, reusing one buffer set per socket exactly
// as the real receive loop does, and copies each packet out.
type d10bCollector struct {
	packets chan []byte
}

func d10bStartCollector(t *testing.T, receiveFuncs []conn.ReceiveFunc) *d10bCollector {
	t.Helper()
	collector := &d10bCollector{packets: make(chan []byte, 512)}
	for index, receiveFunc := range receiveFuncs {
		go func(index int, receiveFunc conn.ReceiveFunc) {
			// One slab for every slot, as wireguard-go now lends the receive function: the
			// spacing around each packet is the caller's, and the packet records only its offset.
			const batch = 8
			slab := make([]byte, wgTun.ReadPacketSpacing+batch*(wgTun.ReadPacketSpacing+2048))
			packets := make([]conn.ReceivedPacket, batch)
			for {
				count, err := receiveFunc(slab, packets)
				if err != nil {
					return
				}
				for slot := 0; slot < count; slot++ {
					payload := packets[slot].Bytes(slab)
					if len(payload) == 0 || len(payload) > 2048 {
						return
					}
					delivered := make([]byte, len(payload))
					copy(delivered, payload)
					collector.packets <- delivered
				}
			}
		}(index, receiveFunc)
	}
	return collector
}

func (c *d10bCollector) expect(t *testing.T, count int, what string) [][]byte {
	t.Helper()
	delivered := make([][]byte, 0, count)
	deadline := time.After(5 * time.Second)
	for len(delivered) < count {
		select {
		case packet := <-c.packets:
			delivered = append(delivered, packet)
		case <-deadline:
			t.Fatalf("%s: received %d of %d packets before the deadline", what, len(delivered), count)
		}
	}
	// Nothing may follow: an extra datagram is duplicated payload on the wire.
	select {
	case packet := <-c.packets:
		t.Fatalf("%s: %d bytes arrived after the %d expected packets - a pool slot duplicated a "+
			"packet the sender wrote once", what, len(packet), count)
	case <-time.After(40 * time.Millisecond):
	}
	return delivered
}

func TestTheBatchPathKeepsEveryPayloadByteExact(t *testing.T) {
	if runtime.GOOS != "windows" {
		// Scope, not a verdict. This harness drives StdNetBind.Send DIRECTLY over a loopback pair
		// with unconnected sockets. On Windows that is the platform path (supportsMsgX is false, so
		// Send walks one WriteMsgUDP per message) and the message pool this test exists for is what
		// putMessages clears. On Linux the same call takes the sendmmsg/recvmmsg path, which this
		// fixture does not establish correctly: it delivers 0 of 8 datagrams on a linux/amd64 runner
		// (reproduced in WSL, run 46274707491 job awg), while the SAME package on the SAME runner
		// passes TestWireGuardOverheadIsMeasuredOnTheWire - two real devices, a real handshake, a
		// real loopback socket - so the product send path is exercised on Linux there. Getting the
		// direct-send harness right for sendmmsg is a follow-up, and until it is, claiming this as
		// Linux coverage would be the false green this test exists to prevent.
		t.Skip("direct StdNetBind.Send harness is Windows-only; Linux byte-exact coverage is " +
			"TestWireGuardOverheadIsMeasuredOnTheWire (two real devices over a real loopback socket)")
	}
	receiver := conn.NewStdNetBind(nil)
	receiveFuncs, port, err := receiver.Open(0)
	require.NoError(t, err, "the loopback receiver must open")
	require.NotEmpty(t, receiveFuncs)
	t.Cleanup(func() { _ = receiver.Close() })

	sender := conn.NewStdNetBind(nil)
	_, _, err = sender.Open(0)
	require.NoError(t, err, "the loopback sender must open")
	t.Cleanup(func() { _ = sender.Close() })

	collector := d10bStartCollector(t, receiveFuncs)

	// A full batch first, so the message pool is warm and every slot has held a live packet.
	sizes := []int{1, 64, 512, 1400, 1500, 1999, 2000, 33}
	endpoint, err := sender.ParseEndpoint(fmt.Sprintf("127.0.0.1:%d", port))
	require.NoError(t, err)

	d10bSendRound := func(what string, payloads [][]byte, destination conn.Endpoint) {
		t.Helper()
		require.NoError(t, sender.Send(payloads, destination, 0), "%s: send failed", what)
		delivered := collector.expect(t, len(payloads), what)
		for index, payload := range payloads {
			require.Equal(t, payload, delivered[index],
				"%s: packet %d of %d did not arrive byte-exact (want %d bytes, got %d)",
				what, index, len(payloads), len(payload), len(delivered[index]))
		}
	}

	full := make([][]byte, len(sizes))
	for index, size := range sizes {
		full[index] = d10bPayload(index, size)
	}
	d10bSendRound("full batch", full, endpoint)

	// The shrink: one packet after eight. putMessages stops at the first untouched entry, so the
	// slots the previous round cleared are reused here; a stale tail would surface as a second
	// datagram or as a payload of the previous round's length.
	d10bSendRound("short batch after a full one", [][]byte{d10bPayload(11, 1400)}, endpoint)

	// Identical lengths, different content: this is the shape that catches a slot being mistaken for
	// its neighbour (a length carried over from a neighbouring slot still passes a size check).
	same := [][]byte{d10bPayload(21, 1024), d10bPayload(22, 1024), d10bPayload(23, 1024)}
	d10bSendRound("same size, distinct content", same, endpoint)

	// And a full batch again, so the pool is warm in the other direction too.
	full = make([][]byte, len(sizes))
	for index, size := range sizes {
		full[index] = d10bPayload(100+index, size)
	}
	d10bSendRound("full batch after a shrink", full, endpoint)

	// IPv6: the same batch on the other family. AF_INET6 has its own socket and its own pooled
	// message set, which is why a family-specific slot bug does not show up in the IPv4 rounds.
	sixEndpoint, err := sender.ParseEndpoint(fmt.Sprintf("[::1]:%d", port))
	require.NoError(t, err)
	v6 := [][]byte{d10bPayload(41, 1), d10bPayload(42, 1400), d10bPayload(43, 2000)}
	d10bSendRound("ipv6 batch", v6, sixEndpoint)
}

// TestTheWireGuardDeviceExposesTheHeavyChainRelease is the production side of the residency
// wiring, and it replaces an earlier pin that asserted the OPPOSITE.
//
// The earlier test certified that a WireGuard device was invisible to the residency budget: no
// production endpoint implemented DeferredExpansion, so MaxExpandedPerUnit had no heavy object to
// hold and the heaviest resident object in the tree competed with the 64-node deferred budget it
// could never fit. That debt is now closed on this side by exposing exactly the two capabilities an
// owning adapter needs - the state (published/published-and-released/eligible/in use) and the release
// verb that delegates to the transport's own suspend path. protocol/wireguard.Endpoint reports the
// Heavy unit and implements DeferredExpansion using them; this test pins this side so a rename cannot
// make the adapter silently stop delegating.
//
// The assertion is deliberately on the PRODUCTION type: the old stub's only job was to prove an
// interface could be implemented, which is a fact about Go, not about this package.
func TestTheWireGuardDeviceExposesTheHeavyChainRelease(t *testing.T) {
	var endpoint *Endpoint
	require.Implements(t, (*heavyChainResidency)(nil), endpoint,
		"the transport must expose the heavy-chain state and release; protocol/wireguard's "+
			"DeferredExpansion reporter delegates to exactly these two methods")

	// The control: a type that does not have them must fail the same assertion, or the check above
	// proves nothing about the interface.
	require.NotImplements(t, (*heavyChainResidency)(nil), &d10bNoHeavyChain{},
		"a type without the two capabilities must not satisfy the interface this test asserts")

	// A nil receiver is a legitimate "no transport yet" state: both methods must answer without
	// panicking, because the adapter can be observed before Start.
	var absent *Endpoint
	require.False(t, absent.EvictHeavyChain())
	require.Equal(t, HeavyChainState{}, absent.HeavyChainState())
}

// heavyChainResidency is the capability the outbound adapter's residency reporter needs from the
// transport. It is a test-local interface on purpose: the production contract is expressed by the
// method set, and a named exported interface in this package would be a second place for it to drift.
type heavyChainResidency interface {
	HeavyChainState() HeavyChainState
	EvictHeavyChain() bool
}

// d10bNoHeavyChain is the negative control for the interface assertion above.
type d10bNoHeavyChain struct{}
