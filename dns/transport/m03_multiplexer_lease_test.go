package transport

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"

	mDNS "github.com/miekg/dns"
)

// M-03 lease tests for the shared-socket multiplexer code. The serial production dispatch is
// exercised by the ordinary multiplexer tests; these drive exchangeAsync directly because the
// shared path remains in this fork and must not kill a sibling when one query times out.

type m03Conn struct {
	closed     chan struct{}
	closeOnce  sync.Once
	closeCalls atomic.Int32
}

func newM03Conn() *m03Conn { return &m03Conn{closed: make(chan struct{})} }

func (c *m03Conn) Read([]byte) (int, error) {
	<-c.closed
	return 0, net.ErrClosed
}
func (c *m03Conn) Write(p []byte) (int, error) { return len(p), nil }
func (c *m03Conn) Close() error {
	c.closeCalls.Add(1)
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}
func (c *m03Conn) LocalAddr() net.Addr              { return nil }
func (c *m03Conn) RemoteAddr() net.Addr             { return nil }
func (c *m03Conn) SetDeadline(time.Time) error      { return nil }
func (c *m03Conn) SetReadDeadline(time.Time) error  { return nil }
func (c *m03Conn) SetWriteDeadline(time.Time) error { return nil }

type m03Write struct {
	conn    *m03Conn
	message *mDNS.Msg
	queryID uint16
}

type m03Result struct {
	response *mDNS.Msg
	err      error
}

type m03Harness struct {
	t         *testing.T
	mux       *queryMultiplexer
	writes    chan m03Write
	responses chan *mDNS.Msg
	dials     atomic.Int32
	mu        sync.Mutex
	conns     []*m03Conn
	dialPath  []adapter.DialPathStep
}

func m03Underlying(conn net.Conn) *m03Conn {
	if wrapped, ok := conn.(*multiplexConn); ok {
		conn = wrapped.Conn
	}
	return conn.(*m03Conn)
}

func newM03Harness(t *testing.T) *m03Harness {
	t.Helper()
	h := &m03Harness{t: t, writes: make(chan m03Write, 16), responses: make(chan *mDNS.Msg, 16)}
	h.mux = newQueryMultiplexer(queryMultiplexerOptions{
		dial: func(context.Context) (net.Conn, error) {
			c := newM03Conn()
			h.dials.Add(1)
			h.mu.Lock()
			h.conns = append(h.conns, c)
			h.mu.Unlock()
			return c, nil
		},
		write: func(conn net.Conn, message *mDNS.Msg, queryId uint16) error {
			h.writes <- m03Write{conn: m03Underlying(conn), message: message, queryID: queryId}
			return nil
		},
		readNext: func(conn net.Conn) (*mDNS.Msg, error) {
			c := m03Underlying(conn)
			select {
			case response := <-h.responses:
				return response, nil
			case <-c.closed:
				return nil, net.ErrClosed
			}
		},
	})
	t.Cleanup(func() { _ = h.mux.Close() })
	return h
}

func (h *m03Harness) conn(index int) *m03Conn {
	h.mu.Lock()
	defer h.mu.Unlock()
	if index < len(h.conns) {
		return h.conns[index]
	}
	return nil
}

func (h *m03Harness) nextWrite() m03Write {
	h.t.Helper()
	select {
	case w := <-h.writes:
		return w
	case <-time.After(2 * time.Second):
		h.t.Fatal("timed out waiting for query write")
		return m03Write{}
	}
}

func (h *m03Harness) start(ctx context.Context, message *mDNS.Msg) <-chan m03Result {
	result := make(chan m03Result, 1)
	h.mux.exchangeAsync(ctx, message, func(response *mDNS.Msg, err error) {
		result <- m03Result{response: response, err: err}
	}, false)
	return result
}

func (h *m03Harness) wait(result <-chan m03Result) m03Result {
	h.t.Helper()
	select {
	case r := <-result:
		return r
	case <-time.After(3 * time.Second):
		h.t.Fatal("timed out waiting for query result")
		return m03Result{}
	}
}

func m03Query(name string) *mDNS.Msg {
	msg := new(mDNS.Msg)
	msg.SetQuestion(name, mDNS.TypeA)
	return msg
}

func (h *m03Harness) reply(w m03Write) *mDNS.Msg {
	response := new(mDNS.Msg)
	response.SetReply(w.message)
	response.Id = w.queryID
	return response
}

func (h *m03Harness) sharedState() (hasShared bool, users int, waiters int, tracked int) {
	h.mux.connection.access.Lock()
	defer h.mux.connection.access.Unlock()
	state := h.mux.connection.state
	return state.hasShared, state.sharedUsers, state.sharedWaiters, len(state.all)
}

func (h *m03Harness) pendingQueries() int {
	h.mux.queryAccess.Lock()
	defer h.mux.queryAccess.Unlock()
	return len(h.mux.queries)
}

// TestM03ShortTimeoutKeepsSlowSiblingAlive is the original shared-socket counterexample:
// while both queries are outstanding, the short-deadline query expires first. Its timeout must
// release only that query's lease; the slow sibling and its socket must survive.
func TestM03ShortTimeoutKeepsSlowSiblingAlive(t *testing.T) {
	h := newM03Harness(t)
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancelShort()
	longCtx, cancelLong := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelLong()
	shortResult := h.start(shortCtx, m03Query("short.m03.example."))
	longResult := h.start(longCtx, m03Query("long.m03.example."))
	firstWrite, secondWrite := h.nextWrite(), h.nextWrite()
	var shortWrite, longWrite m03Write
	for _, w := range []m03Write{firstWrite, secondWrite} {
		switch w.message.Question[0].Name {
		case "short.m03.example.":
			shortWrite = w
		case "long.m03.example.":
			longWrite = w
		}
	}
	if shortWrite.conn == nil || longWrite.conn == nil || shortWrite.conn != longWrite.conn {
		t.Fatal("the two concurrent queries did not share one socket")
	}

	shortRes := h.wait(shortResult)
	if !errors.Is(shortRes.err, context.DeadlineExceeded) {
		t.Fatalf("short query: got err=%v, want DeadlineExceeded", shortRes.err)
	}
	select {
	case r := <-longResult:
		t.Fatalf("slow sibling was poisoned by the other query's timeout: response=%v err=%v", r.response, r.err)
	case <-time.After(120 * time.Millisecond):
	}
	if got := shortWrite.conn.closeCalls.Load(); got != 0 {
		t.Fatalf("socket closed after a single timed-out query: Close calls=%d", got)
	}

	h.responses <- h.reply(longWrite)
	longRes := h.wait(longResult)
	if longRes.err != nil {
		t.Fatalf("slow sibling failed after peer timeout: %v", longRes.err)
	}
	if longRes.response == nil || longRes.response.Question[0].Name != "long.m03.example." {
		t.Fatalf("slow sibling got wrong response: %+v", longRes.response)
	}
	if got := longWrite.conn.closeCalls.Load(); got != 0 {
		t.Fatalf("healthy recovered socket was closed after sibling success: Close calls=%d", got)
	}
	hasShared, users, waiters, tracked := h.sharedState()
	if !hasShared || users != 0 || waiters != 0 || tracked != 1 {
		t.Fatalf("pool after sibling success: hasShared=%v users=%d waiters=%d tracked=%d", hasShared, users, waiters, tracked)
	}
	if n := h.pendingQueries(); n != 0 {
		t.Fatalf("pending query table has %d entries", n)
	}
}

// TestM03LastHolderTimeoutRetiresOnlyAfterLastRelease covers both sides of the lease:
// a timed-out query with a live sibling must not retire the socket; the last holder's deadline
// retires it once, clears the pool/query tables, and the next query gets a fresh socket.
func TestM03LastHolderTimeoutRetiresOnlyAfterLastRelease(t *testing.T) {
	h := newM03Harness(t)
	firstCtx, cancelFirst := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancelFirst()
	secondCtx, cancelSecond := context.WithTimeout(context.Background(), 350*time.Millisecond)
	defer cancelSecond()
	firstResult := h.start(firstCtx, m03Query("first.m03.example."))
	secondResult := h.start(secondCtx, m03Query("second.m03.example."))
	h.nextWrite()
	h.nextWrite()
	firstRes := h.wait(firstResult)
	if !errors.Is(firstRes.err, context.DeadlineExceeded) {
		t.Fatalf("first query: err=%v", firstRes.err)
	}
	conn := h.conn(0)
	if conn == nil {
		t.Fatal("no first socket")
	}
	if got := conn.closeCalls.Load(); got != 0 {
		t.Fatalf("first timeout retired the socket while a sibling was still a holder: Close calls=%d", got)
	}
	hasShared, users, _, _ := h.sharedState()
	if !hasShared || users != 1 {
		t.Fatalf("after first timeout: hasShared=%v users=%d, want true/1", hasShared, users)
	}
	secondRes := h.wait(secondResult)
	if !errors.Is(secondRes.err, context.DeadlineExceeded) {
		t.Fatalf("second query: err=%v", secondRes.err)
	}
	if got := conn.closeCalls.Load(); got != 1 {
		t.Fatalf("last holder timeout: Close calls=%d, want 1", got)
	}
	hasShared, users, waiters, tracked := h.sharedState()
	if hasShared || users != 0 || waiters != 0 || tracked != 0 {
		t.Fatalf("retired pool not empty: hasShared=%v users=%d waiters=%d tracked=%d", hasShared, users, waiters, tracked)
	}
	if n := h.pendingQueries(); n != 0 {
		t.Fatalf("pending query table has %d entries after retire", n)
	}

	thirdCtx, cancelThird := context.WithTimeout(context.Background(), time.Second)
	defer cancelThird()
	thirdResult := h.start(thirdCtx, m03Query("third.m03.example."))
	thirdWrite := h.nextWrite()
	if thirdWrite.conn == conn {
		t.Fatal("stalled/retired socket was reused after last holder released")
	}
	h.responses <- h.reply(thirdWrite)
	thirdRes := h.wait(thirdResult)
	if thirdRes.err != nil {
		t.Fatalf("fresh query after retire failed: %v", thirdRes.err)
	}
	if got := h.dials.Load(); got != 2 {
		t.Fatalf("dial calls=%d, want 2", got)
	}
}

// TestM03LateReplyDoesNotStrandRetiringSocket: after one query's deadline, a late reply for it
// proves the socket is making progress again. The next query must not accept the late reply as
// its own answer, the socket must stay reusable, and its retiring flag must not leak into later
// releases.
func TestM03LateReplyDoesNotStrandRetiringSocket(t *testing.T) {
	h := newM03Harness(t)
	shortCtx, cancelShort := context.WithTimeout(context.Background(), 120*time.Millisecond)
	defer cancelShort()
	longCtx, cancelLong := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelLong()
	shortResult := h.start(shortCtx, m03Query("late.m03.example."))
	longResult := h.start(longCtx, m03Query("survivor.m03.example."))
	firstWrite, secondWrite := h.nextWrite(), h.nextWrite()
	var shortWrite, longWrite m03Write
	for _, w := range []m03Write{firstWrite, secondWrite} {
		if w.message.Question[0].Name == "late.m03.example." {
			shortWrite = w
		} else {
			longWrite = w
		}
	}
	if res := h.wait(shortResult); !errors.Is(res.err, context.DeadlineExceeded) {
		t.Fatalf("short query err=%v", res.err)
	}
	conn := longWrite.conn
	if got := conn.closeCalls.Load(); got != 0 {
		t.Fatalf("socket closed immediately after first timeout: %d", got)
	}
	// The late reply to the already-cancelled query must be dropped, not handed to survivor.
	h.responses <- h.reply(shortWrite)
	h.responses <- h.reply(longWrite)
	longRes := h.wait(longResult)
	if longRes.err != nil {
		t.Fatalf("survivor failed: %v", longRes.err)
	}
	if longRes.response == nil || longRes.response.Question[0].Name != "survivor.m03.example." {
		t.Fatalf("survivor received wrong response: %+v", longRes.response)
	}
	if got := conn.closeCalls.Load(); got != 0 {
		t.Fatalf("socket closed despite late-read progress: Close calls=%d", got)
	}

	nextCtx, cancelNext := context.WithTimeout(context.Background(), time.Second)
	defer cancelNext()
	nextResult := h.start(nextCtx, m03Query("next.m03.example."))
	nextWrite := h.nextWrite()
	if nextWrite.conn != conn {
		t.Fatal("healthy recovered socket was not reused for the next query")
	}
	h.responses <- h.reply(nextWrite)
	nextRes := h.wait(nextResult)
	if nextRes.err != nil || nextRes.response == nil || nextRes.response.Question[0].Name != "next.m03.example." {
		t.Fatalf("next query on recovered socket: response=%v err=%v", nextRes.response, nextRes.err)
	}
	if got := h.dials.Load(); got != 1 {
		t.Fatalf("recovered socket caused extra dial: dials=%d", got)
	}
}

// TestM03CancelKeepsSiblingAndSocket is the positive control for non-timeout cancellation:
// cancel one query context, then the other must still get its reply on the same socket.
func TestM03CancelKeepsSiblingAndSocket(t *testing.T) {
	h := newM03Harness(t)
	cancelCtx, cancel := context.WithCancel(context.Background())
	keepCtx, cancelKeep := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancelKeep()
	cancelResult := h.start(cancelCtx, m03Query("cancel.m03.example."))
	keepResult := h.start(keepCtx, m03Query("keep.m03.example."))
	_, keepWrite := h.nextWrite(), h.nextWrite()
	cancel()
	res := h.wait(cancelResult)
	if !errors.Is(res.err, context.Canceled) {
		t.Fatalf("cancelled query err=%v", res.err)
	}
	conn := h.conn(0)
	if got := conn.closeCalls.Load(); got != 0 {
		t.Fatalf("cancelling one query closed the shared socket: %d", got)
	}
	h.responses <- h.reply(keepWrite)
	keepRes := h.wait(keepResult)
	if keepRes.err != nil {
		t.Fatalf("sibling failed after cancel: %v", keepRes.err)
	}
	if got := conn.closeCalls.Load(); got != 0 {
		t.Fatalf("socket closed after sibling success: %d", got)
	}
}

type m03PoolConn struct{ id int }

// TestM03SharedKeepIdleFalseDefersRetirementToLastLease covers the fork idle-retention policy
// on ConnPoolSingle (used by the QUIC DNS transport): releasing the first of two shared users
// with keep-idle disabled must not close the socket out from under the remaining holder.
func TestM03SharedKeepIdleFalseDefersRetirementToLastLease(t *testing.T) {
	var closes atomic.Int32
	pool := NewConnPool(ConnPoolOptions[*m03PoolConn]{
		Mode:    ConnPoolSingle,
		IsAlive: func(conn *m03PoolConn) bool { return conn != nil },
		Close: func(conn *m03PoolConn, _ error) {
			if conn != nil {
				closes.Add(1)
			}
		},
	})
	t.Cleanup(func() { _ = pool.Close() })
	first, _, _, err := pool.AcquireShared(context.Background(), func(context.Context) (*m03PoolConn, error) {
		return &m03PoolConn{id: 1}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	second, _, created, err := pool.AcquireShared(context.Background(), func(context.Context) (*m03PoolConn, error) {
		t.Fatal("second AcquireShared dialled a new conn instead of sharing")
		return nil, errors.New("unreachable")
	})
	if err != nil || created || second != first {
		t.Fatalf("second AcquireShared: created=%v err=%v", created, err)
	}
	pool.SetKeepIdle(false)
	if got := closes.Load(); got != 0 {
		t.Fatalf("SetKeepIdle(false) closed a socket with two active users: %d", got)
	}
	pool.Release(first, true)
	if got := closes.Load(); got != 0 {
		t.Fatalf("first release closed the socket while the sibling lease was still active: %d", got)
	}
	pool.access.Lock()
	users := pool.state.sharedUsers
	pool.access.Unlock()
	if users != 1 {
		t.Fatalf("sharedUsers=%d after first release, want 1", users)
	}
	pool.Release(first, true)
	if got := closes.Load(); got != 1 {
		t.Fatalf("last release with keep-idle disabled: closes=%d, want 1", got)
	}
	pool.access.Lock()
	hasShared := pool.state.hasShared
	tracked := len(pool.state.all)
	users = pool.state.sharedUsers
	pool.access.Unlock()
	if hasShared || tracked != 0 || users != 0 {
		t.Fatalf("pool after last release: hasShared=%v tracked=%d users=%d", hasShared, tracked, users)
	}
}
