package mieru

// Unit tests for the per-attempt budget and its attribution. The e2e file
// (cancel_budget_e2e_test.go) proves the same decisions against the real SDK and
// the real inbound; these tests pin the decision table without sockets.

import (
	"context"
	"errors"
	"fmt"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"

	mierumodel "github.com/enfein/mieru/v3/apis/model"
)

func attemptTestDestination(t *testing.T) mierumodel.NetAddrSpec {
	t.Helper()
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.80:443"), N.NetworkTCP)
	require.NoError(t, err)
	return spec
}

// recordingConn records Close so a test can assert that the adapter terminated
// a session whose caller had already withdrawn.
type recordingConn struct {
	net.Conn
	closed atomic.Bool
}

func (c *recordingConn) Close() error {
	c.closed.Store(true)
	return c.Conn.Close()
}

func newRecordingConn() *recordingConn {
	clientSide, _ := net.Pipe()
	return &recordingConn{Conn: clientSide}
}

// blockingDial is the shape of a handshake that never answers: it returns only
// when its context is done.
func blockingDialFunc() func(context.Context, net.Addr) (net.Conn, error) {
	return func(ctx context.Context, _ net.Addr) (net.Conn, error) {
		<-ctx.Done()
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: %w", ctx.Err())
	}
}

func TestDialAttemptAttributesItsOwnBudgetAsAttemptTimeout(t *testing.T) {
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1, attemptTimeout: 60 * time.Millisecond}
	primary := &fakeClient{dialFunc: blockingDialFunc()}

	start := time.Now()
	conn, class, err := outboundInstance.dialAttempt(context.Background(), fakeRuntimeForTest("primary", primary), attemptTestDestination(t))
	elapsed := time.Since(start)

	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, dialAttemptTimeout, class,
		"the caller had no deadline; this is the adapter's budget, not the caller's")
	require.Less(t, elapsed, time.Second)
	require.Contains(t, err.Error(), "attempt budget")
	_, known := adapter.FailureFactsOf(err)
	require.False(t, known, "our own cap is not evidence about the far side")
}

func TestDialAttemptSeparatesCallerCancelFromCallerDeadline(t *testing.T) {
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1, attemptTimeout: 5 * time.Second}

	t.Run("cancel", func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		_, class, err := outboundInstance.dialAttempt(ctx, fakeRuntimeForTest("primary", &fakeClient{dialFunc: blockingDialFunc()}), attemptTestDestination(t))
		require.ErrorIs(t, err, context.Canceled)
		require.Equal(t, dialCallerCancel, class)
	})

	t.Run("deadline", func(t *testing.T) {
		ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
		defer cancel()
		start := time.Now()
		_, class, err := outboundInstance.dialAttempt(ctx, fakeRuntimeForTest("primary", &fakeClient{dialFunc: blockingDialFunc()}), attemptTestDestination(t))
		require.Less(t, time.Since(start), time.Second)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, dialCallerDeadline, class,
			"the caller's deadline is not the adapter's budget")
	})
}

// A handshake that completes after the caller withdrew must not be handed up:
// the session would belong to a flow nobody waits for.
func TestDialAttemptClosesAConnectionThatOutlivedTheCaller(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	conn := newRecordingConn()
	primary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		cancel()
		return conn, nil
	}}
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1, attemptTimeout: time.Second}

	returned, class, err := outboundInstance.dialAttempt(ctx, fakeRuntimeForTest("primary", primary), attemptTestDestination(t))
	require.Nil(t, returned)
	require.ErrorIs(t, err, context.Canceled)
	require.Equal(t, dialCallerCancel, class)
	require.True(t, conn.closed.Load(), "the abandoned session must be closed by its owner")
}

// The decision that must NOT be conflated: an attempt timeout licenses the
// backup because the caller is still waiting; a caller deadline does not,
// because there is nobody left to use the result.
func TestFallbackRetriesAfterAnAttemptTimeoutButNotAfterACallerDeadline(t *testing.T) {
	destination := attemptTestDestination(t)

	t.Run("attempt timeout retries", func(t *testing.T) {
		primary := &fakeClient{dialFunc: blockingDialFunc()}
		secondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
			return nil, errors.New("failed to read socks5 connection response from the server: EOF")
		}}
		selector := newFallbackSelector(1)
		outboundInstance := &Outbound{logger: nopLogger(), generation: 1, attemptTimeout: 60 * time.Millisecond}

		_, err := outboundInstance.dialWithFallback(context.Background(), destination,
			fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
		require.Error(t, err)
		require.Equal(t, 1, primary.dials)
		require.Equal(t, 1, secondary.dials,
			"the backup must be tried while the caller is still waiting")
	})

	t.Run("caller deadline does not retry", func(t *testing.T) {
		primary := &fakeClient{dialFunc: blockingDialFunc()}
		secondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
			t.Fatal("a withdrawn caller must not try the backup")
			return nil, nil
		}}
		selector := newFallbackSelector(1)
		outboundInstance := &Outbound{logger: nopLogger(), generation: 1, attemptTimeout: 5 * time.Second}

		ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
		defer cancel()
		_, err := outboundInstance.dialWithFallback(ctx, destination,
			fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
		require.ErrorIs(t, err, context.DeadlineExceeded)
		require.Equal(t, 1, primary.dials)
		require.Zero(t, secondary.dials)
		require.Equal(t, fallbackPrimary, selector.snapshot().Preferred,
			"the caller's deadline must not demote the primary")
	})
}

// The preference decision is separate from the retry decision: a caller
// withdrawal answers "no" to both, an attempt timeout answers "yes" to the
// retry and only publishes a bounded hint for the next dial.
func TestCallerWithdrawalDoesNotMoveThePreference(t *testing.T) {
	for _, class := range []dialFailureClass{dialCallerCancel, dialCallerDeadline} {
		selector := newFallbackSelector(1)
		selector.report(1, fallbackPrimary, false, class)
		snapshot := selector.snapshot()
		require.Equal(t, fallbackPrimary, snapshot.Preferred)
		require.True(t, snapshot.PrimaryUntil.IsZero())
		require.Zero(t, snapshot.PrimaryFailure)
	}
}

func TestAttemptTimeoutPublishesAHintWithoutProof(t *testing.T) {
	now := time.Unix(9000, 0)
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return now }
	selector.report(1, fallbackPrimary, false, dialAttemptTimeout)

	snapshot := selector.snapshot()
	require.Equal(t, fallbackSecondary, snapshot.Preferred)
	require.Equal(t, now.Add(fallbackCooldown), snapshot.PrimaryUntil)
	require.Equal(t, uint64(1), snapshot.PrimaryFailure)

	// It is not a fact: the same error shape carries no FailureFacts.
	err := wrapFailureFacts(errors.New("attempt budget expired"), dialAttemptTimeout)
	_, known := adapter.FailureFactsOf(err)
	require.False(t, known)
}

// The aggregate decision table needs the new soft class in the same two places
// as dialSocketTimeout: it must not erase the primary's handshake evidence, and
// alone it must not create one.
func TestAggregateFailureClassWithAttemptTimeout(t *testing.T) {
	testCases := []struct {
		name      string
		primary   dialFailureClass
		secondary dialFailureClass
		want      dialFailureClass
		wantKnown bool
	}{
		{"attempt timeout alone", dialAttemptTimeout, dialAttemptTimeout, dialSuccess, false},
		{"attempt timeout then transport", dialAttemptTimeout, dialTransportFailure, dialTransportFailure, true},
		{"attempt timeout then socket", dialAttemptTimeout, dialSocketFailure, dialSocketFailure, true},
		{"attempt timeout then target", dialAttemptTimeout, dialTargetFailure, dialTargetFailure, true},
		{"attempt timeout then ambiguous", dialAttemptTimeout, dialAmbiguousFailure, dialSuccess, false},
		{"attempt timeout then endpoint", dialAttemptTimeout, dialEndpointFailure, dialSuccess, false},
		{"transport then attempt timeout", dialTransportFailure, dialAttemptTimeout, dialTransportFailure, true},
		{"socket then attempt timeout", dialSocketFailure, dialAttemptTimeout, dialSocketFailure, true},
		{"ambiguous then attempt timeout", dialAmbiguousFailure, dialAttemptTimeout, dialSuccess, false},
		{"endpoint then attempt timeout", dialEndpointFailure, dialAttemptTimeout, dialSuccess, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			class, known := aggregateFailureClass(testCase.primary, testCase.secondary)
			require.Equal(t, testCase.wantKnown, known)
			require.Equal(t, testCase.want, class)
		})
	}
}

// TestATimeoutAfterTheCallersDeadlineIsTheCallersOwnFailure pins the window that used to make
// protocol/mieru's caller-deadline tests flaky (and that failed the macOS producer): the standard
// library arms a context's error from a timer goroutine, so a transport timeout observed just after
// the caller's deadline can arrive while ctx.Err() is still nil. A TIMEOUT class in that window means
// "the caller's budget expired", not "the far side is at fault" - and the difference decides whether
// the next request is switched to the backup transport.
func TestATimeoutAfterTheCallersDeadlineIsTheCallersOwnFailure(t *testing.T) {
	expired, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	defer cancelExpired()
	require.True(t, callerDeadlineExpired(expired), "a past deadline is behind us whatever Err() says")

	require.Equal(t, dialCallerDeadline, reclassifyTimeoutForCaller(expired, dialSocketTimeout),
		"a socket timeout after the caller's deadline is the caller's failure")
	require.Equal(t, dialCallerDeadline, reclassifyTimeoutForCaller(expired, dialAttemptTimeout),
		"the adapter's own attempt budget expiring after the caller's deadline is the caller's failure")
	require.Equal(t, dialTransportFailure, reclassifyTimeoutForCaller(expired, dialTransportFailure),
		"an explicit transport failure is still evidence about the far side")
	require.Equal(t, dialSocketFailure, reclassifyTimeoutForCaller(expired, dialSocketFailure),
		"a socket failure is still evidence about the far side")

	live, cancelLive := context.WithTimeout(context.Background(), time.Minute)
	defer cancelLive()
	require.False(t, callerDeadlineExpired(live))
	require.Equal(t, dialSocketTimeout, reclassifyTimeoutForCaller(live, dialSocketTimeout),
		"while the caller still has budget, a timeout keeps its transport meaning")
}

// deadlinePassedContext is the window no std context can be caught in deterministically: the
// deadline is behind us while Err() still reports nil, because the standard library arms the
// error from a timer goroutine. Implementing the two methods the classifier reads is the only way
// to hit that window on purpose instead of waiting for a race.
type deadlinePassedContext struct{ context.Context }

func (deadlinePassedContext) Deadline() (time.Time, bool) { return time.Now().Add(-time.Second), true }
func (deadlinePassedContext) Err() error                  { return nil }

// TestASocksReadTimeoutAfterTheCallersDeadlineIsTheCallersFailure covers the branch the first fix
// missed: the SDK bounds the SOCKS5 response read by the caller's context, so when the budget passes
// the I/O error surfaces as "…: TIMEOUT" and the text rule used to call it a TRANSPORT failure -
// cooling down the primary and switching the next request to the backup, on the strength of the
// caller's own budget. Measured before the fix: -count=20 failed 5 times.
func TestASocksReadTimeoutAfterTheCallersDeadlineIsTheCallersFailure(t *testing.T) {
	readTimeout := errors.New("failed to read socks5 connection response from the server: TIMEOUT")

	class := classifyDialError(deadlinePassedContext{context.Background()}, readTimeout, mieruTransport{}, nil)
	require.Equal(t, dialCallerDeadline, class,
		"a SOCKS read timeout observed after the caller's deadline is the caller's failure")

	// The same error while the caller still has budget keeps its transport meaning: a silent server
	// is exactly what the fallback exists for.
	live, cancelLive := context.WithTimeout(context.Background(), time.Minute)
	defer cancelLive()
	require.Equal(t, dialTransportFailure,
		classifyDialError(live, readTimeout, mieruTransport{}, nil),
		"with budget left, a SOCKS read timeout stays transport evidence")

	// And an explicit transport failure is not reattributed even after the deadline.
	refused := errors.New("failed to read socks5 connection response from the server: connection reset by peer")
	require.Equal(t, dialTransportFailure,
		classifyDialError(deadlinePassedContext{context.Background()}, refused, mieruTransport{}, nil),
		"a reset is the far side's fact, not the caller's budget")
}

// TestTheCallerWrapKeepsDeadlineExceededInTheChain pins the second half of the same contract: the
// caller of DialContext is entitled to errors.Is(err, context.DeadlineExceeded), and E.Cause does NOT
// provide it - causeError.Unwrap returns only the original error. E.Cause1 is the one that keeps it.
func TestTheCallerWrapKeepsDeadlineExceededInTheChain(t *testing.T) {
	ioErr := errors.New("failed to read socks5 connection response from the server: TIMEOUT")
	wrapped := E.Cause1(ioErr, context.DeadlineExceeded)
	require.ErrorIs(t, wrapped, context.DeadlineExceeded,
		"the caller's own reason must survive in the chain")
	require.ErrorIs(t, wrapped, ioErr, "the transport detail must survive too")
}

// The SDK now joins context.DeadlineExceeded into its timeout error whenever the
// deadline it installed from attemptCtx has passed, even if the context timer
// goroutine has not set Err yet. classifyDialError receives only the caller
// context, sees that sentinel and calls it dialCallerDeadline. The owning
// deadline comparison must attribute it to the per-attempt budget when the
// attempt deadline is equal or earlier and has actually been reached by the
// time the error returned; a strictly earlier caller deadline keeps the caller
// classification, and an answer (target) is never re-labelled as a budget.
func TestAttemptBudgetOwnsSDKDeadlineSentinel(t *testing.T) {
	base := time.Now()
	callerLater, cancelCallerLater := context.WithDeadline(context.Background(), base.Add(time.Hour))
	defer cancelCallerLater()
	callerEarlier, cancelCallerEarlier := context.WithDeadline(context.Background(), base.Add(10*time.Second))
	defer cancelCallerEarlier()
	sameDeadline := base.Add(45 * time.Second)
	callerSame, cancelCallerSame := context.WithDeadline(context.Background(), sameDeadline)
	defer cancelCallerSame()
	attemptEarlier := base.Add(30 * time.Second)
	attemptLater := base.Add(2 * time.Hour)
	attemptSame := sameDeadline

	testCases := []struct {
		name          string
		class         dialFailureClass
		deadline      time.Time
		returnedAt    time.Time
		caller        context.Context
		attemptErrSet bool
		want          bool
	}{
		{"attempt deadline earlier and reached", dialCallerDeadline, attemptEarlier, attemptEarlier, callerLater, false, true},
		{"returned after attempt deadline", dialCallerDeadline, attemptEarlier, attemptEarlier.Add(time.Millisecond), callerLater, false, true},
		{"equal deadline goes to the attempt budget", dialCallerDeadline, attemptSame, attemptSame, callerSame, false, true},
		{"no caller deadline", dialCallerDeadline, attemptEarlier, attemptEarlier, context.Background(), false, true},
		{"caller deadline strictly earlier stays caller", dialCallerDeadline, attemptLater, attemptLater, callerEarlier, false, false},
		{"target failure is an answer not a budget", dialTargetFailure, attemptEarlier, attemptLater, callerLater, true, false},
		{"returned before deadline is not consumed", dialCallerDeadline, attemptEarlier, attemptEarlier.Add(-time.Nanosecond), callerLater, false, false},
		{"timer-fired fast path", dialCallerDeadline, attemptEarlier, attemptEarlier.Add(-time.Second), callerLater, true, true},
		{"transport timeout at deadline consumes budget", dialTransportFailure, attemptEarlier, attemptEarlier, callerLater, false, true},
		{"transport timeout before deadline is not consumed", dialTransportFailure, attemptEarlier, attemptEarlier.Add(-time.Millisecond), callerLater, false, false},
		{"caller cancel is never a budget", dialCallerCancel, attemptEarlier, attemptLater, callerLater, true, false},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, attemptBudgetOwnsOutcome(
				testCase.class, testCase.deadline, testCase.returnedAt, testCase.caller, testCase.attemptErrSet))
		})
	}
}

// dialAttempt must use the absolute context deadline and the instant the
// attempt error returned, not an elapsed measurement whose start was recorded
// after the context was created. Here the real timer is one hour away (so
// attemptCtx.Err() is still nil), but the injected clock reports the error at
// the absolute attempt deadline: the class is our attempt budget, not the
// caller's withdrawal.
func TestDialAttemptUsesAbsoluteDeadlineWhenContextTimerLags(t *testing.T) {
	clock := time.Now()
	outboundInstance := &Outbound{
		logger:         nopLogger(),
		generation:     1,
		attemptTimeout: time.Hour,
		now:            func() time.Time { return clock },
	}
	primary := &fakeClient{dialFunc: func(ctx context.Context, _ net.Addr) (net.Conn, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			return nil, errors.New("attempt context has no deadline")
		}
		// The SDK returned exactly at the absolute deadline, before the
		// standard library timer goroutine set attemptCtx.Err().
		clock = deadline
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: TIMEOUT: %w", context.DeadlineExceeded)
	}}

	start := time.Now()
	conn, class, err := outboundInstance.dialAttempt(context.Background(), fakeRuntimeForTest("primary", primary), attemptTestDestination(t))
	require.Less(t, time.Since(start), time.Second, "the test must not wait for the real one-hour timer")
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, dialAttemptTimeout, class)
	require.Contains(t, err.Error(), "attempt budget")
	require.ErrorIs(t, err, context.DeadlineExceeded)
}

// The same absolute-deadline window, but with a caller deadline strictly
// earlier than the attempt budget: the caller owns the outcome and the attempt
// budget must not claim it.
func TestDialAttemptKeepsStrictlyEarlierCallerDeadlineBeforeTimerErr(t *testing.T) {
	clock := time.Now()
	caller, cancel := context.WithDeadline(context.Background(), clock.Add(30*time.Minute))
	defer cancel()
	outboundInstance := &Outbound{
		logger:         nopLogger(),
		generation:     1,
		attemptTimeout: time.Hour,
		now:            func() time.Time { return clock },
	}
	primary := &fakeClient{dialFunc: func(ctx context.Context, _ net.Addr) (net.Conn, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			return nil, errors.New("attempt context has no deadline")
		}
		// WithDeadline chose the caller's earlier deadline for attemptCtx.
		clock = deadline
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: TIMEOUT: %w", context.DeadlineExceeded)
	}}

	start := time.Now()
	conn, class, err := outboundInstance.dialAttempt(caller, fakeRuntimeForTest("primary", primary), attemptTestDestination(t))
	require.Less(t, time.Since(start), time.Second, "the test must not wait for the real caller timer")
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, dialCallerDeadline, class)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotContains(t, err.Error(), "attempt budget")
}

// A DeadlineExceeded-shaped error observed before the absolute attempt
// deadline is not evidence that this attempt consumed its budget.
func TestDialAttemptDoesNotAttributeBeforeAbsoluteDeadline(t *testing.T) {
	clock := time.Now()
	outboundInstance := &Outbound{
		logger:         nopLogger(),
		generation:     1,
		attemptTimeout: time.Hour,
		now:            func() time.Time { return clock },
	}
	primary := &fakeClient{dialFunc: func(ctx context.Context, _ net.Addr) (net.Conn, error) {
		deadline, ok := ctx.Deadline()
		if !ok {
			return nil, errors.New("attempt context has no deadline")
		}
		clock = deadline.Add(-time.Nanosecond)
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: TIMEOUT: %w", context.DeadlineExceeded)
	}}

	conn, class, err := outboundInstance.dialAttempt(context.Background(), fakeRuntimeForTest("primary", primary), attemptTestDestination(t))
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, dialCallerDeadline, class)
	require.NotContains(t, err.Error(), "attempt budget")
}

// A SOCKS target refusal is an answer from the server, even if it arrives
// after the attempt timer has fired. It must stay dialTargetFailure rather
// than becoming a budget timeout.
func TestDialAttemptDoesNotReattributeTargetAnswerToBudget(t *testing.T) {
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1, attemptTimeout: 20 * time.Millisecond}
	primary := &fakeClient{dialFunc: func(ctx context.Context, _ net.Addr) (net.Conn, error) {
		<-ctx.Done()
		return nil, errors.New("server returned socks5 error code 1")
	}}

	conn, class, err := outboundInstance.dialAttempt(context.Background(), fakeRuntimeForTest("primary", primary), attemptTestDestination(t))
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, dialTargetFailure, class)
	require.Contains(t, err.Error(), "socks5 error code 1")
	require.NotContains(t, err.Error(), "attempt budget")
}
