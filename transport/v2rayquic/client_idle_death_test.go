//go:build with_quic

package v2rayquic

// The idle-dead-connection window, and what the pool does about it.
//
// # The failure
//
// A QUIC connection that has been idle can end without telling us: an idle timeout closes it
// SILENTLY (RFC 9000 section 10.1), and the peer's timer starts at its own last received packet,
// so it can fire before ours. The pool's liveness check (active: closed flag + connection
// context) cannot see that state between the check and the stream opening. The old shape opened
// the stream, returned the error, and left the first demand after the idle period failed while
// the second one - after the context finally ended - re-dialed.
//
// # What is pinned here
//
//   - a connection whose lifetime has already ended cannot reserve a stream (the check and the
//     accounting are one decision);
//   - a connection that has been unused for a full idle budget is retired BEFORE it is handed
//     out, and the demand gets a fresh connection;
//   - a connection that ends in the hand-out-to-open window is retired and the failed first
//     stream is retried exactly once on a fresh connection (no bytes were written yet, so the
//     application message cannot be duplicated);
//   - a stream-limit refusal on a healthy connection is returned, not retried, and a live stream
//     on it is neither cut nor retried.
//
// The stream opener is the test seam: the shared-task tests replace Client.openStream so the
// failure is produced at exactly the point DialContext calls the real OpenStream, without a QUIC
// handshake. The retirement and retry bookkeeping under test is the production one.

import (
	"context"
	"errors"
	"net"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/quic-go"
	N "github.com/sagernet/sing/common/network"
	"github.com/stretchr/testify/require"
)

// endedConnection builds a connection whose QUIC lifetime the test cancels.
func endedConnection() (*clientConnection, context.CancelFunc, *atomic.Int32) {
	ctx, cancel := context.WithCancel(context.Background())
	closes := &atomic.Int32{}
	conn := &clientConnection{
		ctx:       ctx,
		closeIdle: &atomic.Bool{},
		closeFn:   func() { closes.Add(1) },
		lastUsed:  time.Now(),
	}
	return conn, cancel, closes
}

// pipeStream returns one end of a net.Pipe as the "stream" a successful open produces. The other
// end is returned so a test can prove the conn is usable.
func pipeStream(t *testing.T) (net.Conn, net.Conn) {
	t.Helper()
	clientSide, serverSide := net.Pipe()
	t.Cleanup(func() {
		_ = clientSide.Close()
		_ = serverSide.Close()
	})
	return clientSide, serverSide
}

// TestAcquireStreamRefusesAConnectionWhoseLifetimeEnded is the first half of the fix at its
// smallest: offer's liveness check and the stream accounting used to be two decisions, and the
// connection could end between them. Reserving a slot on such a connection is what failed the
// first demand instead of dialing.
func TestAcquireStreamRefusesAConnectionWhoseLifetimeEnded(t *testing.T) {
	conn, cancel, _ := endedConnection()
	cancel()

	require.False(t, conn.acquireStream(),
		"a connection whose lifetime ended must not reserve a stream, even if offer saw it as active")
}

// TestAnIdleConnectionPastItsBudgetIsRetiredInsteadOfHandedOut is the idle-death case end to end
// at the pool level.
//
// The connection still looks active (its QUIC context is live), exactly as it does while the
// peer's silent idle timeout has already discarded it and ours has not fired yet. The old shape
// handed it out and the first stream failed; the fix retires it and dials once.
func TestAnIdleConnectionPastItsBudgetIsRetiredInsteadOfHandedOut(t *testing.T) {
	dial := newFakeDial()
	dead, deadCloses := fakeConnection()
	live, liveCloses := fakeConnection()
	dial.results = []offerResult{{conn: dead}, {conn: live}}
	client := newTestClient(t, dial)
	close(dial.release)

	// The first demand establishes the connection. From here the test lets it go idle.
	var deadRefuses atomic.Bool
	client.openStream = func(ctx context.Context, conn *clientConnection) (net.Conn, error) {
		if conn == dead {
			if deadRefuses.Load() {
				// The peer has ended the connection while it sat idle; nothing on our side knows
				// it yet (the QUIC context is still live, exactly as in the silent idle-timeout
				// window).
				return nil, net.ErrClosed
			}
			clientSide, _ := pipeStream(t)
			return clientSide, nil
		}
		clientSide, _ := pipeStream(t)
		return clientSide, nil
	}
	firstStream, err := client.DialContext(context.Background())
	require.NoError(t, err)
	require.NotNil(t, firstStream)
	require.Equal(t, 1, dial.callCount())

	// The flow ends and the connection sits unused for longer than its idle budget.
	firstStream.Close()
	setStreams(dead, 0)
	dead.idleRetireAfter = 20 * time.Millisecond
	dead.lastUsed = time.Now().Add(-time.Minute)
	deadRefuses.Store(true)

	stream, err := client.DialContext(context.Background())
	require.NoError(t, err, "an idle connection past its budget must not fail the first demand")
	require.NotNil(t, stream)
	require.Equal(t, 2, dial.callCount(), "the idle connection is replaced by exactly one new dial")
	require.Equal(t, int32(1), deadCloses.Load(), "the idle connection is retired exactly once")
	require.Same(t, live, client.conn.Load(), "the fresh connection is the published one")
	require.Zero(t, liveCloses.Load())

	// A demand after the replacement reuses it: the retirement did not start a redial loop.
	secondStream, err := client.DialContext(context.Background())
	require.NoError(t, err)
	require.NotNil(t, secondStream)
	require.Equal(t, 2, dial.callCount(), "a demand after the replacement must not dial again")
}

// TestAConnectionThatEndsWhileOpeningIsRetiredAndRetriedOnce is the residual race: offer saw a
// live connection, and it ended before the stream could be opened (the peer's CONNECTION_CLOSE or
// an idle timeout landed in between). No byte of this demand exists yet, so one retry on a fresh
// connection is safe; a second failure is reported.
func TestAConnectionThatEndsWhileOpeningIsRetriedOnce(t *testing.T) {
	dial := newFakeDial()
	first, firstCancel, firstCloses := endedConnection()
	second, secondCloses := fakeConnection()
	dial.results = []offerResult{{conn: first}, {conn: second}}
	client := newTestClient(t, dial)
	close(dial.release)

	client.openStream = func(ctx context.Context, conn *clientConnection) (net.Conn, error) {
		if conn == first {
			// The connection ends inside the hand-out-to-open window: active() already returned
			// true, and the stream can no longer be opened.
			firstCancel()
			return nil, net.ErrClosed
		}
		clientSide, _ := pipeStream(t)
		return clientSide, nil
	}

	stream, err := client.DialContext(context.Background())
	require.NoError(t, err, "a first-stream failure on an ended connection must be retried once")
	require.NotNil(t, stream)
	require.Equal(t, 2, dial.callCount(), "the retry dials exactly one fresh connection")
	require.Equal(t, int32(1), firstCloses.Load(), "the ended connection is retired exactly once")
	require.Zero(t, secondCloses.Load())

	// The retry is not a new policy for every demand: the replacement is reused.
	_, err = client.DialContext(context.Background())
	require.NoError(t, err)
	require.Equal(t, 2, dial.callCount())
}

// TestARefusedStreamOnAHealthyConnectionIsNotRetriedOrRetired is the negative control.
//
// A stream-limit refusal means the connection is healthy and the peer asked for no more streams.
// Retrying on a second connection would bypass the limit, and the live stream sharing the
// connection must not be dropped. The refusal is returned unchanged.
func TestARefusedStreamOnAHealthyConnectionIsNotRetriedOrRetired(t *testing.T) {
	dial := newFakeDial()
	busy, busyCloses := fakeConnection()
	dial.setResult(busy, nil)
	client := newTestClient(t, dial)
	close(dial.release)

	// One live flow already rides this connection.
	setStreams(busy, 1)
	refusal := &quic.StreamLimitReachedError{}
	client.openStream = func(ctx context.Context, conn *clientConnection) (net.Conn, error) {
		return nil, refusal
	}

	_, err := client.DialContext(context.Background())
	require.Error(t, err)
	require.True(t, errors.As(err, &refusal), "the caller must see the peer's stream-limit refusal")
	require.Equal(t, 1, dial.callCount(), "a healthy connection's refusal must not dial a second connection")
	require.Zero(t, busyCloses.Load(), "a healthy connection carrying a live flow must not be retired")
	require.Same(t, busy, client.conn.Load())
	require.Equal(t, 1, streamCountOf(busy), "the live flow is untouched")
}

// streamCountOf reads the connection's reserved stream count for assertions.
func streamCountOf(conn *clientConnection) int {
	conn.access.Lock()
	defer conn.access.Unlock()
	return conn.streams
}

// TestFirstStreamAfterARealIdlePeerCloseSucceeds is the audit's end-to-end acceptance ②: a real
// QUIC endpoint, a real idle period, and a first stream that must work afterwards.
//
// The idle budget is shortened on BOTH sides through the client config (the negotiated timeout is
// the minimum of the two), so the test does not wait the 30 s default. This case is not
// discriminating on its own - once the connection's context has ended the old code also
// re-dialed - but it proves the production shape, the stream accounting and the re-dial agree
// end to end.
func TestFirstStreamAfterARealIdlePeerCloseSucceeds(t *testing.T) {
	server := startMigrationServer(t, nil)
	dialer := &N.DefaultDialer{}
	client := newMigratingClient(t, server, dialer)
	t.Cleanup(func() { _ = client.Close() })
	// Set before the first hand-out: offerNew copies it onto the connection.
	client.quicConfig.MaxIdleTimeout = 300 * time.Millisecond
	client.idleRetireAfter = 300 * time.Millisecond

	stream := openStream(t, client)
	sendRecord(t, stream, 0, "before-idle")
	_ = stream.Close()
	require.Equal(t, int32(1), server.handshakes.Load())

	// Let the idle timeout end the generation. Either the client's timer or the peer's silent
	// close is acceptable; what must not happen is handing the dead connection out again.
	require.Eventually(t, func() bool {
		conn := client.conn.Load()
		return conn == nil || !conn.active()
	}, migrationSettle, 5*time.Millisecond, "the idle connection must end")

	fresh := openStream(t, client)
	sendRecord(t, fresh, 0, "after-the-idle-close")
	require.Equal(t, int32(2), server.handshakes.Load(),
		"the first demand after the idle close must establish a new connection")
}
