package hysteria2

// M02 + F03 joint case on the real Hysteria2 outbound: what a NEW physical carrier costs while the
// process is under Critical pressure, and what an established carrier costs.
//
// The permit belongs to the CREATION, not to the session (resourceguard.AdmitCreation releases it when
// the create function returns). So the fixture reproduces the only pressure the product can produce:
// one creation is already in flight - represented by a permit the test holds - and a second outbound
// instance sharing the same guard asks for its own carrier while the level is Critical. That second
// creation must be refused, and its flow must therefore deliver nothing.
//
// The control is the reuse half: a flow on the carrier that already exists must NOT need a new
// permit. The guard is still exhausted by the in-flight creation while that control runs, so a
// re-charged stream would fail and the control would catch it.
//
// Limitation, recorded here rather than implied: this harness's packet handler closes the packet
// connection instead of echoing, so "the first datagram reaches its session" is not observable here.
// What is asserted is the admission verdict on both sides of the carrier boundary.

import (
	"context"
	"io"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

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

func TestCriticalPressureRefusesANewCarrierAndTheEstablishedOneIsNotRecharged(t *testing.T) {
	var level atomic.Int32
	level.Store(int32(resourceguard.LevelNormal))
	guard := newPressureHysteriaGuard(&level)

	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	destination := M.ParseSocksaddr("echo.test:443")
	ctx := resourceguard.NewContext(context.Background(), guard)

	// The established outbound builds its carrier while the guard is idle.
	established := newAdmittedHysteriaOutbound(t, port, guard)
	firstConn, err := established.DialContext(ctx, N.NetworkTCP, destination)
	require.NoError(t, err, "the first carrier must be created while the guard has room")
	// One echo round trip proves the carrier is real, not just that a dial returned.
	require.NoError(t, firstConn.SetDeadline(time.Now().Add(5*time.Second)))
	_, err = firstConn.Write([]byte("ping"))
	require.NoError(t, err)
	echoed := make([]byte, 4)
	_, err = io.ReadFull(firstConn, echoed)
	require.NoError(t, err, "the established carrier must carry a stream end to end")
	_ = firstConn.Close()

	// One creation is in flight: the permit it took is the one this test holds.
	inFlight, err := guard.Acquire(ctx, resourceguard.ClassNormal)
	require.NoError(t, err)

	// Critical pressure, and a separate cold instance - it cannot join the creation already in flight
	// and it has no carrier to reuse, so it must ask the gate and be refused.
	level.Store(int32(resourceguard.LevelCritical))
	cold := newAdmittedHysteriaOutbound(t, port, guard)
	_, err = cold.ListenPacket(ctx, destination)
	require.Error(t, err, "under Critical, with the only permit held by an in-flight creation, a cold "+
		"instance must not be able to create a carrier")

	// Reuse control, still under the exhausted guard: a flow on the established carrier must not need a
	// new permit. If streams were charged again, this dial would fail.
	reused, err := established.DialContext(ctx, N.NetworkTCP, destination)
	require.NoError(t, err, "a flow on an established carrier must not ask the gate again")
	_ = reused.Close()

	// The in-flight creation returns its permit; the cold instance can now build its carrier.
	inFlight.Release()
	level.Store(int32(resourceguard.LevelNormal))
	var packetConn net.PacketConn
	require.Eventually(t, func() bool {
		packetConn, err = cold.ListenPacket(ctx, destination)
		return err == nil
	}, 5*time.Second, 50*time.Millisecond,
		"once the in-flight creation returns, the cold instance must be admitted")
	require.NoError(t, packetConn.Close())
}
