package mieru

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"

	mieruclient "github.com/enfein/mieru/v3/apis/client"
	"github.com/enfein/mieru/v3/pkg/stderror"
	"github.com/stretchr/testify/require"
)

type timeoutTestError struct{}

func (timeoutTestError) Error() string   { return "i/o timeout" }
func (timeoutTestError) Timeout() bool   { return true }
func (timeoutTestError) Temporary() bool { return true }

func TestFallbackSelectorPrimaryAndTargetFailure(t *testing.T) {
	now := time.Unix(1000, 0)
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return now }

	choice, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackPrimary, choice)
	require.False(t, probe)

	selector.report(1, fallbackPrimary, false, dialSuccess)
	snapshot := selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.False(t, snapshot.Probing)
	require.Zero(t, snapshot.PrimaryFailure)

	// A target refusal proves the proxy transport is healthy and must not
	// start a cooldown or change the preference.
	selector.report(1, fallbackPrimary, false, dialTargetFailure)
	snapshot = selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.True(t, snapshot.PrimaryUntil.IsZero())
}

func TestFallbackSelectorCooldownAndSingleFlightProbe(t *testing.T) {
	now := time.Unix(2000, 0)
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return now }
	selector.cooldown = 30 * time.Second

	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	snapshot := selector.snapshot()
	require.Equal(t, fallbackSecondary, snapshot.Preferred)
	require.Equal(t, uint64(1), snapshot.PrimaryFailure)
	require.Equal(t, now.Add(30*time.Second), snapshot.PrimaryUntil)

	now = now.Add(10 * time.Second)
	choice, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackSecondary, choice)
	require.False(t, probe)

	now = now.Add(20 * time.Second)
	choice, probe, ok = selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackPrimary, choice)
	require.True(t, probe, "the first business request after cooldown becomes the single recovery probe")

	choice, probe, ok = selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackSecondary, choice)
	require.False(t, probe, "other concurrent requests must stay on the secondary while the probe runs")

	// The probe failed at the transport layer: cooldown is extended, not reset
	// to the initial instant.
	now = now.Add(5 * time.Second)
	selector.report(1, fallbackPrimary, true, dialTransportFailure)
	snapshot = selector.snapshot()
	require.Equal(t, fallbackSecondary, snapshot.Preferred)
	require.Equal(t, uint64(2), snapshot.PrimaryFailure)
	require.Equal(t, now.Add(60*time.Second), snapshot.PrimaryUntil)
	require.False(t, snapshot.Probing)
}

func TestFallbackSelectorProbeRecoveryAndTargetReply(t *testing.T) {
	now := time.Unix(3000, 0)
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return now }
	selector.baseCooldown = 10 * time.Second
	selector.cooldown = 10 * time.Second

	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	now = now.Add(10 * time.Second)
	choice, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackPrimary, choice)
	require.True(t, probe)

	// A successful handshake on the probe restores primary preference.
	selector.report(1, fallbackPrimary, true, dialSuccess)
	choice, probe, ok = selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackPrimary, choice)
	require.False(t, probe)
	require.True(t, selector.snapshot().PrimaryUntil.IsZero())

	// A target reply also proves the transport is healthy.
	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	now = now.Add(10 * time.Second)
	choice, probe, ok = selector.choose(1)
	require.True(t, ok)
	require.True(t, probe)
	selector.report(1, fallbackPrimary, true, dialTargetFailure)
	require.Equal(t, fallbackPrimary, selector.snapshot().Preferred)
}

func TestFallbackSelectorProbeCancellationAndGeneration(t *testing.T) {
	now := time.Unix(4000, 0)
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return now }
	selector.baseCooldown = 10 * time.Second
	selector.cooldown = 10 * time.Second

	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	now = now.Add(10 * time.Second)
	_, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.True(t, probe)

	// A caller cancellation does not publish a transport result, but it must
	// release the probe latch so a later request can try again.
	selector.report(1, fallbackPrimary, true, dialCallerCancel)
	require.False(t, selector.snapshot().Probing)
	choice, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackPrimary, choice)
	require.True(t, probe)

	// A completion from generation 1 must not change generation 2.
	selector.reset(2)
	require.Equal(t, uint64(2), selector.snapshot().Generation)
	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	require.Equal(t, fallbackPrimary, selector.snapshot().Preferred)
	require.Equal(t, uint64(2), selector.snapshot().Generation)
	_, _, ok = selector.choose(1)
	require.False(t, ok, "a stale generation may not choose a transport")

	selector.close()
	_, _, ok = selector.choose(2)
	require.False(t, ok)
}

func TestClassifyDialError(t *testing.T) {
	canceledCtx, cancelCanceled := context.WithCancel(context.Background())
	cancelCanceled()
	expiredCtx, cancelExpired := context.WithDeadline(context.Background(), time.Now().Add(-time.Second))
	cancelExpired()
	testCases := []struct {
		name string
		ctx  context.Context
		err  error
		want dialFailureClass
	}{
		{"success", context.Background(), nil, dialSuccess},
		{"canceled", canceledCtx, errors.New("anything"), dialCallerCancel},
		{"deadline", expiredCtx, errors.New("anything"), dialCallerDeadline},
		{"client stopped", context.Background(), mieruclient.ErrClientIsNotRunning, dialLocalFailure},
		{"dns", context.Background(), &net.DNSError{Err: "no such host", Name: "example.com"}, dialEndpointFailure},
		{"target reply", context.Background(), errors.New("server returned socks5 error code 1"), dialTargetFailure},
		{"dial refused", context.Background(), errors.New("NewTCPUnderlay() failed: DialContext() failed: dial tcp 127.0.0.1:1: connect: connection refused"), dialTransportFailure},
		{"write failure", context.Background(), errors.New("failed to write socks5 connection request to the server: broken pipe"), dialTransportFailure},
		{"handshake timeout", context.Background(), fmt.Errorf("failed to read socks5 connection response from the server: %w", timeoutTestError{}), dialTransportFailure},
		{"reset", context.Background(), errors.New("failed to read socks5 connection response from the server: read tcp: connection reset by peer"), dialTransportFailure},
		{"bare eof is ambiguous", context.Background(), fmt.Errorf("failed to read socks5 connection response from the server: %w", io.EOF), dialAmbiguousFailure},
		{"unknown is ambiguous", context.Background(), errors.New("something else"), dialAmbiguousFailure},
		{"typed network", context.Background(), stderror.WrapErrorWithType(errors.New("wire failure"), stderror.NETWORK_ERROR), dialTransportFailure},
	}
	for _, testCase := range testCases {
		t.Run(testCase.name, func(t *testing.T) {
			require.Equal(t, testCase.want, classifyDialError(testCase.ctx, testCase.err, mieruTransport{tcp: true}, nil))
		})
	}
	// Linux surfaces an unreachable UDP peer as a bare EOF. A UDP primary
	// cannot use that value for the TCP authentication/server-close ambiguity.
	require.Equal(t, dialTransportFailure, classifyDialError(
		context.Background(),
		fmt.Errorf("failed to read socks5 connection response from the server: %w", io.EOF),
		mieruTransport{udp: true},
		nil,
	))
}

type fakeClient struct {
	dialFunc func(context.Context, net.Addr) (net.Conn, error)
	dials    int
	running  bool
	startErr error
}

func (c *fakeClient) Load() (*mieruclient.ClientConfig, error) {
	return nil, mieruclient.ErrNoClientConfig
}
func (c *fakeClient) Store(*mieruclient.ClientConfig) error { return nil }
func (c *fakeClient) Start() error {
	if c.startErr != nil {
		return c.startErr
	}
	c.running = true
	return nil
}
func (c *fakeClient) Stop() error     { c.running = false; return nil }
func (c *fakeClient) IsRunning() bool { return c.running }
func (c *fakeClient) DialContext(ctx context.Context, address net.Addr) (net.Conn, error) {
	c.dials++
	if c.dialFunc == nil {
		return nil, errors.New("no fake dial result")
	}
	return c.dialFunc(ctx, address)
}

func fakeRuntimeForTest(label string, client *fakeClient) *transportRuntime {
	return &transportRuntime{label: label, transport: mieruTransport{tcp: true}, client: client}
}

// earlyHandshakeTestConn models the SDK EarlyConn returned by handshake_mode
// no_wait: DialContext has succeeded, but the SOCKS5 exchange has not run.
type earlyHandshakeTestConn struct {
	*closeTrackingConn
}

func (c *earlyHandshakeTestConn) NeedHandshake() bool { return true }

// TestFallbackRejectsUnverifiedEarlyConnection covers the state-machine
// backstop for handshake_mode no_wait. Configuration validation rejects that
// combination, but a runtime handed an EarlyConn must still never let the
// selector record a transport success before the handshake completed: the
// connection is closed and classified as a local configuration failure, and
// the primary preference/cooldown state stays untouched.
func TestFallbackRejectsUnverifiedEarlyConnection(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	var closed atomic.Int32
	primary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return &earlyHandshakeTestConn{closeTrackingConn: &closeTrackingConn{Conn: clientConn, closed: &closed}}, nil
	}}
	secondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		t.Fatal("an unverified early connection must not trigger a fallback attempt")
		return nil, nil
	}}
	selector := newFallbackSelector(1)
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.64:80"), N.NetworkTCP)
	require.NoError(t, err)

	conn, err := outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
	require.Nil(t, conn)
	require.Error(t, err)
	require.Contains(t, err.Error(), "early connection before its handshake completed")
	require.Equal(t, int32(1), closed.Load(), "the unverified early connection must be closed")
	require.Equal(t, 1, primary.dials)
	require.Zero(t, secondary.dials)

	snapshot := selector.snapshot()
	require.Equal(t, fallbackPrimary, snapshot.Preferred)
	require.Zero(t, snapshot.PrimaryFailure)
	require.Zero(t, snapshot.SecondaryWins)
	require.False(t, snapshot.Probing)
}

func TestFallbackTargetRefusalDoesNotTrySecondary(t *testing.T) {
	primary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, errors.New("server returned socks5 error code 1")
	}}
	secondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		t.Fatal("target refusal must not trigger the secondary transport")
		return nil, nil
	}}
	selector := newFallbackSelector(1)
	outboundInstance := &Outbound{logger: nopLogger()}
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.60:80"), N.NetworkTCP)
	require.NoError(t, err)

	_, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
	require.Error(t, err)
	require.Equal(t, 1, primary.dials)
	require.Zero(t, secondary.dials)
	require.Equal(t, fallbackPrimary, selector.snapshot().Preferred)
}

func TestFallbackBothSilentFailuresDoNotLeaveSecondaryPreferred(t *testing.T) {
	primary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: %w", timeoutTestError{})
	}}
	secondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: %w", timeoutTestError{})
	}}
	selector := newFallbackSelector(1)
	outboundInstance := &Outbound{logger: nopLogger()}
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.61:80"), N.NetworkTCP)
	require.NoError(t, err)

	_, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary), selector, 1)
	require.Error(t, err)
	require.Equal(t, 1, primary.dials)
	require.Equal(t, 1, secondary.dials)
	require.Equal(t, fallbackPrimary, selector.snapshot().Preferred,
		"two silent handshakes must not be published as a durable transport preference")
}

func TestFallbackSelectorAmbiguousProbeBacksOff(t *testing.T) {
	now := time.Unix(4500, 0)
	selector := newFallbackSelector(1)
	selector.now = func() time.Time { return now }
	selector.cooldown = 10 * time.Second
	selector.baseCooldown = 10 * time.Second

	selector.report(1, fallbackPrimary, false, dialTransportFailure)
	now = now.Add(10 * time.Second)
	_, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.True(t, probe)
	selector.report(1, fallbackPrimary, true, dialAmbiguousFailure)

	snapshot := selector.snapshot()
	require.Equal(t, fallbackSecondary, snapshot.Preferred)
	require.False(t, snapshot.Probing)
	require.True(t, snapshot.PrimaryUntil.After(now),
		"a silent probe must extend the cooldown instead of allowing a probe on every request")

	choice, probe, ok := selector.choose(1)
	require.True(t, ok)
	require.Equal(t, fallbackSecondary, choice)
	require.False(t, probe)
}

func TestTransportRuntimeClosesConnectionReturnedWithHandshakeError(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	var closed atomic.Int32
	client := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return &closeTrackingConn{Conn: clientConn, closed: &closed}, fmt.Errorf(
			"failed to read socks5 connection response from the server: %w", io.EOF)
	}}
	runtime := fakeRuntimeForTest("primary", client)
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.62:80"), N.NetworkTCP)
	require.NoError(t, err)

	conn, class, err := runtime.dial(context.Background(), context.Background(), spec)
	require.Nil(t, conn)
	require.Error(t, err)
	require.Equal(t, dialAmbiguousFailure, class)
	require.Equal(t, int32(1), closed.Load(),
		"the SDK returns a live connection together with a handshake error; dropping it leaks a session")
}

func BenchmarkFallbackSelectorChooseReport(b *testing.B) {
	selector := newFallbackSelector(1)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		choice, probe, ok := selector.choose(1)
		if !ok || choice != fallbackPrimary || probe {
			b.Fatal("unexpected selector state")
		}
		selector.report(1, choice, probe, dialSuccess)
	}
}

func TestOutboundStartRollsBackBothRuntimesOnSecondaryFailure(t *testing.T) {
	primaryClient := &fakeClient{}
	secondaryClient := &fakeClient{startErr: errors.New("secondary start failed")}
	outboundInstance := &Outbound{
		logger:    nopLogger(),
		primary:   fakeRuntimeForTest("primary", primaryClient),
		secondary: fakeRuntimeForTest("secondary", secondaryClient),
		inFlight:  newInflightGroup(),
	}
	scope := adapter.NewScope(context.Background(), nopLogger())
	err := outboundInstance.Start(adapter.StartStateStart, scope)
	require.Error(t, err)
	require.Contains(t, err.Error(), "start fallback client")
	require.Nil(t, outboundInstance.primary)
	require.Nil(t, outboundInstance.secondary)
	require.False(t, outboundInstance.started)
	require.False(t, primaryClient.running, "the already-started primary must be rolled back")
	require.NoError(t, outboundInstance.Close())
	require.NoError(t, scope.Close())
}

func TestAcceptGeneratedConnRejectsClosedOrStaleConnection(t *testing.T) {
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	var closed atomic.Int32
	outboundInstance := &Outbound{generation: 2}
	conn := &closeTrackingConn{Conn: clientConn, closed: &closed}

	rejected, err := outboundInstance.acceptGeneratedConn(conn, 1)
	require.Nil(t, rejected)
	require.ErrorIs(t, err, errFallbackStale)
	require.Equal(t, int32(1), closed.Load(), "a stale generation's success must close its session")

	clientConn, serverConn = net.Pipe()
	defer serverConn.Close()
	closed.Store(0)
	outboundInstance.closed = true
	rejected, err = outboundInstance.acceptGeneratedConn(
		&closeTrackingConn{Conn: clientConn, closed: &closed}, 2)
	require.Nil(t, rejected)
	require.ErrorIs(t, err, errOutboundClosed)
	require.Equal(t, int32(1), closed.Load(), "a success racing Close must close its session")
}

func TestFallbackStaleGenerationCannotDeliverConnection(t *testing.T) {
	entered := make(chan struct{})
	release := make(chan struct{})
	clientConn, serverConn := net.Pipe()
	defer serverConn.Close()
	var closed atomic.Int32
	primary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		close(entered)
		<-release
		return &closeTrackingConn{Conn: clientConn, closed: &closed}, nil
	}}
	selector := newFallbackSelector(1)
	outboundInstance := &Outbound{logger: nopLogger(), generation: 1}
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.63:80"), N.NetworkTCP)
	require.NoError(t, err)

	type result struct {
		conn net.Conn
		err  error
	}
	resultCh := make(chan result, 1)
	go func() {
		conn, dialErr := outboundInstance.dialWithFallback(context.Background(), spec,
			fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", &fakeClient{}), selector, 1)
		resultCh <- result{conn: conn, err: dialErr}
	}()
	<-entered
	outboundInstance.access.Lock()
	outboundInstance.generation = 2
	outboundInstance.access.Unlock()
	selector.reset(2)
	close(release)

	select {
	case got := <-resultCh:
		require.Nil(t, got.conn)
		require.ErrorIs(t, got.err, errFallbackStale)
		require.Equal(t, int32(1), closed.Load(),
			"a generation-1 success must be closed when generation 2 owns the outbound")
	case <-time.After(10 * time.Second):
		t.Fatal("stale-generation dial did not return")
	}
}

type captureLogger struct {
	log.ContextLogger
	access   sync.Mutex
	messages []string
}

func (l *captureLogger) Debug(args ...any) {
	l.access.Lock()
	l.messages = append(l.messages, fmt.Sprint(args...))
	l.access.Unlock()
	l.ContextLogger.Debug(args...)
}

func (l *captureLogger) contains(fragment string) bool {
	l.access.Lock()
	defer l.access.Unlock()
	for _, message := range l.messages {
		if strings.Contains(message, fragment) {
			return true
		}
	}
	return false
}

func TestFallbackSecondaryTargetLogNamesTheSelectedTransport(t *testing.T) {
	primary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		t.Fatal("the selector should prefer the secondary in this fixture")
		return nil, nil
	}}
	secondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, errors.New("server returned socks5 error code 2")
	}}
	capture := &captureLogger{ContextLogger: nopLogger()}
	outboundInstance := &Outbound{logger: capture}
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.65:80"), N.NetworkTCP)
	require.NoError(t, err)
	selector := newFallbackSelector(1)
	selector.report(1, fallbackPrimary, false, dialTransportFailure)

	_, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", primary), fakeRuntimeForTest("secondary", secondary),
		selector, 1)
	require.Error(t, err)
	require.True(t, capture.contains("target failure on secondary transport"),
		"the log must name the transport that actually returned the target failure, got %v", capture.messages)
	require.False(t, capture.contains("target failure on primary transport"),
		"the primary transport was not the one with the target failure")
}

func TestMieruFailureFactsReachGroupConsumers(t *testing.T) {

	outboundInstance := &Outbound{logger: nopLogger()}
	spec, err := toNetAddrSpec(M.ParseSocksaddr("192.0.2.64:80"), N.NetworkTCP)
	require.NoError(t, err)

	targetPrimary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, errors.New("server returned socks5 error code 2")
	}}
	_, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", targetPrimary), fakeRuntimeForTest("secondary", &fakeClient{}),
		newFallbackSelector(1), 1)
	require.Error(t, err)
	facts, ok := adapter.FailureFactsOf(err)
	require.True(t, ok)
	require.Equal(t, adapter.TargetFailureFacts(), facts)

	pathPrimary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: %w", timeoutTestError{})
	}}
	pathSecondary := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: %w", timeoutTestError{})
	}}
	_, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", pathPrimary), fakeRuntimeForTest("secondary", pathSecondary),
		newFallbackSelector(1), 1)
	require.Error(t, err)
	facts, ok = adapter.FailureFactsOf(err)
	require.True(t, ok)
	require.Equal(t, adapter.FailureOriginPath, facts.Origin)

	ambiguous := &fakeClient{dialFunc: func(context.Context, net.Addr) (net.Conn, error) {
		return nil, fmt.Errorf("failed to read socks5 connection response from the server: %w", io.EOF)
	}}
	_, err = outboundInstance.dialWithFallback(context.Background(), spec,
		fakeRuntimeForTest("primary", ambiguous), fakeRuntimeForTest("secondary", &fakeClient{}),
		newFallbackSelector(1), 1)
	require.Error(t, err)
	_, ok = adapter.FailureFactsOf(err)
	require.False(t, ok, "an ambiguous EOF must stay Unknown rather than claim a target/path fact")
}
