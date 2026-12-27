package transport

import (
	"context"
	"errors"
	"net"
	"strings"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	E "github.com/sagernet/sing/common/exceptions"

	mDNS "github.com/miekg/dns"
)

type queryMultiplexerOptions struct {
	dial           func(ctx context.Context) (net.Conn, error)
	write          func(conn net.Conn, message *mDNS.Msg, queryId uint16) error
	readNext       func(conn net.Conn) (*mDNS.Msg, error)
	retryReadError bool
}

type queryMultiplexer struct {
	options    queryMultiplexerOptions
	connection *ConnPool[*multiplexConn]
	// serial is the reuse pool for servers that do NOT support concurrent outstanding
	// queries. See dispatch: "unsupported" means "no pipelining", not "no reuse", and
	// dialing per query was paying a TCP handshake for a server that is happy to answer
	// sequentially on one connection.
	//
	// ConnPoolOrdered gives exactly the required shape: one holder at a time, an idle
	// list, and stale-connection eviction through IsAlive.
	serial *ConnPool[*multiplexConn]

	queryAccess sync.Mutex
	queries     map[uint16]*pendingQuery

	// keepIdle is a POOL state, not a one-off action: the serial pool owns the retention
	// decision so a later query cannot release its connection back into a pool the caller
	// asked to drain.
	keepIdle atomic.Bool
}

type multiplexConn struct {
	net.Conn
	writeAccess sync.Mutex
	readEpoch   atomic.Uint64
	// Shared-path transaction IDs are never reused on the same physical
	// connection. A late response for an already-removed query is
	// indistinguishable on the wire from a fresh response if its 16-bit ID and
	// question are reused, so the only safe reuse point is a new connection.
	// Registration allocates under queryAccess; the bitmap covers all 65536
	// IDs and exhaustion rotates the connection.
	nextQueryID  uint16
	usedQueryIDs [sharedQueryIDWords]uint64
	closeOnce    sync.Once
	closeErr     error
	// dialPath is the outbound chain this connection was established on, captured at the dial.
	//
	// A connection outlives the exchange that dialled it, and may be reused by queries from
	// unrelated flows. "Which outbound carried this query" is then a property of the CONNECTION,
	// not of the query, and reading the group's current selection per query would attribute a
	// reused socket to a member it was never opened through. It is published back into a reusing
	// exchange's record so the event can say which path actually carried it.
	dialPath []adapter.DialPathStep
}

const sharedQueryIDWords = 1 << 10 // 65536 IDs / 64 bits

var errSharedQueryIDExhausted = errors.New("shared DNS query id space exhausted")

// Close makes the multiplexConn own the raw socket's single physical close.
// Context-cancel callbacks, pool removal and a late cleanup may all reach the
// same *multiplexConn; only the first may call the wrapped net.Conn.Close.
func (c *multiplexConn) Close() error {
	c.closeOnce.Do(func() {
		c.closeErr = c.Conn.Close()
	})
	return c.closeErr
}

type queryMultiplexerReadError struct {
	cause error
}

func (e *queryMultiplexerReadError) Error() string {
	return e.cause.Error()
}

func (e *queryMultiplexerReadError) Unwrap() error {
	return e.cause
}

type pendingQuery struct {
	conn        *multiplexConn
	message     *mDNS.Msg
	readEpoch   uint64
	contextCtx  context.Context
	connCtx     context.Context
	callback    func(response *mDNS.Msg, err error)
	stopContext func() bool
	stopConn    func() bool
	retryCtx    context.Context
}

func newQueryMultiplexer(options queryMultiplexerOptions) *queryMultiplexer {
	multiplexer := &queryMultiplexer{
		options: options,
		queries: make(map[uint16]*pendingQuery),
		connection: NewConnPool(ConnPoolOptions[*multiplexConn]{
			Mode: ConnPoolSingle,
			IsAlive: func(conn *multiplexConn) bool {
				return conn != nil
			},
			Close: func(conn *multiplexConn, cause error) {
				conn.Close()
			},
		}),
	}
	multiplexer.serial = NewConnPool(ConnPoolOptions[*multiplexConn]{
		Mode: ConnPoolOrdered,
		// One in-progress establishment, per transport.
		//
		// ConnPoolOrdered already holds at most ONE CONNECTION out at a time, which is what makes
		// the one-outstanding-query invariant structural - but that guarantee starts once a
		// connection exists. Before one does, every concurrent caller takes the same branch: no
		// idle connection, so dial. A network transition invalidates the socket underneath twenty
		// waiting queries and twenty of them dial, run a TCP handshake and a TLS handshake, and
		// nineteen of the results are closed unused.
		//
		// The slot is held for the DIAL, not for the query, so this bounds establishment without
		// serialising the queries themselves: the first caller installs the connection and the ones
		// waiting behind it find it idle and reuse it, which is the behaviour this pool was written
		// for. The cap is per transport - each transport builds its own multiplexer - so independent
		// servers, and the other DNS transports, are unaffected.
		MaxInflight: 1,
		IsAlive: func(conn *multiplexConn) bool {
			// Only a nil connection is rejected here.
			//
			// This deliberately does NOT consult readEpoch. That counter is incremented by
			// recvLoop, which only the shared/connection-oriented path runs; the serial path
			// reads inline and never starts one, so readEpoch stays zero for the entire life
			// of a serial connection and a readEpoch check would report every connection as
			// healthy forever. An earlier comment claimed it detected a dead serial socket,
			// which it cannot - it was measuring something the serial path never updates.
			//
			// Detecting a stale serial connection is done where it can actually be observed:
			// the next read or write fails, the connection is invalidated, and the query is
			// retried once on a genuinely fresh socket. That needs no syscall, no polling and
			// no background goroutine, so it costs nothing on a healthy connection and does
			// not burn power probing.
			return conn != nil
		},
		Close: func(conn *multiplexConn, cause error) {
			if conn != nil {
				conn.Close()
			}
		},
	})
	multiplexer.keepIdle.Store(true)
	return multiplexer
}

func (m *queryMultiplexer) SetKeepIdleConnections(keep bool) {
	m.keepIdle.Store(keep)
	// The serial pool owns its own retention decision, so the flag is pushed down rather than
	// being re-checked at each Release site. Without this, disabling keep-idle dropped the
	// connections that were idle AT THAT MOMENT while the next query released its connection
	// straight back into the pool.
	m.serial.SetKeepIdle(keep)
	m.closeIdleConnection()
}

func (m *queryMultiplexer) CloseIdleConnections() {
	m.connection.CloseIdle()
	// The serial pool holds its own idle connection. Leaving it out here would keep a TCP
	// socket open to the resolver after the caller asked for idle connections to be
	// dropped - which is the whole point of this call on a mobile device.
	m.serial.CloseIdle()
}

func (m *queryMultiplexer) closeIdleConnection() {
	if !m.keepIdle.Load() {
		m.connection.CloseIdle()
		// Same reasoning as CloseIdleConnections: with keep-idle disabled, no pooled
		// connection may outlive the query that created it.
		m.serial.CloseIdle()
	}
}

func (m *queryMultiplexer) Close() error {
	// Both pools must be closed. Missing the serial pool would leave a connection open
	// and, worse, let a query after Close still succeed by dialing through it - Close is
	// supposed to make this transport unusable.
	err := m.connection.Close()
	if serialErr := m.serial.Close(); err == nil {
		err = serialErr
	}
	return err
}

func (m *queryMultiplexer) Reset() {
	m.connection.Reset()
	// A Reset drops cached connections so the next query re-dials - used when the network
	// has changed. The serial pool must follow, or a query after Reset would keep using a
	// connection established on the old path.
	m.serial.Reset()
}

func (m *queryMultiplexer) Exchange(ctx context.Context, message *mDNS.Msg) (*mDNS.Msg, error) {
	done := make(chan struct{})
	var (
		response *mDNS.Msg
		err      error
	)
	m.ExchangeAsync(ctx, message, func(callbackResponse *mDNS.Msg, callbackErr error) {
		response = callbackResponse
		err = callbackErr
		close(done)
	})
	<-done
	return response, err
}

func (m *queryMultiplexer) ExchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	m.dispatch(ctx, message, callback, true)
}

func (m *queryMultiplexer) dispatch(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error), retryReadError bool) {
	// # Why there is no pipelining capability probe
	//
	// Deciding whether a resolver tolerates several outstanding queries requires sending several
	// queries. The probe did that with its OWN raw connection and the caller's QNAME, so the
	// resolver received A and AAAA questions the DNS Router had never authorised: query_type
	// routing was bypassed, a strict single-family strategy still emitted the forbidden family,
	// and the traffic used context.WithoutCancel so cancelling the real query did not stop it.
	//
	// There is no way to learn this without generating traffic the user did not ask for, so the
	// probe is gone and the serial path is unconditional: one connection at a time, held across
	// sequential queries by the serial pool. Only intra-connection pipelining is given up.
	_ = retryReadError
	// The asynchronous entry point must not run CONNECTION SETUP on the caller's goroutine.
	//
	// exchangeSingle acquires a connection from the serial pool, and acquiring may dial: that
	// is a TCP/TLS setup with a network round trip in it. Dispatch is reached from the DNS
	// hijack path of the packet tunnel, so doing it inline made the first query to a cold
	// server block packet processing for the whole dial - the upstream defect fixed by
	// 04b42a81231 ("Fix DNS connection setup blocking TUN packet processing"). This fork has
	// no async transport path to fix instead (the capability probe was removed, see below), so
	// the fix belongs at the one funnel every caller goes through.
	//
	// The connection pool is concurrency-safe and holds at most one connection out at a time,
	// so moving this off the caller's goroutine cannot put two queries on one socket.
	go m.exchangeSingle(ctx, message, callback)
}

// exchangeSingle answers one query on a connection that is NOT used concurrently.
//
// # What changed, and why it matters
//
// "The server cannot pipeline" was being treated as "the connection cannot be reused",
// so every query paid a full TCP handshake and teardown. Plenty of resolvers refuse
// concurrent outstanding queries but are perfectly happy to answer sequentially on a
// kept-alive connection - which is the overwhelmingly common case and costs one dial
// rather than one per query.
//
// The connection now comes from the serial pool, and is returned for reuse only when it
// is still healthy. The one-outstanding-query invariant is enforced structurally rather
// than by convention: ConnPoolOrdered holds at most one connection out at a time, so
// two callers cannot both be mid-query on the same socket.
func (m *queryMultiplexer) exchangeSingle(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	conn, created, err := m.serial.Acquire(ctx, m.dialSerialConn)
	if err != nil {
		callback(nil, err)
		return
	}
	if !created {
		// The connection was established by an EARLIER exchange, so no dial runs for this one and
		// nothing would be recorded. Publishing the connection's own chain is what keeps the
		// attribution a fact about the path that carried this query.
		adapter.ReplayDialPath(ctx, conn.dialPath)
	}

	// THE POOL OWNS THIS CONNECTION. Every path out of this function must end in exactly one
	// hand-back to the pool - Release(conn, true) for a healthy connection, or an invalidation
	// for one that must not be reused. Calling conn.Close() directly and dropping the local
	// reference, which an earlier version did, leaves the socket dead while the pool still
	// tracks it in state.all: repeated server-side idle closes then accumulate dead objects.
	//
	// settled makes that "exactly one" structural rather than a property of every return path.
	settled := false
	releaseReusable := func() {
		if settled {
			return
		}
		settled = true
		m.serial.Release(conn, true)
	}
	invalidate := func(cause error) {
		if settled {
			return
		}
		settled = true
		m.serial.Invalidate(conn, cause)
	}
	defer func() {
		// Any path that did not explicitly settle leaves the stream in an unknown position,
		// so the connection is invalidated rather than reused.
		invalidate(net.ErrClosed)
	}()

	// Closing on context cancellation is what makes a timeout interrupt a read or write that
	// is already in flight.
	//
	// The callback captures a COPY of the connection pointer. It must not capture a variable
	// the main goroutine can reassign: an earlier version closed over `conn` and then set
	// `conn = nil` on the success path, which is a data race between the cancellation
	// goroutine reading it and this goroutine writing it - and worse, a cancellation landing
	// in that window would close a connection that had just been returned to the idle pool.
	//
	// The callback's ONLY job is to interrupt I/O. Pool bookkeeping stays with this goroutine.
	interruptConn := conn
	stopCancel := context.AfterFunc(ctx, func() {
		interruptConn.Close()
	})

	queryId, queryIdErr := m.nextSerialQueryID(conn)
	if queryIdErr != nil {
		stopCancel()
		if errors.Is(queryIdErr, errSharedQueryIDExhausted) {
			// A serial socket has also used every 16-bit wire ID once.
			// Reusing one could misdeliver a delayed old answer, so replace
			// the socket and use the existing once-only fresh retry.
			invalidate(queryIdErr)
			m.retrySerialOnce(ctx, message, callback)
			return
		}
		releaseReusable()
		callback(nil, queryIdErr)
		return
	}

	err = m.options.write(conn, message, queryId)
	if err != nil {
		interruptStopped := stopCancel()
		if ctxErr := ctx.Err(); ctxErr != nil {
			invalidate(ctxErr)
			callback(nil, ctxErr)
			return
		}
		// A write failure on a REUSED connection is the other half of stale keep-alive
		// handling. A server that closed an idle socket commonly surfaces as EPIPE or
		// ECONNRESET on the NEXT write rather than as a read error, and the earlier
		// implementation only retried the read case - so the write case returned a spurious
		// error to the caller for a connection that was merely stale.
		if !created && interruptStopped {
			invalidate(err)
			m.retrySerialOnce(ctx, message, callback)
			return
		}
		invalidate(err)
		callback(nil, E.Cause(err, "write request"))
		return
	}

	for {
		response, readErr := m.options.readNext(conn)
		if readErr != nil {
			interruptStopped := stopCancel()
			if ctxErr := ctx.Err(); ctxErr != nil {
				invalidate(ctxErr)
				callback(nil, ctxErr)
				return
			}
			if !created && interruptStopped {
				// The server closed an idle connection between queries. That is normal
				// keep-alive behaviour, so retry once on a fresh connection.
				invalidate(readErr)
				m.retrySerialOnce(ctx, message, callback)
				return
			}
			invalidate(readErr)
			callback(nil, E.Cause(readErr, "read response"))
			return
		}
		if response == nil {
			continue
		}
		if !dnsResponseMatchesQuery(response, message, queryId) {
			// The serial socket is reused. A duplicate/late datagram from an earlier exchange
			// carries that exchange's transaction id and question; accepting it as this query's
			// answer would poison a different QNAME. Keep reading until the matching response
			// arrives or the context (and therefore the socket) is cancelled.
			continue
		}

		// The response is complete. Before allowing reuse, cancel the interrupt hook AND
		// confirm it had not already started closing the connection.
		//
		// Checking ctx.Err() alone is not enough: cancellation can arrive at the same instant
		// as the response, and a cancellation callback that has already begun Close() must not
		// have its connection handed to the next query. stopCancel reports whether the
		// callback was prevented from running at all, which is the only condition under which
		// the socket is provably untouched.
		interruptStopped := stopCancel()
		if !interruptStopped {
			invalidate(context.Canceled)
			if ctxErr := ctx.Err(); ctxErr != nil {
				callback(nil, ctxErr)
				return
			}
			callback(nil, E.New("response received but the connection was interrupted"))
			return
		}

		response.Id = message.Id
		releaseReusable()
		callback(response, nil)
		return
	}
}

// retrySerialOnce re-runs a query exactly once, on a connection that is guaranteed FRESH.
//
// # Why the retry must not simply re-enter the pool
//
// A stale idle connection is not the only one in the pool: the server may have closed several.
// Invalidating the failed connection and calling Acquire again could hand back ANOTHER stale
// idle connection, which fails the same way, and the retry would repeat - an unbounded loop
// dressed up as a bounded one, with a dial or two per iteration.
//
// Clearing the pool's idle connections before re-acquiring is what makes "fresh" true rather
// than hopeful. The failed connection is already invalidated by the caller, so this removes any
// OTHER idle connection that might be stale too.
//
// # Boundedness
//
// The retry runs with a flag that forces a NEW connection regardless of what the pool holds.
// Combined with the once-only call sites, a query performs at most one retry, and that retry
// cannot itself be retried: a failure on a fresh connection is a real error and is reported.
func (m *queryMultiplexer) retrySerialOnce(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	if ctx.Err() != nil {
		callback(nil, ctx.Err())
		return
	}

	// Drop every remaining idle serial connection. A server that closed one idle socket has
	// very likely closed the others, and re-acquiring a different stale one would defeat the
	// point of retrying.
	m.serial.CloseIdle()

	go m.exchangeSingleFresh(ctx, message, callback)
}

// exchangeSingleFresh is exchangeSingle with a forced new connection.
//
// It reports created=true semantics for the retry: the connection cannot have come from the
// idle pool, because the pool's idle list was cleared and the acquire below dials directly.
func (m *queryMultiplexer) exchangeSingleFresh(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error)) {
	// AcquireFresh rather than dialSerialConn: the retry must not be able to create a socket
	// after the transport has been closed. A bare dial bypassed the pool's lifecycle, so a retry
	// that started before Close could install a connection afterwards - leaving a socket alive
	// inside a transport that was supposed to be shut.
	conn, err := m.serial.AcquireFresh(ctx, m.dialSerialConn)
	if err != nil {
		callback(nil, err)
		return
	}
	m.exchangeOnFreshConn(ctx, message, conn, callback)
}

// exchangeOnFreshConn runs one query on a connection this function owns outright.
//
// The connection is never handed to the pool, so there is no reuse decision to get wrong: it
// is closed exactly once, on every path.
func (m *queryMultiplexer) exchangeOnFreshConn(ctx context.Context, message *mDNS.Msg, conn *multiplexConn, callback func(response *mDNS.Msg, err error)) {
	defer conn.Close()

	interruptConn := conn
	stopCancel := context.AfterFunc(ctx, func() {
		interruptConn.Close()
	})
	defer stopCancel()

	queryId, queryIdErr := m.nextSerialQueryID(conn)
	if queryIdErr != nil {
		callback(nil, queryIdErr)
		return
	}
	if err := m.options.write(conn, message, queryId); err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			callback(nil, ctxErr)
			return
		}
		// A failure on a genuinely fresh connection is a real error. It is reported, not
		// retried: retrying here is exactly the unbounded loop this path exists to avoid.
		callback(nil, E.Cause(err, "write request"))
		return
	}

	for {
		response, err := m.options.readNext(conn)
		if err != nil {
			if ctxErr := ctx.Err(); ctxErr != nil {
				callback(nil, ctxErr)
				return
			}
			callback(nil, E.Cause(err, "read response"))
			return
		}
		if response == nil {
			continue
		}
		if !dnsResponseMatchesQuery(response, message, queryId) {
			continue
		}
		response.Id = message.Id
		callback(response, nil)
		return
	}
}

// dialSerialConn dials for the serial pool, wrapping the transport's own dialer so the
// pool caches multiplexConn values like the shared path does.
func (m *queryMultiplexer) dialSerialConn(ctx context.Context) (*multiplexConn, error) {
	conn, err := m.options.dial(ctx)
	if err != nil {
		return nil, err
	}
	return &multiplexConn{Conn: conn, dialPath: adapter.DialPathFromContext(ctx).Snapshot()}, nil
}

// exchangeAsync answers a query on the SHARED (concurrent) connection.
//
// # Currently unreachable
//
// This path belonged to the pipelining design: the transport used it only once a capability probe
// had established that the resolver tolerated several outstanding queries. That probe is gone
// because it generated DNS traffic the caller never authorised, so dispatch now always takes the
// serial path above and nothing calls this.
//
// It is left in place rather than deleted because removing the shared pool is a larger change
// than this fix, and dead-but-correct code is not a release blocker. If pipelining is ever
// reinstated, it must be decided without extra DNS queries - which is the reason it was removed.
func (m *queryMultiplexer) exchangeAsync(ctx context.Context, message *mDNS.Msg, callback func(response *mDNS.Msg, err error), retryReadError bool) {
	idExhaustionRetries := 0
	for firstAttempt := true; ; firstAttempt = false {
		conn, connCtx, created, err := m.connection.AcquireShared(ctx, m.dialConn)
		if err != nil {
			callback(nil, err)
			return
		}
		if created {
			go m.recvLoop(conn)
		} else {
			adapter.ReplayDialPath(ctx, conn.dialPath)
		}
		queryId, registered, err := m.registerPending(ctx, connCtx, conn, message, callback, retryReadError && m.options.retryReadError && !created)
		if err != nil {
			if errors.Is(err, errSharedQueryIDExhausted) && idExhaustionRetries == 0 {
				// Every wire ID on this connection has been used at least
				// once, so reusing one could hand a delayed response to a new
				// query. Retire this physical connection after its current
				// holders drain and let the acquire path wait for / dial a
				// fresh one. The replacement has a fresh ID lifetime.
				idExhaustionRetries++
				m.connection.Release(conn, false)
				m.closeIdleConnection()
				continue
			}
			m.connection.Release(conn, true)
			m.closeIdleConnection()
			callback(nil, err)
			return
		}
		conn.writeAccess.Lock()
		writeErr := m.options.write(conn, message, queryId)
		conn.writeAccess.Unlock()
		if writeErr == nil {
			return
		}
		pending := m.takeIf(queryId, registered)
		m.connection.Invalidate(conn, writeErr)
		if pending == nil {
			return
		}
		if !created && firstAttempt {
			continue
		}
		callback(nil, E.Cause(writeErr, "write request"))
		return
	}
}

func (m *queryMultiplexer) dialConn(ctx context.Context) (*multiplexConn, error) {
	conn, err := m.options.dial(ctx)
	if err != nil {
		return nil, err
	}
	return &multiplexConn{Conn: conn, dialPath: adapter.DialPathFromContext(ctx).Snapshot()}, nil
}

func (m *queryMultiplexer) register(ctx context.Context, connCtx context.Context, conn *multiplexConn, message *mDNS.Msg, callback func(response *mDNS.Msg, err error), retryReadError bool) (uint16, error) {
	queryId, _, err := m.registerPending(ctx, connCtx, conn, message, callback, retryReadError)
	return queryId, err
}

func (m *queryMultiplexer) registerPending(ctx context.Context, connCtx context.Context, conn *multiplexConn, message *mDNS.Msg, callback func(response *mDNS.Msg, err error), retryReadError bool) (uint16, *pendingQuery, error) {
	m.queryAccess.Lock()
	defer m.queryAccess.Unlock()
	queryId, err := m.nextConnectionQueryIDLocked(conn)
	if err != nil {
		return 0, nil, err
	}
	pending := &pendingQuery{
		conn:       conn,
		message:    message,
		readEpoch:  conn.readEpoch.Load(),
		contextCtx: ctx,
		connCtx:    connCtx,
		callback:   callback,
	}
	if retryReadError {
		pending.retryCtx = ctx
	}
	m.queries[queryId] = pending
	pending.stopContext = context.AfterFunc(ctx, func() {
		m.completeContextDoneFor(queryId, pending, ctx)
	})
	pending.stopConn = context.AfterFunc(connCtx, func() {
		m.completeConnDoneFor(queryId, pending, connCtx)
	})
	return queryId, pending, nil
}

// nextSerialQueryID allocates a wire ID that has never been used on this
// serial connection. The serial path reads inline rather than through the
// shared pending table, so its only safe reuse point is a fresh connection.
func (m *queryMultiplexer) nextSerialQueryID(conn *multiplexConn) (uint16, error) {
	m.queryAccess.Lock()
	defer m.queryAccess.Unlock()
	return m.nextConnectionQueryIDLocked(conn)
}

// nextConnectionQueryIDLocked allocates a wire ID that has never before been
// used on conn. It also avoids IDs of currently outstanding shared queries on
// any connection, since those share the query table. queryAccess must be held.
func (m *queryMultiplexer) nextConnectionQueryIDLocked(conn *multiplexConn) (uint16, error) {
	for attempts := 0; attempts < 1<<16; attempts++ {
		queryId := conn.nextQueryID
		conn.nextQueryID++
		word, bit := int(queryId)/64, uint(queryId)%64
		if conn.usedQueryIDs[word]&(uint64(1)<<bit) != 0 {
			continue
		}
		if _, exists := m.queries[queryId]; exists {
			continue
		}
		conn.usedQueryIDs[word] |= uint64(1) << bit
		return queryId, nil
	}
	return 0, errSharedQueryIDExhausted
}

// dnsResponseMatchesQuery rejects a response that does not belong to the question just sent. The
// transaction id is alone enough to reject a stale serial-socket datagram when ids change per
// exchange; the question check also rejects an id collision or a late duplicate of a retried
// question.
func dnsResponseMatchesQuery(response *mDNS.Msg, message *mDNS.Msg, queryId uint16) bool {
	if response.Id != queryId {
		return false
	}
	if len(response.Question) == 0 {
		// A few servers omit the question section; the transaction id still binds the answer.
		return true
	}
	if len(response.Question) != len(message.Question) {
		return false
	}
	for index, question := range response.Question {
		expected := message.Question[index]
		if question.Qtype != expected.Qtype || question.Qclass != expected.Qclass ||
			!strings.EqualFold(question.Name, expected.Name) {
			return false
		}
	}
	return true
}

// dnsResponseMatchesSharedQuery is the stricter shared-path acceptance
// contract. A shared response must actually be a reply, carry the complete
// question list matching the outstanding query, and have the expected ID.
// The serial path may tolerate question-less legacy replies, but such a
// packet cannot prove progress for shared retirement or consume a new query.
func dnsResponseMatchesSharedQuery(response *mDNS.Msg, message *mDNS.Msg, queryId uint16) bool {
	if response == nil || !response.Response || response.Id != queryId ||
		len(response.Question) == 0 || len(response.Question) != len(message.Question) {
		return false
	}
	for index, question := range response.Question {
		expected := message.Question[index]
		if question.Qtype != expected.Qtype || question.Qclass != expected.Qclass ||
			!strings.EqualFold(question.Name, expected.Name) {
			return false
		}
	}
	return true
}

func (m *queryMultiplexer) completeConnDone(queryId uint16, connCtx context.Context) {
	m.queryAccess.Lock()
	pending := m.queries[queryId]
	if pending == nil || pending.connCtx != connCtx {
		m.queryAccess.Unlock()
		return
	}
	m.queryAccess.Unlock()
	m.completeConnDoneFor(queryId, pending, connCtx)
}

// completeConnDoneFor is the generation-checked callback used by the real
// AfterFunc closure. The pending pointer, not the 16-bit wire ID alone, makes
// a callback already queued from an old connection generation a no-op after
// the ID has been reused on a new connection.
func (m *queryMultiplexer) completeConnDoneFor(queryId uint16, expected *pendingQuery, connCtx context.Context) {
	m.queryAccess.Lock()
	pending := m.queries[queryId]
	if pending == nil || pending != expected {
		m.queryAccess.Unlock()
		return
	}
	delete(m.queries, queryId)
	m.queryAccess.Unlock()
	pending.stopContext()
	pending.stopConn()
	connErr := context.Cause(connCtx)
	_, readFailed := connErr.(*queryMultiplexerReadError)
	if pending.retryCtx != nil && readFailed {
		m.dispatch(pending.retryCtx, pending.message, pending.callback, false)
		return
	}
	pending.callback(nil, connErr)
}

func (m *queryMultiplexer) take(queryId uint16) *pendingQuery {
	m.queryAccess.Lock()
	pending := m.removePendingLocked(queryId)
	m.queryAccess.Unlock()
	if pending == nil {
		return nil
	}
	pending.stopContext()
	pending.stopConn()
	return pending
}

// takeIf removes a pending query only when the map still holds the exact
// registration that the caller started. A delayed write error from an old
// connection may fire after Reset and after a new query reused the numeric
// ID; it must not remove that new query or invoke a second stale callback.
func (m *queryMultiplexer) takeIf(queryId uint16, expected *pendingQuery) *pendingQuery {
	m.queryAccess.Lock()
	pending := m.queries[queryId]
	if pending == nil || pending != expected {
		m.queryAccess.Unlock()
		return nil
	}
	delete(m.queries, queryId)
	m.queryAccess.Unlock()
	pending.stopContext()
	pending.stopConn()
	return pending
}

// removePendingLocked removes one outstanding query. The caller holds
// queryAccess. Stopping the context/connection callbacks happens after the
// lock is released by take or by the caller.
func (m *queryMultiplexer) removePendingLocked(queryId uint16) *pendingQuery {
	pending, loaded := m.queries[queryId]
	if !loaded {
		return nil
	}
	delete(m.queries, queryId)
	return pending
}

// completeContextDone is the context-identity checked compatibility entry
// point for direct pool tests. Production AfterFunc closures call
// completeContextDoneFor with their exact pending pointer.
func (m *queryMultiplexer) completeContextDone(queryId uint16, ctx context.Context) {
	m.queryAccess.Lock()
	pending := m.queries[queryId]
	if pending == nil || pending.contextCtx != ctx {
		m.queryAccess.Unlock()
		return
	}
	m.queryAccess.Unlock()
	m.completeContextDoneFor(queryId, pending, ctx)
}

func (m *queryMultiplexer) completeContextDoneFor(queryId uint16, expected *pendingQuery, ctx context.Context) {
	// Removal and the timeout's progress test share queryAccess with
	// recvLoop's response acceptance below. A response either is accepted
	// before this removal (and advances readEpoch) or finds no query and is
	// ignored; a timeout either records its generation before a sibling is
	// accepted (so that accepted response can withdraw the soft request) or
	// sees the advance and does not record one.
	m.queryAccess.Lock()
	pending := m.queries[queryId]
	if pending == nil || pending != expected {
		m.queryAccess.Unlock()
		return
	}
	delete(m.queries, queryId)
	err := ctx.Err()
	if errors.Is(err, context.DeadlineExceeded) && pending.conn.readEpoch.Load() == pending.readEpoch {
		// Record a retirement request instead of invalidating the shared socket
		// immediately. Other queries may still hold leases on this connection;
		// their sibling exchanges must not be poisoned by this one's deadline.
		// Release below returns this query's lease and performs the physical
		// Close only when the last shared holder has also returned.
		m.connection.retireSharedWhenIdleAt(pending.conn, err, pending.readEpoch)
	}
	m.queryAccess.Unlock()
	pending.stopContext()
	pending.stopConn()
	m.connection.Release(pending.conn, true)
	pending.callback(nil, err)
	m.closeIdleConnection()
}

func (m *queryMultiplexer) recvLoop(conn *multiplexConn) {
	for {
		message, err := m.options.readNext(conn)
		if err != nil {
			m.connection.Invalidate(conn, &queryMultiplexerReadError{cause: err})
			return
		}
		if !m.acceptSharedResponse(conn, message) {
			continue
		}
	}
}

// acceptSharedResponse accepts one read only if it is a matching response for
// a query that is still pending on this exact connection. Within one
// queryAccess critical section it removes that query, withdraws a soft
// timeout retirement from the same accepted-read generation, and advances the
// generation. Empty reads, responses for already removed queries, unknown
// transaction IDs, responses for another connection, and responses whose
// question does not match therefore neither advance the generation nor
// withdraw a retirement. A mismatched response is dropped without touching
// the still-pending query it happened to name.
func (m *queryMultiplexer) acceptSharedResponse(conn *multiplexConn, message *mDNS.Msg) bool {
	if message == nil {
		return false
	}
	m.queryAccess.Lock()
	pending := m.queries[message.Id]
	if pending == nil || pending.conn != conn ||
		!m.connection.isSharedCurrent(conn) ||
		!dnsResponseMatchesSharedQuery(message, pending.message, message.Id) {
		m.queryAccess.Unlock()
		return false
	}
	delete(m.queries, message.Id)
	generation := conn.readEpoch.Load()
	m.connection.resumeSharedAt(conn, generation)
	conn.readEpoch.Add(1)
	m.queryAccess.Unlock()

	pending.stopContext()
	pending.stopConn()
	// Do not rewrite the caller's input message: responses can be shared with
	// diagnostics/tests, and the wire format is restored to the caller's
	// original ID only on the response delivered to the callback.
	responseCopy := *message
	response := &responseCopy
	response.Id = pending.message.Id
	m.connection.Release(pending.conn, true)
	pending.callback(response, nil)
	m.closeIdleConnection()
	return true
}
