package hysteria2

// Round15 review: an already-cancelled caller must not win the creation token's
// handoff race. Both the free-token and established-winner cases make selecting
// the token and the caller's Done channel simultaneously ready; a context-aware
// gate must check the caller's error after taking the token before starting an
// attempt or opening a stream on the winner.

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-quic/hysteria2"
	"github.com/stretchr/testify/require"
)

func TestR15Hysteria2AlreadyCanceledCallerNeverStartsOrStreams(t *testing.T) {
	t.Run("first-creation-token-free", func(t *testing.T) {
		carrier := newFamilyCarrier(nil)
		carrier.families = 1
		carrier.clients = [2]*hysteria2.Client{{}}
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var attempts atomic.Int32
		for iteration := 0; iteration < 64; iteration++ {
			value, err := carrier.race(ctx, func(context.Context, *hysteria2.Client) (any, error) {
				attempts.Add(1)
				return "created-for-cancelled-caller", nil
			})
			if err == nil {
				t.Fatalf("iteration %d: already-cancelled caller established %v after %d attempts", iteration, value, attempts.Load())
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("iteration %d: err=%v, want context.Canceled", iteration, err)
			}
		}
		require.Zero(t, attempts.Load(), "a caller already cancelled before race() must never start an attempt")
		carrier.access.Lock()
		established := carrier.established
		carrier.access.Unlock()
		require.False(t, established, "a cancelled caller must not publish a winner")
	})

	t.Run("established-winner-token-free", func(t *testing.T) {
		carrier := newFamilyCarrier(nil)
		carrier.families = 1
		carrier.clients = [2]*hysteria2.Client{{}}
		carrier.access.Lock()
		carrier.winner = 1
		carrier.established = true
		carrier.access.Unlock()
		ctx, cancel := context.WithCancel(context.Background())
		cancel()
		var attempts atomic.Int32
		for iteration := 0; iteration < 64; iteration++ {
			value, err := carrier.race(ctx, func(context.Context, *hysteria2.Client) (any, error) {
				attempts.Add(1)
				return "stream-opened-for-cancelled-caller", nil
			})
			if err == nil {
				t.Fatalf("iteration %d: already-cancelled waiter opened %v on the winner", iteration, value)
			}
			if !errors.Is(err, context.Canceled) {
				t.Fatalf("iteration %d: err=%v, want context.Canceled", iteration, err)
			}
		}
		require.Zero(t, attempts.Load(), "a caller already cancelled before race() must not dial the winner")
	})
}
