//go:build with_quic

package masque

import (
	"context"
	"net/http"
	"runtime"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// A first business demand can call BeginDemand/Resume after TrySuspendOnDemandIdle has cancelled
// the generation but before the loop reaches its interrupted check. GOMAXPROCS=1 makes that
// interleaving deterministic. Before the fix the loop classified the resumed client as a normal
// failure: it recorded the "suspended" error and slept the initial reconnect backoff, so the first
// demand after the idle sleep took ~1.000s instead of starting a new CONNECT at once.
//
// The resume is a wake, not an error verdict: a demand that resumed during the suspend unwind must
// retry immediately, keep lastError nil, and let the next generation satisfy WaitReady.
func TestOnDemandResumeDuringSuspendUnwindRetriesImmediately(t *testing.T) {
	setMASQUESetupTimeout(t, time.Second)
	peer := startSetupTestPeer(t, func(attempt int, writer http.ResponseWriter, request *http.Request) {
		writeSetupTunnelOK(writer)
		_ = writeSetupCapsule(writer, setupTestAddressCapsule("10.77.0.2"))
		<-request.Context().Done()
	})
	client, _ := newSetupTestClient(t, peer.address, nil, nil)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	require.NoError(t, client.WaitReady(ctx))
	require.True(t, client.Ready())

	previous := runtime.GOMAXPROCS(1)
	defer runtime.GOMAXPROCS(previous)

	for cycle := 0; cycle < 2; cycle++ {
		client.access.Lock()
		current := client.current
		old := time.Now().Add(-2 * time.Minute).UnixNano()
		current.lastActivity.Store(old)
		client.lastDemand.Store(old)
		client.access.Unlock()
		before := peer.attempts.Load()
		require.True(t, client.TrySuspendOnDemandIdle(current, time.Minute, func() bool { return true }), "cycle %d", cycle)
		finish := client.BeginDemand() // the first demand resumes before the loop observes the suspend

		require.Eventually(t, func() bool { return peer.attempts.Load() > before }, 500*time.Millisecond, time.Millisecond,
			"the demand that resumed during the suspend unwind waited for the reconnect backoff (cycle %d)", cycle)
		client.access.Lock()
		lastError := client.lastError
		client.access.Unlock()
		require.NoError(t, lastError, "the resumed generation was recorded as a failed attempt (cycle %d)", cycle)
		require.NoError(t, client.WaitReady(ctx), "cycle %d", cycle)
		finish()
	}
}
