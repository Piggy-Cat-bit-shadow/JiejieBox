//go:build with_quic

package trusttunnel

// P3-T03: the CONNECT-establishment timeout classifier at its boundaries.
//
// These cases use deterministic scripted sessions to pin the evidence rules:
//   - one timed-out CONNECT on a carrier whose other streams are still receiving bytes is one slow
//     target; the session is kept and only its own error is returned (no retry, no cooldown);
//   - a server answer resets the consecutive-unanswered counter;
//   - a second consecutive unanswered timeout, a second concurrent pending waiter, or all new
//     streams going silent is corroborated carrier evidence: retire + arm the HTTP/3 verdict;
//   - a caller's own tighter deadline (on a fresh or a stale session) is that caller's
//     cancellation, never carrier evidence.

import (
	"context"
	"net"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// markReceivedTraffic drives the receive watermark of one session from another "stream".
func markReceivedTraffic(session *clientSession) (stop func()) {
	stopCh := make(chan struct{})
	done := make(chan struct{})
	go func() {
		defer close(done)
		ticker := time.NewTicker(2 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-stopCh:
				return
			case <-ticker.C:
				session.markReceived()
			}
		}
	}()
	var once atomic.Bool
	return func() {
		if once.CompareAndSwap(false, true) {
			close(stopCh)
			<-done
		}
	}
}

// TestReceivingCarrierKeepsSingleTimedOutCONNECTUntilUnansweredRepeats drives one healthy HTTP/3
// session through a slow target (receiving continues on the session): the first timeout keeps the
// carrier; an answer resets the counter; a second isolated timeout also keeps it; the second
// consecutive unanswered timeout retires the session, arms the HTTP/3 cooldown and the demand is
// served by the HTTP/2 fallback.
func TestReceivingCarrierKeepsSingleTimedOutCONNECTUntilUnansweredRepeats(t *testing.T) {
	slow := &selectiveSession{}
	h2Session := newFakeSession()
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return slow, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
	)
	client.connectBudget = 40 * time.Millisecond
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	fast, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.EqualValues(t, 1, slow.fast.Load())
	session := currentClientSession(client)
	require.NotNil(t, session)
	require.Same(t, slow, session.conn)

	stopTraffic := markReceivedTraffic(session)
	defer stopTraffic()

	slowDestination := M.ParseSocksaddr("slow.test:443")

	// 1. One slow target while the carrier keeps receiving: report the timeout, keep the session,
	//    do not retry the CONNECT on the same carrier and do not arm the verdict.
	_, err = client.DialContext(ctx, slowDestination)
	require.Error(t, err)
	require.ErrorIs(t, err, errConnectEstablishTimeout)
	require.NotErrorIs(t, err, errCarrierRetired)
	require.False(t, client.h3Cordoned(), "one slow target on a receiving carrier armed the HTTP/3 verdict")
	require.False(t, session.retiring.Load(), "one slow target on a receiving carrier retired the session")
	require.Same(t, session, currentClientSession(client))
	require.EqualValues(t, 1, slow.slow.Load(), "the slow CONNECT was retried")
	require.EqualValues(t, 1, session.unanswered.Load())
	require.Zero(t, session.pending.Load())

	// 2. Any answer - even one for another target - resets the unanswered evidence.
	answered, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.EqualValues(t, 0, session.unanswered.Load(), "a server answer did not reset the unanswered counter")
	require.NoError(t, answered.Close())
	require.Same(t, session, currentClientSession(client))

	// 3. After the reset, one more slow timeout is again just one slow target.
	_, err = client.DialContext(ctx, slowDestination)
	require.ErrorIs(t, err, errConnectEstablishTimeout)
	require.NotErrorIs(t, err, errCarrierRetired)
	require.False(t, client.h3Cordoned())
	require.False(t, session.retiring.Load())
	require.EqualValues(t, 1, session.unanswered.Load())
	require.EqualValues(t, 2, slow.slow.Load())

	// 4. A second consecutive unanswered timeout corroborates the silence: retire the session, arm
	//    the HTTP/3 verdict and retry this demand over the HTTP/2 fallback.
	recovered, err := client.DialContext(ctx, slowDestination)
	require.NoError(t, err, "the corroborated timeout did not recover over HTTP/2")
	require.NoError(t, recovered.Close())
	require.True(t, client.h3Cordoned())
	require.True(t, session.retiring.Load())
	require.EqualValues(t, 1, h2Dials.Load())
	require.EqualValues(t, 1, h2Session.roundTrips.Load())
	require.EqualValues(t, 3, slow.slow.Load(), "the slow CONNECT was retried on the HTTP/3 carrier")
	require.True(t, fallbackSessionOf(client))

	require.NoError(t, fast.Close())
	require.Eventually(t, func() bool { return session.ctx.Err() != nil }, 2*time.Second, 5*time.Millisecond,
		"the retired HTTP/3 session did not drain after its last stream closed")
}

// TestConcurrentPendingCONNECTTimeoutsCorroborateWhileCarrierReceives pins the second half of the
// heuristic (client.go establishTimedOut): while one pending waiter alone is "one slow target", a
// second concurrent pending CONNECT is corroboration even when the carrier is receiving bytes.
func TestConcurrentPendingCONNECTTimeoutsCorroborateWhileCarrierReceives(t *testing.T) {
	slow := &selectiveSession{}
	h2Session := newFakeSession()
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return slow, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
	)
	client.connectBudget = 150 * time.Millisecond
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	fast, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	session := currentClientSession(client)
	require.NotNil(t, session)
	stopTraffic := markReceivedTraffic(session)
	defer stopTraffic()
	defer fast.Close()

	slowDestination := M.ParseSocksaddr("slow.test:443")
	const callers = 2
	type dialResult struct {
		conn net.Conn
		err  error
	}
	results := make(chan dialResult, callers)
	for index := 0; index < callers; index++ {
		go func() {
			conn, dialErr := client.DialContext(ctx, slowDestination)
			results <- dialResult{conn: conn, err: dialErr}
		}()
	}
	require.Eventually(t, func() bool { return slow.slow.Load() == callers }, 2*time.Second, time.Millisecond,
		"both slow CONNECTs did not become pending together")

	for index := 0; index < callers; index++ {
		select {
		case result := <-results:
			require.NoError(t, result.err, "a concurrent pending timeout did not recover on HTTP/2")
			if result.conn != nil {
				require.NoError(t, result.conn.Close())
			}
		case <-time.After(5 * time.Second):
			t.Fatal("concurrent slow CONNECTs did not finish")
		}
	}
	require.True(t, client.h3Cordoned(), "two concurrent pending timeouts did not corroborate the verdict")
	require.True(t, session.retiring.Load())
	require.EqualValues(t, 1, h3Dials.Load())
	require.EqualValues(t, 1, h2Dials.Load(), "the HTTP/2 recovery session was not shared by both retries")
	require.EqualValues(t, callers, h2Session.roundTrips.Load())
	require.EqualValues(t, callers, slow.slow.Load())
	require.True(t, fallbackSessionOf(client))
}

// TestAllNewStreamsSilentOnEstablishedHTTP3RetiresOnceAndMovesToHTTP2 is the "all new streams are
// silent" shape: several concurrent demands share one real (scripted) HTTP/3 session whose
// roundTrip accepts the CONNECT and never answers. None receives anything, so each timeout is
// carrier evidence; the session is retired exactly once, the shared creation opens exactly one
// HTTP/2 session and every waiter is served there.
func TestAllNewStreamsSilentOnEstablishedHTTP3RetiresOnceAndMovesToHTTP2(t *testing.T) {
	stalled := &stalledSession{}
	h2Session := newFakeSession()
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return stalled, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
	)
	client.connectBudget = 300 * time.Millisecond
	client.creationBudget = 5 * time.Second
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	const callers = 3
	results := make(chan error, callers)
	for index := 0; index < callers; index++ {
		go func() {
			conn, dialErr := client.DialContext(ctx, fallbackDestination)
			if dialErr == nil {
				_ = conn.Close()
			}
			results <- dialErr
		}()
	}
	require.Eventually(t, func() bool { return stalled.entered.Load() == callers }, 2*time.Second, time.Millisecond,
		"the concurrent demands did not all share the one HTTP/3 session")

	for index := 0; index < callers; index++ {
		select {
		case dialErr := <-results:
			require.NoError(t, dialErr, "a silent HTTP/3 demand did not recover over HTTP/2")
		case <-time.After(5 * time.Second):
			t.Fatal("a silent HTTP/3 demand did not finish")
		}
	}
	require.True(t, client.h3Cordoned())
	require.EqualValues(t, 1, h3Dials.Load(), "silent demands opened more than one HTTP/3 session")
	require.EqualValues(t, 1, h2Dials.Load(), "the HTTP/2 recovery session was not shared")
	require.EqualValues(t, callers, h2Session.roundTrips.Load())
	require.True(t, fallbackSessionOf(client))
	require.Eventually(t, func() bool { return stalled.closed.Load() }, 2*time.Second, 5*time.Millisecond,
		"the silent HTTP/3 session was not released after its last waiter left")
	require.Eventually(t, func() bool {
		ledger := client.ResidencyLedger()
		return ledger.Draining == 0 && ledger.Active+ledger.Idle == 1
	}, 2*time.Second, 5*time.Millisecond, "unexpected residency: %+v", client.ResidencyLedger())
}

// TestCallerDeadlineOnStaleHTTP3SessionDoesNotRetireOrCordon pins the boundary between the caller's
// own deadline and the stale-probe budget: a session that is stale (silent past staleWindow) is
// still not retired or cordoned when the caller's deadline is the tighter bound. The caller's
// expiry is reported as context.DeadlineExceeded, never as errConnectEstablishTimeout.
func TestCallerDeadlineOnStaleHTTP3SessionDoesNotRetireOrCordon(t *testing.T) {
	slow := &selectiveSession{}
	h2Session := newFakeSession()
	var h3Dials, h2Dials atomic.Int32
	client, _ := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) { h3Dials.Add(1); return slow, nil },
		func(context.Context) (sessionConn, error) { h2Dials.Add(1); return h2Session, nil },
	)
	// Keep the default 15 s / 3 s budgets: the caller's 40 ms must win over the 3 s stale probe.
	client.h3Cooldown = time.Minute
	ctx := testContext(t)

	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, first.Close())
	session := currentClientSession(client)
	require.NotNil(t, session)

	// Make the session stale: the server has not proved anything for longer than staleWindow.
	client.access.Lock()
	session.received.Store(time.Now().Add(-client.staleWindow - time.Second).UnixNano())
	client.access.Unlock()
	require.Greater(t, session.silentFor(), client.staleWindow)

	short, cancel := context.WithTimeout(ctx, 40*time.Millisecond)
	defer cancel()
	_, err = client.DialContext(short, M.ParseSocksaddr("slow.test:443"))
	require.Error(t, err)
	require.ErrorIs(t, err, context.DeadlineExceeded)
	require.NotErrorIs(t, err, errConnectEstablishTimeout, "a caller deadline was reported as the stale-probe timeout")
	require.NotErrorIs(t, err, errCarrierRetired)
	require.False(t, client.h3Cordoned(), "a caller deadline on a stale session armed the HTTP/3 verdict")
	require.False(t, session.retiring.Load(), "a caller deadline on a stale session retired it")
	require.False(t, slow.closed.Load())
	require.Same(t, session, currentClientSession(client))
	require.Zero(t, h2Dials.Load())

	// The same session is still usable after the impatient caller left.
	next, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	require.NoError(t, next.Close())
	require.Same(t, session, currentClientSession(client))
	require.EqualValues(t, 1, h3Dials.Load())
	require.Zero(t, h2Dials.Load())
}
