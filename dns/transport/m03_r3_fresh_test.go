package transport

import (
	"context"
	"errors"
	mDNS "github.com/miekg/dns"
	"net"
	"testing"
	"time"
)

func TestM03FreshOldWriteAfterReset(t *testing.T) {
	h := newM03Harness(t)
	m := h.mux
	unblock := make(chan struct{})
	done := make(chan struct{})
	h.mux.options.write = func(c net.Conn, q *mDNS.Msg, id uint16) error {
		raw := m03Underlying(c)
		h.writes <- m03Write{raw, q, id}
		if raw == h.conn(0) {
			<-unblock
			return net.ErrClosed
		}
		return nil
	}
	old := make(chan error, 2)
	go func() {
		defer close(done)
		m.exchangeAsync(context.Background(), m03Query("old.example."), func(_ *mDNS.Msg, e error) { old <- e }, false)
	}()
	a := h.nextWrite()
	m.Reset()
	if e := <-old; !errors.Is(e, net.ErrClosed) {
		t.Fatal(e)
	}
	fresh := h.start(context.Background(), m03Query("fresh.example."))
	b := h.nextWrite()
	if a.queryID != b.queryID || a.conn == b.conn {
		t.Fatal("expected reused ID on new connection")
	}
	close(unblock)
	<-done
	if !m.acceptSharedResponse(m.connection.state.shared, h.reply(b)) {
		t.Fatalf("old write failure removed fresh pending id=%d, old callbacks=%d, new callbacks=%d, new leases=%d", b.queryID, 1+len(old), len(fresh), m.connection.state.sharedUsers)
	}
	if r := h.wait(fresh); r.err != nil {
		t.Fatal(r.err)
	}
}

type freshWaitCtx struct {
	context.Context
	reached, proceed chan struct{}
}

func (c *freshWaitCtx) Done() <-chan struct{} {
	close(c.reached)
	<-c.proceed
	return c.Context.Done()
}
func TestM03FreshCanceledCollector(t *testing.T) {
	for i := 0; i < 64; i++ {
		h := newM03Harness(t)
		pool := h.mux.connection
		resume := make(chan struct{})
		first := make(chan *multiplexConn, 1)
		dial := func(ctx context.Context) (*multiplexConn, error) { <-resume; return h.mux.dialConn(ctx) }
		go func() { c, _, _, _ := pool.AcquireShared(context.Background(), dial); first <- c }()
		for {
			pool.access.Lock()
			started := pool.state.connecting != nil
			pool.access.Unlock()
			if started {
				break
			}
			time.Sleep(time.Millisecond)
		}
		base, cancel := context.WithCancel(context.Background())
		ctx := &freshWaitCtx{base, make(chan struct{}), make(chan struct{})}
		result := make(chan error, 1)
		go func() {
			c, _, _, e := pool.AcquireShared(ctx, dial)
			if e == nil {
				pool.Release(c, true)
			}
			result <- e
		}()
		<-ctx.reached
		close(resume)
		c := <-first
		cancel()
		close(ctx.proceed)
		err := <-result
		pool.Release(c, true)
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("iteration %d: canceled waiter obtained lease, err=%v", i, err)
		}
	}
}

func TestM03FreshSerialIdleCanceled(t *testing.T) {
	h := newM03Harness(t)
	m := h.mux
	c, _, err := m.serial.Acquire(context.Background(), m.dialSerialConn)
	if err != nil {
		t.Fatal(err)
	}
	m.serial.Release(c, true)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	got, _, err := m.serial.Acquire(ctx, m.dialSerialConn)
	if got != nil || !errors.Is(err, context.Canceled) {
		t.Fatalf("canceled serial acquire got idle=%v err=%v", got == c, err)
	}
}
