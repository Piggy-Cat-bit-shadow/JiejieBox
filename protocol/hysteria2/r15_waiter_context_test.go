package hysteria2

import (
	"context"
	"io"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/trafficclass"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

type r15HysteriaDialResult struct {
	conn net.Conn
	err  error
}

func r15HysteriaRoundTrip(t *testing.T, conn net.Conn, payload string) {
	t.Helper()
	require.NoError(t, conn.SetDeadline(time.Now().Add(10*time.Second)))
	_, err := conn.Write([]byte(payload))
	require.NoError(t, err)
	echo := make([]byte, len(payload))
	_, err = io.ReadFull(conn, echo)
	require.NoError(t, err)
	require.Equal(t, payload, string(echo))
}

func r15WaitHysteriaDial(t *testing.T, result <-chan r15HysteriaDialResult, timeout time.Duration) r15HysteriaDialResult {
	t.Helper()
	select {
	case dialed := <-result:
		return dialed
	case <-time.After(timeout):
		t.Fatal("Hysteria2 dial did not settle")
		return r15HysteriaDialResult{}
	}
}

// TestR15Hysteria2QueuedWaitersHonorContextAndShareWinner drives the production
// outbound through a real loopback Hysteria2 server and credential authentication.
func TestR15Hysteria2QueuedWaitersHonorContextAndShareWinner(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 4, Wait: 5 * time.Second,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newAdmittedHysteriaOutbound(t, port, guard)
	destination := M.ParseSocksaddr("echo.test:443")
	base := resourceguard.NewContext(context.Background(), guard)

	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	starter := make(chan r15HysteriaDialResult, 1)
	go func() {
		conn, dialErr := outbound.DialContext(
			trafficclass.WithClass(context.Background(), trafficclass.ClassBulk),
			N.NetworkTCP, destination)
		starter <- r15HysteriaDialResult{conn, dialErr}
	}()
	require.Eventually(t, func() bool { return guard.Stats().Gate.Waiters == 1 },
		3*time.Second, time.Millisecond, "the shared Hysteria2 creation never queued at the saturated gate")

	cancelCtx, cancelWaiter := context.WithCancel(
		trafficclass.WithClass(context.Background(), trafficclass.ClassBulk))
	cancelled := make(chan error, 1)
	go func() {
		conn, dialErr := outbound.DialContext(cancelCtx, N.NetworkTCP, destination)
		if conn != nil {
			_ = conn.Close()
		}
		cancelled <- dialErr
	}()
	time.Sleep(50 * time.Millisecond)
	cancelWaiter()
	select {
	case dialErr := <-cancelled:
		require.ErrorIs(t, dialErr, context.Canceled)
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled waiter did not leave the first-creation gate")
	}
	require.Equal(t, 1, guard.Stats().Gate.Waiters,
		"a cancelled waiter must not withdraw the starter's gate waiter")
	require.Zero(t, guard.Stats().Gate.Canceled)

	deadlineCtx, cancelDeadline := context.WithTimeout(
		trafficclass.WithClass(context.Background(), trafficclass.ClassBulk), 150*time.Millisecond)
	defer cancelDeadline()
	deadline := make(chan error, 1)
	go func() {
		conn, dialErr := outbound.DialContext(deadlineCtx, N.NetworkTCP, destination)
		if conn != nil {
			_ = conn.Close()
		}
		deadline <- dialErr
	}()
	select {
	case dialErr := <-deadline:
		require.ErrorIs(t, dialErr, context.DeadlineExceeded)
	case <-time.After(2 * time.Second):
		t.Fatal("deadline waiter did not leave the first-creation gate")
	}
	require.Equal(t, 1, guard.Stats().Gate.Waiters,
		"a waiter deadline must not withdraw the starter's gate waiter")
	require.Zero(t, guard.Stats().Gate.TimedOut)

	survivor := make(chan r15HysteriaDialResult, 1)
	go func() {
		conn, dialErr := outbound.DialContext(
			trafficclass.WithClass(context.Background(), trafficclass.ClassBulk),
			N.NetworkTCP, destination)
		survivor <- r15HysteriaDialResult{conn, dialErr}
	}()
	time.Sleep(50 * time.Millisecond)
	require.Equal(t, 1, guard.Stats().Gate.Waiters)
	select {
	case dialed := <-starter:
		if dialed.conn != nil {
			_ = dialed.conn.Close()
		}
		t.Fatalf("creation returned while the permit was still held: %+v", dialed)
	case dialed := <-survivor:
		if dialed.conn != nil {
			_ = dialed.conn.Close()
		}
		t.Fatalf("survivor returned while the permit was still held: %+v", dialed)
	default:
	}

	held.Release()
	firstResult := r15WaitHysteriaDial(t, starter, 10*time.Second)
	require.NoError(t, firstResult.err)
	require.NotNil(t, firstResult.conn)
	survivorResult := r15WaitHysteriaDial(t, survivor, 10*time.Second)
	require.NoError(t, survivorResult.err)
	require.NotNil(t, survivorResult.conn)
	t.Cleanup(func() {
		_ = firstResult.conn.Close()
		_ = survivorResult.conn.Close()
	})
	r15HysteriaRoundTrip(t, firstResult.conn, "starter-session")
	r15HysteriaRoundTrip(t, survivorResult.conn, "survivor-stream-on-winner")
	require.Eventually(t, func() bool { return handler.streams.Load() == 2 },
		3*time.Second, time.Millisecond, "survivor waiter must open exactly one stream on the winner")

	require.NoError(t, firstResult.conn.Close())
	require.NoError(t, survivorResult.conn.Close())

	outbound.InterfaceUpdated(context.Background())
	held, err = guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	reconnect := make(chan r15HysteriaDialResult, 1)
	go func() {
		conn, dialErr := outbound.DialContext(
			trafficclass.WithClass(context.Background(), trafficclass.ClassBulk),
			N.NetworkTCP, destination)
		reconnect <- r15HysteriaDialResult{conn, dialErr}
	}()
	require.Eventually(t, func() bool { return guard.Stats().Gate.Waiters == 1 },
		3*time.Second, time.Millisecond, "the new-generation Hysteria2 creation did not queue at the gate")
	held.Release()
	reconnectResult := r15WaitHysteriaDial(t, reconnect, 10*time.Second)
	require.NoError(t, reconnectResult.err)
	require.NotNil(t, reconnectResult.conn)
	t.Cleanup(func() { _ = reconnectResult.conn.Close() })
	r15HysteriaRoundTrip(t, reconnectResult.conn, "new-generation-session")
	require.Eventually(t, func() bool { return handler.streams.Load() == 3 },
		3*time.Second, time.Millisecond, "the new generation must authenticate one fresh stream")

	stats := guard.Stats().Gate
	require.Zero(t, stats.Canceled, "waiter cancellation must not reach the shared gate waiter")
	require.Zero(t, stats.TimedOut, "waiter deadline must not reach the shared gate waiter")
	require.Zero(t, stats.Inflight)
	require.Zero(t, stats.Waiters)
}

func TestR15Hysteria2InteractiveReserveWithHeldNormalPermit(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 4, Wait: 5 * time.Second, InteractiveReserve: 1,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newAdmittedHysteriaOutbound(t, port, guard)
	base := resourceguard.NewContext(context.Background(), guard)
	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	defer held.Release()

	ctx, cancel := context.WithTimeout(
		trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive), 800*time.Millisecond)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err, "interactive Hysteria2 creation must use reserve; stats=%+v", guard.Stats())
	t.Cleanup(func() { _ = conn.Close() })
	r15HysteriaRoundTrip(t, conn, "interactive-reserve")
}

func TestR15Hysteria2WithHeldPermitSkipsCreationAdmission(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 1, Wait: 5 * time.Second,
	}, func() resourceguard.Level { return resourceguard.LevelNormal })
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newAdmittedHysteriaOutbound(t, port, guard)
	base := resourceguard.NewContext(context.Background(), guard)
	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)

	leaseCtx, releaseLease := resourceguard.WithPermitLease(base, held)
	defer releaseLease()
	ctx, cancel := context.WithTimeout(leaseCtx, 800*time.Millisecond)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err, "held-permit marker lost before Hysteria2 creation admission; stats=%+v", guard.Stats())
	t.Cleanup(func() { _ = conn.Close() })
	r15HysteriaRoundTrip(t, conn, "held-permit")
}
