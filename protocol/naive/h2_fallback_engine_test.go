//go:build with_naive_outbound

package naive

import (
	"context"
	"errors"
	"net"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/cronet-go"
	"github.com/sagernet/sing/common/logger"
	M "github.com/sagernet/sing/common/metadata"

	"github.com/stretchr/testify/require"
)

// The engine-level H2 fallback client: lazy creation, reuse, failure handling,
// close, and the two places it is used instead of the per-request H2 choice.

type fakeH2Client struct {
	access       sync.Mutex
	dialEarly    int
	dialWithQUIC []bool
	closed       int
	closedConns  int
	dialErr      error
	// closeAllGate, when non-nil, holds CloseAllConnections until it is closed, so a test can park a
	// native call inside the engine and then ask the lifecycle to release it.
	closeAllGate    chan struct{}
	closeAllEntered chan struct{}
	closeAllOnce    sync.Once
}

func (c *fakeH2Client) DialEarly(context.Context, M.Socksaddr) (cronet.NaiveConn, error) {
	c.access.Lock()
	c.dialEarly++
	c.access.Unlock()
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	return &fakeNaiveConn{}, nil
}

func (c *fakeH2Client) DialEarlyWithQUIC(_ context.Context, _ M.Socksaddr, forceQUIC bool) (cronet.NaiveConn, error) {
	c.access.Lock()
	c.dialWithQUIC = append(c.dialWithQUIC, forceQUIC)
	c.access.Unlock()
	if c.dialErr != nil {
		return nil, c.dialErr
	}
	return &fakeNaiveConn{}, nil
}

func (c *fakeH2Client) Close() error {
	c.access.Lock()
	c.closed++
	c.access.Unlock()
	return nil
}

func (c *fakeH2Client) CloseAllConnections() {
	c.access.Lock()
	c.closedConns++
	c.access.Unlock()
	if c.closeAllEntered != nil {
		c.closeAllOnce.Do(func() { close(c.closeAllEntered) })
	}
	if c.closeAllGate != nil {
		<-c.closeAllGate
	}
}

func (c *fakeH2Client) earlyDials() int {
	c.access.Lock()
	defer c.access.Unlock()
	return c.dialEarly
}

// engineCount reports how many times this fake was closed, under the same lock the production
// close path would need.
func (c *fakeH2Client) closeCount() int {
	c.access.Lock()
	defer c.access.Unlock()
	return c.closed
}

func (c *fakeH2Client) quicChoices() []bool {
	c.access.Lock()
	defer c.access.Unlock()
	return append([]bool(nil), c.dialWithQUIC...)
}

// h2EngineFactory is the fallback slot's create function plus the two events a lifecycle test needs
// to control: "the native start has begun" and "the native start may finish".
type h2EngineFactory struct {
	access      sync.Mutex
	engines     []*fakeH2Client
	entered     chan struct{}
	enteredOnce sync.Once
	gate        chan struct{}
}

func (f *h2EngineFactory) create() (naiveH2Client, error) {
	if f.entered != nil {
		f.enteredOnce.Do(func() { close(f.entered) })
	}
	if f.gate != nil {
		<-f.gate
	}
	engine := &fakeH2Client{}
	f.access.Lock()
	f.engines = append(f.engines, engine)
	f.access.Unlock()
	return engine, nil
}

func (f *h2EngineFactory) engineAt(index int) *fakeH2Client {
	f.access.Lock()
	defer f.access.Unlock()
	return f.engines[index]
}

func (f *h2EngineFactory) count() int {
	f.access.Lock()
	defer f.access.Unlock()
	return len(f.engines)
}

func TestH2FallbackClientCreatesOneEngineUnderConcurrency(t *testing.T) {
	var creates atomic.Int32
	engine := &fakeH2Client{}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		creates.Add(1)
		return engine, nil
	})

	var (
		wg      sync.WaitGroup
		access  sync.Mutex
		results []naiveH2Client
		errs    []error
	)
	for index := 0; index < 32; index++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			client, err := fallback.get()
			access.Lock()
			results = append(results, client)
			errs = append(errs, err)
			access.Unlock()
		}()
	}
	wg.Wait()
	require.EqualValues(t, 1, creates.Load(), "concurrent first use must build one engine")
	require.Len(t, results, 32)
	for index := range errs {
		require.NoError(t, errs[index])
		require.Same(t, engine, results[index])
	}
}

func TestH2FallbackClientCreationFailureIsRetried(t *testing.T) {
	var attempts atomic.Int32
	engine := &fakeH2Client{}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		if attempts.Add(1) == 1 {
			return nil, errors.New("native engine unavailable")
		}
		return engine, nil
	})

	_, err := fallback.get()
	require.Error(t, err)
	client, err := fallback.get()
	require.NoError(t, err)
	require.Same(t, engine, client)
	require.EqualValues(t, 2, attempts.Load(), "a creation failure must not be cached")
}

func TestH2FallbackClientClose(t *testing.T) {
	engine := &fakeH2Client{}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) { return engine, nil })
	_, err := fallback.get()
	require.NoError(t, err)
	require.NoError(t, fallback.Close())
	require.Equal(t, 1, engine.closed)
	require.NoError(t, fallback.Close(), "Close is idempotent")
	require.Equal(t, 1, engine.closed)
	_, err = fallback.get()
	require.Error(t, err, "a closed fallback client must not create a new engine")
	require.Zero(t, engine.closedConns)
}

func TestDialNaiveH2PrefersTheEngineLevelClient(t *testing.T) {
	primary := newScriptedClient()
	engine := &fakeH2Client{}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) { return engine, nil })

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Equal(t, 1, engine.earlyDials(), "the engine-level client owns the H2 attempt")
	require.Empty(t, primary.recorded(), "the primary client must not be used")
}

func TestDialNaiveH2FallsBackToThePerRequestChoice(t *testing.T) {
	primary := newScriptedClient()
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		return nil, errors.New("no second engine")
	})

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Equal(t, []bool{false}, primary.recorded(),
		"without a second engine the previous per-request H2 choice is used")
}

func TestFallbackPathUsesTheEngineLevelH2Client(t *testing.T) {
	primary := newScriptedClient()
	primary.dial[true] = cronet.NetErrorQUICHandshakeFailed
	engine := &fakeH2Client{}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) { return engine, nil })

	conn, err := dialNaiveWithH3Fallback(context.Background(), primary, &h3Fallback{}, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Equal(t, []bool{true}, primary.recorded(), "only the H3 attempt belongs to the primary client")
	require.Equal(t, 1, engine.earlyDials(), "the retry is the engine-level H2 client's")
}

func TestFallbackPathWithoutEngineKeepsThePerRequestChoice(t *testing.T) {
	primary := newScriptedClient()
	primary.dial[true] = cronet.NetErrorQUICHandshakeFailed

	conn, err := dialNaiveWithH3Fallback(context.Background(), primary, &h3Fallback{}, nil, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NotNil(t, conn)
	require.Equal(t, []bool{true, false}, primary.recorded())
}

// TestDialNaiveH2ClosedFallbackTerminatesWithoutPrimary is the review's P1: a
// closed owner must terminate the retry, never dispatch a CONNECT on the primary
// engine just because the second engine is gone.
func TestDialNaiveH2ClosedFallbackTerminatesWithoutPrimary(t *testing.T) {
	primary := newScriptedClient()
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		return &fakeH2Client{}, nil
	})
	require.NoError(t, fallback.Close())

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	if conn != nil {
		_ = conn.Close()
	}
	require.ErrorIs(t, err, errH2FallbackClosed)
	require.Empty(t, primary.recorded(), "shutdown must not dispatch a CONNECT on the primary engine")
}

// TestCanceledWaiterLeavesTheCreationWait is the review's P2: the first request
// starts the native engine, a second CONNECT waits for it and is cancelled. The
// waiter must leave on its own context, not after the engine start finishes.
func TestCanceledWaiterLeavesTheCreationWait(t *testing.T) {
	primary := newScriptedClient()
	entered := make(chan struct{})
	release := make(chan struct{})
	var once sync.Once
	unblock := func() { once.Do(func() { close(release) }) }
	defer unblock()
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		close(entered)
		<-release
		return &fakeH2Client{}, nil
	})
	t.Cleanup(func() { _ = fallback.Close() })

	owner := make(chan struct{})
	go func() {
		defer close(owner)
		_, _ = fallback.get()
	}()
	<-entered

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() {
		conn, err := dialNaiveH2(ctx, primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
		if conn != nil {
			_ = conn.Close()
		}
		done <- err
	}()
	cancel()
	select {
	case err := <-done:
		require.ErrorIs(t, err, context.Canceled)
	case <-time.After(200 * time.Millisecond):
		unblock()
		<-owner
		<-done
		t.Fatal("a cancelled fallback waiter could not leave the lazy-engine initialization")
	}
	require.Empty(t, primary.recorded(), "a cancelled fallback must not dispatch on the primary engine")

	unblock()
	<-owner
	require.NotNil(t, fallback.peek(), "the owner's creation still publishes its engine")
}

// TestCloseDuringCreationReleasesTheLateEngine: the owner closes while the engine
// is being built. The result is retired - never published, closed exactly once -
// and every later caller gets the terminating error.
func TestCloseDuringCreationReleasesTheLateEngine(t *testing.T) {
	primary := newScriptedClient()
	entered := make(chan struct{})
	release := make(chan struct{})
	engine := &fakeH2Client{}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		close(entered)
		<-release
		return engine, nil
	})
	done := make(chan error, 1)
	go func() {
		_, err := fallback.get()
		done <- err
	}()
	<-entered
	require.NoError(t, fallback.Close(), "Close returns while the engine is still starting")
	close(release)
	require.ErrorIs(t, <-done, errH2FallbackClosed)
	require.Equal(t, 1, engine.closed, "the late engine is released exactly once")
	require.Nil(t, fallback.peek(), "a retired engine is never published")
	require.NoError(t, fallback.Close(), "Close stays idempotent")

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	if conn != nil {
		_ = conn.Close()
	}
	require.ErrorIs(t, err, errH2FallbackClosed)
	require.Empty(t, primary.recorded())
}

// The MEM-01c half: a fallback engine that has been used is destroyed once its last tunnel ends,
// and the next fallback builds a new generation. These tests are the counterexample to the previous
// shape, where the second engine lived until Outbound.Close: a node that fell back once kept two
// Chromium network stacks for the rest of the process life.

// TestH2FallbackIdleReleaseWaitsForTheLastTunnel: the release is refused while the CONNECT that
// acquired the engine is open, and honours the close of that CONNECT. A release that only counted
// "creation finished" would close the engine under the very flow that triggered the fallback.
func TestH2FallbackIdleReleaseWaitsForTheLastTunnel(t *testing.T) {
	primary := newScriptedClient()
	factory := &h2EngineFactory{}
	fallback := newH2FallbackClient(factory.create)

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.Equal(t, 1, factory.count())
	engine := factory.engineAt(0)

	require.False(t, fallback.releaseIdle(), "a release while a fallback tunnel is open must be refused")
	require.Zero(t, engine.closeCount(), "the fallback engine was closed under a live tunnel")
	require.NotNil(t, fallback.peek())

	require.NoError(t, conn.Close())
	require.True(t, fallback.releaseIdle())
	require.Equal(t, 1, engine.closeCount(), "the idle fallback engine must be released exactly once")
	require.Nil(t, fallback.peek())
	require.False(t, fallback.releaseIdle(), "an empty slot must not report a second release")
	require.Equal(t, 1, engine.closeCount())
}

// TestH2FallbackRebuildsAfterAnIdleRelease is the "and it still works" half: the next fallback
// creates a new engine, the old generation stays closed, and the old close does not disturb the new
// one. The failure this rules out is a released slot that cannot be re-created (the flow would stay
// on the primary engine forever, or fail) or a generation mix-up where the new CONNECT lands on the
// closed engine.
func TestH2FallbackRebuildsAfterAnIdleRelease(t *testing.T) {
	primary := newScriptedClient()
	factory := &h2EngineFactory{}
	fallback := newH2FallbackClient(factory.create)

	firstConn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NoError(t, firstConn.Close())
	require.True(t, fallback.releaseIdle())
	first := factory.engineAt(0)
	require.Equal(t, 1, first.closeCount())

	secondConn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.Equal(t, 2, factory.count(), "the next fallback must build a new engine")
	second := factory.engineAt(1)
	require.Same(t, second, fallback.peek())
	require.Equal(t, 1, second.earlyDials(), "the new CONNECT must use the new generation")
	require.Zero(t, second.closeCount(), "closing the old generation must not touch the new one")
	require.Equal(t, 1, first.closeCount(), "the old generation is closed exactly once")
	require.NoError(t, secondConn.Close())

	stats := fallback.stats()
	require.EqualValues(t, 2, stats.generations)
	require.EqualValues(t, 1, stats.releases)
	require.True(t, stats.resident)
}

// TestH2FallbackReleaseRefusesWhileCreationIsInFlight: the release runs while the native start is
// still running. Publishing and releasing must not interleave - the start's own demand is holding
// the engine it is about to publish, so the walk must be a no-op.
func TestH2FallbackReleaseRefusesWhileCreationIsInFlight(t *testing.T) {
	primary := newScriptedClient()
	factory := &h2EngineFactory{entered: make(chan struct{}), gate: make(chan struct{})}
	fallback := newH2FallbackClient(factory.create)

	type dialResult struct {
		conn net.Conn
		err  error
	}
	result := make(chan dialResult, 1)
	go func() {
		conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
		result <- dialResult{conn: conn, err: err}
	}()
	<-factory.entered

	require.False(t, fallback.releaseIdle(), "the release ran while the engine was still starting")
	require.Zero(t, fallback.stats().releases)

	close(factory.gate)
	completed := <-result
	require.NoError(t, completed.err)
	require.NoError(t, completed.conn.Close())
	require.True(t, fallback.releaseIdle())
	require.Equal(t, 1, factory.engineAt(0).closeCount())
}

// TestH2FallbackRepeatedIdleWalksDoNotRebuild: the walks are periodic, and a release on an empty
// slot must not create work. A create-on-release confusion is what turns a periodic trim into a
// handshake storm.
func TestH2FallbackRepeatedIdleWalksDoNotRebuild(t *testing.T) {
	primary := newScriptedClient()
	factory := &h2EngineFactory{}
	fallback := newH2FallbackClient(factory.create)

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.True(t, fallback.releaseIdle())

	for range 5 {
		require.False(t, fallback.releaseIdle())
	}
	require.Equal(t, 1, factory.count(), "an idle walk rebuilt the fallback engine")
	require.Equal(t, 1, factory.engineAt(0).closeCount())
	require.EqualValues(t, 1, fallback.stats().releases)
}

// TestH2FallbackCloseAfterAnIdleReleaseStaysFinal: a released engine must not make Close revive it,
// and a dial after Close must terminate without creating a third generation.
func TestH2FallbackCloseAfterAnIdleReleaseStaysFinal(t *testing.T) {
	primary := newScriptedClient()
	factory := &h2EngineFactory{}
	fallback := newH2FallbackClient(factory.create)

	conn, err := dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	require.NoError(t, err)
	require.NoError(t, conn.Close())
	require.True(t, fallback.releaseIdle())

	require.NoError(t, fallback.Close())
	require.NoError(t, fallback.Close(), "Close is idempotent")
	require.False(t, fallback.releaseIdle())

	conn, err = dialNaiveH2(context.Background(), primary, fallback, logger.NOP(), M.ParseSocksaddr("example.com:443"))
	if conn != nil {
		_ = conn.Close()
	}
	require.ErrorIs(t, err, errH2FallbackClosed)
	require.Equal(t, 1, factory.count(), "a dial after Close built an engine")
	require.Empty(t, primary.recorded(), "shutdown must not dispatch on the primary engine")
}
