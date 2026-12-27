//go:build with_quic

package masque

import (
	"context"
	"net/http"
	"sync"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestRestartSessionResetIsABarrierForTheNextAttempt is the deterministic ordering experiment for
// R2-05 / LX SPEC 199: hold RestartSession between its notification and its ResetConnections and
// see whether the woken loop can begin the next generation before the reset of the old one has
// returned.
//
// Base bf4b0d10: the loop clears restarting and opens attempt 2 while the reset is held; when the
// reset then runs it closes that new HTTP/3 connection, the ready generation is lost and the loop
// opens attempt 3 after the reconnect backoff.
//
// Candidate: the loop waits outside Client.access until the reset has returned, so attempt 2 is
// opened after the old connections are closed and stays ready.
func TestRestartSessionResetIsABarrierForTheNextAttempt(t *testing.T) {
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		<-request.Context().Done()
	})
	client, _ := newSetupTestClient(t, peer.address, nil, nil)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.EqualValues(t, 1, peer.attempts.Load())

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	testHookRestartSessionBeforeReset = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	t.Cleanup(func() { testHookRestartSessionBeforeReset = nil })
	var releaseOnce sync.Once
	releaseReset := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseReset)

	restarted := make(chan struct{})
	go func() {
		defer close(restarted)
		client.RestartSession()
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("RestartSession never reached the point before its reset")
	}

	// Waiting for the slow close must not hold Client.access: the packet path and Ready take it.
	answer := make(chan bool, 1)
	go func() { answer <- client.Ready() }()
	select {
	case <-answer:
	case <-time.After(time.Second):
		t.Fatal("Client.access was held across the reset of the old connections")
	}

	sawNewAttemptDuringReset := false
	deadline := time.Now().Add(500 * time.Millisecond)
	for time.Now().Before(deadline) {
		if peer.attempts.Load() >= 2 {
			sawNewAttemptDuringReset = true
			break
		}
		time.Sleep(time.Millisecond)
	}

	releaseReset()
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("RestartSession did not return after its reset was released")
	}

	require.Eventually(t, client.Ready, 5*time.Second, time.Millisecond,
		"the restart never produced a usable generation")
	// Base loses attempt 2 to the reset and reconnects after the 1 s backoff. Candidate keeps
	// attempt 2: the loop could not start it until ResetConnections had returned.
	quietUntil := time.Now().Add(1500 * time.Millisecond)
	for time.Now().Before(quietUntil) {
		if peer.attempts.Load() >= 3 || client.sessionsCreated.Load() >= 3 {
			t.Fatalf("a new attempt began while the old reset was still pending and the reset tore it down: during=%v attempts=%d created=%d",
				sawNewAttemptDuringReset, peer.attempts.Load(), client.sessionsCreated.Load())
		}
		time.Sleep(5 * time.Millisecond)
	}
	require.False(t, sawNewAttemptDuringReset,
		"the loop opened the next generation before ResetConnections returned")
	require.EqualValues(t, 2, peer.attempts.Load())
	require.EqualValues(t, 2, client.sessionsCreated.Load())
	require.True(t, client.Ready())
}

// TestCloseInterruptsAPendingRestartReset makes the close path wait on the same barrier as the
// loop: Close must end the wait of a loop parked for a reset that has not returned, and the
// delayed RestartSession must still finish its bracket without panicking on the closed client.
func TestCloseInterruptsAPendingRestartReset(t *testing.T) {
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		<-request.Context().Done()
	})
	client, _ := newSetupTestClient(t, peer.address, nil, nil)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	testHookRestartSessionBeforeReset = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	t.Cleanup(func() { testHookRestartSessionBeforeReset = nil })
	var releaseOnce sync.Once
	releaseReset := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseReset)

	restarted := make(chan struct{})
	go func() {
		defer close(restarted)
		client.RestartSession()
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("RestartSession never reached the point before its reset")
	}

	closed := make(chan error, 1)
	go func() { closed <- client.Close() }()
	select {
	case err := <-closed:
		require.NoError(t, err)
	case <-time.After(3 * time.Second):
		t.Fatal("Close waited for the reset barrier of a network change")
	}
	releaseReset()
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("RestartSession did not return after its reset was released")
	}
}

// TestRestartSessionEndsTheOldOpeningBeforeItsReset holds the second RestartSession before its
// ResetConnections while the loop is inside a new CONNECT-IP opening. The owner must cancel that
// opening before the reset: otherwise the opening outlives the network change and only the reset
// happens to kill its connection, so its own outcome is decided by the close of the old path.
func TestRestartSessionEndsTheOldOpeningBeforeItsReset(t *testing.T) {
	secondArrived := make(chan struct{})
	secondDone := make(chan struct{})
	var secondOnce sync.Once
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		if attempt == 2 {
			secondOnce.Do(func() { close(secondArrived) })
			<-request.Context().Done()
			close(secondDone)
			return
		}
		writeSetupTunnelOK(writer)
		_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		<-request.Context().Done()
	})
	client, _ := newSetupTestClient(t, peer.address, nil, nil)
	waitCtx, cancelWait := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelWait()
	require.NoError(t, client.WaitReady(waitCtx))
	require.EqualValues(t, 1, peer.attempts.Load())

	// The first network change opens attempt 2, whose response the peer withholds.
	client.RestartSession()
	select {
	case <-secondArrived:
	case <-time.After(5 * time.Second):
		t.Fatal("the first restart never opened attempt 2")
	}

	entered := make(chan struct{})
	release := make(chan struct{})
	var enteredOnce sync.Once
	testHookRestartSessionBeforeReset = func() {
		enteredOnce.Do(func() { close(entered) })
		<-release
	}
	t.Cleanup(func() { testHookRestartSessionBeforeReset = nil })
	var releaseOnce sync.Once
	releaseReset := func() { releaseOnce.Do(func() { close(release) }) }
	t.Cleanup(releaseReset)

	restarted := make(chan struct{})
	go func() {
		defer close(restarted)
		client.RestartSession()
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the second RestartSession never reached the point before its reset")
	}

	// Candidate: holdReconnect cancels the registered opening before the reset. Base: nothing
	// cancels the dial context, so attempt 2 stays blocked in the peer until the reset is released.
	select {
	case <-secondDone:
	case <-time.After(500 * time.Millisecond):
		releaseReset()
		<-restarted
		t.Fatal("the opening of the old generation was still running before the reset returned")
	}
	require.False(t, client.Ready())

	releaseReset()
	select {
	case <-restarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the second RestartSession did not return after its reset was released")
	}
	require.Eventually(t, client.Ready, 5*time.Second, time.Millisecond,
		"the generation after the second network change never became ready")
	require.GreaterOrEqual(t, peer.attempts.Load(), int32(3),
		"the ended opening must be followed by a new attempt after the reset")
}
