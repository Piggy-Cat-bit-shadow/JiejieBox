package tuic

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

func newCouplingTUICOutbound(t *testing.T, port uint16, guard *resourceguard.Guard) *Outbound {
	t.Helper()
	ctx := resourceguard.NewContext(context.Background(), guard)
	created, err := NewOutbound(ctx, nil, log.NewNOPFactory().NewLogger("tuic-admission-coupling"), "tuic-admission-coupling",
		option.TUICOutboundOptions{
			ServerOptions: option.ServerOptions{Server: "127.0.0.1", ServerPort: port},
			UUID:          carrierTestUUID,
			Password:      carrierTestPassword,
			OutboundTLSOptionsContainer: option.OutboundTLSOptionsContainer{
				TLS: &option.OutboundTLSOptions{Enabled: true, ServerName: "localhost", Insecure: true},
			},
		})
	require.NoError(t, err)
	outbound := created.(*Outbound)
	t.Cleanup(func() { _ = outbound.client.CloseWithError(net.ErrClosed) })
	return outbound
}

func couplingTUICRoundTrip(t *testing.T, conn net.Conn, payload string) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err := conn.Write([]byte(payload))
	require.NoError(t, err)
	echo := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, payload, string(echo))
}

// TestTUICAdmissionCouplesSharedOfferCancellationReuseAndReconnect drives the
// production outbound through a real loopback TUIC server and real credential
// authentication. A saturated process gate holds the one shared creation; two
// other waiters cancel or time out without withdrawing that creation. The
// surviving waiter gets the connection once the permit is released, a stream on
// the established session is not admitted again, and a product network reset
// makes exactly one fresh admitted creation.
func TestTUICAdmissionCouplesSharedOfferCancellationReuseAndReconnect(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 4, Wait: 5 * time.Second,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &carrierHandler{target: startCarrierEcho(t)}
	port := startCarrierServer(t, handler)
	outbound := newCouplingTUICOutbound(t, port, guard)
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
		3*time.Second, time.Millisecond, "the shared TUIC creation never waited at the saturated gate")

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
		t.Fatal("a cancelled waiter on the shared TUIC offer did not return")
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
		t.Fatal("a waiter with its own deadline on the shared TUIC offer did not return")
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
		t.Fatal("the surviving TUIC waiter did not receive the shared authenticated connection")
	}
	t.Cleanup(func() { _ = firstConn.Close() })
	couplingTUICRoundTrip(t, firstConn, "first-shared-session")
	require.EqualValues(t, 1, handler.streams.Load(),
		"the cancelled/deadline waiters must not have opened streams or extra sessions")

	// Reuse while the gate is saturated: a new outer stream creates no session
	// and must not ask the admission gate for another permit.
	held, err = guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	admittedBeforeReuse := guard.Stats().Gate.Admitted
	reused, err := outbound.DialContext(context.Background(), N.NetworkTCP, destination)
	require.NoError(t, err)
	require.NotNil(t, reused)
	require.Equal(t, admittedBeforeReuse, guard.Stats().Gate.Admitted,
		"reuse on the established TUIC session was charged as a new creation")
	require.EqualValues(t, 1, guard.Stats().Gate.Inflight)
	couplingTUICRoundTrip(t, reused, "reuse-under-saturation")
	require.NoError(t, reused.Close())
	held.Release()

	// Real product network-change path: retire the session and authenticate a
	// fresh one on the next demand, admitted exactly once behind the gate.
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
		3*time.Second, time.Millisecond, "the post-reset TUIC creation did not queue at the gate")
	held.Release()
	var reconnectConn net.Conn
	select {
	case result := <-reconnectResult:
		require.NoError(t, result.err)
		require.NotNil(t, result.conn)
		reconnectConn = result.conn
	case <-time.After(10 * time.Second):
		t.Fatal("the post-reset TUIC creation did not complete after the permit was released")
	}
	t.Cleanup(func() { _ = reconnectConn.Close() })
	couplingTUICRoundTrip(t, reconnectConn, "fresh-authentication-after-reset")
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

// TestTUICAdmissionInteractiveReserveWhileNormalPermitHeld checks the flow
// class reaches the real TUIC/QUIC/TLS/auth creation. The normal permit is
// held and the gate is at its base limit; only a high-priority demand may use
// the configured interactive reserve. The bulk arm in the neighboring test
// establishes the control: bulk stays queued.
func TestTUICAdmissionInteractiveReserveWhileNormalPermitHeld(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 4, Wait: 5 * time.Second, InteractiveReserve: 1,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &carrierHandler{target: startCarrierEcho(t)}
	port := startCarrierServer(t, handler)
	outbound := newCouplingTUICOutbound(t, port, guard)
	base := resourceguard.NewContext(context.Background(), guard)
	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)

	interactiveCtx, cancel := context.WithTimeout(
		trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive), 3*time.Second)
	defer cancel()
	conn, err := outbound.DialContext(interactiveCtx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err,
		"an interactive TUIC creation did not receive its flow class or could not use the interactive reserve")
	defer conn.Close()
	couplingTUICRoundTrip(t, conn, "interactive-reserve-authenticated")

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
