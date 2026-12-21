package hysteria2

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/trafficclass"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestR16Hysteria2ExpiredLeaseDoesNotSkipAdmission(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 0, Wait: 100 * time.Millisecond,
	}, nil)
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newAdmittedHysteriaOutbound(t, port, guard)
	base := resourceguard.NewContext(context.Background(), guard)

	var stale context.Context
	require.NoError(t, guard.AdmitCreation(base, "outer", func(ctx context.Context) error {
		stale = ctx
		return nil
	}))
	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	defer held.Release()
	before := guard.Stats().Gate

	ctx, cancel := context.WithTimeout(stale, 500*time.Millisecond)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.ErrorIs(t, err, resourceguard.ErrQueueFull,
		"an expired lease copied by the shared offer must fall back to fresh admission")
	require.Nil(t, conn)
	require.Zero(t, handler.streams.Load())

	after := guard.Stats().Gate
	require.Equal(t, before.Requested+1, after.Requested)
	require.Equal(t, before.Refused+1, after.Refused)
	require.Equal(t, before.Admitted, after.Admitted)
}

func TestR16Hysteria2ExpiredLeaseFallsBackToInteractiveReserve(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 0, Wait: 100 * time.Millisecond, InteractiveReserve: 1,
	}, nil)
	handler := &hysteriaCarrierHandler{target: startHysteriaCarrierEcho(t)}
	port := startHysteriaCarrierServer(t, handler)
	outbound := newAdmittedHysteriaOutbound(t, port, guard)
	base := resourceguard.NewContext(context.Background(), guard)

	interactive := trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive)
	var stale context.Context
	require.NoError(t, guard.AdmitCreation(interactive, "outer", func(ctx context.Context) error {
		stale = ctx
		return nil
	}))
	held, err := guard.Acquire(base, resourceguard.ClassNormal)
	require.NoError(t, err)
	defer held.Release()
	before := guard.Stats().Gate

	ctx, cancel := context.WithTimeout(stale, 2*time.Second)
	defer cancel()
	conn, err := outbound.DialContext(ctx, N.NetworkTCP, M.ParseSocksaddr("echo.test:443"))
	require.NoError(t, err, "the stale interactive lease must fall back to a fresh interactive permit")
	require.NotNil(t, conn)
	t.Cleanup(func() { _ = conn.Close() })
	r15HysteriaRoundTrip(t, conn, "stale-lease-interactive-reserve")

	after := guard.Stats().Gate
	require.Equal(t, before.Requested+1, after.Requested, "the fallback must really acquire")
	require.Equal(t, before.Admitted+1, after.Admitted)
	require.Equal(t, before.Inflight, after.Inflight, "the fresh interactive permit is released after authentication")
}
