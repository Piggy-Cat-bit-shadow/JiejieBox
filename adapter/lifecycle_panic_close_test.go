package adapter

// A panic inside one cleanup must neither abort the remaining cleanups nor leave the Scope
// permanently uncloseable.
//
// # The shape this pins
//
// The completion signal used to be a plain `close(done)` at the end of the drain, so a cleanup that
// panicked skipped it: the FIRST Close unwound through the panic and every LATER Close found
// `scopeClosing`, parked on `<-done`, and waited for a signal nothing would ever send. A libbox host
// recovers the panic and keeps the process alive, which is exactly when the hang is reachable - the
// second Close is what the app's shutdown path calls.
//
// The old rule that cleanups after a panicking one are NOT run has been replaced: the drain now
// isolates each cleanup (see Scope.Close and runCleanup), so the later cleanup DOES run and the
// panic is reported through closeErr as "panic during close: ...". This test asserts the whole
// contract: the later cleanup ran, the panic is still visible rather than swallowed, and a second
// Close returns the same final aggregate instead of parking.

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

func TestAPanickingCleanupDoesNotMakeTheScopeUncloseable(t *testing.T) {
	scope := NewScope(context.Background(), nil)

	var ranLater atomic.Bool
	// Registered first, so it runs LAST in the reverse-order drain: it must still run even though
	// the cleanup before it panicked.
	scope.Add(func() error {
		ranLater.Store(true)
		return nil
	})
	// Registered second, so it runs FIRST and used to abort the drain.
	scope.Add(func() error {
		panic("a component's Close panicked")
	})

	// The panic no longer propagates: it is recovered per cleanup and folded into closeErr with the
	// same wording Box.Close has always reported.
	closeErr := scope.Close()
	require.ErrorContains(t, closeErr, "panic during close: a component's Close panicked",
		"the panic must remain visible in the close result: this fix may not swallow it")
	require.True(t, ranLater.Load(),
		"a cleanup after the panicking one must run: the remaining resources depend on it")

	// The point: a later Close returns instead of parking on a completion nothing will send, and it
	// reports the same final result rather than re-running the queue.
	closeReturned := make(chan error, 1)
	go func() { closeReturned <- scope.Close() }()
	select {
	case secondErr := <-closeReturned:
		require.ErrorContains(t, secondErr, "panic during close: a component's Close panicked",
			"closeErr is final; a repeated Close must return the same aggregate")
	case <-time.After(5 * time.Second):
		t.Fatal("a second Close never returned after a cleanup panicked: the drain's completion " +
			"signal was skipped by the panic, so the scope stayed in scopeClosing and every later " +
			"Close waited forever")
	}
}
