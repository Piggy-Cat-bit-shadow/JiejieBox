package libbox

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type closeContractProgressServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (s *closeContractProgressServer) GetStartedAt(context.Context, *emptypb.Empty) (*daemon.StartedAt, error) {
	return &daemon.StartedAt{StartedAt: time.Now().Unix()}, nil
}

func (s *closeContractProgressServer) StartNetworkQualityTest(_ *daemon.NetworkQualityTestRequest, stream grpc.ServerStreamingServer[daemon.NetworkQualityTestProgress]) error {
	if err := stream.Send(&daemon.NetworkQualityTestProgress{DownloadCapacity: 1}); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

type closeContractProgressHandler struct {
	session chan *NetworkQualityTestSession
	result  chan error
}

func (h *closeContractProgressHandler) OnProgress(NetworkQualityProgress) {
	session := <-h.session
	h.result <- session.Close()
}
func (h *closeContractProgressHandler) OnResult(NetworkQualityResult) {}
func (h *closeContractProgressHandler) OnError(string)                {}

// Session.Close must be an idempotent cancel-and-return announcement: a synchronous OnProgress
// callback calling Close cannot wait for the receive goroutine that is waiting for the callback.
func TestStreamSessionCloseInsideOnProgressReturnsImmediately(t *testing.T) {
	startStreamSessionTestServer(t, &closeContractProgressServer{})
	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() { _ = client.Disconnect() })
	handler := &closeContractProgressHandler{session: make(chan *NetworkQualityTestSession, 1), result: make(chan error, 1)}
	session, err := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
	require.NoError(t, err)
	require.NotNil(t, session)
	handler.session <- session
	select {
	case closeErr := <-handler.result:
		require.NoError(t, closeErr)
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("session.Close() called from OnProgress never returned (self-wait deadlock)")
	}
	require.NoError(t, session.Close(), "Close must also be idempotent after the callback returned")
}

type closeContractStatusServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (s *closeContractStatusServer) GetStartedAt(context.Context, *emptypb.Empty) (*daemon.StartedAt, error) {
	return &daemon.StartedAt{StartedAt: time.Now().Unix()}, nil
}

func (s *closeContractStatusServer) SubscribeStatus(_ *daemon.SubscribeStatusRequest, stream grpc.ServerStreamingServer[daemon.Status]) error {
	if err := stream.Send(&daemon.Status{Memory: 1}); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

type closeContractStatusHandler struct {
	statuses     atomic.Int32
	disconnected atomic.Int32
}

func (h *closeContractStatusHandler) Connected()               {}
func (h *closeContractStatusHandler) Disconnected(string)      { h.disconnected.Add(1) }
func (h *closeContractStatusHandler) SetDefaultLogLevel(int32) {}
func (h *closeContractStatusHandler) ClearLogs()               {}
func (h *closeContractStatusHandler) WriteLogs([]LogEntry)     {}
func (h *closeContractStatusHandler) WriteStatus(StatusMessage) {
	h.statuses.Add(1)
}
func (h *closeContractStatusHandler) WriteGroups([]OutboundGroup)             {}
func (h *closeContractStatusHandler) WriteOutbounds([]OutboundGroupItem)      {}
func (h *closeContractStatusHandler) InitializeClashMode([]string, string)    {}
func (h *closeContractStatusHandler) UpdateClashMode(string)                  {}
func (h *closeContractStatusHandler) WriteConnectionEvents(*ConnectionEvents) {}

// Disconnect must retire the current connection generation under the same boundary that clears
// client state. A dispatch stream from the old connection must not tell the platform that the
// (nonexistent) current connection failed.
func TestDisconnectRetiresGenerationAndSuppressesOldDispatchDisconnected(t *testing.T) {
	startStreamSessionTestServer(t, &closeContractStatusServer{})
	handler := &closeContractStatusHandler{}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandStatus}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.Connect())
	require.Eventually(t, func() bool { return handler.statuses.Load() > 0 }, time.Second, time.Millisecond)
	generationBefore := client.connectionGeneration.Load()
	require.NoError(t, client.Disconnect())
	require.Greater(t, client.connectionGeneration.Load(), generationBefore,
		"Disconnect must invalidate the old connection generation")
	time.Sleep(200 * time.Millisecond)
	require.Zero(t, handler.disconnected.Load(),
		"an old dispatch stream must not report Disconnected after the owner explicitly disconnected")
}

type closeContractBufferedProgressServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (s *closeContractBufferedProgressServer) GetStartedAt(context.Context, *emptypb.Empty) (*daemon.StartedAt, error) {
	return &daemon.StartedAt{StartedAt: time.Now().Unix()}, nil
}

func (s *closeContractBufferedProgressServer) StartNetworkQualityTest(_ *daemon.NetworkQualityTestRequest, stream grpc.ServerStreamingServer[daemon.NetworkQualityTestProgress]) error {
	if err := stream.Send(&daemon.NetworkQualityTestProgress{DownloadCapacity: 1}); err != nil {
		return err
	}
	if err := stream.Send(&daemon.NetworkQualityTestProgress{DownloadCapacity: 2}); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

type closeContractBufferedProgressHandler struct {
	session  chan *NetworkQualityTestSession
	progress atomic.Int32
	closed   chan struct{}
}

func (h *closeContractBufferedProgressHandler) OnProgress(NetworkQualityProgress) {
	if h.progress.Add(1) == 1 {
		// The channel establishes happens-before from the test's assignment before the first
		// OnProgress touches the session; the earlier plain field raced under -race.
		session := <-h.session
		_ = session.Close()
		close(h.closed)
	}
}
func (h *closeContractBufferedProgressHandler) OnResult(NetworkQualityResult) {}
func (h *closeContractBufferedProgressHandler) OnError(string)                {}

// NetworkQuality has its own non-terminal callback closure, separate from subscribeStatus. A
// second progress already buffered in the transport must not be admitted after the first
// callback closes the session.
func TestNetworkQualityBufferedProgressIsNotDeliveredAfterClose(t *testing.T) {
	startStreamSessionTestServer(t, &closeContractBufferedProgressServer{})
	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() { _ = client.Disconnect() })
	handler := &closeContractBufferedProgressHandler{session: make(chan *NetworkQualityTestSession, 1), closed: make(chan struct{})}
	session, err := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
	require.NoError(t, err)
	require.NotNil(t, session)
	handler.session <- session
	select {
	case <-handler.closed:
	case <-time.After(1500 * time.Millisecond):
		t.Fatal("first NetworkQuality progress never reached the handler")
	}
	require.Eventually(t, func() bool {
		select {
		case <-session.closeDone:
			return true
		default:
			return false
		}
	}, time.Second, time.Millisecond)
	require.Equal(t, int32(1), handler.progress.Load(), "no NetworkQuality progress may be admitted after Close")
}

type connectRaceHandler struct {
	closeContractStatusHandler
	connected atomic.Int32
}

func (h *connectRaceHandler) Connected() { h.connected.Add(1) }

// Connect × Connect: the first dial is still blocked when a second Connect replaces its generation.
// The first must fail without reporting Connected, and the superseding connect must install a live
// generation whose status subscription delivers events.
func TestSupersedingConnectRetiresTheDialingGeneration(t *testing.T) {
	startStreamSessionTestServer(t, &closeContractStatusServer{})
	handler := &connectRaceHandler{}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandStatus}})
	t.Cleanup(func() { _ = client.Disconnect() })
	firstDialEntered := make(chan struct{})
	firstDone := make(chan error, 1)
	go func() {
		firstDone <- client.connect(func(ctx context.Context) (*grpc.ClientConn, daemon.StartedServiceClient, error) {
			close(firstDialEntered)
			<-ctx.Done()
			return nil, nil, ctx.Err()
		})
	}()
	select {
	case <-firstDialEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("first connect never entered its dial")
	}
	require.NoError(t, client.Connect())
	select {
	case err := <-firstDone:
		require.Error(t, err, "the superseded dial must not succeed")
	case <-time.After(2 * time.Second):
		t.Fatal("superseded connect did not return")
	}
	require.Eventually(t, func() bool { return handler.statuses.Load() > 0 }, time.Second, time.Millisecond,
		"the winning generation must deliver status events")
	require.Equal(t, int32(1), handler.connected.Load(), "only the winning connection reports Connected")
}

// Connect × Disconnect: an explicit Disconnect while the dial is still in flight retires that
// generation. The dial must not report Connected after the owner has disconnected.
func TestDisconnectRetiresAnInFlightConnect(t *testing.T) {
	startStreamSessionTestServer(t, &closeContractStatusServer{})
	handler := &connectRaceHandler{}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandStatus}})
	t.Cleanup(func() { _ = client.Disconnect() })
	dialEntered := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		done <- client.connect(func(ctx context.Context) (*grpc.ClientConn, daemon.StartedServiceClient, error) {
			close(dialEntered)
			<-ctx.Done()
			return nil, nil, ctx.Err()
		})
	}()
	select {
	case <-dialEntered:
	case <-time.After(2 * time.Second):
		t.Fatal("connect never entered its dial")
	}
	require.NoError(t, client.Disconnect())
	select {
	case err := <-done:
		require.Error(t, err)
	case <-time.After(2 * time.Second):
		t.Fatal("disconnected in-flight connect did not return")
	}
	time.Sleep(100 * time.Millisecond)
	require.Zero(t, handler.connected.Load(), "a Dial completed after Disconnect must not report Connected")
}
