//go:build with_quic

package v2rayquic

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/sagernet/sing-box/common/resourceguard"
	"github.com/sagernet/sing-box/common/trafficclass"

	"github.com/stretchr/testify/require"
)

// newOfferContext copies caller VALUES (including the lease pointer) into the
// client-lifetime shared offer. An expired lease must fail Retain and fall back to
// a fresh admission — it must never be treated like a live held permit.
func TestR16V2RayQUICStaleLeaseDoesNotSkipAdmission(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 0, Wait: 100 * time.Millisecond,
	}, nil)
	var stale context.Context
	require.NoError(t, guard.AdmitCreation(context.Background(), "outer", func(ctx context.Context) error {
		stale = ctx
		return nil
	}))
	require.False(t, resourceguard.HasHeldPermit(stale))

	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	defer held.Release()

	dial := &countingDial{}
	conn, _ := fakeConnection()
	dial.conn = conn
	client := admittedTestClient(t, guard, dial.dial)
	before := guard.Stats().Gate

	created, err := client.offer(stale)
	require.ErrorIs(t, err, resourceguard.ErrQueueFull,
		"an expired copied lease must fall back to a fresh admission, not skip the saturated gate")
	require.Nil(t, created)
	require.Zero(t, dial.callCount())

	after := guard.Stats().Gate
	require.Equal(t, before.Requested+1, after.Requested, "the stale lease must really ask the gate")
	require.Equal(t, before.Refused+1, after.Refused)
	require.Equal(t, before.Admitted, after.Admitted)
}

// The same stale lease carries the triggering flow class. A fresh fallback must
// use the interactive reserve, proving trafficclass survived newOfferContext.
func TestR16V2RayQUICStaleLeaseFallsBackToInteractiveReserve(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 0, Wait: 100 * time.Millisecond, InteractiveReserve: 1,
	}, nil)
	interactive := trafficclass.WithClass(context.Background(), trafficclass.ClassInteractive)
	var stale context.Context
	require.NoError(t, guard.AdmitCreation(interactive, "outer", func(ctx context.Context) error {
		stale = ctx
		return nil
	}))

	held, err := guard.Acquire(context.Background(), resourceguard.ClassNormal)
	require.NoError(t, err)
	defer held.Release()

	dial := &countingDial{}
	conn, _ := fakeConnection()
	dial.conn = conn
	client := admittedTestClient(t, guard, dial.dial)
	before := guard.Stats().Gate

	created, err := client.offer(stale)
	require.NoError(t, err, "stale interactive lease must use a fresh interactive reserve permit")
	require.Same(t, conn, created)
	require.Equal(t, 1, dial.callCount())

	after := guard.Stats().Gate
	require.Equal(t, before.Requested+1, after.Requested)
	require.Equal(t, before.Admitted+1, after.Admitted)
	require.Equal(t, before.Inflight, after.Inflight, "the freshly acquired interactive permit is released after the creation")
}

// A real outer AdmitCreation owns the only permit, starts the shared offer with a
// cancelable child ctx, then cancels the caller while the background constructor is
// still blocked (modelling slow auth). The caller returns and the outer admission
// releases its reference, but the nested shared creation retained the lease: the
// permit must stay held until that constructor exits, and a second creation must
// be refused in the meantime. Old WithHeldPermit bool released the slot early.
func TestR16V2RayQUICOuterCancelKeepsBackgroundCreationBudgeted(t *testing.T) {
	guard := resourceguard.NewGuard(resourceguard.Config{
		Limit: 1, Queue: 0, Wait: 100 * time.Millisecond,
	}, nil)
	dialEntered := make(chan struct{})
	releaseDial := make(chan struct{})
	dial := func(context.Context) (*clientConnection, error) {
		close(dialEntered)
		<-releaseDial
		return nil, errors.New("round16 blocked constructor failed")
	}
	client := admittedTestClient(t, guard, dial)
	base := resourceguard.NewContext(context.Background(), guard)

	outerErr := guard.AdmitCreation(base, "outer", func(outerCtx context.Context) error {
		dialCtx, cancelDial := context.WithCancel(outerCtx)
		defer cancelDial()
		offerErr := make(chan error, 1)
		go func() {
			_, err := client.offer(dialCtx)
			offerErr <- err
		}()
		select {
		case <-dialEntered:
		case <-time.After(2 * time.Second):
			return errors.New("shared offer never reached the blocked constructor")
		}
		cancelDial()
		return <-offerErr
	})
	require.ErrorIs(t, outerErr, context.Canceled, "caller must leave while its shared offer continues in background")

	stats := guard.Stats().Gate
	require.EqualValues(t, 1, stats.Inflight,
		"the retained nested lease must hold the real permit after the outer caller cancels and returns")
	require.EqualValues(t, 0, stats.Released)
	require.EqualValues(t, 1, stats.Admitted)

	secondRan := false
	secondErr := guard.AdmitCreation(context.Background(), "second", func(context.Context) error {
		secondRan = true
		return nil
	})
	require.ErrorIs(t, secondErr, resourceguard.ErrQueueFull)
	require.False(t, secondRan, "no second expensive creation may run while the background one still owns the permit")
	require.EqualValues(t, 1, guard.Stats().Gate.Refused)
	require.EqualValues(t, 2, guard.Stats().Gate.Requested)

	close(releaseDial)
	require.Eventually(t, func() bool {
		stats := guard.Stats().Gate
		return stats.Inflight == 0 && stats.Released == 1
	}, 2*time.Second, time.Millisecond, "the permit must release exactly once after the background constructor exits")
}
