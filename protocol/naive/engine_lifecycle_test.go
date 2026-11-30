//go:build with_naive_outbound

package naive

// The lazy primary engine: one start under concurrent demand, retry after a failed start, terminal
// close, and release only when no dial and no tunnel is using it.
//
// # Why these tests do not need the native archive
//
// Everything the mechanism decides is Go state: whether a start is in flight, whether a demand is
// inside the outbound, whether a tunnel is still open, and which generation is published. The
// production engine is the one part that needs the pinned library, and the real-engine counterparts
// of the two headline properties live in engine_lifecycle_native_test.go (they skip, with a stated
// reason, on a host without the archive). Keeping the admission rules testable without a native
// engine is what makes the counterexample tests - especially "release while a dial is in flight" -
// deterministic instead of a race that only sometimes fires.
//
// The counterexample each of these would catch is named in the test that pins it: the point is that
// the OLD behaviour (started eagerly at Start, closed never) or a plausible WRONG implementation
// (release after a one-shot count, cache a failed start, resurrect after Close) turns one of them
// red.

import (
	"context"
	"errors"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/cronet-go"
	"github.com/sagernet/sing-box/adapter"
	outboundadapter "github.com/sagernet/sing-box/adapter/outbound"
	C "github.com/sagernet/sing-box/constant"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// The idle release must be reachable through the process's existing walk, not through a private
// timer. Compile-time pin: if this outbound stops implementing the interface, the trim/DEEP_IDLE
// pass goes silent again and a quiet node keeps its Chromium stack (see shed_contract_test.go).
var _ adapter.IdleConnectionReleaser = (*Outbound)(nil)

// fakeLifecycleEngine is one engine generation, with the two events the lifecycle can observe:
// Start (the factory's job) and Close. It reproduces the one real-client behaviour the mechanism
// depends on: after Close, a dial is refused with net.ErrClosed, so a release that races a dial is
// visible as a dial failure instead of a silent use-after-close. It also records a Close that
// happened while one of its tunnels was still open - the "released the engine that was in use"
// defect, which is otherwise invisible from the data path.
type fakeLifecycleEngine struct {
	access         sync.Mutex
	closed         int
	closedWithOpen int
	openConns      int
	closeAll       int
	dials          int
	forceQUIC      []bool
	dialErr        error
	// gate, when non-nil, holds DialEarly until it is closed. It lets a test park a dial inside the
	// engine while it calls CloseIdleConnections.
	gate chan struct{}
	// entered, when non-nil, is closed on entry to DialEarly/DialEarlyWithQUIC.
	entered     chan struct{}
	enteredOnce sync.Once
	// closeAllGate, when non-nil, holds CloseAllConnections until it is closed; closeAllEntered is
	// closed on entry. They let a test park a native call inside the engine and then ask the
	// lifecycle to release that engine, which is the order that must not free the handle.
	closeAllGate    chan struct{}
	closeAllEntered chan struct{}
	closeAllOnce    sync.Once
}

// lifecycleFakeConn is the tunnel handle: the engine's open-connection count is decremented when the
// CALLER closes the flow, which is the definition of "no longer in use" the lifecycle relies on.
type lifecycleFakeConn struct {
	*fakeNaiveConn
	engine *fakeLifecycleEngine
	once   sync.Once
}

func (c *lifecycleFakeConn) Close() error {
	err := c.fakeNaiveConn.Close()
	c.once.Do(func() { c.engine.connClosed() })
	return err
}

func (e *fakeLifecycleEngine) enter() {
	if e.entered != nil {
		e.enteredOnce.Do(func() { close(e.entered) })
	}
	if e.gate != nil {
		<-e.gate
	}
}

// Start exists because the production client starts itself inside the factory; the fake's factory
// returns an already-started engine. It is never called by the holder.
func (e *fakeLifecycleEngine) Start() error { return nil }

func (e *fakeLifecycleEngine) DialEarly(_ context.Context, _ M.Socksaddr) (cronet.NaiveConn, error) {
	e.enter()
	return e.dial()
}

func (e *fakeLifecycleEngine) DialEarlyWithQUIC(_ context.Context, _ M.Socksaddr, forceQUIC bool) (cronet.NaiveConn, error) {
	e.enter()
	e.access.Lock()
	e.forceQUIC = append(e.forceQUIC, forceQUIC)
	e.access.Unlock()
	return e.dial()
}

// dial is the lock-protected body both entries share. Splitting it out keeps the gate/entered
// signal to exactly one per dial attempt.
func (e *fakeLifecycleEngine) dial() (cronet.NaiveConn, error) {
	e.access.Lock()
	defer e.access.Unlock()
	if e.closed > 0 {
		return nil, net.ErrClosed
	}
	e.dials++
	if e.dialErr != nil {
		return nil, e.dialErr
	}
	e.openConns++
	return &lifecycleFakeConn{fakeNaiveConn: &fakeNaiveConn{}, engine: e}, nil
}

func (e *fakeLifecycleEngine) connClosed() {
	e.access.Lock()
	if e.openConns > 0 {
		e.openConns--
	}
	e.access.Unlock()
}

func (e *fakeLifecycleEngine) Close() error {
	e.access.Lock()
	if e.openConns > 0 {
		e.closedWithOpen++
	}
	e.closed++
	e.access.Unlock()
	return nil
}

func (e *fakeLifecycleEngine) CloseAllConnections() {
	e.access.Lock()
	e.closeAll++
	e.access.Unlock()
	if e.closeAllEntered != nil {
		e.closeAllOnce.Do(func() { close(e.closeAllEntered) })
	}
	if e.closeAllGate != nil {
		<-e.closeAllGate
	}
}

func (e *fakeLifecycleEngine) closeCount() int {
	e.access.Lock()
	defer e.access.Unlock()
	return e.closed
}

func (e *fakeLifecycleEngine) closedWhileInUse() int {
	e.access.Lock()
	defer e.access.Unlock()
	return e.closedWithOpen
}

func (e *fakeLifecycleEngine) dialCount() int {
	e.access.Lock()
	defer e.access.Unlock()
	return e.dials
}

// lifecycleFactory is the create function's observable form: how many starts were attempted, and
// which engines were produced. `failures` makes the first N attempts fail, which is the only way to
// exercise "a failed start is not cached" deterministically.
type lifecycleFactory struct {
	access      sync.Mutex
	calls       int
	failures    int
	engines     []*fakeLifecycleEngine
	next        *fakeLifecycleEngine
	gate        chan struct{}
	entered     chan struct{}
	enteredOnce sync.Once
}

func newLifecycleFactory() *lifecycleFactory {
	return &lifecycleFactory{}
}

func (f *lifecycleFactory) create() (naiveEngine, error) {
	f.access.Lock()
	f.calls++
	call := f.calls
	next := f.next
	f.access.Unlock()
	if f.entered != nil {
		f.enteredOnce.Do(func() { close(f.entered) })
	}
	if f.gate != nil {
		<-f.gate
	}
	if call <= f.failures {
		return nil, errors.New("native engine start failed")
	}
	if next != nil {
		return next, nil
	}
	engine := &fakeLifecycleEngine{}
	f.access.Lock()
	f.engines = append(f.engines, engine)
	f.access.Unlock()
	return engine, nil
}

func (f *lifecycleFactory) callCount() int {
	f.access.Lock()
	defer f.access.Unlock()
	return f.calls
}

func (f *lifecycleFactory) engineAt(index int) *fakeLifecycleEngine {
	f.access.Lock()
	defer f.access.Unlock()
	return f.engines[index]
}

func (f *lifecycleFactory) allEngines() []*fakeLifecycleEngine {
	f.access.Lock()
	defer f.access.Unlock()
	return append([]*fakeLifecycleEngine(nil), f.engines...)
}

// newEngineTestOutbound is the smallest real Outbound that owns a lazy slot. The adapter needs only
// to answer Type/Tag/Network here; the dial path under test is the production one.
func newEngineTestOutbound(factory *lifecycleFactory) *Outbound {
	return &Outbound{
		Adapter: outboundadapter.NewAdapter(C.TypeNaive, "engine-lifecycle", []string{N.NetworkTCP, N.NetworkUDP}, nil),
		ctx:     context.Background(),
		logger:  logger.NOP(),
		primary: newEngineHolder(factory.create),
	}
}

func dialTestTunnel(t *testing.T, outbound *Outbound) (net.Conn, error) {
	t.Helper()
	return outbound.DialContext(context.Background(), N.NetworkTCP, M.ParseSocksaddr("example.com:443"))
}

// TestEngineHolderStartsOneEngineForConcurrentFirstUse pins the single-flight start. An
// implementation that let every first demand call the factory would build one Chromium engine per
// concurrent dial - the exact resource explosion this task exists to remove.
func TestEngineHolderStartsOneEngineForConcurrentFirstUse(t *testing.T) {
	factory := newLifecycleFactory()
	// Hold the native start open so every other caller has time to arrive while it is in flight.
	// Without this gate the fake start finishes before the other goroutines get scheduled, and the
	// test would pass even without single-flight.
	factory.gate = make(chan struct{})
	factory.entered = make(chan struct{})
	holder := newEngineHolder(factory.create)

	const callers = 64
	var (
		waitGroup   sync.WaitGroup
		access      sync.Mutex
		clients     []naiveEngine
		generations []uint64
		failures    []error
	)
	for index := 0; index < callers; index++ {
		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			client, generation, err := holder.acquire(context.Background())
			access.Lock()
			defer access.Unlock()
			if err != nil {
				failures = append(failures, err)
				return
			}
			clients = append(clients, client)
			generations = append(generations, generation)
		}()
	}
	<-factory.entered
	// Give the remaining callers time to reach the wait: they must be waiting on the one start, not
	// starting their own.
	time.Sleep(20 * time.Millisecond)
	require.Equal(t, 1, factory.callCount(), "callers raced past the start in flight and built their own engines")

	close(factory.gate)
	waitGroup.Wait()
	require.Empty(t, failures)

	require.Equal(t, 1, factory.callCount(), "concurrent first demands started more than one engine")
	require.Len(t, clients, callers)
	for index := range clients {
		require.Same(t, factory.engineAt(0), clients[index], "every demand must get the one published engine")
	}
	published := 0
	for index := range generations {
		if generations[index] > 0 {
			published++
		}
	}
	require.Equal(t, 1, published, "exactly one caller owns the generation announcement")
	require.EqualValues(t, 1, holder.stats().generations)
}

// TestEngineHolderRetriesAFailedStartWithANewClient pins the retry. cronet's Start is terminal on
// failure (the client is closed for good, see native_contract.go's sibling comment), so a holder
// that kept the failed client would report the error forever. The counterexample is a factory that
// is called once and a node that never recovers.
func TestEngineHolderRetriesAFailedStartWithANewClient(t *testing.T) {
	factory := newLifecycleFactory()
	factory.failures = 1
	holder := newEngineHolder(factory.create)

	_, _, err := holder.acquire(context.Background())
	require.Error(t, err, "the first start failed and must be reported")
	require.Equal(t, 1, factory.callCount())
	require.False(t, holder.stats().resident)
	require.EqualValues(t, 1, holder.stats().failures)

	client, generation, err := holder.acquire(context.Background())
	require.NoError(t, err, "the next demand must retry, not replay the cached failure")
	require.EqualValues(t, 1, generation)
	require.Equal(t, 2, factory.callCount())
	require.Same(t, factory.engineAt(0), client)
	require.True(t, holder.stats().resident)
}

// TestEngineHolderTeardownIsFinal pins "closed after Close" in both directions: a later demand gets
// net.ErrClosed WITHOUT starting anything, and the holder's counters do not move. The regression this
// catches is a close that only clears the current client, letting the next dial silently build a new
// engine after the outbound was torn down.
func TestEngineHolderTeardownIsFinal(t *testing.T) {
	factory := newLifecycleFactory()
	holder := newEngineHolder(factory.create)
	_, _, err := holder.acquire(context.Background())
	require.NoError(t, err)
	require.NoError(t, holder.close())

	_, _, err = holder.acquire(context.Background())
	require.ErrorIs(t, err, net.ErrClosed)
	require.Equal(t, 1, factory.callCount(), "a demand after Close started an engine")
	require.Nil(t, holder.current())
	require.False(t, holder.stats().resident)
}

// TestEngineHolderCloseDuringCreationRetiresTheLateEngine: the start finishes after Close. The
// engine must be closed exactly once and never published, and the demand must terminate - not
// receive a client that the outbound no longer believes in.
func TestEngineHolderCloseDuringCreationRetiresTheLateEngine(t *testing.T) {
	factory := newLifecycleFactory()
	factory.gate = make(chan struct{})
	factory.entered = make(chan struct{})
	holder := newEngineHolder(factory.create)

	result := make(chan error, 1)
	go func() {
		_, _, err := holder.acquire(context.Background())
		result <- err
	}()
	<-factory.entered
	require.NoError(t, holder.close(), "Close must not wait for the native start")
	close(factory.gate)

	require.ErrorIs(t, <-result, net.ErrClosed)
	require.Equal(t, 1, factory.callCount())
	require.Equal(t, 1, factory.engineAt(0).closeCount(), "the late engine must be released exactly once")
	require.Nil(t, holder.current(), "a retired engine is never published")
	require.EqualValues(t, 1, holder.stats().lateRetired)
	require.Zero(t, holder.stats().generations)
}

// TestEngineHolderWaiterLeavesOnItsOwnContext: the second demand waits for the first start and is
// cancelled. It must leave on its own context, not after the native start finishes - otherwise a
// cancelled CONNECT can be held for the whole engine start.
func TestEngineHolderWaiterLeavesOnItsOwnContext(t *testing.T) {
	factory := newLifecycleFactory()
	factory.gate = make(chan struct{})
	factory.entered = make(chan struct{})
	holder := newEngineHolder(factory.create)

	owner := make(chan struct{})
	go func() {
		defer close(owner)
		_, _, _ = holder.acquire(context.Background())
	}()
	<-factory.entered

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		_, _, err := holder.acquire(ctx)
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(2 * time.Second):
		close(factory.gate)
		<-owner
		t.Fatal("a cancelled waiter could not leave the engine start")
	}
	close(factory.gate)
	<-owner
	require.True(t, holder.stats().resident)
}

// TestIdleReleaseSparesALiveTunnel is the core MEM-01b safety property: with a tunnel open, the
// idle walk must not touch the engine, and the tunnel must still carry bytes afterwards. The old
// behaviour this contrasts with is "the engine is never released at all"; the wrong implementation
// it rules out is a one-shot count that closes the engine after sampling zero.
func TestIdleReleaseSparesALiveTunnel(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	conn, err := dialTestTunnel(t, outbound)
	require.NoError(t, err)
	require.Equal(t, 1, factory.callCount())
	engine := factory.engineAt(0)

	outbound.CloseIdleConnections()
	require.Zero(t, engine.closeCount(), "the idle walk closed an engine with an open tunnel")
	require.NotNil(t, outbound.primary.current())
	require.EqualValues(t, 0, outbound.primary.stats().releases)

	_, err = conn.Write([]byte("still-alive"))
	require.NoError(t, err, "the tunnel must survive the trim")

	require.NoError(t, conn.Close())
	outbound.CloseIdleConnections()
	require.Equal(t, 1, engine.closeCount(), "the idle engine must be released once the tunnel ended")
	require.Zero(t, engine.closedWhileInUse(), "the engine was closed while a tunnel was still open")
	require.Nil(t, outbound.primary.current())
	require.EqualValues(t, 1, outbound.primary.stats().releases)
	require.False(t, outbound.NativeContract().EngineResident)

	// And a released engine is not a broken node: the next demand builds a new generation and the
	// flow works.
	conn, err = dialTestTunnel(t, outbound)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.Equal(t, 2, factory.callCount(), "the next demand must rebuild the engine")
	require.EqualValues(t, 2, outbound.primary.stats().generations)
	require.Equal(t, 1, factory.engineAt(0).closeCount(), "the old generation must stay closed")
	require.Zero(t, factory.engineAt(1).closeCount(), "the new generation must not be closed by the old release")
}

// TestIdleReleaseRefusesWhileTheFirstDialIsStarting parks the first demand inside the native start
// and runs the idle walk: nothing is published yet, so the walk must be a no-op rather than racing
// the start by closing what is about to be published.
func TestIdleReleaseRefusesWhileTheFirstDialIsStarting(t *testing.T) {
	factory := newLifecycleFactory()
	factory.gate = make(chan struct{})
	factory.entered = make(chan struct{})
	outbound := newEngineTestOutbound(factory)

	dialDone := make(chan error, 1)
	go func() {
		conn, err := dialTestTunnel(t, outbound)
		if conn != nil {
			_ = conn.Close()
		}
		dialDone <- err
	}()
	<-factory.entered

	outbound.CloseIdleConnections()
	require.EqualValues(t, 0, outbound.primary.stats().releases)
	require.Equal(t, 1, factory.callCount())

	close(factory.gate)
	require.NoError(t, <-dialDone)
	outbound.CloseIdleConnections()
	require.EqualValues(t, 1, outbound.primary.stats().releases)
	require.Nil(t, outbound.primary.current())
}

// TestIdleReleaseRefusesWhileADialIsInFlight parks a dial inside the engine's DialEarly - after
// admission, before the connection exists - and runs the idle walk. The engine must stay. This is
// the deterministic form of "release must not cut the dial that is being used"; the stochastic
// version runs in TestConcurrentIdleWalksAndDialsNeverFail.
func TestIdleReleaseRefusesWhileADialIsInFlight(t *testing.T) {
	factory := newLifecycleFactory()
	engine := &fakeLifecycleEngine{entered: make(chan struct{}), gate: make(chan struct{})}
	factory.next = engine
	outbound := newEngineTestOutbound(factory)

	dialDone := make(chan error, 1)
	go func() {
		conn, err := dialTestTunnel(t, outbound)
		if conn != nil {
			_ = conn.Close()
		}
		dialDone <- err
	}()
	<-engine.entered

	outbound.CloseIdleConnections()
	require.Zero(t, engine.closeCount(), "the idle walk closed the engine under an in-flight dial")
	require.EqualValues(t, 0, outbound.primary.stats().releases)

	close(engine.gate)
	require.NoError(t, <-dialDone)
}

// TestIdleReleaseNeverStartsAnEngine pins the "it must not dial" half of the IdleConnectionReleaser
// contract: on a cold node the walk is a no-op.
func TestIdleReleaseNeverStartsAnEngine(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	outbound.CloseIdleConnections()
	outbound.CloseIdleConnections()
	require.Zero(t, factory.callCount())
	require.Nil(t, outbound.Client())
	require.Zero(t, outbound.NativeContract().EngineGenerations)
}

// TestTeardownIsFinalForTheOutbound covers the outbound-level order: shutdown closes the engine and
// marks the node closed BEFORE any engine work, and a dial afterwards is refused without starting
// anything. The regression: a lazily started engine that revives after scope.Close.
func TestTeardownIsFinalForTheOutbound(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)
	conn, err := dialTestTunnel(t, outbound)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	require.NoError(t, outbound.shutdown())
	require.Equal(t, 1, factory.engineAt(0).closeCount())
	require.Nil(t, outbound.primary.current())

	_, err = dialTestTunnel(t, outbound)
	require.ErrorIs(t, err, net.ErrClosed)
	require.Equal(t, 1, factory.callCount(), "a dial after shutdown started a new engine")
	require.NoError(t, outbound.shutdown(), "shutdown is idempotent")
	require.Equal(t, 1, factory.engineAt(0).closeCount())
}

// TestAStartFailureFailsTheDialAndTheNextDialRetries pins the behaviour the operator sees: the flow
// that hit the failed start fails with the native error (not a silent no-op), and the next flow
// tries again.
func TestAStartFailureFailsTheDialAndTheNextDialRetries(t *testing.T) {
	factory := newLifecycleFactory()
	factory.failures = 1
	outbound := newEngineTestOutbound(factory)

	_, err := dialTestTunnel(t, outbound)
	require.Error(t, err)
	require.Contains(t, err.Error(), "native engine start failed")
	require.Equal(t, 1, factory.callCount())

	conn, err := dialTestTunnel(t, outbound)
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.Equal(t, 2, factory.callCount())
	require.EqualValues(t, 1, outbound.primary.stats().generations)
	require.EqualValues(t, 1, outbound.primary.stats().failures)
}

// TestInterfaceUpdatedOnAColdOutboundStartsNothing: a network change is a path event, not a demand.
// It must clear the pool and the fallback window of the engine that exists, and do nothing at all
// when none does. The regression this catches: routing "close the pool" through acquire.
func TestInterfaceUpdatedOnAColdOutboundStartsNothing(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	outbound.InterfaceUpdated(context.Background())
	require.Zero(t, factory.callCount())
	require.Nil(t, outbound.primary.current())

	conn, err := dialTestTunnel(t, outbound)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	outbound.InterfaceUpdated(context.Background())
	require.Equal(t, 1, factory.engineAt(0).closeAll, "the resident engine's pool must be reset")
	require.Equal(t, 1, factory.callCount(), "InterfaceUpdated must not rebuild the engine")
}

// TestEnsureClientStartsOneGeneration is the tooling door: it starts on demand, is idempotent, and
// does not create a second generation on the second call.
func TestEnsureClientStartsOneGeneration(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	require.Nil(t, outbound.Client())
	_, err := outbound.EnsureClient(context.Background())
	require.Error(t, err, "the fake is not a *cronet.NaiveClient; the start itself must succeed")
	require.Equal(t, 1, factory.callCount())
	require.EqualValues(t, 1, outbound.primary.stats().generations)

	outbound.EnsureClient(context.Background())
	require.Equal(t, 1, factory.callCount(), "EnsureClient rebuilt a resident engine")
}

// TestRepeatedIdleWalksDoNotRebuild: the walks are periodic. Releasing an already empty slot must
// not create anything, and must not count a release it did not perform.
func TestRepeatedIdleWalksDoNotRebuild(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)
	conn, err := dialTestTunnel(t, outbound)
	require.NoError(t, err)
	require.NoError(t, conn.Close())

	for range 5 {
		outbound.CloseIdleConnections()
	}
	require.Equal(t, 1, factory.callCount())
	require.EqualValues(t, 1, outbound.primary.stats().releases)
	require.Equal(t, 1, factory.engineAt(0).closeCount())
}

// TestConcurrentIdleWalksAndDialsNeverFail is the stochastic admission test: dials and idle walks
// run at the same time, and every dial must succeed with exactly one engine started. A release that
// sampled "nothing in use" outside the admission lock would close the engine between a dial's
// admission and its DialEarly; this fake returns net.ErrClosed in that case, so the failure mode is
// a failed dial rather than a silently broken tunnel.
func TestConcurrentIdleWalksAndDialsNeverFail(t *testing.T) {
	for round := 0; round < 64; round++ {
		factory := newLifecycleFactory()
		outbound := newEngineTestOutbound(factory)
		start := make(chan struct{})
		var waitGroup sync.WaitGroup

		waitGroup.Add(1)
		go func() {
			defer waitGroup.Done()
			<-start
			outbound.CloseIdleConnections()
		}()
		const dialers = 16
		dialErrors := make(chan error, dialers)
		for index := 0; index < dialers; index++ {
			waitGroup.Add(1)
			go func() {
				defer waitGroup.Done()
				<-start
				conn, err := dialTestTunnel(t, outbound)
				if err != nil {
					dialErrors <- err
					return
				}
				_, _ = conn.Write([]byte("admission"))
				_ = conn.Close()
			}()
		}
		close(start)
		waitGroup.Wait()
		close(dialErrors)
		for err := range dialErrors {
			t.Fatalf("round %d: a dial failed while the idle walk ran: %v", round, err)
		}
		// The walk may legitimately land BETWEEN two dials: the first flow ends, the engine becomes
		// idle, the walk releases it, and a later dial rebuilds it. That is the on-demand shape, not
		// a bug. What must never happen is a dial failing because the engine was released under it -
		// which is exactly what the fake reports as net.ErrClosed - so the assertion below is about
		// progress and the final state rather than a fixed generation count.
		require.NotZero(t, factory.callCount(),
			"round %d: no dial ever started an engine", round)
		require.LessOrEqual(t, factory.callCount(), dialers,
			"round %d: more engine starts (%d) than dials (%d)", round, factory.callCount(), dialers)
		for _, engine := range factory.allEngines() {
			require.Zero(t, engine.closedWhileInUse(),
				"round %d: an engine was closed while one of its tunnels was still open", round)
		}
		outbound.CloseIdleConnections()
		require.Nil(t, outbound.primary.current(), "round %d: the idle outbound kept its engine", round)
	}
}

// TestNativeContractReportsTheLazyState is the diagnostics contract: before any demand the runtime
// half is empty and explicitly not resident, and it fills in once an engine is published. The old
// code read Engine().Version() at Start, which an unstarted engine cannot answer.
func TestNativeContractReportsTheLazyState(t *testing.T) {
	factory := newLifecycleFactory()
	outbound := newEngineTestOutbound(factory)

	contract := outbound.NativeContract()
	require.False(t, contract.EngineResident)
	require.Empty(t, contract.EngineVersion)
	require.Zero(t, contract.EngineGenerations)
	require.Zero(t, factory.callCount(), "reading the contract started an engine")

	conn, err := dialTestTunnel(t, outbound)
	require.NoError(t, err)
	contract = outbound.NativeContract()
	require.True(t, contract.EngineResident)
	require.EqualValues(t, 1, contract.EngineGenerations)
	require.NoError(t, conn.Close())

	outbound.CloseIdleConnections()
	contract = outbound.NativeContract()
	require.False(t, contract.EngineResident)
	require.Empty(t, contract.EngineVersion)
	require.EqualValues(t, 1, contract.EngineGenerations,
		"the generation history must survive an idle release")
}
