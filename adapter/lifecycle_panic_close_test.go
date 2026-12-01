package adapter

// A panic inside one cleanup must not leave the Scope permanently uncloseable.
//
// # The shape this pins
//
// `Scope.Close` marks the scope `scopeClosing`, takes the cleanup list, arms `closeDone` and then
// drains. The completion signal used to be a plain `close(done)` at the end of that drain, so a
// cleanup that panicked skipped it: the FIRST Close unwound through the panic and every LATER Close
// found `scopeClosing`, parked on `<-done`, and waited for a signal nothing would ever send. A
// libbox host recovers the panic and keeps the process alive, which is exactly when the hang is
// reachable - the second Close is what the app's shutdown path calls.
//
// The documented rule that cleanups after a panicking one are NOT run is unchanged, so this test
// asserts both halves: the later cleanup did not run, and the second Close still returned.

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
	// Registered first, so it runs LAST in the reverse-order drain: it must not run once the
	// panicking cleanup has aborted the drain.
	scope.Add(func() error {
		ranLater.Store(true)
		return nil
	})
	// Registered second, so it runs FIRST and aborts the drain.
	scope.Add(func() error {
		panic("a component's Close panicked")
	})

	// The panic propagates out of the first Close; that is the documented behaviour and not what
	// this test is about. Recover it so the test process survives to make the second call.
	require.Panics(t, func() {
		_ = scope.Close()
	}, "the panic must still propagate: this fix may not swallow it")
	require.False(t, ranLater.Load(),
		"a cleanup after the panicking one must not run: that ordering rule is documented and unchanged")

	// The point: a later Close returns instead of parking on a completion nothing will send.
	closeReturned := make(chan error, 1)
	go func() { closeReturned <- scope.Close() }()
	select {
	case <-closeReturned:
	case <-time.After(5 * time.Second):
		t.Fatal("a second Close never returned after a cleanup panicked: the drain's completion " +
			"signal was skipped by the panic, so the scope stayed in scopeClosing and every later " +
			"Close waited forever")
	}
}
