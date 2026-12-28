//go:build with_naive_outbound

package naive

import (
	"context"
	"errors"
	"fmt"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing/common/logger"
	"github.com/stretchr/testify/require"
)

// closeErrorRecordingLogger is the existing ContextLogger seam: these tests assert that a failed
// native engine teardown reaches the outbound's normal logs, not just a lifecycle counter.
type closeErrorRecordingLogger struct {
	access   sync.Mutex
	warnings []string
}

func (l *closeErrorRecordingLogger) record(args ...any) {
	l.access.Lock()
	l.warnings = append(l.warnings, fmt.Sprint(args...))
	l.access.Unlock()
}

func (l *closeErrorRecordingLogger) snapshot() []string {
	l.access.Lock()
	defer l.access.Unlock()
	return append([]string(nil), l.warnings...)
}

func (l *closeErrorRecordingLogger) Trace(...any)                         {}
func (l *closeErrorRecordingLogger) Debug(...any)                         {}
func (l *closeErrorRecordingLogger) Info(...any)                          {}
func (l *closeErrorRecordingLogger) Warn(args ...any)                     { l.record(args...) }
func (l *closeErrorRecordingLogger) Error(...any)                         {}
func (l *closeErrorRecordingLogger) Fatal(...any)                         {}
func (l *closeErrorRecordingLogger) Panic(...any)                         {}
func (l *closeErrorRecordingLogger) TraceContext(context.Context, ...any) {}
func (l *closeErrorRecordingLogger) DebugContext(context.Context, ...any) {}
func (l *closeErrorRecordingLogger) InfoContext(context.Context, ...any)  {}
func (l *closeErrorRecordingLogger) WarnContext(_ context.Context, args ...any) {
	l.record(args...)
}
func (l *closeErrorRecordingLogger) ErrorContext(context.Context, ...any) {}
func (l *closeErrorRecordingLogger) FatalContext(context.Context, ...any) {}
func (l *closeErrorRecordingLogger) PanicContext(context.Context, ...any) {}

var _ logger.ContextLogger = (*closeErrorRecordingLogger)(nil)

type failingCloseEngine struct {
	*fakeLifecycleEngine
	err error
}

func (e *failingCloseEngine) Close() error {
	_ = e.fakeLifecycleEngine.Close()
	return e.err
}

type failingCloseH2Client struct {
	*fakeH2Client
	err error
}

func (c *failingCloseH2Client) Close() error {
	_ = c.fakeH2Client.Close()
	return c.err
}

func newCloseErrorTestOutbound(t *testing.T, log logger.ContextLogger, primary naiveEngine, secondary naiveH2Client) *Outbound {
	t.Helper()
	outbound := &Outbound{
		logger:  log,
		primary: newEngineHolder(func() (naiveEngine, error) { return primary, nil }),
	}
	_, _, err := outbound.primary.acquire(context.Background())
	require.NoError(t, err)
	if secondary != nil {
		outbound.h2Fallback = newH2FallbackClient(func() (naiveH2Client, error) { return secondary, nil })
		_, release, acquireErr := outbound.h2Fallback.acquire(context.Background())
		require.NoError(t, acquireErr)
		release()
	}
	outbound.wireEngineCloseErrorReporting()
	return outbound
}

func TestCloseIdleConnectionsReportsPrimaryAndFallbackCloseFailures(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	primary := &fakeLifecycleEngine{}
	secondary := &fakeH2Client{}
	primaryErr := errors.New("injected primary native close failure")
	secondaryErr := errors.New("injected h2 fallback native close failure")
	outbound := newCloseErrorTestOutbound(t, log,
		&failingCloseEngine{fakeLifecycleEngine: primary, err: primaryErr},
		&failingCloseH2Client{fakeH2Client: secondary, err: secondaryErr})

	outbound.CloseIdleConnections()

	require.Equal(t, 1, primary.closeCount())
	require.Equal(t, 1, secondary.closeCount())
	require.False(t, outbound.primary.stats().resident)
	require.False(t, outbound.h2Fallback.stats().resident)
	warnings := log.snapshot()
	require.Len(t, warnings, 2, "both discarded idle-close errors must be reported: %v", warnings)
	require.True(t, strings.Contains(warnings[0], primaryErr.Error()), "primary warning = %q", warnings[0])
	require.True(t, strings.Contains(warnings[1], secondaryErr.Error()), "fallback warning = %q", warnings[1])
	require.Contains(t, warnings[0], "primary")
	require.Contains(t, warnings[1], "h2 fallback")
}

func TestShutdownRetainsBothEngineCloseFailures(t *testing.T) {
	primary := &fakeLifecycleEngine{}
	secondary := &fakeH2Client{}
	primaryErr := errors.New("injected primary close failure")
	secondaryErr := errors.New("injected fallback close failure")
	outbound := newCloseErrorTestOutbound(t, &closeErrorRecordingLogger{},
		&failingCloseEngine{fakeLifecycleEngine: primary, err: primaryErr},
		&failingCloseH2Client{fakeH2Client: secondary, err: secondaryErr})

	err := outbound.shutdown()

	require.Error(t, err)
	require.ErrorIs(t, err, primaryErr)
	require.ErrorIs(t, err, secondaryErr, "shutdown must preserve both native close failures")
	require.Equal(t, 1, primary.closeCount())
	require.Equal(t, 1, secondary.closeCount())
}

func TestSuccessfulIdleCloseDoesNotWarn(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	primary := &fakeLifecycleEngine{}
	secondary := &fakeH2Client{}
	outbound := newCloseErrorTestOutbound(t, log, primary, secondary)

	outbound.CloseIdleConnections()

	require.Equal(t, 1, primary.closeCount())
	require.Equal(t, 1, secondary.closeCount())
	require.False(t, outbound.primary.stats().resident)
	require.False(t, outbound.h2Fallback.stats().resident)
	require.Empty(t, log.snapshot())
}

func TestReleaseIdleReportsCloseFailures(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	primaryErr := errors.New("injected primary releaseIdle close failure")
	fallbackErr := errors.New("injected fallback releaseIdle close failure")
	primary := &failingCloseEngine{fakeLifecycleEngine: &fakeLifecycleEngine{}, err: primaryErr}
	holder := newEngineHolder(func() (naiveEngine, error) { return primary, nil })
	holder.reportCloseError = func(operation string, err error) {
		reportEngineCloseError(log, "primary", operation, err)
	}
	_, _, err := holder.acquire(context.Background())
	require.NoError(t, err)

	secondary := &failingCloseH2Client{fakeH2Client: &fakeH2Client{}, err: fallbackErr}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) { return secondary, nil })
	fallback.reportCloseError = func(operation string, err error) {
		reportEngineCloseError(log, "h2 fallback", operation, err)
	}
	_, release, err := fallback.acquire(context.Background())
	require.NoError(t, err)
	release()

	require.True(t, holder.releaseIdle())
	require.True(t, fallback.releaseIdle())
	require.Equal(t, 1, primary.closeCount())
	require.Equal(t, 1, secondary.closeCount())
	warnings := log.snapshot()
	require.Len(t, warnings, 2)
	require.Contains(t, warnings[0], primaryErr.Error())
	require.Contains(t, warnings[1], fallbackErr.Error())
	require.Contains(t, warnings[0], "primary")
	require.Contains(t, warnings[1], "h2 fallback")
	require.Contains(t, warnings[0], "idle release")
	require.Contains(t, warnings[1], "idle release")
}

type closeErrorStartClient struct {
	startErr error
	closeErr error
	starts   int
	closes   int
}

func (c *closeErrorStartClient) Start() error {
	c.starts++
	return c.startErr
}

func (c *closeErrorStartClient) Close() error {
	c.closes++
	return c.closeErr
}

func TestFailedFallbackStartReportsCloseFailureAndReturnsStartError(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	startErr := errors.New("injected fallback Start failure")
	closeErr := errors.New("injected fallback cleanup close failure")
	client := &closeErrorStartClient{startErr: startErr, closeErr: closeErr}

	err := startH2FallbackClient(client, log)

	require.ErrorIs(t, err, startErr)
	require.False(t, errors.Is(err, closeErr), "the original Start error remains the returned error")
	require.Equal(t, 1, client.starts)
	require.Equal(t, 1, client.closes)
	warnings := log.snapshot()
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], closeErr.Error())
	require.Contains(t, warnings[0], "h2 fallback")
	require.Contains(t, warnings[0], "failed start cleanup")
}

func TestSuccessfulFallbackStartDoesNotCloseOrWarn(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	client := &closeErrorStartClient{closeErr: errors.New("must not be called")}

	require.NoError(t, startH2FallbackClient(client, log))
	require.Equal(t, 1, client.starts)
	require.Zero(t, client.closes)
	require.Empty(t, log.snapshot())
}

func TestEngineHolderReportsLateStartCloseFailure(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	closeErr := errors.New("injected late primary close failure")
	engine := &failingCloseEngine{fakeLifecycleEngine: &fakeLifecycleEngine{}, err: closeErr}
	entered := make(chan struct{})
	gate := make(chan struct{})
	holder := newEngineHolder(func() (naiveEngine, error) {
		close(entered)
		<-gate
		return engine, nil
	})
	holder.reportCloseError = func(operation string, err error) {
		reportEngineCloseError(log, "primary", operation, err)
	}
	acquired := make(chan error, 1)
	go func() {
		_, _, err := holder.acquire(context.Background())
		acquired <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("primary start did not enter the factory")
	}
	require.NoError(t, holder.close())
	close(gate)
	select {
	case err := <-acquired:
		require.ErrorIs(t, err, net.ErrClosed)
	case <-time.After(time.Second):
		t.Fatal("late primary start did not return")
	}
	require.Equal(t, 1, engine.closeCount())
	warnings := log.snapshot()
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], closeErr.Error())
	require.Contains(t, warnings[0], "primary")
	require.Contains(t, warnings[0], "late start retirement")
}

func TestEngineHolderReportsRetiredCloseFailure(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	closeErr := errors.New("injected retired primary close failure")
	entered := make(chan struct{})
	gate := make(chan struct{})
	engine := &failingCloseEngine{
		fakeLifecycleEngine: &fakeLifecycleEngine{closeAllEntered: entered, closeAllGate: gate},
		err:                 closeErr,
	}
	holder := newEngineHolder(func() (naiveEngine, error) { return engine, nil })
	_, _, err := holder.acquire(context.Background())
	require.NoError(t, err)
	holder.reportCloseError = func(operation string, err error) {
		reportEngineCloseError(log, "primary", operation, err)
	}
	callDone := make(chan struct{})
	go func() {
		holder.CloseAllConnections()
		close(callDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("native CloseAllConnections did not start")
	}
	require.NoError(t, holder.close(), "a close while the native call is running is retired")
	close(gate)
	select {
	case <-callDone:
	case <-time.After(time.Second):
		t.Fatal("native CloseAllConnections did not return")
	}
	require.Equal(t, 1, engine.closeCount())
	warnings := log.snapshot()
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], closeErr.Error())
	require.Contains(t, warnings[0], "primary")
	require.Contains(t, warnings[0], "deferred close after native call")
}

func TestH2FallbackReportsLateStartCloseFailure(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	closeErr := errors.New("injected late fallback close failure")
	engine := &failingCloseH2Client{fakeH2Client: &fakeH2Client{}, err: closeErr}
	entered := make(chan struct{})
	gate := make(chan struct{})
	fallback := newH2FallbackClient(func() (naiveH2Client, error) {
		close(entered)
		<-gate
		return engine, nil
	})
	fallback.reportCloseError = func(operation string, err error) {
		reportEngineCloseError(log, "h2 fallback", operation, err)
	}
	acquired := make(chan error, 1)
	go func() {
		_, _, err := fallback.acquire(context.Background())
		acquired <- err
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("fallback start did not enter the factory")
	}
	require.NoError(t, fallback.Close())
	close(gate)
	select {
	case err := <-acquired:
		require.ErrorIs(t, err, errH2FallbackClosed)
	case <-time.After(time.Second):
		t.Fatal("late fallback start did not return")
	}
	require.Equal(t, 1, engine.closeCount())
	warnings := log.snapshot()
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], closeErr.Error())
	require.Contains(t, warnings[0], "h2 fallback")
	require.Contains(t, warnings[0], "late start retirement")
}

func TestH2FallbackReportsRetiredCloseFailure(t *testing.T) {
	log := &closeErrorRecordingLogger{}
	closeErr := errors.New("injected retired fallback close failure")
	entered := make(chan struct{})
	gate := make(chan struct{})
	engine := &failingCloseH2Client{
		fakeH2Client: &fakeH2Client{closeAllEntered: entered, closeAllGate: gate},
		err:          closeErr,
	}
	fallback := newH2FallbackClient(func() (naiveH2Client, error) { return engine, nil })
	_, release, err := fallback.acquire(context.Background())
	require.NoError(t, err)
	release()
	fallback.reportCloseError = func(operation string, err error) {
		reportEngineCloseError(log, "h2 fallback", operation, err)
	}
	callDone := make(chan struct{})
	go func() {
		fallback.CloseAllConnections()
		close(callDone)
	}()
	select {
	case <-entered:
	case <-time.After(time.Second):
		t.Fatal("fallback CloseAllConnections did not start")
	}
	require.NoError(t, fallback.Close(), "a close while the native call is running is retired")
	close(gate)
	select {
	case <-callDone:
	case <-time.After(time.Second):
		t.Fatal("fallback CloseAllConnections did not return")
	}
	require.Equal(t, 1, engine.closeCount())
	warnings := log.snapshot()
	require.Len(t, warnings, 1)
	require.Contains(t, warnings[0], closeErr.Error())
	require.Contains(t, warnings[0], "h2 fallback")
	require.Contains(t, warnings[0], "deferred close after native call")
}
