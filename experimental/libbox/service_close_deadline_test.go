package libbox

// AP01, the evidence half: does `ServiceClose` (the synchronous gomobile call the Apple client makes
// from a detached task) have a client-side deadline?
//
// # Why this is measured rather than argued
//
// The audit's AP01 is a decision between "add a ctx/timeout overload and raise the ABI" and "accept
// one resident thread at a time". Both sides of that decision are cheap to state and expensive to get
// wrong, so the plan asks for evidence first and says explicitly: do not bump the ABI on an
// unreproduced risk.
//
// What can be reproduced here is the mechanism, not the symptom. The symptom is an Apple UI thread
// parked behind a daemon that is slow to stop; the mechanism is that no deadline exists on the call,
// so the caller waits exactly as long as the daemon takes. This test stages a daemon that holds
// `StopService` and measures the call.
//
// # What a PASS of this test means
//
// It means the risk is REAL and still present: `ServiceClose` returned successfully only after the
// daemon's own delay, i.e. the caller inherits an unbounded wait. If someone later adds a deadline,
// this test fails - on purpose - and the failure is the decision being revisited, not a regression.

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// blockingStopService holds StopService for a fixed delay and records that it was reached.
type blockingStopService struct {
	daemon.UnimplementedManagedServiceServer

	hold    time.Duration
	started chan struct{}
	once    sync.Once
}

func (s *blockingStopService) StopService(context.Context, *emptypb.Empty) (*emptypb.Empty, error) {
	s.once.Do(func() { close(s.started) })
	time.Sleep(s.hold)
	return &emptypb.Empty{}, nil
}

// TestServiceCloseInheritsTheDaemonsStopDurationWithoutADeadline is AP01's reproduction attempt.
//
// The hold is deliberately long enough that a client deadline would show up as a failure rather than
// as a slow success, and the bounds are one-sided where the claim is one-sided: a loaded runner can
// only make the call SLOWER, never faster, so the lower bound is what carries the finding and the
// upper bound exists only to catch the test measuring something else.
func TestServiceCloseInheritsTheDaemonsStopDurationWithoutADeadline(t *testing.T) {
	const hold = 2 * time.Second
	service := &blockingStopService{hold: hold, started: make(chan struct{})}
	connection := startIdentityServer(t, func(server *grpc.Server) {
		daemon.RegisterManagedServiceServer(server, service)
	})
	client := commandClientOn(connection)

	began := time.Now()
	err := client.ServiceClose()
	elapsed := time.Since(began)

	select {
	case <-service.started:
	default:
		t.Fatal("the daemon never received StopService, so the elapsed time measures nothing")
	}
	require.NoError(t, err, "the call must complete against a slow daemon, not fail on its own")
	require.GreaterOrEqual(t, elapsed, hold-500*time.Millisecond,
		"ServiceClose returned after %s while the daemon held StopService for %s: that would mean a "+
			"client-side deadline exists and AP01's premise is wrong", elapsed, hold)
	require.Less(t, elapsed, hold+30*time.Second,
		"ServiceClose took %s for a %s hold: the wait is not the daemon's duration, so this test is "+
			"measuring something else", elapsed, hold)
}

// TestTheCallerIsNotBlockedByAnotherCallersStop is the boundary that decides how bad the finding is.
//
// "No deadline on one call" and "one slow stop blocks every subsequent call" are different defects
// with different fixes. The plan's second option - accept one resident thread at a time - is only
// defensible if the block is confined to the caller, so the confinement is measured rather than
// assumed.
//
// The assertion is "the unrelated call finished BEFORE the stop did", not "it was faster than half
// the hold". The weaker form is the one that says what is meant, and it does not turn a busy runner
// into a failure: a loaded machine can slow the read down, but it cannot make the read wait for a
// stop that is still running.
func TestTheCallerIsNotBlockedByAnotherCallersStop(t *testing.T) {
	const hold = 3 * time.Second
	service := &blockingStopService{hold: hold, started: make(chan struct{})}
	connection := startIdentityServer(t, func(server *grpc.Server) {
		daemon.RegisterManagedServiceServer(server, service)
		// The unrelated call this test makes is a StartedService read, so that service has to exist
		// too - otherwise "unrelated call was fast" would be measuring an UNIMPLEMENTED error.
		daemon.RegisterStartedServiceServer(server,
			daemon.NewStartedService(daemon.ServiceOptions{Context: context.Background()}))
	})
	client := commandClientOn(connection)

	began := time.Now()
	done := make(chan error, 1)
	go func() { done <- client.ServiceClose() }()
	select {
	case <-service.started:
	case <-time.After(10 * time.Second):
		t.Fatal("the daemon never received StopService")
	}

	// While one stop is in flight, an unrelated read must not be serialised behind it.
	_, err := client.GetAPIVersion()
	elapsed := time.Since(began)
	require.NoError(t, err)
	require.Less(t, elapsed, hold,
		"the unrelated call finished after %s, at or past the %s the stop is holding: the block is "+
			"not confined to its caller, which changes what the fix has to be", elapsed, hold)

	require.NoError(t, <-done)
}
