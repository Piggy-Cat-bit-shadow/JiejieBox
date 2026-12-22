package socks

import (
	"context"
	"fmt"
	"net/netip"
	"sync"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// Independent review regression: two names that land on the same numeric relay endpoint must not be
// attributed to either of them on the reply path.
func TestOwnedReplyConflictLeavesNumericSource(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	ip := netip.MustParseAddr("203.0.113.70")
	setOwnershipLookupAnswers(h, map[string][]netip.Addr{
		"first.example":  {ip},
		"second.example": {ip},
	})
	first := M.ParseSocksaddr("first.example:5353")
	second := M.ParseSocksaddr("second.example:5353")
	conn, err := h.outbound.ListenPacket(context.Background(), first)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.WriteTo([]byte("one"), first.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, ip.String(), got.host)
	_, err = conn.WriteTo([]byte("two"), second.NetAddr())
	require.NoError(t, err)
	got2 := h.relay.awaitDatagram(t)
	require.Equal(t, ip.String(), got2.host)

	h.relay.sendReply(t, got2.from, M.SocksaddrFrom(ip, 5353), []byte("back"))
	buffer := make([]byte, 128)
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(wireTimeout)))
	n, addr, err := conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, "back", string(buffer[:n]))
	require.Equal(t, ip.String()+":5353", addr.String(),
		"an endpoint claimed by two names must be reported numerically, never as one arbitrary name")
}

// Independent review regression: the reply attribution table is bounded. After 512 newer endpoints the
// oldest one is forgotten (reply is numeric), while the newest one still maps back to its name.
func TestOwnedReturnMappingEvictsOldest(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false)
	ip := netip.MustParseAddr("203.0.113.71")
	answers := map[string][]netip.Addr{"oldest.example": {ip}}
	for i := 0; i < ownedDestinationReturnCapacity; i++ {
		answers[fmt.Sprintf("d%03d.example", i)] = []netip.Addr{ip}
	}
	setOwnershipLookupAnswers(h, answers)
	first := M.ParseSocksaddr("oldest.example:2000")
	conn, err := h.outbound.ListenPacket(context.Background(), first)
	require.NoError(t, err)
	defer conn.Close()
	_, err = conn.WriteTo([]byte("x"), first.NetAddr())
	require.NoError(t, err)
	got := h.relay.awaitDatagram(t)
	require.Equal(t, ip.String(), got.host)

	for i := 0; i < ownedDestinationReturnCapacity; i++ {
		destination := M.ParseSocksaddrHostPort(fmt.Sprintf("d%03d.example", i), uint16(2001+i))
		_, err = conn.WriteTo([]byte("y"), destination.NetAddr())
		require.NoError(t, err)
		got = h.relay.awaitDatagram(t)
		require.Equal(t, ip.String(), got.host)
	}
	require.NoError(t, conn.SetReadDeadline(time.Now().Add(wireTimeout)))
	buffer := make([]byte, 128)

	h.relay.sendReply(t, got.from, M.SocksaddrFrom(ip, 2000), []byte("old-reply"))
	n, addr, err := conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, "old-reply", string(buffer[:n]))
	require.Equal(t, ip.String()+":2000", addr.String(), "the evicted endpoint has no retained name")

	newestPort := uint16(2001 + ownedDestinationReturnCapacity - 1)
	h.relay.sendReply(t, got.from, M.SocksaddrFrom(ip, newestPort), []byte("new-reply"))
	n, addr, err = conn.ReadFrom(buffer)
	require.NoError(t, err)
	require.Equal(t, "new-reply", string(buffer[:n]))
	require.Equal(t, fmt.Sprintf("d%03d.example:%d", ownedDestinationReturnCapacity-1, newestPort), addr.String())
}

// Independent review regression: concurrent writes racing Close must be safe and must not deadlock.
func TestOwnedConnConcurrentWritesAndClose(t *testing.T) {
	h := newUDPOwnershipHarness(t, true, false, netip.MustParseAddr("203.0.113.72"))
	destination := M.ParseSocksaddr("race.example:15353")
	conn, err := h.outbound.ListenPacket(context.Background(), destination)
	require.NoError(t, err)
	var wait sync.WaitGroup
	for i := 0; i < 8; i++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			for j := 0; j < 300; j++ {
				_, _ = conn.WriteTo([]byte("x"), destination.NetAddr())
			}
		}()
	}
	time.Sleep(2 * time.Millisecond)
	closed := make(chan error, 1)
	go func() { closed <- conn.Close() }()
	wait.Wait()
	require.NoError(t, <-closed)
	_, err = conn.WriteTo([]byte("after-close"), destination.NetAddr())
	require.Error(t, err, "writes after Close must fail rather than reach the relay")
}
