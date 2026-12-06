package masque

// P10 (WP-MASQUE-READY) - WaitReady must not hand back the error of a generation whose
// session is already gone.
//
// # The state this is about
//
// loop() clears lastError at the start of every attempt and sets it again only after
// connect() returns. A non-nil lastError observed while current == nil and the client is
// neither suspended nor restarting therefore always means: the previous attempt failed,
// and the loop is sleeping in its reconnect backoff before the next one. The error is a
// verdict on a generation that no longer has a session; the current generation has not
// produced one yet.
//
// Returning it there loses a race against the retry: an on-demand wake-up (Resume then
// WaitReady) fails for a problem that is already being retried, instead of waiting for
// the retry's own outcome. What is left is a fast-fail path that only fires in the
// backoff window and can never be reproduced on demand once the next attempt succeeds.
//
// The contract pinned here: the stale value is cleared (only the value the caller
// observed, re-checked under the lock) and WaitReady keeps waiting; a later generation
// that publishes a ready session makes it return nil.

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestWaitReadyIgnoresTheErrorOfAReplacedGeneration(t *testing.T) {
	client := &Client{
		ctx:          context.Background(),
		stateUpdated: make(chan struct{}),
	}
	stale := errors.New("previous generation failed")
	client.lastError = stale

	waitCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	ready := make(chan error, 1)
	go func() {
		ready <- client.WaitReady(waitCtx)
	}()

	select {
	case err := <-ready:
		require.Failf(t, "WaitReady returned the replaced generation's error",
			"err = %v; the retry has not produced a verdict, so there is nothing to report yet", err)
	case <-time.After(100 * time.Millisecond):
		// Still waiting for the retry: that is the behaviour under test.
	}

	// The retry succeeded: a later generation publishes a ready session.
	session := newLedgerSession(client, true)
	client.access.Lock()
	client.current = session
	client.notifyStateLocked()
	client.access.Unlock()

	require.NoError(t, <-ready, "the ready retry must be reported as success")
}
