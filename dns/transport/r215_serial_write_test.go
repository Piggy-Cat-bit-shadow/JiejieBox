package transport

import (
	"context"
	"fmt"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	mDNS "github.com/miekg/dns"
)

// r215WriteState is a deterministic fake for the active serial path. The write
// callback holds its first caller until a second caller enters (or the bounded
// hold expires), so an unserialized path would be observed as maxActive == 2.
type r215WriteState struct {
	mu    sync.Mutex
	conns []*r215SerialConn
	dials int32
}

type r215SerialConn struct {
	net.Conn
	active   int32
	max      int32
	second   chan struct{}
	secondOn sync.Once
	message  *mDNS.Msg
	queryId  uint16
}

func (c *r215SerialConn) Close() error { return nil }

func newR215WriteState() *r215WriteState {
	return &r215WriteState{}
}

func (s *r215WriteState) dial(context.Context) (net.Conn, error) {
	conn := &r215SerialConn{second: make(chan struct{})}
	s.mu.Lock()
	s.conns = append(s.conns, conn)
	s.mu.Unlock()
	atomic.AddInt32(&s.dials, 1)
	return conn, nil
}

func (s *r215WriteState) write(conn net.Conn, message *mDNS.Msg, queryId uint16) error {
	mc, ok := conn.(*multiplexConn)
	if !ok {
		return fmt.Errorf("unexpected multiplexer connection type %T", conn)
	}
	c, ok := mc.Conn.(*r215SerialConn)
	if !ok {
		return fmt.Errorf("unexpected connection type %T", conn)
	}
	active := atomic.AddInt32(&c.active, 1)
	for {
		max := atomic.LoadInt32(&c.max)
		if active <= max || atomic.CompareAndSwapInt32(&c.max, max, active) {
			break
		}
	}
	if active == 1 {
		timer := time.NewTimer(200 * time.Millisecond)
		select {
		case <-c.second:
		case <-timer.C:
		}
		timer.Stop()
	} else {
		c.secondOn.Do(func() { close(c.second) })
	}
	c.message = message.Copy()
	c.queryId = queryId
	atomic.AddInt32(&c.active, -1)
	return nil
}

func (s *r215WriteState) readNext(conn net.Conn) (*mDNS.Msg, error) {
	c := conn.(*multiplexConn).Conn.(*r215SerialConn)
	response := new(mDNS.Msg)
	response.SetReply(c.message)
	response.Id = c.queryId
	response.RecursionAvailable = true
	return response, nil
}

func (s *r215WriteState) newMultiplexer() *queryMultiplexer {
	return newQueryMultiplexer(queryMultiplexerOptions{
		dial:     s.dial,
		write:    s.write,
		readNext: s.readNext,
	})
}

func r215Question(name string) *mDNS.Msg {
	message := new(mDNS.Msg)
	message.SetQuestion(name, mDNS.TypeA)
	return message
}

// TestR215SerialDispatchSerializesWrites covers the client half on the active
// dispatch path: two callers reach ExchangeAsync concurrently, but the serial
// multiplexer's write callback is never entered concurrently.
func TestR215SerialDispatchSerializesWrites(t *testing.T) {
	state := newR215WriteState()
	mux := state.newMultiplexer()
	defer mux.Close()

	var wait sync.WaitGroup
	errs := make(chan error, 2)
	for index := range 2 {
		message := r215Question(fmt.Sprintf("q%d.example.", index))
		wait.Add(1)
		go func() {
			defer wait.Done()
			_, err := mux.Exchange(context.Background(), message)
			errs <- err
		}()
	}
	finished := make(chan struct{})
	go func() {
		wait.Wait()
		close(finished)
	}()
	select {
	case <-finished:
	case <-time.After(5 * time.Second):
		t.Fatal("concurrent serial exchanges did not finish")
	}
	close(errs)
	for err := range errs {
		if err != nil {
			t.Fatalf("serial exchange: %v", err)
		}
	}
	state.mu.Lock()
	conns := append([]*r215SerialConn(nil), state.conns...)
	state.mu.Unlock()
	if len(conns) == 0 {
		t.Fatal("no connection was dialled")
	}
	for index, conn := range conns {
		if max := atomic.LoadInt32(&conn.max); max != 1 {
			t.Fatalf("connection %d wrote concurrently: max active writes = %d", index, max)
		}
	}
}

// TestR215SerialCallbackReentryNoDeadlock makes the callback re-enter Exchange
// synchronously. The successful path must have released its connection and
// all multiplexer locks before invoking the caller.
func TestR215SerialCallbackReentryNoDeadlock(t *testing.T) {
	state := newR215WriteState()
	mux := state.newMultiplexer()
	defer mux.Close()

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	done := make(chan error, 1)
	mux.ExchangeAsync(ctx, r215Question("first.example."), func(_ *mDNS.Msg, err error) {
		if err != nil {
			done <- err
			return
		}
		_, err = mux.Exchange(ctx, r215Question("second.example."))
		done <- err
	})
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("reentrant exchange: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("callback re-entry deadlocked")
	}
	state.mu.Lock()
	conns := append([]*r215SerialConn(nil), state.conns...)
	state.mu.Unlock()
	for index, conn := range conns {
		if max := atomic.LoadInt32(&conn.max); max != 1 {
			t.Fatalf("connection %d wrote concurrently on re-entry: max active writes = %d", index, max)
		}
	}
}
