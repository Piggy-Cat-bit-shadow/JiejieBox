//go:build with_utls

package tls

// The REALITY fallback must be bounded by the handshake timeout, not the connect timeout.
//
// # The defect
//
// After REALITY verification fails, the client re-plays its initial bytes to the camouflage site. That
// work was bounded by `C.TCPTimeout` - the connect budget - which is a different promise. A healthy
// link with a stalled site then reported a timeout for a connection the caller never asked to be
// time-limited, and a configured handshake timeout was ignored on exactly the path that is standing
// in for the handshake.
//
// A zero (or negative) handshake timeout means "no bound". That must stay unbounded rather than
// quietly becoming the connect timeout again, which is what the old hardcoded value did.

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestRealityFallbackFollowsTheHandshakeTimeout(t *testing.T) {
	parent := context.Background()

	// Zero means unbounded.
	bounded, cancel := realityFallbackContext(parent, 0)
	defer cancel()
	_, hasDeadline := bounded.Deadline()
	require.False(t, hasDeadline, "a zero handshake timeout must not impose any deadline")

	negative, cancelNegative := realityFallbackContext(parent, -time.Second)
	defer cancelNegative()
	_, hasDeadline = negative.Deadline()
	require.False(t, hasDeadline, "a negative timeout is also 'no bound', not an immediate expiry")

	// A real timeout is applied as given.
	const budget = 90 * time.Second
	start := time.Now()
	timed, cancelTimed := realityFallbackContext(parent, budget)
	defer cancelTimed()
	deadline, hasDeadline := timed.Deadline()
	require.True(t, hasDeadline, "a positive handshake timeout must bound the fallback")
	require.WithinDuration(t, start.Add(budget), deadline, 5*time.Second)
}

func TestRealityFallbackKeepsAnEarlierParentDeadline(t *testing.T) {
	// The fallback runs in the connection's own goroutine, so its context may already be closer to
	// expiry than the handshake budget. The earlier deadline must win; extending a context is not
	// something context.WithTimeout can do, and asserting it here keeps the guarantee explicit.
	parent, cancelParent := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelParent()
	start := time.Now()

	timed, cancelTimed := realityFallbackContext(parent, time.Hour)
	defer cancelTimed()

	deadline, hasDeadline := timed.Deadline()
	require.True(t, hasDeadline)
	require.WithinDuration(t, start.Add(2*time.Second), deadline, time.Second,
		"the parent's nearer deadline must survive")
}
