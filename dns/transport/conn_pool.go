package transport

import (
	"context"
	"net"
	"sync"
	"sync/atomic"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/common/x/list"

	"golang.org/x/sync/semaphore"
)

type ConnPoolMode int

const (
	ConnPoolSingle ConnPoolMode = iota
	ConnPoolOrdered
)

type ConnPoolOptions[T comparable] struct {
	Mode ConnPoolMode
	// MaxInflight caps concurrent in-progress dials. Only honored in ConnPoolOrdered mode.
	MaxInflight int
	// MaxIdle caps how many connections may be retained as idle. Zero means one for
	// ConnPoolOrdered, which is the pool that keeps a reusable serial socket.
	//
	// Concurrency above the cap is still allowed: several queries may be in flight at once, and
	// they each get their own connection. The cap governs what is KEPT once they finish. Without
	// it a burst leaves every connection from that burst idle forever, so a 100-query burst would
	// park 100 sockets - which is not a keep-alive pool but a leak that happens to be reachable.
	MaxIdle int
	IsAlive func(T) bool
	Close   func(T, error)
}

type ConnPool[T comparable] struct {
	options ConnPoolOptions[T]

	sem *semaphore.Weighted

	access sync.Mutex
	closed bool
	state  *connPoolState[T]

	// maxIdle caps retained connections. See ConnPoolOptions.MaxIdle.
	maxIdle int

	// keepIdle is the pool's own authority on whether a released connection may be retained.
	//
	// It lives here rather than being consulted by each caller because retention is decided in
	// Release, and a caller that forgot to check would silently keep a socket the transport had
	// asked to stop keeping. Defaults to true, matching the historical behaviour.
	keepIdle atomic.Bool

	// dialPaths is the attribution of the connections this pool holds: the chain each one was
	// dialled on, recorded at establishment and published again whenever the connection is REUSED.
	//
	// It is guarded by access, like the state maps, and pruned wherever a connection leaves the pool
	// (removeConn, the idle eviction paths, Reset/Close), so an entry cannot outlive its connection.
	// A connection dialled with no recorder installed has no entry: that is the honest
	// "reused-connection-untracked", and it must not be turned into an empty path.
	dialPaths map[T][]adapter.DialPathStep
}

type connPoolState[T comparable] struct {
	ctx    context.Context
	cancel context.CancelCauseFunc

	all map[T]struct{}

	idle         list.List[T]
	idleElements map[T]*list.Element[T]

	shared        T
	hasShared     bool
	sharedClaimed bool
	sharedUsers   int
	sharedWaiters int
	// sharedRetiring is a physical-retirement request recorded against the shared
	// connection without tearing it down underneath its other holders. Release
	// performs the actual Close only after the last shared user has returned its
	// lease (and no waiter is still collecting this connection).
	sharedRetiring    bool
	sharedRetireCause error
	// sharedRetireHard records an explicit non-reuse request (Release with
	// reuse=false). Unlike a soft timeout retirement, it is never withdrawn by
	// later socket progress; it stays until the same connection has drained.
	sharedRetireHard bool
	// sharedRetireEpoch binds a soft retirement request to the accepted-read
	// generation of the multiplexer that recorded it. A matching response can
	// withdraw only the soft request from that generation.
	sharedRetireEpoch uint64
	// sharedWake is closed and replaced whenever a waiter blocked on a
	// retiring shared connection may be able to make progress (soft retirement
	// withdrawn, or the drained connection removed). Waiting acquires are not
	// counted in sharedWaiters: they must never keep a retired socket alive.
	sharedWake   chan struct{}
	sharedCtx    context.Context
	sharedCancel context.CancelCauseFunc

	connecting *connPoolConnect[T]
}

type connPoolConnect[T comparable] struct {
	done chan struct{}
	err  error
}

func NewConnPool[T comparable](options ConnPoolOptions[T]) *ConnPool[T] {
	p := &ConnPool[T]{
		options: options,
	}
	if options.Mode == ConnPoolOrdered && options.MaxInflight > 0 {
		p.sem = semaphore.NewWeighted(int64(options.MaxInflight))
	}
	p.state = newConnPoolState[T](options.Mode)
	p.keepIdle.Store(true)
	p.maxIdle = options.MaxIdle
	if p.maxIdle == 0 && options.Mode == ConnPoolOrdered {
		// Serial reuse exists to reuse ONE healthy socket, not to cache peak concurrency.
		p.maxIdle = 1
	}
	return p
}

func newConnPoolState[T comparable](mode ConnPoolMode) *connPoolState[T] {
	ctx, cancel := context.WithCancelCause(context.Background())
	state := &connPoolState[T]{
		ctx:        ctx,
		cancel:     cancel,
		all:        make(map[T]struct{}),
		sharedWake: make(chan struct{}),
	}
	if mode == ConnPoolOrdered {
		state.idleElements = make(map[T]*list.Element[T])
	}
	return state
}

func (p *ConnPool[T]) Acquire(ctx context.Context, dial func(context.Context) (T, error)) (T, bool, error) {
	tracked, wasDialed := p.trackingDial(dial)
	switch p.options.Mode {
	case ConnPoolSingle:
		conn, _, created, err := p.acquireShared(ctx, tracked)
		p.replayOnReuse(ctx, conn, err, wasDialed)
		return conn, created, err
	case ConnPoolOrdered:
		conn, created, err := p.acquireOrdered(ctx, tracked)
		p.replayOnReuse(ctx, conn, err, wasDialed)
		return conn, created, err
	default:
		var zero T
		return zero, false, net.ErrClosed
	}
}

// trackingDial wraps a dial function so this pool can tell, for one Acquire, whether a NEW connection
// was established or an existing one was handed over - and, when it was established, record the
// chain the dial actually took.
//
// The bool is read after the pool returns, so no assumption is made about how each pool mode reports
// "created": what matters is whether the dial ran at all.
func (p *ConnPool[T]) trackingDial(dial func(context.Context) (T, error)) (func(context.Context) (T, error), *atomic.Bool) {
	var wasDialed atomic.Bool
	return func(dialCtx context.Context) (T, error) {
		wasDialed.Store(true)
		conn, err := dial(dialCtx)
		if err == nil {
			p.rememberDialPath(conn, dialCtx)
		}
		return conn, err
	}, &wasDialed
}

// rememberDialPath stores the chain a connection was established on.
func (p *ConnPool[T]) rememberDialPath(conn T, dialCtx context.Context) {
	steps := adapter.DialPathFromContext(dialCtx).Snapshot()
	if len(steps) == 0 {
		return
	}
	p.access.Lock()
	if !p.closed {
		if p.dialPaths == nil {
			p.dialPaths = make(map[T][]adapter.DialPathStep)
		}
		p.dialPaths[conn] = steps
	}
	p.access.Unlock()
}

// replayOnReuse publishes a reused connection's chain into the exchange that asked for it.
//
// The reuse is published even when the connection carries no chain: the exchange was served by a
// connection it did not dial, and leaving the record untouched would make the reason say
// `no-connection` - which claims this exchange never had one. Marking it keeps the honest answer,
// `reused-connection-untracked`, for a socket established before anything was recording.
func (p *ConnPool[T]) replayOnReuse(ctx context.Context, conn T, err error, wasDialed *atomic.Bool) {
	if err != nil || wasDialed.Load() {
		return
	}
	p.access.Lock()
	steps := p.dialPaths[conn]
	p.access.Unlock()
	adapter.ReplayDialPath(ctx, steps)
}

// forgetDialPath drops the attribution of a connection that is leaving the pool. The caller holds
// access.
func (p *ConnPool[T]) forgetDialPath(conn T) {
	delete(p.dialPaths, conn)
}

func (p *ConnPool[T]) AcquireShared(ctx context.Context, dial func(context.Context) (T, error)) (T, context.Context, bool, error) {
	if p.options.Mode != ConnPoolSingle {
		var zero T
		return zero, nil, false, net.ErrClosed
	}
	tracked, wasDialed := p.trackingDial(dial)
	conn, sharedCtx, created, err := p.acquireShared(ctx, tracked)
	p.replayOnReuse(ctx, conn, err, wasDialed)
	return conn, sharedCtx, created, err
}

func (p *ConnPool[T]) Release(conn T, reuse bool) {
	p.access.Lock()
	// A late return is not ownership of a new close. Close/Reset and every
	// removal path close the connection once while dropping it from tracking;
	// an untracked or already-closed-pool Release must be a no-op so a late
	// holder cannot issue a second physical Close.
	if p.closed {
		p.access.Unlock()
		return
	}
	state := p.state
	if _, tracked := state.all[conn]; !tracked {
		p.access.Unlock()
		return
	}
	if p.options.Mode == ConnPoolSingle {
		if state.hasShared && state.shared == conn {
			// ConnPoolSingle leases one shared connection to several callers.
			// A retired/dead/idle-forbidden connection must not be closed while
			// another holder still owns a lease: the last Release is the only
			// place that can safely turn a retirement request into a Close.
			// Keep the pool's existing immediate-close behaviour for dead conns.
			if !p.options.IsAlive(conn) {
				p.removeConn(state, conn, net.ErrClosed)
				p.access.Unlock()
				p.options.Close(conn, net.ErrClosed)
				return
			}
			if !reuse {
				state.sharedRetiring = true
				state.sharedRetireHard = true
				if state.sharedRetireCause == nil {
					state.sharedRetireCause = net.ErrClosed
				}
			}
			if state.sharedUsers > 0 {
				state.sharedUsers--
			}
			retiredConn, cause, shouldRetire := p.settleSharedIdleLocked(state)
			if shouldRetire {
				p.access.Unlock()
				p.options.Close(retiredConn, cause)
				return
			}
			p.access.Unlock()
			return
		}
	}
	if !reuse || !p.keepIdle.Load() || !p.options.IsAlive(conn) {
		// keepIdle is checked here, not at the call sites: a transport that disabled keep-idle
		// must not retain a connection even when the caller asked for reuse, and Release is the
		// only place that decides retention.
		p.removeConn(state, conn, net.ErrClosed)
		p.access.Unlock()
		p.options.Close(conn, net.ErrClosed)
		return
	}
	if p.options.Mode == ConnPoolOrdered {
		if _, idle := state.idleElements[conn]; !idle {
			state.idleElements[conn] = state.idle.PushBack(conn)
		}
		// Trim after inserting, so the cap applies to retention rather than to admission.
		//
		// The newest connection is kept and older ones are closed: a connection that has just
		// completed a query is the one most likely to still be alive and warm.
		for p.maxIdle > 0 && state.idle.Len() > p.maxIdle {
			oldest := state.idle.Front()
			if oldest == nil {
				break
			}
			evicted := state.idle.Remove(oldest)
			delete(state.idleElements, evicted)
			delete(state.all, evicted)
			p.forgetDialPath(evicted)
			go p.options.Close(evicted, net.ErrClosed)
		}
	}
	p.access.Unlock()
}

// settleSharedIdleLocked removes the current shared connection once there is
// no owner or dial waiter left and either an explicit/soft retirement is
// pending or the idle-retention policy forbids keeping it. The caller holds
// p.access and must call options.Close outside the lock when shouldRetire is
// true. Keeping this transition in one place makes every path that gives up a
// shared connection (Release, cancelled/collecting waiters, and a failed
// collector after a newer dial succeeded) finish the same departure.
func (p *ConnPool[T]) settleSharedIdleLocked(state *connPoolState[T]) (T, error, bool) {
	var zero T
	if p.options.Mode != ConnPoolSingle || state == nil || p.state != state ||
		!state.hasShared || state.sharedUsers != 0 || state.sharedWaiters != 0 {
		return zero, nil, false
	}
	if !state.sharedRetiring && p.keepIdle.Load() {
		return zero, nil, false
	}
	conn := state.shared
	cause := net.ErrClosed
	if state.sharedRetiring && state.sharedRetireCause != nil {
		cause = state.sharedRetireCause
	}
	p.removeConn(state, conn, cause)
	return conn, cause, true
}

// retireSharedWhenIdle asks the pool to retire conn once its remaining shared
// leases are released. It does not disturb other holders of the same socket.
// This is the generic soft-retirement entry point (generation zero); the
// multiplexer uses retireSharedWhenIdleAt with its accepted-read generation.
func (p *ConnPool[T]) retireSharedWhenIdle(conn T, cause error) {
	p.retireSharedWhenIdleAt(conn, cause, 0)
}

// retireSharedWhenIdleAt records a soft timeout retirement for the current
// accepted-read generation. An explicit non-reuse request already present is
// never downgraded to a soft one.
func (p *ConnPool[T]) retireSharedWhenIdleAt(conn T, cause error, generation uint64) {
	p.access.Lock()
	defer p.access.Unlock()
	if p.closed || p.state == nil {
		return
	}
	state := p.state
	if p.options.Mode != ConnPoolSingle || !state.hasShared || state.shared != conn {
		return
	}
	if state.sharedRetireHard || state.sharedRetiring {
		// Preserve the first retirement request and its generation. In
		// particular a later timeout cannot make an explicit non-reuse
		// request soft again.
		return
	}
	state.sharedRetiring = true
	state.sharedRetireCause = cause
	state.sharedRetireEpoch = generation
}

// resumeShared is the compatibility partner of retireSharedWhenIdle: both
// address the generic generation-zero retirement. Progress on a multiplexer
// connection must use resumeSharedAt with its accepted-read generation.
// Explicit non-reuse is final and is never withdrawn here.
func (p *ConnPool[T]) resumeShared(conn T) {
	p.resumeSharedAt(conn, 0)
}

// resumeSharedAt withdraws only the soft retirement recorded for generation.
// It reports whether a request was actually withdrawn. The multiplexer calls
// this while holding queryAccess, after it has accepted a response for an
// existing query on the same connection, so a timeout's retire decision and a
// response's progress decision share one serialization boundary.
func (p *ConnPool[T]) resumeSharedAt(conn T, generation uint64) bool {
	p.access.Lock()
	defer p.access.Unlock()
	if p.closed || p.state == nil {
		return false
	}
	state := p.state
	if p.options.Mode != ConnPoolSingle || !state.hasShared || state.shared != conn ||
		!state.sharedRetiring || state.sharedRetireHard || state.sharedRetireEpoch != generation {
		return false
	}
	state.sharedRetiring = false
	state.sharedRetireCause = nil
	state.sharedRetireEpoch = 0
	p.signalSharedLocked(state)
	return true
}

// isSharedCurrent reports whether conn is still the shared connection owned
// by the pool's current state. A response accepted after Reset/Close or after
// the connection was removed (even if the recvLoop already read it) must not
// consume a new query that happens to have the same numeric ID.
func (p *ConnPool[T]) isSharedCurrent(conn T) bool {
	p.access.Lock()
	defer p.access.Unlock()
	return !p.closed && p.state != nil && p.options.Mode == ConnPoolSingle &&
		p.state.hasShared && p.state.shared == conn
}

// signalSharedLocked wakes acquires waiting for a retiring shared connection
// to either be withdrawn or drained and removed. Caller holds p.access.
func (p *ConnPool[T]) signalSharedLocked(state *connPoolState[T]) {
	if state.sharedWake != nil {
		close(state.sharedWake)
	}
	state.sharedWake = make(chan struct{})
}

// AcquireFresh returns a connection that did NOT come from the pool and is owned outright by the
// caller, who must close it.
//
// # Why this exists rather than a bare dial
//
// A stale-connection retry needs a genuinely new socket, so it cannot go through Acquire - but
// dialling directly would bypass the pool's lifecycle entirely, and a retry that began before
// Close could create a socket AFTER the transport was closed. Close is supposed to make the
// transport unusable, so that socket would outlive the thing that owned it.
//
// The dial is performed under the pool's lock with the closed flag checked first, so a retry
// racing Close either gets its connection before Close and is tracked, or is refused.
func (p *ConnPool[T]) AcquireFresh(ctx context.Context, dial func(context.Context) (T, error)) (T, error) {
	p.access.Lock()
	if p.closed {
		p.access.Unlock()
		var zero T
		return zero, net.ErrClosed
	}
	state := p.state
	p.access.Unlock()

	if err := ctx.Err(); err != nil {
		var zero T
		return zero, err
	}

	// Dialed outside the lock so a slow dial does not block other queries, then re-checked: if
	// Close ran while dialling, the new connection is closed here rather than being leaked.
	//
	// The dial is called DIRECTLY, not through trackingDial. trackingDial records the chain in
	// p.dialPaths, and this connection never enters the pool: the caller owns it and closes it, so
	// none of the pool's removal paths (Release, idle eviction, Reset, Close) will ever run for it.
	// Recording it there would keep the dead connection and its step slice alive for the life of
	// the transport, one entry per stale-connection retry. The caller's own DialPath recorder still
	// receives the dial's steps from the context; only the pool's reuse bookkeeping is skipped.
	conn, err := dial(ctx)
	if err != nil {
		var zero T
		if conn != zero {
			p.options.Close(conn, err)
		}
		return zero, err
	}
	p.access.Lock()
	closed := p.closed || p.state != state
	p.access.Unlock()
	if closed {
		p.options.Close(conn, net.ErrClosed)
		var zero T
		return zero, net.ErrClosed
	}
	return conn, nil
}

// SetKeepIdle reports whether released connections may be retained.
//
// Disabling it also drops what is already idle, because the two halves of the request are the
// same request: from now on, nothing may be kept. Without the flag, Release would put the next
// connection straight back and the setting would apply only to the instant it was made.
func (p *ConnPool[T]) SetKeepIdle(keep bool) {
	p.keepIdle.Store(keep)
	if !keep {
		p.CloseIdle()
	}
}

func (p *ConnPool[T]) Invalidate(conn T, cause error) {
	p.access.Lock()
	// Close already took ownership of every tracked connection. A concurrent
	// late Invalidate must not close it again.
	if p.closed {
		p.access.Unlock()
		return
	}
	state := p.state
	if _, tracked := state.all[conn]; !tracked {
		p.access.Unlock()
		return
	}
	p.removeConn(state, conn, cause)
	p.access.Unlock()
	p.options.Close(conn, cause)
}

func (p *ConnPool[T]) acquireSlot(ctx context.Context, state *connPoolState[T]) error {
	if p.sem == nil {
		return nil
	}
	acquireCtx, cancel := context.WithCancel(ctx)
	stopStateCancel := context.AfterFunc(state.ctx, cancel)
	err := p.sem.Acquire(acquireCtx, 1)
	stopStateCancel()
	cancel()
	if err == nil {
		return nil
	}
	ctxErr := ctx.Err()
	if ctxErr != nil {
		return ctxErr
	}
	return context.Cause(state.ctx)
}

func (p *ConnPool[T]) releaseSlot() {
	if p.sem != nil {
		p.sem.Release(1)
	}
}

// removeConn must be called with p.access held.
func (p *ConnPool[T]) removeConn(state *connPoolState[T], conn T, cause error) {
	delete(state.all, conn)
	p.forgetDialPath(conn)
	switch p.options.Mode {
	case ConnPoolSingle:
		if state.hasShared && state.shared == conn {
			var zero T
			state.shared = zero
			state.hasShared = false
			state.sharedClaimed = false
			state.sharedUsers = 0
			state.sharedRetiring = false
			state.sharedRetireCause = nil
			state.sharedRetireHard = false
			state.sharedRetireEpoch = 0
			state.sharedCtx = nil
			if state.sharedCancel != nil {
				state.sharedCancel(cause)
				state.sharedCancel = nil
			}
			// Acquires blocked on a retiring shared connection must wake and
			// re-evaluate after it has drained and been removed. Closing the
			// old channel is a broadcast; a fresh one serves the next wait.
			p.signalSharedLocked(state)
		}
	case ConnPoolOrdered:
		if element, loaded := state.idleElements[conn]; loaded {
			state.idle.Remove(element)
			delete(state.idleElements, conn)
		}
	}
}

// CloseIdle closes connections that are currently IDLE, and nothing else.
//
// # Why ConnPoolOrdered needs its own branch
//
// The original implementation handled only ConnPoolSingle and returned immediately for any
// other mode. So for the serial DNS pool - which is exactly ConnPoolOrdered - CloseIdle was a
// silent no-op: CloseIdleConnections() and SetKeepIdleConnections(false) could not actually
// release a serial keep-alive connection, and their names claimed otherwise.
//
// # What must never be closed
//
// Only connections sitting in the idle list. A connection that is checked out is owned by a
// caller mid-query, and a connection still being dialled is owned by the dial path; closing
// either would break an in-flight query. Neither is in the idle list, so detaching from the
// list is what selects them correctly - this is not a guess about liveness.
//
// # Bookkeeping consistency
//
// state.all, state.idle and state.idleElements must agree. The connection is removed from the
// list and from BOTH maps while the lock is held, so no reader can observe a connection that
// is in one structure and not the others.
//
// The real Close happens OUTSIDE the lock: a socket close can block, and holding the pool mutex
// across it would stall every other query behind an unrelated teardown.
func (p *ConnPool[T]) CloseIdle() {
	p.access.Lock()
	if p.closed {
		p.access.Unlock()
		return
	}
	state := p.state

	switch p.options.Mode {
	case ConnPoolSingle:
		if !state.hasShared || state.sharedUsers > 0 || state.sharedWaiters > 0 {
			p.access.Unlock()
			return
		}
		conn := state.shared
		p.removeConn(state, conn, net.ErrClosed)
		p.access.Unlock()
		p.options.Close(conn, net.ErrClosed)
	case ConnPoolOrdered:
		// Take the whole idle list while holding the lock, then close outside it.
		idle := make([]T, 0, state.idle.Len())
		for {
			conn, ok := popIdle(&state.idle, state.idleElements)
			if !ok {
				break
			}
			delete(state.all, conn)
			p.forgetDialPath(conn)
			idle = append(idle, conn)
		}
		p.access.Unlock()

		for _, conn := range idle {
			p.options.Close(conn, net.ErrClosed)
		}
	default:
		p.access.Unlock()
	}
}

// popIdle removes the most recently added idle connection.
//
// The list is consulted through its own API rather than by index so the element bookkeeping in
// idleElements stays in step; a connection left in idleElements after its element was removed
// would be untracked but still counted as idle.
func popIdle[T comparable](idle *list.List[T], elements map[T]*list.Element[T]) (T, bool) {
	var zero T
	element := idle.Back()
	if element == nil {
		return zero, false
	}
	conn := element.Value
	idle.Remove(element)
	delete(elements, conn)
	return conn, true
}

func (p *ConnPool[T]) Reset() {
	p.access.Lock()
	if p.closed {
		p.access.Unlock()
		return
	}
	oldState := p.state
	p.state = newConnPoolState[T](p.options.Mode)
	// Every connection of the old state is closed below, so their attributions go with them.
	p.dialPaths = nil
	p.access.Unlock()

	p.closeState(oldState, net.ErrClosed)
}

func (p *ConnPool[T]) Close() error {
	p.access.Lock()
	if p.closed {
		p.access.Unlock()
		return nil
	}
	p.closed = true
	oldState := p.state
	p.state = nil
	p.dialPaths = nil
	p.access.Unlock()

	p.closeState(oldState, net.ErrClosed)
	return nil
}

func (p *ConnPool[T]) acquireOrdered(ctx context.Context, dial func(context.Context) (T, error)) (T, bool, error) {
	var zero T
	for {
		p.access.Lock()
		if p.closed {
			p.access.Unlock()
			return zero, false, net.ErrClosed
		}
		if err := ctx.Err(); err != nil {
			p.access.Unlock()
			return zero, false, err
		}
		current := p.state
		if element := current.idle.Front(); element != nil {
			idleConn := current.idle.Remove(element)
			delete(current.idleElements, idleConn)
			if p.options.IsAlive(idleConn) {
				p.access.Unlock()
				return idleConn, false, nil
			}
			delete(current.all, idleConn)
			p.access.Unlock()
			p.options.Close(idleConn, net.ErrClosed)
			continue
		}
		p.access.Unlock()
		return p.dialAndInstall(ctx, current, dial)
	}
}

func (p *ConnPool[T]) dialAndInstall(ctx context.Context, current *connPoolState[T], dial func(context.Context) (T, error)) (T, bool, error) {
	var zero T
	err := p.acquireSlot(ctx, current)
	if err != nil {
		return zero, false, err
	}
	defer p.releaseSlot()
	dialCtx, dialCancel := context.WithCancelCause(ctx)
	stopStateCancel := context.AfterFunc(current.ctx, func() {
		dialCancel(context.Cause(current.ctx))
	})
	conn, err := dial(dialCtx)
	stateCancelStopped := stopStateCancel()
	dialErr := context.Cause(dialCtx)
	if dialErr == nil && !stateCancelStopped {
		dialErr = context.Cause(current.ctx)
	}
	dialCancel(nil)
	if err != nil {
		if dialErr != nil {
			if conn != zero {
				p.options.Close(conn, dialErr)
			}
			return zero, false, dialErr
		}
		if conn != zero {
			p.options.Close(conn, err)
		}
		return zero, false, err
	}
	if dialErr != nil {
		p.access.Lock()
		p.forgetDialPath(conn)
		p.access.Unlock()
		p.options.Close(conn, dialErr)
		return zero, false, dialErr
	}

	p.access.Lock()
	if p.closed {
		p.forgetDialPath(conn)
		p.access.Unlock()
		p.options.Close(conn, net.ErrClosed)
		return zero, false, net.ErrClosed
	}
	if p.state != current {
		p.forgetDialPath(conn)
		p.access.Unlock()
		p.options.Close(conn, net.ErrClosed)
		return zero, false, net.ErrClosed
	}
	current.all[conn] = struct{}{}
	p.access.Unlock()
	return conn, true, nil
}

func (p *ConnPool[T]) acquireShared(ctx context.Context, dial func(context.Context) (T, error)) (T, context.Context, bool, error) {
	var zero T
	for {
		p.access.Lock()
		if p.closed {
			p.access.Unlock()
			return zero, nil, false, net.ErrClosed
		}
		if err := ctx.Err(); err != nil {
			p.access.Unlock()
			return zero, nil, false, err
		}
		current := p.state
		if current.hasShared {
			conn := current.shared
			if p.options.IsAlive(conn) {
				if current.sharedRetiring {
					// A retiring connection (explicit non-reuse or an
					// unrevoked soft timeout) must drain, not be kept alive
					// by fresh leases. Wait without being counted as a dial
					// waiter so the last existing holder can still retire it.
					// A valid sibling response can withdraw only the soft
					// request; removal or that withdrawal broadcasts wake.
					wake := current.sharedWake
					p.access.Unlock()
					select {
					case <-ctx.Done():
						return zero, nil, false, ctx.Err()
					case <-current.ctx.Done():
						continue
					case <-wake:
						continue
					}
				}
				created := !current.sharedClaimed
				current.sharedClaimed = true
				current.sharedUsers++
				connCtx := current.sharedCtx
				p.access.Unlock()
				return conn, connCtx, created, nil
			}
			p.removeConn(current, conn, net.ErrClosed)
			p.access.Unlock()
			p.options.Close(conn, net.ErrClosed)
			continue
		}

		startDial := current.connecting == nil
		if startDial {
			current.connecting = &connPoolConnect[T]{done: make(chan struct{})}
		}
		state := current.connecting
		current.sharedWaiters++
		p.access.Unlock()

		if startDial {
			go p.connectSingle(current, state, ctx, dial)
		}

		select {
		case <-state.done:
			conn, connCtx, created, retry, err := p.collectSharedContext(ctx, current, state, startDial)
			if retry {
				continue
			}
			return conn, connCtx, created, err
		case <-ctx.Done():
			p.access.Lock()
			retiredConn, retireCause, shouldRetire := p.releaseSharedWaiterLocked(current)
			p.access.Unlock()
			if shouldRetire {
				p.options.Close(retiredConn, retireCause)
			}
			return zero, nil, false, ctx.Err()
		case <-current.ctx.Done():
			p.access.Lock()
			retiredConn, retireCause, shouldRetire := p.releaseSharedWaiterLocked(current)
			closed := p.closed
			p.access.Unlock()
			if shouldRetire {
				p.options.Close(retiredConn, retireCause)
			}
			if closed {
				return zero, nil, false, net.ErrClosed
			}
		}
	}
}

// releaseSharedWaiterLocked accounts for one shared-dial waiter that is
// leaving without a lease. If it was the last waiter and the connection was
// already marked retiring after its last holder returned, nobody else will
// ever perform that deferred Close: finish it here. The caller holds p.access
// and must Close retiredConn outside the lock when shouldRetire is true.
func (p *ConnPool[T]) releaseSharedWaiterLocked(state *connPoolState[T]) (retiredConn T, cause error, shouldRetire bool) {
	if state.sharedWaiters > 0 {
		state.sharedWaiters--
	}
	return p.settleSharedIdleLocked(state)
}

func (p *ConnPool[T]) connectSingle(current *connPoolState[T], state *connPoolConnect[T], ctx context.Context, dial func(context.Context) (T, error)) {
	dialCtx, dialCancel := context.WithCancelCause(ctx)
	stopStateCancel := context.AfterFunc(current.ctx, func() {
		dialCancel(context.Cause(current.ctx))
	})
	conn, err := dial(dialCtx)
	stateCancelStopped := stopStateCancel()
	dialErr := context.Cause(dialCtx)
	if dialErr == nil && !stateCancelStopped {
		dialErr = context.Cause(current.ctx)
	}
	dialCancel(nil)
	var zero T
	partialClosed := false
	if dialErr != nil {
		if conn != zero {
			p.options.Close(conn, dialErr)
			partialClosed = true
		}
		err = dialErr
	}
	if err != nil && !partialClosed && conn != zero {
		p.options.Close(conn, err)
	}

	var closeErr error
	p.access.Lock()
	current.connecting = nil
	if err != nil {
		p.forgetDialPath(conn)
		state.err = err
	} else if p.closed {
		p.forgetDialPath(conn)
		closeErr = net.ErrClosed
		state.err = closeErr
	} else if p.state != current {
		p.forgetDialPath(conn)
		closeErr = net.ErrClosed
		state.err = closeErr
	} else {
		sharedCtx, sharedCancel := context.WithCancelCause(current.ctx)
		current.shared = conn
		current.hasShared = true
		current.sharedCtx = sharedCtx
		current.sharedCancel = sharedCancel
		current.all[conn] = struct{}{}
	}
	p.access.Unlock()

	if closeErr != nil {
		p.options.Close(conn, closeErr)
	}
	close(state.done)
}

func (p *ConnPool[T]) collectShared(current *connPoolState[T], state *connPoolConnect[T], startDial bool) (T, context.Context, bool, bool, error) {
	return p.collectSharedContext(context.Background(), current, state, startDial)
}

func (p *ConnPool[T]) collectSharedContext(ctx context.Context, current *connPoolState[T], state *connPoolConnect[T], startDial bool) (T, context.Context, bool, bool, error) {
	var zero T

	p.access.Lock()
	// state.done and ctx.Done may both be ready when a dial completes. Check
	// cancellation before decrementing the waiter or claiming sharedClaimed:
	// otherwise the canceled first collector leaves created=false for the next
	// caller, which would then skip starting recvLoop for the new connection.
	if err := ctx.Err(); err != nil {
		retiredConn, cause, shouldRetire := p.releaseSharedWaiterLocked(current)
		p.access.Unlock()
		if shouldRetire {
			p.options.Close(retiredConn, cause)
		}
		return zero, nil, false, false, err
	}
	current.sharedWaiters--
	if state.err != nil {
		err := state.err
		retiredConn, cause, shouldRetire := p.settleSharedIdleLocked(current)
		p.access.Unlock()
		if shouldRetire {
			p.options.Close(retiredConn, cause)
		}
		if startDial {
			return zero, nil, false, false, err
		}
		return zero, nil, false, true, nil
	}
	if p.closed {
		p.access.Unlock()
		return zero, nil, false, false, net.ErrClosed
	}
	if p.state != current {
		p.access.Unlock()
		return zero, nil, false, false, net.ErrClosed
	}
	if !current.hasShared {
		retiredConn, cause, shouldRetire := p.settleSharedIdleLocked(current)
		p.access.Unlock()
		if shouldRetire {
			p.options.Close(retiredConn, cause)
		}
		return zero, nil, false, true, nil
	}
	if current.sharedRetiring {
		// The dial produced a connection, but before this waiter collected
		// it a holder explicitly retired it (or a timeout marked it soft).
		// Do not turn this waiter into a fresh lease that keeps it alive.
		// Account for the departure and let the last remaining waiter finish
		// retirement; then retry, which will wait for drain or a new dial.
		retiredConn, cause, shouldRetire := p.settleSharedIdleLocked(current)
		p.access.Unlock()
		if shouldRetire {
			p.options.Close(retiredConn, cause)
		}
		return zero, nil, false, true, nil
	}

	conn := current.shared
	if !p.options.IsAlive(conn) {
		p.removeConn(current, conn, net.ErrClosed)
		p.access.Unlock()
		p.options.Close(conn, net.ErrClosed)
		return zero, nil, false, true, nil
	}

	created := !current.sharedClaimed
	current.sharedClaimed = true
	current.sharedUsers++
	connCtx := current.sharedCtx
	p.access.Unlock()
	return conn, connCtx, created, false, nil
}

func (p *ConnPool[T]) closeState(state *connPoolState[T], cause error) {
	state.cancel(cause)
	for conn := range state.all {
		p.options.Close(conn, cause)
	}
}
