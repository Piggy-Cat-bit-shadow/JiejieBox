package daemon

import (
	"context"
	"io"
	"net"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/log"
	"github.com/sagernet/sing-box/service/powerreport"
	"github.com/sagernet/sing/common/buf"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/types/known/emptypb"
)

func copyCapacityPowerReportOptions(t *testing.T, started *StartedService, basePath string) powerreport.Options {
	t.Helper()
	// These tests exercise authorization by calling MemoryResourceSnapshot as the sample.
	// Do not also install it as the recorder's automatic full-resource provider: the tiered
	// recorder now requests a startup capture immediately, which would invoke the same
	// test-only barrier from its worker and legitimately make a new recording observed
	// before the test's own sample. Provider scheduling is covered by the powerreport tier
	// tests; here the explicit sample below remains the only authorization edge.
	return powerreport.Options{
		BasePath:         basePath,
		Logger:           log.NewNOPFactory().Logger(),
		GateInterval:     time.Hour,
		SampleInterval:   time.Hour,
		BurstInterval:    time.Hour,
		FlushInterval:    time.Hour,
		FallbackInterval: time.Hour,
	}
}

// TestCopyBufferObservationFollowsLivePowerReportRecording is the r2 stop/reopen boundary on a
// real StartedService and its one Box. Observation starts false; only a sample taken while a
// current recorder exists may enable it. StopPowerReport (which clears Recorder() before its
// final sample) must disable it, a late saved sample must not re-enable it, and a reopened
// recording only becomes observed again after its own live sample.
func TestCopyBufferObservationFollowsLivePowerReportRecording(t *testing.T) {
	ctx := libboxContext(t)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)

	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	boxInstance := instance.Box()
	require.NotNil(t, boxInstance)
	require.False(t, boxInstance.CopyBufferObservationEnabled(), "a Box without recording starts off")

	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	require.NotNil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"starting a recorder alone must not open the buffer hook; only its live sample may")

	sample := started.MemoryResourceSnapshot()
	require.Equal(t, powerreport.DiagnosticComplete, sample.Completeness)
	require.True(t, boxInstance.CopyBufferObservationEnabled(),
		"a sample taken with the current recorder may enable the observer")

	lateSample := started.MemoryResourceSnapshot
	_, err := started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Nil(t, manager.Recorder(), "stop must clear the current recorder")
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"successful StopPowerReport with an empty recorder must close observation eligibility")

	late := lateSample()
	require.NotEmpty(t, late.Provider, "a late provider call still returns its normal envelope")
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"a late sample must not re-enable observation after recording stopped")

	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"reopening the recorder becomes eligible only through its live sample")
	require.Equal(t, powerreport.DiagnosticComplete, started.MemoryResourceSnapshot().Completeness)
	require.NotNil(t, manager.Recorder())
	require.True(t, boxInstance.CopyBufferObservationEnabled(),
		"the reopened recording's live sample enables the observer again")

	_, err = started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Nil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled())
}

// copyObservationBlockingConn is a net.Conn whose Read and Write both park until release. It is
// used to keep a production stream copy's read buffers borrowed across a recording stop and
// reopen; no test-only route hook is involved.
type copyObservationBlockingConn struct {
	readStarted  chan struct{}
	writeStarted chan struct{}
	readOnce     sync.Once
	writeOnce    sync.Once
	release      chan struct{}
	releaseOnce  sync.Once
	closed       chan struct{}
	closeOnce    sync.Once
}

func newCopyObservationBlockingConn() *copyObservationBlockingConn {
	return &copyObservationBlockingConn{
		readStarted:  make(chan struct{}),
		writeStarted: make(chan struct{}),
		release:      make(chan struct{}),
		closed:       make(chan struct{}),
	}
}

func (c *copyObservationBlockingConn) Read([]byte) (int, error) {
	c.readOnce.Do(func() { close(c.readStarted) })
	select {
	case <-c.release:
		return 0, io.EOF
	case <-c.closed:
		return 0, net.ErrClosed
	}
}

func (c *copyObservationBlockingConn) Write(p []byte) (int, error) {
	c.writeOnce.Do(func() { close(c.writeStarted) })
	select {
	case <-c.release:
		return len(p), nil
	case <-c.closed:
		return 0, net.ErrClosed
	}
}

func (c *copyObservationBlockingConn) releaseNow() { c.releaseOnce.Do(func() { close(c.release) }) }
func (c *copyObservationBlockingConn) Close() error {
	c.closeOnce.Do(func() { close(c.closed) })
	return nil
}
func (c *copyObservationBlockingConn) LocalAddr() net.Addr              { return &net.TCPAddr{} }
func (c *copyObservationBlockingConn) RemoteAddr() net.Addr             { return &net.TCPAddr{} }
func (c *copyObservationBlockingConn) SetDeadline(time.Time) error      { return nil }
func (c *copyObservationBlockingConn) SetReadDeadline(time.Time) error  { return nil }
func (c *copyObservationBlockingConn) SetWriteDeadline(time.Time) error { return nil }

type copyObservationDialer struct {
	remote net.Conn
}

func (d *copyObservationDialer) DialContext(context.Context, string, M.Socksaddr) (net.Conn, error) {
	return d.remote, nil
}
func (d *copyObservationDialer) ListenPacket(context.Context, M.Socksaddr) (net.PacketConn, error) {
	return nil, io.ErrClosedPipe
}

type copyObservationFlow struct {
	peer    net.Conn
	tracked net.Conn
	remote  *copyObservationBlockingConn
}

func startCopyObservationFlow(t *testing.T, instance *Instance) *copyObservationFlow {
	t.Helper()
	peer, side := net.Pipe()
	tracked := instance.connectionManager.TrackConn(side)
	remote := newCopyObservationBlockingConn()
	dialer := &copyObservationDialer{remote: remote}
	instance.connectionManager.NewConnection(context.Background(), dialer, tracked,
		adapter.InboundContext{Destination: M.ParseSocksaddrHostPort("copy-observation.example", 443)}, nil)
	return &copyObservationFlow{peer: peer, tracked: tracked, remote: remote}
}

func (f *copyObservationFlow) release() {
	f.remote.releaseNow()
	_ = f.peer.Close()
	_ = f.tracked.Close()
}

func copyObservationStats(started *StartedService) adapter.CopyBufferStats {
	return started.Instance().Box().MemoryResourceDiagnostics().Connection.CopyBufferStats
}

// TestCopyBufferObservationSameBoxStopReopenAndHeldBorrow drives real stream copies through the
// same Box's production ConnectionManager around a real Power Report stop/reopen. It asserts the
// observer bucket does not move for a new flow after stop, still settles the buffer borrowed
// before stop, and observes the next flow again after a live sample of the reopened recording.
func TestCopyBufferObservationSameBoxStopReopenAndHeldBorrow(t *testing.T) {
	ctx := libboxContext(t)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	boxInstance := instance.Box()
	require.False(t, boxInstance.CopyBufferObservationEnabled())

	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	require.Equal(t, powerreport.DiagnosticComplete, started.MemoryResourceSnapshot().Completeness)
	require.True(t, boxInstance.CopyBufferObservationEnabled())

	oldFlow := startCopyObservationFlow(t, instance)
	// A duplex stream copy has two directions. Each direction attaches its
	// observer and acquires its initial read buffer independently, so waiting
	// for only the first acquisition lets the second direction legitimately
	// borrow its buffer after heldBeforeStop is sampled but before the stop
	// disables new observers. Wait until both directions are attached and
	// holding their initial buffers before taking the pre-stop snapshot; the
	// post-stop equality assertions below remain strict.
	require.Eventually(t, func() bool {
		stats := copyObservationStats(started).ObservedCapacity
		return stats.Observed && stats.ActiveCopies >= 2 && stats.AcquireCount >= 2 &&
			stats.CurrentBackingBytes >= 2*int64(buf.BufferSize)
	}, 5*time.Second, time.Millisecond, "the live recording must observe a real stream copy buffer")
	heldBeforeStop := copyObservationStats(started).ObservedCapacity

	lateSample := started.MemoryResourceSnapshot
	_, err := started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Nil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled())
	heldAfterStop := copyObservationStats(started).ObservedCapacity
	require.GreaterOrEqual(t, heldAfterStop.CurrentBackingBytes, int64(buf.BufferSize),
		"a buffer borrowed before stop remains in its original generation bucket")
	require.Equal(t, heldBeforeStop.AcquireCount, heldAfterStop.AcquireCount)

	_ = lateSample()
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"a late sample after stop must not re-enable new-flow observation")

	disabledFlow := startCopyObservationFlow(t, instance)
	select {
	case <-disabledFlow.remote.readStarted:
	case <-time.After(5 * time.Second):
		t.Fatal("the post-stop flow did not enter its copy read")
	}
	afterDisabledFlowStarted := copyObservationStats(started).ObservedCapacity
	require.Equal(t, heldAfterStop.AcquireCount, afterDisabledFlowStarted.AcquireCount,
		"a new flow after stop must not acquire an observer callback")
	require.Equal(t, heldAfterStop.CurrentBackingBytes, afterDisabledFlowStarted.CurrentBackingBytes)
	require.Equal(t, heldAfterStop.ActiveCopies, afterDisabledFlowStarted.ActiveCopies)

	oldFlow.release()
	require.Eventually(t, func() bool {
		stats := copyObservationStats(started)
		return stats.ObservedCapacity.CurrentBackingBytes == 0 &&
			stats.ObservedCapacity.ReleaseCount == stats.ObservedCapacity.AcquireCount &&
			stats.ObservedCapacity.ReleaseCount > 0 &&
			stats.ObservedCapacity.ActiveCopies == 0
	}, 5*time.Second, time.Millisecond, "the pre-stop borrow must settle after disable")
	afterOldSettled := copyObservationStats(started).ObservedCapacity
	require.Equal(t, afterOldSettled.GrantedBackingBytes, afterOldSettled.ReturnedBackingBytes)

	disabledFlow.release()
	require.Eventually(t, func() bool {
		return copyObservationStats(started).ActiveCopies == 0
	}, 5*time.Second, time.Millisecond)
	afterDisabledFlowSettled := copyObservationStats(started).ObservedCapacity
	require.Equal(t, afterOldSettled.AcquireCount, afterDisabledFlowSettled.AcquireCount)
	require.Equal(t, afterOldSettled.ReleaseCount, afterDisabledFlowSettled.ReleaseCount)
	require.Equal(t, afterOldSettled.ReturnedBackingBytes, afterDisabledFlowSettled.ReturnedBackingBytes)

	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	require.False(t, boxInstance.CopyBufferObservationEnabled())
	require.Equal(t, powerreport.DiagnosticComplete, started.MemoryResourceSnapshot().Completeness)
	require.True(t, boxInstance.CopyBufferObservationEnabled())

	reopenedFlow := startCopyObservationFlow(t, instance)
	require.Eventually(t, func() bool {
		stats := copyObservationStats(started).ObservedCapacity
		return stats.AcquireCount > afterDisabledFlowSettled.AcquireCount &&
			stats.CurrentBackingBytes > 0 && stats.ActiveCopies >= 1
	}, 5*time.Second, time.Millisecond, "a reopened recording must observe a new flow again")
	reopenedFlow.release()
	require.Eventually(t, func() bool {
		stats := copyObservationStats(started)
		return stats.ActiveCopies == 0 &&
			stats.ObservedCapacity.CurrentBackingBytes == 0 &&
			stats.ObservedCapacity.ReleaseCount == stats.ObservedCapacity.AcquireCount
	}, 5*time.Second, time.Millisecond)

	_, err = started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Nil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled())
}

// TestCopyBufferObservationOverlapSampleCannotReviveAfterStop puts a deterministic barrier
// between the recorder-match check and Enable while the sample holds powerReportAccess. Stop's
// listener must wait for that same boundary, then revoke after the sample releases. The sample
// therefore cannot leave the flag true after StopPowerReport returns.
func TestCopyBufferObservationOverlapSampleCannotReviveAfterStop(t *testing.T) {
	ctx := libboxContext(t)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	boxInstance := instance.Box()

	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	require.Equal(t, powerreport.DiagnosticComplete, started.MemoryResourceSnapshot().Completeness)
	require.True(t, boxInstance.CopyBufferObservationEnabled())

	entered := make(chan struct{})
	release := make(chan struct{})
	instance.copyObservationTestHook = func(stage int) {
		if stage == 1 {
			close(entered)
			<-release
		}
	}
	sampleDone := make(chan struct{})
	go func() {
		_ = started.MemoryResourceSnapshot()
		close(sampleDone)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the sample never reached the post-check barrier")
	}

	stopDone := make(chan error, 1)
	go func() {
		_, stopErr := started.StopPowerReport(context.Background(), &emptypb.Empty{})
		stopDone <- stopErr
	}()
	require.Eventually(t, func() bool { return manager.Recorder() == nil }, 5*time.Second, time.Millisecond,
		"Stop must have swapped the recorder nil while the sample is parked after its match check")
	select {
	case stopErr := <-stopDone:
		t.Fatalf("StopPowerReport returned while the sample still owned the authorization boundary: %v", stopErr)
	default:
	}
	close(release)
	select {
	case stopErr := <-stopDone:
		require.NoError(t, stopErr)
	case <-time.After(5 * time.Second):
		t.Fatal("StopPowerReport did not finish after the in-flight sample released")
	}
	<-sampleDone
	require.Nil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"the in-flight sample must not revive observation after the stop returns")
	instance.copyObservationTestHook = nil
}

// TestCopyBufferObservationOldSampleCannotEnableReopenedRecording parks a sample after it
// captured the old recorder token, stops, immediately reopens, and only then lets the old
// sample continue. Its token is not the new recorder, so it may not enable the new generation;
// only a new sample taken while the new recorder is current may.
func TestCopyBufferObservationOldSampleCannotEnableReopenedRecording(t *testing.T) {
	ctx := libboxContext(t)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	boxInstance := instance.Box()

	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	entered := make(chan struct{})
	release := make(chan struct{})
	instance.copyObservationTestHook = func(stage int) {
		if stage == 0 {
			close(entered)
			<-release
		}
	}
	sampleDone := make(chan struct{})
	go func() {
		_ = started.MemoryResourceSnapshot()
		close(sampleDone)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the old sample never captured its recorder token")
	}

	_, err := started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.Nil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled())
	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))
	require.NotNil(t, manager.Recorder())
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"reopening starts unobserved until the new recorder's own sample")

	close(release)
	<-sampleDone
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"the old recorder token must not enable the reopened recording")
	instance.copyObservationTestHook = nil

	require.Equal(t, powerreport.DiagnosticComplete, started.MemoryResourceSnapshot().Completeness)
	require.True(t, boxInstance.CopyBufferObservationEnabled(),
		"the new recorder's own live sample enables observation")
	_, err = started.StopPowerReport(context.Background(), &emptypb.Empty{})
	require.NoError(t, err)
	require.False(t, boxInstance.CopyBufferObservationEnabled())
}

// TestCopyBufferObservationSampleCannotEnableAfterInstanceClose parks a sample before its
// authorization commit, closes the owning Instance, then releases it. The closed instance has
// no current recorder authority, so the old sample may not re-enable the Box.
func TestCopyBufferObservationSampleCannotEnableAfterInstanceClose(t *testing.T) {
	ctx := libboxContext(t)
	started := NewStartedService(ServiceOptions{Context: ctx})
	t.Cleanup(func() { started.Close() })
	manager := powerreport.NewManager()
	service.MustRegister[*powerreport.Manager](ctx, manager)
	t.Cleanup(func() { _ = manager.Close() })
	require.NoError(t, started.StartOrReloadService(context.Background(), minimalConfig, nil))
	instance := started.Instance()
	require.NotNil(t, instance)
	boxInstance := instance.Box()
	require.NoError(t, manager.Start(copyCapacityPowerReportOptions(t, started, t.TempDir())))

	entered := make(chan struct{})
	release := make(chan struct{})
	instance.copyObservationTestHook = func(stage int) {
		if stage == 0 {
			close(entered)
			<-release
		}
	}
	sampleDone := make(chan struct{})
	go func() {
		_ = started.MemoryResourceSnapshot()
		close(sampleDone)
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the sample never reached the pre-authorization barrier")
	}

	require.NoError(t, instance.Close())
	require.False(t, boxInstance.CopyBufferObservationEnabled(), "Instance.Close revokes eligibility")
	close(release)
	<-sampleDone
	require.False(t, boxInstance.CopyBufferObservationEnabled(),
		"a sample that entered before Instance.Close must not re-open observation")
	instance.copyObservationTestHook = nil
}
