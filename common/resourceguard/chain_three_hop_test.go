package resourceguard

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A chain of three expensive creations must hold ONE permit, not three.
//
// AdmitCreation is the shared body every seam uses (common/tls's handshake, the AnyTLS client's
// session creation, the QUIC clients, ...). Its marker is what stops a chained dial from queueing
// behind its own outer permit: with Limit=1 the second seam that asks the gate again is refused in
// constant time (Queue=0), so a broken marker turns a working chain into a deterministic failure
// rather than a slow one. The same-seam case was already covered from protocol/anytls; this pins
// the shared body at three hops, and the control proves the slot really is held.
func TestAThreeHopChainAdmitsItselfUnderOneSlot(t *testing.T) {
	guard := NewGuard(Config{
		Limit:           1,
		Queue:           0,
		Wait:            50 * time.Millisecond,
		DemoteAfter:     time.Second,
		StarvationAfter: time.Second,
	}, func() Level { return LevelNormal })

	var order []string
	var heldAtSeam []bool
	var controlErr error

	err := guard.AdmitCreation(context.Background(), "hop-1", func(first context.Context) error {
		order = append(order, "hop-1")
		heldAtSeam = append(heldAtSeam, HasHeldPermit(first))
		return guard.AdmitCreation(first, "hop-2", func(second context.Context) error {
			order = append(order, "hop-2")
			heldAtSeam = append(heldAtSeam, HasHeldPermit(second))
			return guard.AdmitCreation(second, "hop-3", func(third context.Context) error {
				order = append(order, "hop-3")
				heldAtSeam = append(heldAtSeam, HasHeldPermit(third))
				// The control: an UNMARKED creation with the only slot held must be refused.
				// Without this, "the chain succeeded" could also mean the gate was never armed.
				controlErr = guard.AdmitCreation(context.Background(), "control", func(context.Context) error {
					order = append(order, "control")
					return nil
				})
				return nil
			})
		})
	})
	require.NoError(t, err, "a three-hop chain was refused by its own outer permit")
	require.Equal(t, []string{"hop-1", "hop-2", "hop-3"}, order,
		"the chain did not run every hop")
	require.Equal(t, []bool{true, true, true}, heldAtSeam,
		"the held-permit marker was lost between hops")
	require.ErrorIs(t, controlErr, ErrQueueFull,
		"the control creation was not refused; the one-slot premise is wrong")

	stats := guard.Stats().Gate
	require.EqualValues(t, 2, stats.Requested, "the chain asked the gate more than once")
	require.EqualValues(t, 1, stats.Admitted)
	require.EqualValues(t, 1, stats.Released)
	require.EqualValues(t, 1, stats.Refused, "only the control should have been refused")
	require.Zero(t, stats.Inflight, "the chain leaked a permit")
	require.Zero(t, stats.Waiters)
}
