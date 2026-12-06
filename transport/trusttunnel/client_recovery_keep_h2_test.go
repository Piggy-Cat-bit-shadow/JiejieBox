package trusttunnel

// H3-04: the HTTP/3 verification opportunity opened when the fallback's cooldown expires.
//
// The HTTP/2 session the fallback produced is a HEALTHY carrier. "到期仅打开验证机会" therefore means
// exactly that: the demand opens ONE bounded HTTP/3 candidate and the healthy HTTP/2 session stays the
// owner of everything already on it. The candidate may fail; when it does, the demand continues on
// the same HTTP/2 session ("H3 候选失败后继续复用原 H2"), because a failed candidate is not evidence
// that a carrier which is still delivering must be replaced.
//
// Both cases below are RED before the fix: getSession retired the fallback session as soon as the
// cooldown expired, so
//   - the demand waited out the candidate instead of being carried by the healthy session, and every
//     other demand queued behind the same candidate;
//   - the retired session stopped taking new streams, and a failed candidate paid for a SECOND
//     HTTP/2 session (h2Calls grew by one for a carrier that had never failed).

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestFallbackExpiryKeepsTheHealthyHTTP2SessionWhenTheCandidateFails pins the failure half of the
// recovery contract: the expired cooldown opens one HTTP/3 candidate, the candidate fails, and the
// demand is still carried by the SAME HTTP/2 session, which is neither retired nor replaced.
//
// Before the fix this is red: require.Same(carrier, after) sees a second session and
// require.EqualValues(1, h2Calls) sees the second HTTP/2 dial the unnecessary retirement paid for.
func TestFallbackExpiryKeepsTheHealthyHTTP2SessionWhenTheCandidateFails(t *testing.T) {
	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			h3Calls.Add(1)
			return nil, errors.New("quic handshake: udp unreachable")
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return newFakeSession(), nil
		},
	)
	ctx := testContext(t)

	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	carrier := client.session
	client.access.Unlock()
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2, "the fallback must have published its HTTP/2 session")
	require.EqualValues(t, 1, h2Calls.Load(), "one creation, one HTTP/2 session")

	// The cooldown expires while the HTTP/2 stream is still open: the next demand opens exactly one
	// HTTP/3 candidate over the healthy session.
	clock.Add(int64(2 * time.Second))
	second, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err, "a failed HTTP/3 candidate must not fail a demand the HTTP/2 session can serve")

	client.access.Lock()
	after := client.session
	client.access.Unlock()
	require.Same(t, carrier, after, "the healthy HTTP/2 session was replaced after the failed HTTP/3 candidate")
	require.False(t, carrier.retiring.Load(),
		"the healthy HTTP/2 session was retired although HTTP/3 never recovered")
	require.EqualValues(t, 2, h3Calls.Load(), "the expired cooldown must open exactly one HTTP/3 candidate")
	require.EqualValues(t, 1, h2Calls.Load(),
		"the failed candidate must not pay for a second HTTP/2 session")
	require.EqualValues(t, 2, carrier.streams.Load(),
		"both streams must be owned by the kept session: the one from before the candidate and this one")
	require.NoError(t, carrier.ctx.Err(), "the kept session was closed under its open streams")

	// The stream that was open across the candidate is still the session's own.
	_, err = first.Write([]byte("after-the-candidate"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.NoError(t, second.Close())

	// One opportunity per window: the failed candidate armed the cooldown, so the next demand must
	// reuse the session without another attempt.
	require.NoError(t, dialFallback(t, ctx, client))
	require.EqualValues(t, 2, h3Calls.Load(), "a demand inside the re-armed window opened another candidate")
	require.EqualValues(t, 1, h2Calls.Load(), "a demand inside the re-armed window opened another HTTP/2 session")
}

// TestFallbackExpiryRetiresHTTP2OnlyWhenTheCandidateIsPublished pins the success half: while the
// candidate runs the HTTP/2 session is still the client's carrier, and it is retired only when the
// candidate has actually been published. Its stream keeps working across that retirement and the
// session is released when the last stream returns ("已有流保持").
//
// Before the fix this is red: the session was detached and marked retiring before the candidate even
// dialled, so the "still the carrier while the candidate runs" assertions fail.
func TestFallbackExpiryRetiresHTTP2OnlyWhenTheCandidateIsPublished(t *testing.T) {
	probeStarted := make(chan struct{})
	releaseProbe := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseProbe) }) }
	t.Cleanup(release)

	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			if h3Calls.Add(1) == 1 {
				return nil, errors.New("quic handshake: udp unreachable")
			}
			close(probeStarted)
			<-releaseProbe
			return newFakeSession(), nil
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return newFakeSession(), nil
		},
	)
	client.h3Budget = 10 * time.Second
	ctx := testContext(t)

	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	carrier := client.session
	client.access.Unlock()
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2)

	clock.Add(int64(2 * time.Second))
	candidate := make(chan net.Conn, 1)
	candidateErr := make(chan error, 1)
	go func() {
		conn, dialErr := client.DialContext(ctx, fallbackDestination)
		if dialErr != nil {
			candidateErr <- dialErr
			return
		}
		candidate <- conn
	}()
	<-probeStarted

	// The candidate is in flight: the healthy HTTP/2 session is STILL the carrier, and it has not
	// been retired for a candidate that proved nothing yet.
	client.access.Lock()
	during := client.session
	client.access.Unlock()
	require.Same(t, carrier, during, "the cooldown expiry detached the HTTP/2 session before the candidate resolved")
	require.False(t, carrier.retiring.Load(), "the HTTP/2 session was retired before the candidate was published")

	release()
	var recovered net.Conn
	select {
	case recovered = <-candidate:
	case err := <-candidateErr:
		t.Fatalf("the HTTP/3 candidate was not published: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the candidate demand did not finish")
	}
	client.access.Lock()
	after := client.session
	client.access.Unlock()
	require.NotSame(t, carrier, after, "the published HTTP/3 candidate must become the new streams' carrier")
	require.Equal(t, ProtocolHTTP3, after.carrier)
	require.True(t, carrier.retiring.Load(), "the superseded HTTP/2 session must stop taking new streams")
	require.NoError(t, carrier.ctx.Err(), "the retirement cut the stream that was already on the HTTP/2 session")
	require.EqualValues(t, 1, h2Calls.Load(), "the recovery must not open another HTTP/2 session")

	// The reclamation ledger sees the superseded session as draining, not as a second live one.
	ledger := client.ResidencyLedger()
	require.EqualValues(t, 1, ledger.Draining, "the superseded HTTP/2 session must be draining while its stream runs")
	require.EqualValues(t, 1, ledger.Active+ledger.Idle, "exactly one live carrier is left: the published HTTP/3 one")

	// The stream opened on the HTTP/2 session crosses the retirement untouched, and the session is
	// released once it ends.
	_, err = first.Write([]byte("across-the-recovery"))
	require.NoError(t, err)
	require.NoError(t, first.Close())
	require.Eventually(t, func() bool { return carrier.ctx.Err() != nil }, 5*time.Second, 10*time.Millisecond,
		"the superseded HTTP/2 session was not released after its last stream")
	ledger = client.ResidencyLedger()
	require.Zero(t, ledger.Draining, "the drained HTTP/2 session is still counted as draining")
	require.EqualValues(t, 1, ledger.Terminated, "the drained HTTP/2 session was not released exactly once")
	require.NoError(t, recovered.Close())
}

// TestFallbackExpiryServesOtherDemandsFromHTTP2WhileTheCandidateRuns pins the "only an opportunity"
// half: while the single HTTP/3 candidate is in flight, another demand must be carried by the healthy
// HTTP/2 session immediately instead of queueing behind the candidate.
//
// Before the fix this is red: the first demand detached the session before creating the candidate, so
// the second demand saw no session and joined the candidate's shared creation, and the 2 s bound in
// the select expired without an answer.
func TestFallbackExpiryServesOtherDemandsFromHTTP2WhileTheCandidateRuns(t *testing.T) {
	probeStarted := make(chan struct{})
	releaseProbe := make(chan struct{})
	var releaseOnce sync.Once
	release := func() { releaseOnce.Do(func() { close(releaseProbe) }) }
	t.Cleanup(release)

	var h3Calls, h2Calls atomic.Int32
	client, clock := newFallbackTestClient(t,
		func(context.Context) (sessionConn, error) {
			if h3Calls.Add(1) == 1 {
				return nil, errors.New("quic handshake: udp unreachable")
			}
			close(probeStarted)
			<-releaseProbe
			return nil, errors.New("quic handshake: udp unreachable")
		},
		func(context.Context) (sessionConn, error) {
			h2Calls.Add(1)
			return newFakeSession(), nil
		},
	)
	client.h3Budget = 10 * time.Second
	ctx := testContext(t)

	first, err := client.DialContext(ctx, fallbackDestination)
	require.NoError(t, err)
	client.access.Lock()
	carrier := client.session
	client.access.Unlock()
	require.NotNil(t, carrier)
	require.True(t, carrier.fallbackH2)

	clock.Add(int64(2 * time.Second))
	candidate := make(chan net.Conn, 1)
	candidateErr := make(chan error, 1)
	go func() {
		conn, dialErr := client.DialContext(ctx, fallbackDestination)
		if dialErr != nil {
			candidateErr <- dialErr
			return
		}
		candidate <- conn
	}()
	<-probeStarted

	served := make(chan net.Conn, 1)
	servedErr := make(chan error, 1)
	go func() {
		conn, dialErr := client.DialContext(ctx, fallbackDestination)
		if dialErr != nil {
			servedErr <- dialErr
			return
		}
		served <- conn
	}()
	var fast net.Conn
	select {
	case fast = <-served:
	case err := <-servedErr:
		t.Fatalf("a demand made while the candidate runs failed: %v", err)
	case <-time.After(2 * time.Second):
		t.Fatal("a demand queued behind the HTTP/3 candidate although a healthy HTTP/2 session was serving")
	}
	client.access.Lock()
	during := client.session
	client.access.Unlock()
	require.Same(t, carrier, during,
		"the cooldown expiry detached the healthy HTTP/2 session before the candidate proved anything")

	release()
	select {
	case kept := <-candidate:
		require.NoError(t, kept.Close())
	case err := <-candidateErr:
		t.Fatalf("the demand that opened the candidate did not continue on the kept HTTP/2 session: %v", err)
	case <-time.After(5 * time.Second):
		t.Fatal("the candidate demand did not finish")
	}
	require.EqualValues(t, 1, h2Calls.Load(), "the failed candidate paid for a second HTTP/2 session")
	require.NoError(t, first.Close())
	require.NoError(t, fast.Close())
}
