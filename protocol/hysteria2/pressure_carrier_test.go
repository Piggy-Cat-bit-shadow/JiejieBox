package hysteria2

// M02 + F03 joint case on the real Hysteria2 outbound: what a NEW physical carrier costs while the
// process is under Critical pressure.
//
// # How the pressure is produced
//
// The permit belongs to the CREATION (resourceguard.AdmitCreation releases it when the create
// function returns), so a test that holds a permit by hand proves nothing about the product. This
// fixture instead makes a real creation stay in flight: a cold outbound is pointed at a UDP blackhole,
// so its QUIC handshake never completes and its admission permit stays held for as long as that
// handshake runs. The blackhole's datagram counter is the evidence that the creation actually started.
//
// With that permit held and the level at Critical, a second, independent cold outbound - pointed at
// the real echo server - must be refused by the gate, and the error must be the gate's own refusal
// (ErrQueueFull / ErrWaitTimeout), not a handshake or dial failure. Cancelling the in-flight creation
// returns the permit; the same cold outbound then creates successfully.
//
// # Why there is no first-datagram marker here
//
// The harness's packet handler closes the packet connection instead of echoing, and an echoing
// variant was written and measured: the reply did not arrive reliably (2 of 3 iterations timed
// out on the read), because the client's packet connection is bound to one destination while the
// server answers through its own session path. A flaky marker would have signed nothing, so it is
// not in this case. The first-datagram attribution is covered by the adapter/route cases that do
// not need a live Hysteria2 server, and this file asserts the admission verdict only.

import (
	"context"
	"errors"
	"net"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

func newPressureHysteriaGuard(level *atomic.Int32) *resourceguard.Guard {
	return resourceguard.NewGuard(resourceguard.Config{
		Limit:              1,
		Queue:              1,
		Wait:               300 * time.Millisecond,
		InteractiveReserve: 0,
		DemoteAfter:        time.Second,
		StarvationAfter:    time.Second,
	}, func() resourceguard.Level { return resourceguard.Level(level.Load()) })
}

func portOf(t *testing.T, address string) uint16 {
	t.Helper()
	_, portText, err := net.SplitHostPort(address)
	require.NoError(t, err)
	port, err := strconv.ParseUint(portText, 10, 16)
	require.NoError(t, err)
	return uint16(port)
}

func TestAnInFlightCreationExhaustsTheGateAndReturnsItOnCancel(t *testing.T) {
	var level atomic.Int32
	level.Store(int32(resourceguard.LevelNormal))
	guard := newPressureHysteriaGuard(&level)
	destination := M.ParseSocksaddr("echo.test:443")

	// The blackhole keeps the first creation's handshake running, which is what holds its permit.
	blackholeAddress, blackholeDatagrams, stopBlackhole := startBlackholeUDP4(t)
	t.Cleanup(stopBlackhole)
	inFlightOutbound := newAdmittedHysteriaOutbound(t, portOf(t, blackholeAddress), guard)

	inFlightCtx, cancelInFlight := context.WithCancel(resourceguard.NewContext(context.Background(), guard))
	inFlightResult := make(chan error, 1)
	go func() {
		_, err := inFlightOutbound.ListenPacket(inFlightCtx, destination)
		inFlightResult <- err
	}()
	require.Eventually(t, func() bool { return blackholeDatagrams.Load() >= 1 }, 5*time.Second, 10*time.Millisecond,
		"the in-flight creation never reached the blackhole, so it was not in flight")

	// Critical pressure, and an independent cold outbound pointed at the real server.
	level.Store(int32(resourceguard.LevelCritical))
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	echoPort := startHysteriaCarrierServer(t, handler)
	cold := newAdmittedHysteriaOutbound(t, echoPort, guard)
	ctx := resourceguard.NewContext(context.Background(), guard)

	_, err := cold.ListenPacket(ctx, destination)
	require.Error(t, err, "with the only permit held by an in-flight creation, a cold outbound must be refused")
	refusedByGate := errors.Is(err, resourceguard.ErrQueueFull) || errors.Is(err, resourceguard.ErrWaitTimeout)
	require.True(t, refusedByGate,
		"the refusal must be the gate's own (ErrQueueFull/ErrWaitTimeout), not a handshake or dial failure: %v", err)

	// Cancelling the creation releases its permit, and the cold outbound can then create.
	cancelInFlight()
	select {
	case <-inFlightResult:
	case <-time.After(5 * time.Second):
		t.Fatal("the in-flight creation did not return after its context was cancelled")
	}
	level.Store(int32(resourceguard.LevelNormal))

	var packetConn net.PacketConn
	require.Eventually(t, func() bool {
		packetConn, err = cold.ListenPacket(ctx, destination)
		return err == nil
	}, 5*time.Second, 50*time.Millisecond,
		"once the in-flight creation returns its permit, the cold outbound must be admitted")
	require.NoError(t, packetConn.Close())

}
