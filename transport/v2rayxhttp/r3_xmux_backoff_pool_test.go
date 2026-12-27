package v2rayxhttp

import (
	"context"
	"errors"
	"testing"
	"time"
)

// TestR3XmuxBackoffHoldsNonEmptyPoolGrowth pins the R2-35 / SPEC 076 rule that
// the breaker backoff holds OPENING a transport, not only an empty pool: with
// the default pool (max_connections 3) a trip must not let the pool grow back
// inside the window while live connections remain. Inside the window dials ride
// the live connections; each elapsed window opens one transport; a genuine
// success lets the pool grow again at once.
//
// Negative control: base xmux.go gates only len(clients)==0, so the first
// get() after the trip reopens the pool to max_connections immediately.
func TestR3XmuxBackoffHoldsNonEmptyPoolGrowth(t *testing.T) {
	now := time.Unix(1_700_000_000, 0)
	savedNow := timeNow
	timeNow = func() time.Time { return now }
	defer func() { timeNow = savedNow }()

	config, err := normalizeXmux(nil)
	if err != nil {
		t.Fatal(err)
	}
	manager, conns := poolOf(t, config)
	if manager.connections <= 1 {
		t.Fatalf("default pool max_connections = %d, want the pooled multi-connection default", manager.connections)
	}
	first, _ := manager.get()
	manager.get()
	manager.get()
	if got := len(conns()); got != manager.connections {
		t.Fatalf("initial pool opened %d transports, want %d", got, manager.connections)
	}

	for i := int32(0); i < xmuxBreakerThreshold; i++ {
		first.noteFailure()
	}
	if !manager.backoffArmed.Load() {
		t.Fatal("breaker trip did not arm the backoff")
	}

	// Inside the 100ms window the live connections must serve new streams; the
	// pool must not grow back to max_connections by opening transports.
	for i := 0; i < 5; i++ {
		client, wait := manager.get()
		if client == nil {
			t.Fatalf("get() inside the window = (nil, %s), want a live pooled connection", wait)
		}
		if client == first {
			t.Fatal("the tripped connection was handed out again")
		}
		if wait != 0 {
			t.Fatalf("get() inside the window returned wait %s for a live connection", wait)
		}
	}
	if got := len(conns()); got != manager.connections {
		t.Fatalf("opened %d transports inside the backoff window, want the initial %d", got, manager.connections)
	}

	// The window elapsed: exactly one transport may be opened, and opening it
	// starts the next window instead of resetting the backoff.
	now = now.Add(xmuxBackoffInitial + time.Millisecond)
	fresh, _ := manager.get()
	if fresh == nil {
		t.Fatal("get() after the window elapsed returned no connection")
	}
	if got := len(conns()); got != manager.connections+1 {
		t.Fatalf("%d transports after the window elapsed, want %d", got, manager.connections+1)
	}

	// The fresh one dies as well: the streak is not reset by opening it, the
	// window doubles, and inside the doubled window the pool must stay put.
	for i := int32(0); i < xmuxBreakerThreshold; i++ {
		fresh.noteFailure()
	}
	now = now.Add(xmuxBackoffInitial + time.Millisecond)
	survivor, _ := manager.get()
	if survivor == nil {
		t.Fatal("get() inside the doubled window returned no live connection")
	}
	if got := len(conns()); got != manager.connections+1 {
		t.Fatalf("%d transports inside the doubled window, want %d", got, manager.connections+1)
	}

	// A genuine success disarms the backoff and lets the pool grow at once.
	survivor.noteSuccess()
	manager.get()
	if got := len(conns()); got != manager.connections+2 {
		t.Fatalf("%d transports after a success, want the pool to grow to %d opened", got, manager.connections+2)
	}
}

// TestR3XmuxBackoffGatesFullConcurrency: every connection being at
// max_concurrency is an opening like any other. Inside the window get() yields
// (nil, wait) and getContext waits; the first genuine success - not the end of
// the window - wakes the waiter and lets one transport open.
func TestR3XmuxBackoffGatesFullConcurrency(t *testing.T) {
	savedInitial := xmuxBackoffInitial
	xmuxBackoffInitial = time.Minute
	defer func() { xmuxBackoffInitial = savedInitial }()

	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
	busy, _ := manager.get()
	if busy == nil || busy.getOpenUsage() != 1 {
		t.Fatalf("busy pool handout = %v, want one reserved live stream", busy)
	}
	manager.noteBreakerTrip()

	if client, wait := manager.get(); client != nil || wait <= 0 {
		t.Fatalf("busy pool in window: got (%v, %s), want (nil, >0)", client, wait)
	}
	if got := len(conns()); got != 1 {
		t.Fatalf("full-concurrency get() inside the window opened a transport: %d conns", got)
	}

	dialed := make(chan error, 1)
	go func() {
		client, err := manager.getContext(context.Background())
		if err == nil {
			newXmuxRelease(client).release()
		}
		dialed <- err
	}()
	select {
	case err := <-dialed:
		t.Fatalf("dial did not wait out the window: %v", err)
	case <-time.After(50 * time.Millisecond):
	}

	busy.noteSuccess()
	select {
	case err := <-dialed:
		if err != nil {
			t.Fatal(err)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("dial still parked after a success disarmed the backoff")
	}
	if got := len(conns()); got != 2 {
		t.Fatalf("opened %d transports, want 2", got)
	}
}

// TestR3XmuxBackoffFullConcurrencyWaitCancels: a dial parked on a full pool
// during the window must still return on context cancellation without opening
// a transport.
func TestR3XmuxBackoffFullConcurrencyWaitCancels(t *testing.T) {
	savedInitial := xmuxBackoffInitial
	xmuxBackoffInitial = time.Minute
	defer func() { xmuxBackoffInitial = savedInitial }()

	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
	busy, _ := manager.get()
	if busy == nil {
		t.Fatal("first get() returned no connection")
	}
	manager.noteBreakerTrip()

	ctx, cancel := context.WithCancel(context.Background())
	result := make(chan error, 1)
	go func() {
		client, err := manager.getContext(ctx)
		if err == nil {
			newXmuxRelease(client).release()
		}
		result <- err
	}()
	select {
	case err := <-result:
		t.Fatalf("getContext returned before cancellation: %v", err)
	case <-time.After(30 * time.Millisecond):
	}
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("cancelled wait err = %v, want context.Canceled", err)
		}
	case <-time.After(writeFreeBudget):
		t.Fatal("cancelled full-concurrency wait did not return")
	}
	if got := len(conns()); got != 1 {
		t.Fatalf("a cancelled wait opened a transport: %d conns", got)
	}
}
