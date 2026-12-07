//go:build with_trusttunnel && with_quic

package trusttunnel

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// TestWaitHTTP3SettingsRequiresThePeersSettings pins the deliverability bound on its own: a QUIC
// handshake is not a usable HTTP/3 session.
//
// The candidate this guards is the one publishOffer can retire the healthy HTTP/2 for. A peer that
// completes the handshake and then never sends SETTINGS would be published as a working candidate,
// the old H2 would be retired on the strength of it, and the very next request would have nowhere to
// go. The failure has to be observed BEFORE the session is published, which is what the wait does.
func TestWaitHTTP3SettingsRequiresThePeersSettings(t *testing.T) {
	previous := http3SettingsTimeout
	http3SettingsTimeout = 50 * time.Millisecond
	t.Cleanup(func() { http3SettingsTimeout = previous })

	t.Run("settings arrive", func(t *testing.T) {
		received := make(chan struct{})
		close(received)
		require.True(t, waitHTTP3Settings(context.Background(), received),
			"a peer that sent SETTINGS is deliverable")
	})

	t.Run("settings never arrive", func(t *testing.T) {
		received := make(chan struct{})
		start := time.Now()
		require.False(t, waitHTTP3Settings(context.Background(), received),
			"a peer that never sends SETTINGS must not be treated as a usable session")
		require.GreaterOrEqual(t, time.Since(start), 40*time.Millisecond,
			"the wait must actually be bounded by the timeout, not return early")
	})

	t.Run("settings arrive while waiting", func(t *testing.T) {
		received := make(chan struct{})
		go func() {
			time.Sleep(5 * time.Millisecond)
			close(received)
		}()
		require.True(t, waitHTTP3Settings(context.Background(), received))
	})

	t.Run("the caller's deadline wins", func(t *testing.T) {
		http3SettingsTimeout = time.Minute
		received := make(chan struct{})
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Millisecond)
		defer cancel()
		require.False(t, waitHTTP3Settings(ctx, received),
			"a withdrawn caller must not keep the flow waiting for a silent peer")
	})

	t.Run("a nil channel is not deliverable", func(t *testing.T) {
		require.False(t, waitHTTP3Settings(context.Background(), nil))
	})
}
