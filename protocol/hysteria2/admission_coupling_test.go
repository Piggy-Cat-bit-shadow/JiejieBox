package hysteria2

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/trafficclass"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/option"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func newCouplingHysteriaOutbound(t *testing.T, port uint16, guard *resourceguard.Guard) *Outbound {
	t.Helper()
	ctx := resourceguard.NewContext(context.Background(), guard)
	created, err := NewOutbound(ctx, nil, log.NewNOPFactory().NewLogger("hysteria2-admission-coupling"), "hysteria2-admission-coupling",
		option.Hysteria2OutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
			Password:      hysteriaCarrierPassword,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{Enabled: true, ServerName: "localhost", Insecure: true},
			},
		})
	require.NoError(t, err)
	outbound := created.(*Outbound)
	t.Cleanup(func() { outbound.client.CloseWithError(net.ErrClosed) })
	return outbound
}

func couplingHysteriaRoundTrip(t *testing.T, conn net.Conn, payload string) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err := conn.Write([]byte(payload))
	require.NoError(t, err)
	echo := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, payload, string(echo))
}

// TestHysteria2AdmissionCouplesSharedOfferCancellationReuseAndReconnect is
// the Hysteria2 counterpart of the TUIC coupling test: real loopback server
// and password authentication, a full creation gate behind which the starter
// waits, two other waiters that cancel or reach their own deadline, one
// surviving authenticated session, reuse while saturated, and a fresh
// admitted authentication after the product network-change reset.
func TestHysteria2AdmissionCouplesSharedOfferCancellationReuseAndReconnect(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 4, Wait: 5 * time.Second,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newCouplingHysteriaOutbound(t, port, guard)
	destination := M.ParseSocksaddr("echo.test:443")
	base := resourceguard.NewContext(context.Background(), guard)

	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	firstResult := make(chan struct {
		conn net.Conn
		err  error
	}, 1)
	go func() {
		conn, dialErr := outbound.DialContext(
			trafficclass.WithClass(context.Background(), trafficclass.ClassBulk),
			N.NetworkTCP, destination)
		firstResult <- struct {
			conn net.Conn
			err  error
		}{conn, dialErr}
	}()
	require.Eventually(t, func() bool { return guard.Stats().Gate.Waiters == 1 },
		3*time.Second, time.Millisecond, "the shared Hysteria2 creation never waited at the saturated gate")

	cancelCtx, cancelWaiter := context.WithCancel(
		trafficclass.WithClass(context.Background(), trafficclass.ClassBulk))
	cancelledResult := make(chan error, 1)
	go func() {
		conn, dialErr := outbound.DialContext(cancelCtx, N.NetworkTCP, destination)
		if conn != nil {
			_ = conn.Close()
		}
		cancelledResult <- dialErr
	}()
	time.Sleep(50 * time.Millisecond)
	cancelWaiter()
	select {
	case dialErr := <-cancelledResult:
		require.ErrorIs(t, dialErr, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("a cancelled waiter on the shared Hysteria2 offer did not return")
	}
	require.Equal(t, 1, guard.Stats().Gate.Waiters,
		"one waiter leaving must not withdraw the shared creation from the gate")
	require.Zero(t, guard.Stats().Gate.Canceled)

	deadlineCtx, cancelDeadline := context.WithTimeout(
		trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive), 150*time.Millisecond)
	defer cancelDeadline()
	deadlineResult := make(chan error, 1)
	go func() {
		conn, dialErr := outbound.DialContext(deadlineCtx, N.NetworkTCP, destination)
		if conn != nil {
			_ = conn.Close()
		}
		deadlineResult <- dialErr
	}()
	select {
	case dialErr := <-deadlineResult:
		require.ErrorIs(t, dialErr, context.DeadlineExceeded)
	case <-time.After(2 * time.Second):
		t.Fatal("a waiter with its own deadline on the shared Hysteria2 offer did not return")
	}
	require.Equal(t, 1, guard.Stats().Gate.Waiters,
		"the per-waiter deadline must not withdraw the shared creation")
	require.Zero(t, guard.Stats().Gate.TimedOut)
	select {
	case result := <-firstResult:
		t.Fatalf("a creation returned while the permit was still held: %+v", result)
	default:
	}

	held.Release()
	var firstConn net.Conn
	select {
	case result := <-firstResult:
		require.NoError(t, result.err)
		require.NotNil(t, result.conn)
		firstConn = result.conn
	case <-time.After(10 * time.Second):
		t.Fatal("the surviving Hysteria2 waiter did not receive the shared authenticated connection")
	}
	t.Cleanup(func() { _ = firstConn.Close() })
	couplingHysteriaRoundTrip(t, firstConn, "first-shared-session")
	require.EqualValues(t, 1, handler.streams.Load(),
		"the cancelled/deadline waiters must not have opened streams or extra sessions")

	held, err = guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	admittedBeforeReuse := guard.Stats().Gate.Admitted
	reused, err := outbound.DialContext(context.Background(), N.NetworkTCP, destination)
	require.NoError(t, err)
	require.NotNil(t, reused)
	require.Equal(t, admittedBeforeReuse, guard.Stats().Gate.Admitted,
		"reuse on the established Hysteria2 session was charged as a new creation")
	require.EqualValues(t, 1, guard.Stats().Gate.Inflight)
	couplingHysteriaRoundTrip(t, reused, "reuse-under-saturation")
	require.NoError(t, reused.Close())
	held.Release()

	outbound.InterfaceUpdated(context.Background())
	held, err = guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	reconnectResult := make(chan struct {
		conn net.Conn
		err  error
	}, 1)
	go func() {
		conn, dialErr := outbound.DialContext(
			trafficclass.WithClass(context.Background(), trafficclass.ClassBulk),
			N.NetworkTCP, destination)
		reconnectResult <- struct {
			conn net.Conn
			err  error
		}{conn, dialErr}
	}()
	require.Eventually(t, func() bool { return guard.Stats().Gate.Waiters == 1 },
		3*time.Second, time.Millisecond, "the post-reset Hysteria2 creation did not queue at the gate")
	held.Release()
	var reconnectConn net.Conn
	select {
	case result := <-reconnectResult:
		require.NoError(t, result.err)
		require.NotNil(t, result.conn)
		reconnectConn = result.conn
	case <-time.After(10 * time.Second):
		t.Fatal("the post-reset Hysteria2 creation did not complete after the permit was released")
	}
	t.Cleanup(func() { _ = reconnectConn.Close() })
	couplingHysteriaRoundTrip(t, reconnectConn, "fresh-authentication-after-reset")
	require.Eventually(t, func() bool { return handler.streams.Load() == 3 },
		3*time.Second, time.Millisecond, "expected exactly one stream per successful dial")

	stats := guard.Stats().Gate
	require.EqualValues(t, 5, stats.Requested, "three explicit holds and two real creations")
	require.EqualValues(t, 5, stats.Admitted)
	require.EqualValues(t, 5, stats.Released)
	require.EqualValues(t, 2, stats.Queued)
	require.Zero(t, stats.Refused)
	require.Zero(t, stats.TimedOut)
	require.Zero(t, stats.Canceled, "waiter cancellations must not cancel/refuse the shared gate waiter")
	require.Zero(t, stats.Inflight)
	require.EqualValues(t, 0, stats.Waiters)
}

// TestHysteria2AdmissionInteractiveReserveWhileNormalPermitHeld is the
// Hysteria2 counterpart of the real traffic-class/reserve regression.
func TestHysteria2AdmissionInteractiveReserveWhileNormalPermitHeld(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 4, Wait: 5 * time.Second, InteractiveReserve: 1,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newCouplingHysteriaOutbound(t, port, guard)
	base := resourceguard.NewContext(context.Background(), guard)
	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)

	interactiveCtx, cancel := context.WithTimeout(
		trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive), 3*time.Second)
	defer cancel()
	conn, err := outbound.DialContext(interactiveCtx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err,
		"an interactive Hysteria2 creation did not receive its flow class or could not use the interactive reserve")
	defer conn.Close()
	couplingHysteriaRoundTrip(t, conn, "interactive-reserve-authenticated")

	stats := guard.Stats().Gate
	require.EqualValues(t, 2, stats.Admitted, "held normal permit plus one interactive creation")
	require.EqualValues(t, 1, stats.Released, "the creation permit returns after authentication; the held permit remains")
	require.EqualValues(t, 1, stats.Inflight)
	require.Zero(t, stats.Queued)
	require.Zero(t, stats.Refused)
	require.Zero(t, stats.TimedOut)
	require.Zero(t, stats.Canceled)
	held.Release()
	require.Eventually(t, func() bool {
		stats = guard.Stats().Gate
		return stats.Inflight == 0 && stats.Released == 2 && stats.Waiters == 0
	}, 3*time.Second, time.Millisecond)
	require.EqualValues(t, 1, handler.streams.Load())
}
