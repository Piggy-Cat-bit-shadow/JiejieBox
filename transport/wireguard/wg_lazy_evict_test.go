package wireguard

// The heavy-chain release is driven by the residency budget's sweep, which runs asynchronously with
// traffic. "The chain looks idle" and "the chain is released" are therefore two different moments,
// and a UDP association that appears in between must not be punished for it.
//
// The release path used to take the device Down BEFORE it re-checked whether a release was safe:
// a sweep observed no association, the association was created, the device was taken down, and the
// sweep then reported "release refused". Nothing was reclaimed, a single post-sweep datagram timed
// out until something else brought the device back up, and the budget counted the endpoint as
// in-use despite having just disturbed it.
//
// These tests pin the ordering: a refused release leaves the endpoint exactly as it found it, and an
// association that is open for the whole sweep keeps working.

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"

	"github.com/stretchr/testify/require"
)

// TestASweepDoesNotDownAChainWithAnOpenUDPAssociation is the deterministic shape of the race.
//
// The association is open BEFORE the sweep starts, so every implementation sees the same state at
// the observation point; only the order of "take the device down" and "judge the release safe"
// differs. Under the old order the device was already down when the answer came back, so the
// datagram below failed even though the sweep had refused to release.
func TestASweepDoesNotDownAChainWithAnOpenUDPAssociation(t *testing.T) {
	pair := lazyStartPair(t, option.AmneziaWGOptions{})
	startUDPEcho(t, pair)

	conn, err := pair.client.DialContext(context.Background(), "udp", pair.destination)
	require.NoError(t, err)
	require.NoError(t, exchangeUDP(t, conn, "before-sweep", 10*time.Second))
	require.EqualValues(t, 1, pair.client.udpAssociations.Load())

	require.False(t, pair.client.EvictHeavyChain(),
		"a chain an open association needs must not be reported as released")
	require.False(t, pair.client.suspended.Load(),
		"a refused release must not suspend the endpoint: the device was not released")

	published, released := pair.client.lazyState()
	require.True(t, published, "a refused release must keep the device")
	require.False(t, released)

	// The proof that the device was not merely kept but left running: ONE datagram, no wake call in
	// between. With the old order this timed out.
	require.NoError(t, exchangeUDP(t, conn, "after-refused-sweep", 10*time.Second),
		"a refused sweep must not disturb the device an association is using")

	// Closing the association makes the same verb succeed, and the saving still happens.
	require.NoError(t, conn.Close())
	require.EqualValues(t, 0, pair.client.udpAssociations.Load())
	require.True(t, pair.client.EvictHeavyChain(),
		"with nothing using the chain the sweep must release it")
	published, released = pair.client.lazyState()
	require.False(t, published)
	require.True(t, released)
}

// TestConcurrentSweepsLeaveAnOpenAssociationWorking is the concurrent shape: sweeps run while the
// application keeps sending, and none of them may disturb the open association.
//
// This is the "先观察后执行" window in its natural form - the sweep's state read and its action are
// separated by real scheduling - so it also asserts the invariant the budget relies on under -race:
// a sweep either releases the chain or changes nothing, and "refused" is never a partial action.
func TestConcurrentSweepsLeaveAnOpenAssociationWorking(t *testing.T) {
	pair := lazyStartPair(t, option.AmneziaWGOptions{})
	startUDPEcho(t, pair)

	conn, err := pair.client.DialContext(context.Background(), "udp", pair.destination)
	require.NoError(t, err)
	defer conn.Close()
	require.NoError(t, exchangeUDP(t, conn, "before-concurrent-sweeps", 10*time.Second))

	const sweeps = 64
	sweepAnswers := make(chan bool, sweeps)
	sweepsDone := make(chan struct{})
	go func() {
		defer close(sweepsDone)
		for index := 0; index < sweeps; index++ {
			sweepAnswers <- pair.client.EvictHeavyChain()
		}
	}()

	for index := 0; index < 4; index++ {
		require.NoError(t, exchangeUDP(t, conn, "during-concurrent-sweeps", 10*time.Second),
			"an open association must not be disturbed by a concurrent sweep")
	}
	<-sweepsDone
	close(sweepAnswers)
	for answer := range sweepAnswers {
		require.False(t, answer,
			"no sweep may report a release while the association is open")
	}
	require.False(t, pair.client.suspended.Load())
	published, released := pair.client.lazyState()
	require.True(t, published)
	require.False(t, released)
	require.NoError(t, exchangeUDP(t, conn, "after-concurrent-sweeps", 10*time.Second))
}
