package trusttunnel

// H3-10: SessionReused must name the carrier that actually carries the request.
//
// A quic_fallback_to_h2 client is configured as HTTP/3, but after a failed attempt every byte may be
// on the HTTP/2 session. Both hand-off sites used the CONFIGURED protocol (c.protocol):
//
//   - getSession's live-session branch: a later demand reuses the published fallback session;
//   - getSession's shared-creation waiter branch: a demand that waited for an in-flight creation.
//
// The trace therefore said "h3" while the traffic was on TCP - the same false signal that made the
// original incident report HTTP/3 as working. SessionOpen keeps naming the protocol the creation
// ATTEMPTS (there is no carrier yet at that point); SessionReused must name the one it got.
//
// Both cases are RED before the fix, one for each call site.

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// firstTraceEvent returns the first recorded event of the given kind, if any.
func firstTraceEvent(events []traceEvent, kind string) (traceEvent, bool) {
	for _, event := range events {
		if event.kind == kind {
			return event, true
		}
	}
	return traceEvent{}, false
}

// waitForOfferWaiters blocks until the shared creation in flight has the expected number of waiters,
// so a case can be sure a demand really joined it instead of creating its own session.
func waitForOfferWaiters(t *testing.T, client *Client, want int32) {
	t.Helper()
	require.Eventually(t, func() bool {
		client.access.Lock()
		defer client.access.Unlock()
		return client.pending != nil && client.pending.waiters.Load() == want
	}, 5*time.Second, time.Millisecond, "the shared creation never reached %d waiters", want)
}

func TestSessionReusedNamesTheActualCarrier(t *testing.T) {
	h3Failure := errors.New("quic handshake: udp unreachable")

	t.Run("live session", func(t *testing.T) {
		client, _ := newFallbackTestClient(t,
			func(context.Context) (sessionConn, error) { return nil, h3Failure },
			func(context.Context) (sessionConn, error) { return newFakeSession(), nil },
		)
		recorder := &traceRecorder{}
		ctx := WithClientTrace(testContext(t), recorder.trace())

		require.NoError(t, dialFallback(t, ctx, client))
		opened := recorder.take()
		require.Len(t, opened, 2)
		require.Equal(t, "open", opened[0].kind)
		require.Equal(t, ProtocolHTTP3, opened[0].info.Protocol,
			"SessionOpen names the protocol the creation attempts")

		require.NoError(t, dialFallback(t, ctx, client))
		events := recorder.take()
		reused, ok := firstTraceEvent(events, "reused")
		require.True(t, ok, "the second demand must be traced as a reused session: %+v", events)
		require.Equal(t, ProtocolHTTP2, reused.info.Protocol,
			"SessionReused reported the configured protocol instead of the session's real carrier")
	})

	t.Run("shared creation waiter", func(t *testing.T) {
		release := make(chan struct{})
		var h3Calls atomic.Int32
		client, _ := newFallbackTestClient(t,
			func(context.Context) (sessionConn, error) {
				h3Calls.Add(1)
				<-release
				return nil, h3Failure
			},
			func(context.Context) (sessionConn, error) { return newFakeSession(), nil },
		)
		client.h3Budget = 10 * time.Second
		baseCtx := testContext(t)

		creatorDone := make(chan error, 1)
		go func() {
			conn, err := client.DialContext(baseCtx, fallbackDestination)
			if err == nil {
				_ = conn.Close()
			}
			creatorDone <- err
		}()
		require.Eventually(t, func() bool { return h3Calls.Load() == 1 }, 5*time.Second, time.Millisecond,
			"the creator never reached the HTTP/3 attempt")
		waitForOfferWaiters(t, client, 1)

		recorder := &traceRecorder{}
		waiterCtx := WithClientTrace(baseCtx, recorder.trace())
		waiterDone := make(chan error, 1)
		go func() {
			conn, err := client.DialContext(waiterCtx, fallbackDestination)
			if err == nil {
				_ = conn.Close()
			}
			waiterDone <- err
		}()
		waitForOfferWaiters(t, client, 2)
		close(release)
		require.NoError(t, <-creatorDone)
		require.NoError(t, <-waiterDone)

		events := recorder.take()
		reused, ok := firstTraceEvent(events, "reused")
		require.True(t, ok, "the waiter must be traced as a reused session: %+v", events)
		require.Equal(t, ProtocolHTTP2, reused.info.Protocol,
			"the shared-creation waiter reported the configured protocol instead of the real carrier")
	})
}
