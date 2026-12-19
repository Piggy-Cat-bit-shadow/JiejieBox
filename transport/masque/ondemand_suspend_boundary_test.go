package masque

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing/common/buf"
	"github.com/stretchr/testify/require"
)

func TestCodexDemandAfterSafeSuspendCannotUseRetiringReadySession(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	session.lastActivity.Store(time.Now().Add(-2 * time.Minute).UnixNano())
	require.True(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }))
	// The loop has not cleared the old ready publication yet.
	client.Resume()
	ctx, cancel := context.WithTimeout(context.Background(), 50*time.Millisecond)
	defer cancel()
	require.ErrorIs(t, client.WaitReady(ctx), context.DeadlineExceeded, "only the next ready session can satisfy the demand")
}

func TestCodexRejectedSuspendDoesNotDropInboundDatagram(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	handler := &benchHandler{}
	client.handler = handler
	session.configuration.Address = []netip.Prefix{netip.MustParsePrefix("10.0.0.2/32")}
	session.publishStateLocked()
	session.lastActivity.Store(time.Now().UnixNano())
	data := buildBenchIPv4Packet(128, 17, netip.MustParseAddr("192.0.2.1"), netip.MustParseAddr("10.0.0.2"))
	calls := 0
	require.False(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool {
		calls++
		if calls == 2 {
			// A peer datagram reaches ingress during the provisional suspend.
			session.handlePacket(buf.As(data))
		}
		return true
	}), "pre-existing recent activity already disqualifies suspend")
	require.Equal(t, 2, calls)
	require.Equal(t, 1, handler.packetCount(), "a proposal which never commits must not drop admitted payload")
}

func TestCodexReadyUnusedSessionCanSuspendAfterDemandGrace(t *testing.T) {
	client, session := newSafeSuspendTestClient()
	client.lastDemand.Store(time.Now().Add(-2 * time.Minute).UnixNano())
	require.True(t, client.TrySuspendOnDemandIdle(session, time.Minute, func() bool { return true }),
		"ready with no payload and an elapsed demand grace is idle")
}
