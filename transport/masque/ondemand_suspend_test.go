package masque

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/stretchr/testify/require"
)

func newSafeSuspendTestClient() (*Client, *clientSession) {
	client := &Client{ctx: context.Background(), stateUpdated: make(chan struct{})}
	session := &clientSession{
		session: &session{cancel: func(error) {}},
		client:  client,
		ready:   true,
	}
	session.publishStateLocked()
	client.current = session
	return client, session
}

func TestTrySuspendOnDemandIdleRefusesActivityAndStaleDecisions(t *testing.T) {
	client, currentSession := newSafeSuspendTestClient()
	snapshot := client.OnDemandSuspendSnapshot()
	now := time.Now()
	currentSession.lastActivity.Store(now.UnixNano())
	require.False(t, client.TrySuspendOnDemandIdle(snapshot, time.Minute, func() bool { return true }),
		"recent session activity must refuse the safe suspend")
	require.False(t, client.suspended)

	// A later session identity must not be suspended by an old proposal.
	currentSession.lastActivity.Store(0)
	replacement := &clientSession{session: &session{cancel: func(error) {}}, client: client, ready: true}
	replacement.publishStateLocked()
	replacement.lastActivity.Store(now.Add(-2 * time.Minute).UnixNano())
	client.current = replacement
	require.False(t, client.TrySuspendOnDemandIdle(snapshot, time.Minute, func() bool { return true }),
		"a queued proposal captured before the session replacement must refuse itself")
	require.False(t, client.suspended)

	require.False(t, client.TrySuspendOnDemandIdle(client.OnDemandSuspendSnapshot(), time.Minute, func() bool { return false }),
		"an invalidated pause generation must refuse the safe suspend")
	require.False(t, client.suspended)

	require.True(t, client.TrySuspendOnDemandIdle(client.OnDemandSuspendSnapshot(), time.Minute, func() bool { return true }))
	require.True(t, client.suspended)
	require.False(t, client.TrySuspendOnDemandIdle(client.OnDemandSuspendSnapshot(), time.Minute, func() bool { return true }),
		"suspend is committed at most once for this captured session")
}

func TestTrySuspendOnDemandIdleRequiresAnElapsedWindowForZeroActivity(t *testing.T) {
	client, _ := newSafeSuspendTestClient()
	require.False(t, client.TrySuspendOnDemandIdle(client.OnDemandSuspendSnapshot(), time.Minute, func() bool { return true }),
		"a ready session with no activity must not be suspended inside the activity window")
	require.False(t, client.suspended)
	// A demand recorded by Resume is not old enough either.
	client.Resume()
	require.False(t, client.TrySuspendOnDemandIdle(client.OnDemandSuspendSnapshot(), time.Minute, func() bool { return true }))
	require.False(t, client.suspended)
}

func TestInFlightDemandBlocksSafeSuspendUntilReleased(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	old := time.Now().Add(-2 * time.Minute).UnixNano()
	session.lastActivity.Store(old)
	finish := client.BeginDemand()
	client.lastDemand.Store(old)
	require.False(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }),
		"an operation that began a dial/send must keep the current session admissible until it finishes")
	finish()
	finish() // the returned release is idempotent
	require.True(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }))
}

func TestInFlightInboundAdmissionBlocksSafeSuspendUntilHandoff(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	old := time.Now().Add(-2 * time.Minute).UnixNano()
	session.lastActivity.Store(old)
	require.True(t, client.admitInboundPacket(session))
	session.lastActivity.Store(old) // isolate the operation counter from the activity timestamp
	require.False(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }),
		"a packet being handed to the handler is an in-flight operation")
	client.endSessionAdmission(session)
	require.True(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }))
}

func TestBeginDemandAfterSafeSuspendWaitsForANewGeneration(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	session.lastActivity.Store(time.Now().Add(-2 * time.Minute).UnixNano())
	require.True(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }))
	finish := client.BeginDemand()
	defer finish()
	require.False(t, client.Ready(), "the retiring generation must not become current again on demand")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, client.WaitReady(ctx), context.DeadlineExceeded,
		"only a newly ready generation may satisfy the demand")
}

func TestSuspendedClientReturnsUntypedNilSnapshot(t *testing.T) {
	client, _ := newSafeSuspendTestClient()
	client.suspended = true
	require.True(t, client.OnDemandSuspendSnapshot() == nil,
		"an already suspended endpoint must give the proposal producer an untyped nil, so it ends the retry chain")
}

func TestOnDemandSuspendStateReportsReadyConnectingInactive(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	snapshot, disposition := client.OnDemandSuspendState()
	require.Equal(t, adapter.OnDemandSuspendReady, disposition)
	require.Same(t, session, snapshot)

	client.current = nil
	snapshot, disposition = client.OnDemandSuspendState()
	require.Equal(t, adapter.OnDemandSuspendConnecting, disposition)
	require.Nil(t, snapshot)

	client.current = session
	client.suspended = true
	snapshot, disposition = client.OnDemandSuspendState()
	require.Equal(t, adapter.OnDemandSuspendInactive, disposition)
	require.Nil(t, snapshot)
}

func TestReadySessionWithNoActivityUsesReadyTimeAsIdleAnchor(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	session.readySince.Store(time.Now().Add(-2 * time.Minute).UnixNano())
	require.True(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }),
		"a ready generation that never carried activity or a demand is idle after its ready window")

	fresh, freshSession := newSafeSuspendTestClient()
	freshSession.readySince.Store(time.Now().UnixNano())
	require.False(t, fresh.TrySuspendOnDemandIdle(freshSession, time.Minute, func() bool { return true }),
		"a just-ready generation must not be suspended inside the same window")
}
