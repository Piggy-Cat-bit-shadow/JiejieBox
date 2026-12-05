package group

// DS-02 x M06: a LOCAL admission rejection is not a path failure.
//
// The HTTP/3 admission gate reports "the wait expired before the attempt started" as an error that
// carries BOTH resourceguard.ErrWaitTimeout (the gate's own name for it, which route classifies as
// local backpressure) and the attempt window's context.DeadlineExceeded (the value a real QUIC
// handshake timeout returns). The flow classifier used to match the deadline and call the attempt a
// path failure, so the outer group spent its one replacement dialling a healthy sibling that would
// queue behind the SAME process-wide budget.
//
// The fixed topology is the nested one from the DS-02 tests, with the inner primary refusing its
// own first hop and the inner alternate returning the gate's dual-identity error:
//
//	outer: [inner, proxy-healthy]         failover: true
//	inner: [proxy-dead-a, proxy-admit]    failover: true
//
// A local rejection cannot be cured by another member, so the outer must make ZERO further dials
// and the caller must still be able to recognise ErrWaitTimeout. The deadline control below keeps
// the opposite shape: a real attempt-window deadline IS retryable and still spends one replacement.

import (
	"context"
	"errors"
	"testing"

	"github.com/sagernet/sing-box/common/resourceguard"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// admissionDeferredError is the shape transport/http produces when the gate made the attempt wait
// and the window expired before any socket was opened: ErrWaitTimeout as the guard's own name, the
// window's deadline as the cause.
func admissionDeferredError() error {
	return errors.Join(context.DeadlineExceeded, resourceguard.ErrWaitTimeout)
}

func TestLoadBalanceFailoverNestedLocalAdmissionRejectionStopsTheOuterGroup(t *testing.T) {
	topology := newNestedOutcomeTopology(t, admissionDeferredError())

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())

	require.Equal(t, 1, topology.dead.dialCount(), "the inner primary was attempted once")
	require.Equal(t, 1, topology.alternate.dialCount(), "the inner alternate was attempted once")
	require.Equal(t, 0, topology.healthy.dialCount(),
		"a local admission rejection cannot be cured by another member; got %d healthy dial(s), err=%v",
		topology.healthy.dialCount(), err)
	require.Equal(t, 2, topology.dialTotal(),
		"the whole flow is the two inner attempts: the local rejection is not retried above the group")
	require.Error(t, err)
	require.Nil(t, conn)
	require.ErrorIs(t, err, resourceguard.ErrWaitTimeout,
		"the caller must still recognise the local rejection after the nested marker unwraps")
	require.False(t, RetryThisFlow(err),
		"a process-wide admission budget is not a path failure, so the flow must not be retried")
	require.Equal(t, 0, penaltyCountOf(topology.inner, "proxy-admit"),
		"the member was never contacted, so the local rejection is not penalty evidence")
}

// TestLoadBalanceFailoverNestedAttemptDeadlineStillReclaims is the control that keeps the previous
// semantics for a REAL attempt deadline: no admission gate was involved, the attempt ran and timed
// out, another member is worth trying, and the flow still costs at most three leaf dials.
func TestLoadBalanceFailoverNestedAttemptDeadlineStillReclaims(t *testing.T) {
	topology := newNestedOutcomeTopology(t, context.DeadlineExceeded)

	conn, err := topology.outer.DialWithFailover(failoverContext(t), failoverMetadata("example.com"), N.NetworkTCP, failoverDestination())

	require.NoError(t, err, "a real attempt deadline is retryable and a healthy sibling can carry the flow")
	require.NotNil(t, conn)
	_ = conn.Close()
	require.Equal(t, 1, topology.healthy.dialCount(),
		"the outer group spends exactly one replacement on a real attempt deadline")
	require.Equal(t, 3, topology.dialTotal(),
		"three leaf dials: inner primary, inner alternate, one outer replacement - never a fourth")
	require.True(t, RetryThisFlow(context.DeadlineExceeded),
		"the plain deadline keeps its retryable classification")
}
