package masque

// A generation stops being admissible at the moment the owner revokes it, not when the loop
// eventually gets around to clearing c.current. Suspend/RestartSession cancel the session and set
// the client state under Client.access; until the old run() unwinds, its published state.ready
// snapshot is still the last ready snapshot. Every admission point has to observe the SAME
// revocation, otherwise WaitReady reports a cancelled generation as usable while Ready and the
// packet writer disagree.

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	transportHTTP "github.com/sagernet/sing-box/transport/http"
	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

func TestSuspendRevokesWaitReadyBeforeTheOldSessionUnwinds(t *testing.T) {
	client, _ := newSafeSuspendTestClient()
	client.httpClient = &transportHTTP.Client{}
	client.Suspend()

	require.False(t, client.Ready(), "a suspended client cannot be ready")
	waitCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, client.WaitReady(waitCtx), context.DeadlineExceeded,
		"WaitReady handed out a generation that Suspend already cancelled")
}

func TestRestartSessionRevokesReadyBeforeTheOldSessionUnwinds(t *testing.T) {
	client, _ := newSafeSuspendTestClient()
	client.httpClient = &transportHTTP.Client{}
	client.RestartSession()

	require.False(t, client.Ready(), "a restarted client still exposed its cancelled generation")
	waitCtx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, client.WaitReady(waitCtx), context.DeadlineExceeded,
		"WaitReady handed out a generation that RestartSession already cancelled")
}

func TestRestartSessionDropsBusinessPacketsBeforeTheOldSessionUnwinds(t *testing.T) {
	client, _ := newSafeSuspendTestClient()
	client.httpClient = &transportHTTP.Client{}
	client.RestartSession()

	before := client.datagramsDroppedNoSession.Load()
	require.NoError(t, client.WritePacketBuffers([]*buf.Buffer{buf.NewSize(64)}, false))
	require.Equal(t, before+1, client.datagramsDroppedNoSession.Load(),
		"a cancelled generation accepted a business packet instead of dropping it")
	require.Zero(t, client.current.inFlight, "the rejected packet was admitted as in-flight work")
}

func TestCancelledSessionIsNeitherSuspendableNorAReadySnapshot(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	session.lastActivity.Store(time.Now().Add(-2 * time.Minute).UnixNano())
	sessionCtx, cancelSession := context.WithCancel(context.Background())
	defer cancelSession()
	session.session.ctx = sessionCtx

	snapshot, disposition := client.OnDemandSuspendState()
	require.Equal(t, adapter.OnDemandSuspendReady, disposition)
	require.Same(t, session, snapshot)

	// The session's error path cancels its context synchronously. The loop only clears c.current and
	// republishes ready=false after run() has unwound, so the state machine must consult the
	// cancelled context during that window.
	cancelSession()
	_, disposition = client.OnDemandSuspendState()
	require.Equal(t, adapter.OnDemandSuspendConnecting, disposition,
		"a cancelled current session was still offered as a suspendable Ready generation")
	require.False(t, client.TrySuspendOnDemandIdle(snapshot, time.Minute, func() bool { return true }),
		"a queued safe-suspend proposal committed on an already cancelled generation")
	require.False(t, client.suspended, "the rejected proposal changed the suspend state")
	require.False(t, client.Ready(), "a cancelled session cannot be Ready")
}

func TestClosedClientRevokesItsCurrentSessionBeforeTheLoopClearsIt(t *testing.T) {
	client, _ := newSafeSuspendTestClient()
	ctx, cancel := context.WithCancel(context.Background())
	client.ctx = ctx
	cancel()

	require.False(t, client.Ready(), "a closed client still exposed its old session")
	require.ErrorIs(t, client.WaitReady(context.Background()), context.Canceled,
		"WaitReady succeeded after the client context was cancelled")
	before := client.datagramsDroppedNoSession.Load()
	require.NoError(t, client.WritePacketBuffers([]*buf.Buffer{buf.NewSize(64)}, false))
	require.Equal(t, before+1, client.datagramsDroppedNoSession.Load(),
		"a closed client admitted a business packet to its cancelled generation")
}

func TestRevokedSessionDoesNotEmitOldPacketTooBigIntoTheSharedHandler(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	client.httpClient = &transportHTTP.Client{}
	handler := &benchHandler{}
	client.handler = handler
	session.configuration = Configuration{
		Address: []netip.Prefix{netip.MustParsePrefix("10.77.0.2/32")},
	}
	session.publishStateLocked()
	packet := buildBenchIPv4Packet(64, 17,
		netip.MustParseAddr("10.77.0.2"), netip.MustParseAddr("10.77.0.5"))

	client.RestartSession()
	session.handlePacketTooBig(buf.As(packet), 1200)
	require.Zero(t, handler.packetCount(),
		"a revoked generation wrote an ICMP Packet Too Big into the shared endpoint handler")
}
