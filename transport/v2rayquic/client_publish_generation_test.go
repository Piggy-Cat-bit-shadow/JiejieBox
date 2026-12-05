//go:build with_quic

package v2rayquic

// R-B2: publishing a completed creation and acknowledging its generation used to be two steps, with a
// lock in between and the acknowledgement after it. The dial's own re-confirmation closed the large
// window (a change during the handshake), but not the instruction-sized one: an Advance landing
// between the comparison and the acknowledgement made Acknowledge() stamp the NEW epoch onto a
// connection built on the OLD network. After that nothing retires it - Stale() is false - so every
// later demand is handed a session from the network that just ended. That is audit F-15 reached
// through a gap a comparison cannot close, and it is why the sibling pools' publish decisions became
// one call; the QUIC pool was the last one left.
//
// The test moves the epoch inside exactly that window with the client's test hook, which is the only
// deterministic way to stand in it.
//
// R-B2 follow-up (E-03): the hook used to be a package-level variable, and this test was the only
// caller that expected it. A test binary also runs the offers that earlier tests left in flight - a
// shared creation lives on the CLIENT's lifetime, not the caller's, so the drop-everything control
// returns on its own deadline while its creation keeps dialing - and one of those reached the same
// load while this test had the hook installed. The leftover consumed the move: it advanced the epoch
// before this dial had read its start generation, this dial then published with nothing having
// changed since it read the clock, and the failure surfaced here as `require.Nil(t, conn)` with the
// hook nowhere in the message. The hook is now scoped to the client this test drives (see
// Client.testHookBeforePublish), and the count below makes a move that did not happen here fail as
// itself instead of as a published connection.

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/common/runtimecoord"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

func TestAPublishIsNotAcknowledgedForAGenerationItWasNotBuiltFor(t *testing.T) {
	server := startMigrationServer(t, nil)
	dialer := &migratingDialer{base: &N.DefaultDialer{}}
	coordinator := runtimecoord.New()
	t.Cleanup(func() { _ = coordinator.Close() })
	client := newGenerationClient(t, server, dialer, coordinator)
	t.Cleanup(func() { _ = client.Close() })

	// The epoch moves after the dial's own re-confirmation and before the publish decision.
	var hookRuns atomic.Int32
	hook := func() {
		hookRuns.Add(1)
		client.testHookBeforePublish.Store(nil)
		coordinator.Advance(1)
	}
	client.testHookBeforePublish.Store(&hook)
	t.Cleanup(func() { client.testHookBeforePublish.Store(nil) })

	conn, err := client.DialContext(context.Background())
	require.EqualValues(t, 1, hookRuns.Load(),
		"this dial's publish seam must be the one that moved the epoch: a hook that ran %d times "+
			"means the window under test was never stood in, and the assertions below would be "+
			"describing a dial that never crossed the change", hookRuns.Load())
	require.Nil(t, conn, "a connection built for the previous generation must not be handed out")
	require.True(t, errors.As(err, new(staleGenerationError)),
		"a result published across a network change is a retryable stale generation, got %v", err)
	require.Nil(t, client.conn.Load(),
		"the connection was published into the pool even though the network had moved on")
	require.True(t, client.generationStale(),
		"the pool recorded itself as current for a generation it was not built for; nothing will "+
			"retire the stale connection and every later demand would be handed it")

	// The next demand starts on the network that is current now, and the pool is current again.
	next, err := client.DialContext(context.Background())
	require.NoError(t, err)
	defer next.Close()
	require.NotNil(t, client.conn.Load())
	require.False(t, client.generationStale())
	require.Equal(t, 2, dialer.count(),
		"the retry must dial the new generation rather than reuse the discarded one")
	// One RECORD, not raw bytes: the endpoint reads a 16-byte header and then a payload of the length
	// that header names (migrationServer.readStream). The bare write this replaced was itself exactly
	// 16 bytes, so the endpoint read "afte" as a length of 1634107493 and allocated 1.63 GB for a
	// payload that never came - a repetition run of this test dies of it (fatal error: out of memory)
	// and a single run puts that much pressure on the release runner for a record nothing checked.
	sendRecord(t, next, 0, "after-the-change")
	require.EqualValues(t, 1, server.streamCount.Load(),
		"exactly one stream must have opened: the discarded connection carried none, and the "+
			"recovered one carries this record")
	require.Len(t, server.waitRecords(t, 0, 1), 1,
		"the record the recovered connection carried must have been accepted by the endpoint")
}
