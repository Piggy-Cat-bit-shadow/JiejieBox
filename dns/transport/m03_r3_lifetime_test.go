package transport

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
)

func TestM03R3OldCompletionAfterIDReuse(t *testing.T) {
	for _, mode := range []string{"context", "connection"} {
		t.Run(mode, func(t *testing.T) {
			h := newM03Harness(t)
			m := h.mux
			q := m03Query("same.example.")
			old, oldCtx, _, err := m.connection.AcquireShared(context.Background(), m.dialConn)
			if err != nil {
				t.Fatal(err)
			}
			cancelCtx, cancel := context.WithCancel(context.Background())
			defer cancel()
			id, err := m.register(cancelCtx, oldCtx, old, q, func(*mDNS.Msg, error) {}, false)
			if err != nil {
				t.Fatal(err)
			}
			r := new(mDNS.Msg)
			r.SetReply(q)
			r.Id = id
			if !m.acceptSharedResponse(old, r) {
				t.Fatal("old response rejected")
			}
			cancel()
			m.connection.Reset()
			fresh, freshCtx, _, err := m.connection.AcquireShared(context.Background(), m.dialConn)
			if err != nil {
				t.Fatal(err)
			}
			delivered := make(chan error, 1)
			nextID, err := m.register(context.Background(), freshCtx, fresh, q, func(_ *mDNS.Msg, err error) { delivered <- err }, false)
			if err != nil || nextID != id {
				t.Fatalf("no cross-connection reuse old=%d new=%d err=%v", id, nextID, err)
			}
			// Model the last scheduling step of an old callback already started before stopContext/stopConn.
			if mode == "context" {
				m.completeContextDone(id, cancelCtx)
			} else {
				m.completeConnDone(id, oldCtx)
			}
			select {
			case e := <-delivered:
				t.Fatalf("old %s callback completed new query id=%d with %v", mode, id, e)
			default:
			}
			if !m.acceptSharedResponse(fresh, r) {
				t.Fatal("new query no longer pending")
			}
		})
	}
}

func TestM03R3SharedProgressRejectsUnboundResponses(t *testing.T) {
	for _, mode := range []string{"no-question", "not-reply", "after-reset"} {
		t.Run(mode, func(t *testing.T) {
			h := newM03Harness(t)
			m := h.mux
			q := m03Query("same.example.")
			conn, _, _, err := m.connection.AcquireShared(context.Background(), m.dialConn)
			if err != nil {
				t.Fatal(err)
			}
			const id = 17
			m.queries[id] = &pendingQuery{conn: conn, message: q, callback: func(*mDNS.Msg, error) {}, stopContext: func() bool { return true }, stopConn: func() bool { return true }}
			m.connection.retireSharedWhenIdleAt(conn, context.DeadlineExceeded, 0)
			r := new(mDNS.Msg)
			r.SetReply(q)
			r.Id = id
			switch mode {
			case "no-question":
				r.Question = nil
			case "not-reply":
				r.Response = false
			case "after-reset":
				m.connection.Reset()
			}
			if m.acceptSharedResponse(conn, r) {
				t.Fatalf("%s accepted as progress, epoch=%d", mode, conn.readEpoch.Load())
			}
		})
	}
}

func TestM03R3SerialCancelCloseCount(t *testing.T) {
	h := newM03Harness(t)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	result := make(chan error, 1)
	h.mux.ExchangeAsync(ctx, m03Query("serial.example."), func(_ *mDNS.Msg, err error) { result <- err })
	_ = h.nextWrite()
	cancel()
	select {
	case err := <-result:
		if !errors.Is(err, context.Canceled) {
			t.Fatal(err)
		}
	case <-time.After(time.Second):
		t.Fatal("cancel did not finish")
	}
	if n := h.conn(0).closeCalls.Load(); n != 1 {
		t.Fatalf("serial cancel raw Close count=%d", n)
	}
}

func TestM03R3SerialIDExhaustionRealEntry(t *testing.T) {
	h := newM03Harness(t)
	m := h.mux
	ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
	defer cancel()
	conn, _, err := m.serial.Acquire(ctx, m.dialSerialConn)
	if err != nil {
		t.Fatal(err)
	}
	for i := range conn.usedQueryIDs {
		conn.usedQueryIDs[i] = ^uint64(0)
	}
	m.serial.Release(conn, true)
	result := make(chan error, 1)
	m.ExchangeAsync(ctx, m03Query("serial.example."), func(_ *mDNS.Msg, err error) { result <- err })
	w := h.nextWrite()
	if w.conn == conn.Conn || h.dials.Load() != 2 || h.conn(0).closeCalls.Load() != 1 {
		t.Fatal("old serial connection was not rotated once")
	}
	h.responses <- h.reply(w)
	select {
	case err := <-result:
		if err != nil {
			t.Fatal(err)
		}
	case <-ctx.Done():
		t.Fatal(ctx.Err())
	}
}

func TestM03R3SharedLeaseAtCancellation(t *testing.T) {
	h := newM03Harness(t)
	m := h.mux
	conn, _, _, err := m.connection.AcquireShared(context.Background(), m.dialConn)
	if err != nil {
		t.Fatal(err)
	}
	m.connection.Release(conn, true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	c, _, _, err := m.connection.AcquireShared(ctx, m.dialConn)
	if err == nil {
		m.connection.Release(c, true)
		t.Fatal("canceled context obtained a lease")
	}
	if !errors.Is(err, context.Canceled) {
		t.Fatal(err)
	}
}

var _ net.Conn = (*m03Conn)(nil)
