package v2rayxhttp

// R3 R2-09 / DBG-R2-09: the XMUX pool must count a stream in the same pool
// critical section that selects the connection for it. Before that change
// selection (get/getContext) and reservation (acquireUsage) were two steps, so
// two handouts could observe the same idle slot and both reserve it, and a
// connection just handed out could be evicted as idle and closed before its
// stream started.
//
// These tests use the pool's own selection API and fake connections; the
// production DialContext path uses the same handout.

import (
	"context"
	"sync"
	"testing"
	"time"
)

// TestR3XMUXHandoutReservesSlotBeforeReturning pins the unit contract: a
// connection returned by get()/getContext() already carries one live stream.
// With max_concurrency=1 the next handout must therefore open a fresh
// connection instead of selecting the same one twice before either stream was
// reserved.
func TestR3XMUXHandoutReservesSlotBeforeReturning(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})

	first, wait := manager.get()
	if first == nil || wait != 0 {
		t.Fatalf("first get() = (%v, %s), want a pooled client now", first, wait)
	}
	if got := first.getOpenUsage(); got != 1 {
		t.Fatalf("handout returned without reserving the stream: openUsage=%d, want 1", got)
	}

	second, err := manager.getContext(context.Background())
	if err != nil {
		t.Fatalf("second getContext: %v", err)
	}
	if second == first {
		t.Fatalf("selected one client twice before either reservation, openUsage=%d limit=1", first.getOpenUsage())
	}
	if got := first.getOpenUsage(); got != 1 {
		t.Fatalf("first client openUsage=%d, want 1 (max_concurrency=1)", got)
	}
	if got := second.getOpenUsage(); got != 1 {
		t.Fatalf("second client openUsage=%d, want 1 (max_concurrency=1)", got)
	}
	if got := len(conns()); got != 2 {
		t.Fatalf("opened %d connections, want 2 (one per handed-out stream at the limit)", got)
	}

	stats := manager.stats()
	if stats.Active != 2 || stats.Idle != 0 {
		t.Fatalf("stats after two reserved handouts = %+v, want Active=2 Idle=0", stats)
	}

	newXmuxRelease(first).release()
	newXmuxRelease(second).release()
	if got := first.getOpenUsage(); got != 0 {
		t.Fatalf("first client openUsage=%d after release, want 0", got)
	}
	if got := second.getOpenUsage(); got != 0 {
		t.Fatalf("second client openUsage=%d after release, want 0", got)
	}
	stats = manager.stats()
	if stats.Active != 0 || stats.Idle != 2 || stats.Pooled != 2 {
		t.Fatalf("stats after both releases = %+v, want Pooled=2 Active=0 Idle=2", stats)
	}
	manager.Close()
	for index, conn := range conns() {
		if got := conn.closes(); got != 1 {
			t.Fatalf("connection %d closed %d times, want exactly 1", index, got)
		}
	}
}

// TestR3XMUXOriginalSurveyCounterexample replays the R2 survey's sequence on
// the current base: two handouts at max_concurrency=1, then the reservation
// the old DialContext made after each handout. The same source is the red
// counterexample before the fix and green after it.
func TestR3XMUXOriginalSurveyCounterexample(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
	first, err := manager.getContext(context.Background())
	if err != nil {
		t.Fatalf("first getContext: %v", err)
	}
	second, err := manager.getContext(context.Background())
	if err != nil {
		t.Fatalf("second getContext: %v", err)
	}
	// Base snapshot: getContext only selected (usage 0) and DialContext reserved
	// right after with acquireUsage. Fixed contract: the handout already counted
	// the stream, so there is nothing left to reserve here.
	if first.getOpenUsage() == 0 {
		if !first.acquireUsage() || !second.acquireUsage() {
			t.Fatal("base contract: both post-handout reservations were expected to succeed")
		}
	}
	if first == second {
		t.Fatalf("selected one client twice before either reservation, openUsage=%d limit=1", first.getOpenUsage())
	}
	if got := first.getOpenUsage(); got != 1 {
		t.Fatalf("first client openUsage=%d, want 1 (max_concurrency=1)", got)
	}
	if got := second.getOpenUsage(); got != 1 {
		t.Fatalf("second client openUsage=%d, want 1 (max_concurrency=1)", got)
	}
	if got := len(conns()); got != 2 {
		t.Fatalf("opened %d connections for two reserved handouts at the limit, want 2", got)
	}
	newXmuxRelease(first).release()
	newXmuxRelease(second).release()
	manager.Close()
}

// TestR3XMUXConcurrentHandoutsStayWithinLimit runs several concurrent handouts
// at max_concurrency=1. Every handout outlives the call (it stands in for an
// attached stream), so each returned client owns exactly one slot and the pool
// has to open one connection per handout: never two streams on one connection.
func TestR3XMUXConcurrentHandoutsStayWithinLimit(t *testing.T) {
	const handouts = 8
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})

	results := make(chan *xmuxClient, handouts)
	start := make(chan struct{})
	var wait sync.WaitGroup
	for index := 0; index < handouts; index++ {
		wait.Add(1)
		go func() {
			defer wait.Done()
			<-start
			client, _ := manager.get()
			results <- client
		}()
	}
	close(start)
	wait.Wait()
	close(results)

	seen := make(map[*xmuxClient]int)
	for client := range results {
		if client == nil {
			t.Fatal("concurrent handout returned nil inside an open pool")
		}
		seen[client]++
		if got := client.getOpenUsage(); got != 1 {
			t.Fatalf("client openUsage=%d, want 1 at max_concurrency=1", got)
		}
	}
	for client, count := range seen {
		if count > 1 {
			t.Fatalf("client %p was handed to %d concurrent streams (limit=1, openUsage=%d)", client, count, client.getOpenUsage())
		}
	}
	if got := len(seen); got != handouts {
		t.Fatalf("handed out %d distinct clients for %d concurrent streams, want one per stream", got, handouts)
	}
	if got := len(conns()); got != handouts {
		t.Fatalf("opened %d connections for %d concurrent streams at the limit, want %d", got, handouts, handouts)
	}
	if stats := manager.stats(); stats.Active != handouts || stats.Idle != 0 {
		t.Fatalf("stats after concurrent handouts = %+v, want Active=%d Idle=0", stats, handouts)
	}

	for client := range seen {
		newXmuxRelease(client).release()
	}
	if got := r3PoolUsage(manager); got != 0 {
		t.Fatalf("openUsage after releasing every handout = %d, want 0", got)
	}
	manager.Close()
	for index, conn := range conns() {
		if got := conn.closes(); got != 1 {
			t.Fatalf("connection %d closed %d times, want exactly 1", index, got)
		}
	}
}

// TestR3XMUXHandoutSurvivesEvictionUntilRelease pins the second consequence of
// counting at handout: a connection that was already given to a stream is
// busy, so an eviction (rotation or reuse boundary) must defer its teardown
// until that stream releases the slot exactly once.
func TestR3XMUXHandoutSurvivesEvictionUntilRelease(t *testing.T) {
	t.Run("rotation-evicts-busy", func(t *testing.T) {
		manager, conns := poolOf(t, xmuxConfig{
			maxConcurrency: intRange{1, 1},
			cMaxReuseTimes: intRange{1, 1},
		})
		first, _ := manager.get()
		if first == nil || first.getOpenUsage() != 1 {
			t.Fatalf("first handout = %v, openUsage=%d; want live reserved client", first, first.getOpenUsage())
		}
		second, _ := manager.get()
		if second == first {
			t.Fatal("handout past c_max_reuse_times reused the retired connection")
		}
		if got := conns()[0].closes(); got != 0 {
			t.Fatalf("rotation tore down a connection that still owns a handed-out stream (closes=%d)", got)
		}
		stats := manager.stats()
		if stats.Pooled != 1 || stats.Draining != 1 {
			t.Fatalf("stats after rotation = %+v, want Pooled=1 Draining=1", stats)
		}
		newXmuxRelease(first).release()
		if got := conns()[0].closes(); got != 1 {
			t.Fatalf("evicted connection closed %d times after its stream released, want exactly 1", got)
		}
		if got := first.getOpenUsage(); got != 0 {
			t.Fatalf("evicted client openUsage=%d after release, want 0", got)
		}
		stats = manager.stats()
		if stats.Draining != 0 || stats.Pooled != 1 {
			t.Fatalf("stats after the drain completed = %+v, want Draining=0 Pooled=1", stats)
		}
		newXmuxRelease(second).release()
		manager.Close()
		if got := conns()[1].closes(); got != 1 {
			t.Fatalf("second connection closed %d times, want exactly 1", got)
		}
	})

	t.Run("retire-boundary-drains", func(t *testing.T) {
		manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
		first, _ := manager.get()
		if first == nil || first.getOpenUsage() != 1 {
			t.Fatalf("first handout = %v, openUsage=%d; want live reserved client", first, first.getOpenUsage())
		}
		manager.RetireSuspect()
		if got := conns()[0].closes(); got != 0 {
			t.Fatalf("reuse boundary closed a connection with a handed-out stream (closes=%d)", got)
		}
		if !first.draining.Load() {
			t.Fatal("reuse boundary did not detach the handed-out connection as draining")
		}
		stats := manager.stats()
		if stats.Draining != 1 || stats.Pooled != 0 {
			t.Fatalf("stats after boundary = %+v, want Pooled=0 Draining=1", stats)
		}

		next, err := manager.getContext(context.Background())
		if err != nil {
			t.Fatalf("post-boundary getContext: %v", err)
		}
		if next == first {
			t.Fatal("post-boundary handout reused the draining connection")
		}
		if got := next.getOpenUsage(); got != 1 {
			t.Fatalf("post-boundary client openUsage=%d, want 1", got)
		}
		if got := len(conns()); got != 2 {
			t.Fatalf("opened %d connections across the boundary, want 2", got)
		}
		firstRelease := newXmuxRelease(first)
		firstRelease.release()
		if got := conns()[0].closes(); got != 1 {
			t.Fatalf("drained connection closed %d times after its stream released, want exactly 1", got)
		}
		firstRelease.release()
		if got := conns()[0].closes(); got != 1 {
			t.Fatalf("repeated release changed drained close count to %d, want 1", got)
		}
		if got := first.getOpenUsage(); got != 0 {
			t.Fatalf("drained client openUsage=%d after release, want 0", got)
		}
		newXmuxRelease(next).release()
		manager.Close()
		if got := conns()[1].closes(); got != 1 {
			t.Fatalf("new-generation connection closed %d times, want exactly 1", got)
		}
		if got := manager.released.Load(); got != 2 {
			t.Fatalf("pool released %d connections, want 2", got)
		}
	})
}

// TestR3XMUXReleaseIdempotentAfterHandout pins that a reserved handout is
// returned exactly once even when the release closure (failed dial, failed
// delivery, repeated Close) runs more than once.
func TestR3XMUXReleaseIdempotentAfterHandout(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{4, 4}})
	client, _ := manager.get()
	if client == nil || client.getOpenUsage() != 1 {
		t.Fatalf("handout = %v, openUsage=%d; want live reserved client", client, client.getOpenUsage())
	}
	release := newXmuxRelease(client)
	release.release()
	if got := client.getOpenUsage(); got != 0 {
		t.Fatalf("openUsage after first release = %d, want 0", got)
	}
	release.release()
	release.release()
	if got := client.getOpenUsage(); got != 0 {
		t.Fatalf("openUsage after repeated release = %d, want 0 (not negative)", got)
	}
	if got := conns()[0].closes(); got != 0 {
		t.Fatalf("live pooled connection closed %d times, want 0", got)
	}
	manager.Close()
	if got := conns()[0].closes(); got != 1 {
		t.Fatalf("pool close after release closed the connection %d times, want 1", got)
	}
	release.release()
	if got := conns()[0].closes(); got != 1 {
		t.Fatalf("release after pool close changed close count to %d, want 1", got)
	}
	if got := manager.released.Load(); got != 1 {
		t.Fatalf("pool released %d connections, want 1", got)
	}
}

// TestR3XMUXFullLoadWaitsOutBackoffAndKeepsHealthyReuseUngated pins the load
// and backoff semantics around the counted handout: at the limit the next
// stream is an opening and waits out an armed backoff (a non-empty pool is
// behind the gate too, R2-35), while a connection with concurrency to spare is
// still reused without waiting inside a backoff window. A genuine success
// disarms the backoff and lets the full-load opening through at once.
func TestR3XMUXFullLoadWaitsOutBackoffAndKeepsHealthyReuseUngated(t *testing.T) {
	manager, conns := poolOf(t, xmuxConfig{maxConcurrency: intRange{1, 1}})
	first, _ := manager.get()
	if first == nil || first.getOpenUsage() != 1 {
		t.Fatalf("first handout = %v, openUsage=%d; want live reserved client", first, first.getOpenUsage())
	}
	manager.noteBreakerTrip()
	// The trip arms the backoff. The pool is NOT empty, but the full connection
	// cannot take another stream: the next stream would be an opening, so it
	// waits for the window instead of dialing at once.
	started := time.Now()
	second, wait := manager.get()
	if second != nil || wait <= 0 {
		t.Fatalf("full-load handout = (%v, %s), want (nil, >0) while the backoff holds the opening", second, wait)
	}
	if elapsed := time.Since(started); elapsed >= xmuxBackoffInitial {
		t.Fatalf("full-load backoff wait blocked for %s inside the window", elapsed)
	}
	if got := len(conns()); got != 1 {
		t.Fatalf("full-load get() opened %d connections inside the backoff window, want 1", got)
	}

	// A genuine success disarms the backoff: the same full-load opening is
	// allowed immediately and gets a fresh connection.
	first.noteSuccess()
	second, wait = manager.get()
	if second == nil || wait != 0 {
		t.Fatalf("full-load handout after success = (%v, %s), want a fresh client now", second, wait)
	}
	if second == first {
		t.Fatalf("full-load handout reused the client at max_concurrency: openUsage=%d limit=1", first.getOpenUsage())
	}
	if got := second.getOpenUsage(); got != 1 {
		t.Fatalf("fresh client openUsage=%d, want 1", got)
	}
	if got := len(conns()); got != 2 {
		t.Fatalf("opened %d connections, want 2", got)
	}
	newXmuxRelease(first).release()
	newXmuxRelease(second).release()
	manager.Close()

	healthy, _ := poolOf(t, xmuxConfig{maxConcurrency: intRange{4, 4}})
	held, _ := healthy.get()
	if held == nil || held.getOpenUsage() != 1 {
		t.Fatalf("healthy handout = %v, openUsage=%d; want live reserved client", held, held.getOpenUsage())
	}
	healthy.noteBreakerTrip()
	reused, wait := healthy.get()
	if reused != held || wait != 0 {
		t.Fatalf("backoff window gated a healthy reusable connection: got (%v, %s), want same client immediately", reused, wait)
	}
	if got := held.getOpenUsage(); got != 2 {
		t.Fatalf("healthy reused client openUsage=%d, want 2", got)
	}
	newXmuxRelease(held).release()
	newXmuxRelease(reused).release()
	healthy.Close()
}
