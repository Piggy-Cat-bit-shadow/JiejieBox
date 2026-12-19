//go:build with_xhttp && with_quic

package v2rayxhttp

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestH3TrimKeepsLongFlowOnTheSharedPoolAndReleasesLastHolder is the RES-01/R2-shared XHTTP H3
// matrix case. The real HTTP/3 pool holds ONE underlying connection. A long stream and a short
// stream interleave on it; after the short closes, Client.CloseIdleConnections must keep the long
// stream and the pooled connection, and the next short stream must reuse the same carrier
// (Opened/Generation unchanged). After the last stream closes the same trim must release that
// connection exactly once, and a subsequent demand builds a fresh connection and carries bytes.
func TestH3TrimKeepsLongFlowOnTheSharedPoolAndReleasesLastHolder(t *testing.T) {
	_, serverAddress, hash, finished := startH3EchoServer(t)
	client := newH3PoolClient(t, serverAddress, hash)
	defer client.Close()
	client.xmux.config.maxConnections = intRange{1, 1}
	client.xmux.connections = 1

	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	longFlow, err := client.DialContext(ctx)
	require.NoError(t, err)
	echoThrough(t, longFlow, "lng1")
	before := client.xmux.stats()
	require.EqualValues(t, 1, before.Opened)
	require.Equal(t, 1, before.Active)
	require.Zero(t, before.Idle)

	shortFlow, err := client.DialContext(ctx)
	require.NoError(t, err)
	echoThrough(t, shortFlow, "sht1")
	shared := client.xmux.stats()
	require.EqualValues(t, 1, shared.Opened, "the interleaved short stream must reuse the single shared H3 connection")
	require.Equal(t, before.Generation, shared.Generation)
	require.Equal(t, 1, shared.Active)

	require.NoError(t, shortFlow.Close())
	client.CloseIdleConnections()
	echoThrough(t, longFlow, "lng2")
	kept := client.xmux.stats()
	require.EqualValues(t, 1, kept.Opened)
	require.Equal(t, before.Generation, kept.Generation, "a trim while the long stream lives must not retire the pool generation")
	require.Equal(t, 1, kept.Active)
	require.Zero(t, kept.Released, "the shared connection still carries the long flow and must not be released")

	nextShort, err := client.DialContext(ctx)
	require.NoError(t, err)
	echoThrough(t, nextShort, "sht2")
	reused := client.xmux.stats()
	require.EqualValues(t, 1, reused.Opened, "next short stream after the live trim must reuse the same shared connection")
	require.Equal(t, before.Generation, reused.Generation)
	require.NoError(t, nextShort.Close())
	echoThrough(t, longFlow, "lng3")
	require.NoError(t, longFlow.Close())

	require.Eventually(t, func() bool {
		s := client.xmux.stats()
		return s.Active == 0 && s.Idle == 1 && s.Released == 0
	}, 10*time.Second, 10*time.Millisecond, "after the last stream closes the connection must be idle while still pooled")
	client.CloseIdleConnections()
	require.Eventually(t, func() bool {
		s := client.xmux.stats()
		return s.Released == before.Released+1 && s.Pooled == 0 && s.Active == 0 && s.Idle == 0
	}, 10*time.Second, 10*time.Millisecond, "trim after the last holder must release the shared connection exactly once")
	deadline := time.Now().Add(10 * time.Second)
	for finished.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	require.GreaterOrEqual(t, finished.Load(), int32(1))

	fresh, err := client.DialContext(ctx)
	require.NoError(t, err)
	echoThrough(t, fresh, "next")
	after := client.xmux.stats()
	require.EqualValues(t, before.Opened+1, after.Opened,
		"after the last-holder release the next demand must build a new H3 connection")
	require.Equal(t, 1, after.Active)
	require.NoError(t, fresh.Close())
	require.NoError(t, client.Close())
}
