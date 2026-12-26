package transport

import (
	"context"
	"errors"
	"testing"
	"time"
)

// A 16-bit wire ID must not be allocated twice on one physical connection:
// after the counter wraps, a delayed answer with the old ID and an identical
// question would otherwise be indistinguishable from the new query's answer.
func TestM03R2SharedQueryIDsNeverReusedWithinConnection(t *testing.T) {
	h := newM03Harness(t)
	conn, _, created, err := h.mux.connection.AcquireShared(context.Background(), h.mux.dialConn)
	if err != nil || !created {
		t.Fatalf("shared connection: created=%v err=%v", created, err)
	}
	h.mux.connection.Release(conn, true)
	seen := make([]bool, 1<<16)
	h.mux.queryAccess.Lock()
	defer h.mux.queryAccess.Unlock()
	for index := 0; index < 1<<16; index++ {
		queryId, allocateErr := h.mux.nextConnectionQueryIDLocked(conn)
		if allocateErr != nil {
			t.Fatalf("allocation %d/%d failed before wrap: %v", index+1, 1<<16, allocateErr)
		}
		if seen[queryId] {
			t.Fatalf("wire ID %d was reused on the same connection after %d allocations", queryId, index)
		}
		seen[queryId] = true
	}
	if queryId, allocateErr := h.mux.nextConnectionQueryIDLocked(conn); !errors.Is(allocateErr, errSharedQueryIDExhausted) {
		t.Fatalf("exhausted ID lifetime allocated %d err=%v, want errSharedQueryIDExhausted", queryId, allocateErr)
	}
}

// When a connection's ID lifetime is exhausted, the exchange must hard-retire
// that physical connection and retry registration on a newly dialled one
// instead of wrapping and putting a new query at risk of an old answer.
func TestM03R2SharedIDExhaustionRetiresAndRetriesOnFreshConnection(t *testing.T) {
	h := newM03Harness(t)
	firstCtx, cancelFirst := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancelFirst()
	firstResult := h.start(firstCtx, m03Query("first.queryid.m03.example."))
	firstWrite := h.nextWrite()
	h.responses <- h.reply(firstWrite)
	if result := h.wait(firstResult); result.err != nil || result.response == nil {
		t.Fatalf("positive first exchange: response=%v err=%v", result.response, result.err)
	}
	if got := h.dials.Load(); got != 1 {
		t.Fatalf("first exchange dials=%d, want 1", got)
	}
	h.mux.queryAccess.Lock()
	h.mux.connection.access.Lock()
	firstConn := h.mux.connection.state.shared
	h.mux.connection.access.Unlock()
	if firstConn == nil {
		h.mux.queryAccess.Unlock()
		t.Fatal("no retained shared connection after first exchange")
	}
	for index := range firstConn.usedQueryIDs {
		firstConn.usedQueryIDs[index] = ^uint64(0)
	}
	h.mux.queryAccess.Unlock()

	secondCtx, cancelSecond := context.WithCancel(context.Background())
	defer cancelSecond()
	secondResult := h.start(secondCtx, m03Query("second.queryid.m03.example."))
	secondWrite := h.nextWrite()
	if secondWrite.conn == firstWrite.conn {
		t.Fatal("exhausted connection accepted another query after its wire ID lifetime ended")
	}
	if got := h.dials.Load(); got != 2 {
		t.Fatalf("exhaustion did not retry on exactly one fresh dial: dials=%d", got)
	}
	if got := h.conn(0).closeCalls.Load(); got != 1 {
		t.Fatalf("exhausted physical connection close calls=%d, want 1", got)
	}
	h.mux.queryAccess.Lock()
	pending := h.mux.queries[secondWrite.queryID]
	secondPendingOK := pending != nil && pending.conn != nil && pending.conn.Conn == secondWrite.conn
	queryCount := len(h.mux.queries)
	h.mux.queryAccess.Unlock()
	if !secondPendingOK || queryCount != 1 {
		t.Fatalf("second query was not registered on the fresh connection: pendingOK=%v queries=%d", secondPendingOK, queryCount)
	}
	cancelSecond()
	select {
	case result := <-secondResult:
		if !errors.Is(result.err, context.Canceled) {
			t.Fatalf("cancelled second query err=%v, want context.Canceled", result.err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("cancelled second query did not finish")
	}
	h.mux.queryAccess.Lock()
	queryCount = len(h.mux.queries)
	h.mux.queryAccess.Unlock()
	if queryCount != 0 {
		t.Fatalf("cancelled second query left %d entries in query table", queryCount)
	}
}
