package libbox

// Regression coverage for the libbox stream-session fix from upstream 5064134b7f, ported onto the
// fork's lease-based connection ownership.
//
// Two failures are pinned here over a real local gRPC transport, through the production
// StartNetworkQualityTest path:
//
//   - a handler that calls session.Close() from its terminal callback used to deadlock: the old
//     receive loop invoked OnResult/OnError before closing closeDone, so Close() waited for the
//     callback whose return was needed to close it;
//   - Disconnect() cancels the client's parent context, and the old receive loop treated that as an
//     explicit Close (session.ctx.Err() != nil) and returned silently: the handler saw no OnError.

import (
	"context"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/emptypb"
)

func startStreamSessionTestServer(t *testing.T, implementation daemon.StartedServiceServer) {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	daemon.RegisterStartedServiceServer(server, implementation)
	go func() {
		_ = server.Serve(listener)
	}()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})
	useControlServerPort(t, uint16(listener.Addr().(*net.TCPAddr).Port))
}

func streamSessionStartedAt(context.Context, *emptypb.Empty) (*daemon.StartedAt, error) {
	return &daemon.StartedAt{StartedAt: time.Now().Unix()}, nil
}

// streamSessionFinalServer sends a successful final progress event: the session's terminal
// callback is OnResult.
type streamSessionFinalServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (s *streamSessionFinalServer) GetStartedAt(ctx context.Context, _ *emptypb.Empty) (*daemon.StartedAt, error) {
	return streamSessionStartedAt(ctx, nil)
}

func (s *streamSessionFinalServer) StartNetworkQualityTest(_ *daemon.NetworkQualityTestRequest, stream grpc.ServerStreamingServer[daemon.NetworkQualityTestProgress]) error {
	return stream.Send(&daemon.NetworkQualityTestProgress{IsFinal: true, DownloadCapacity: 1})
}

// streamSessionHoldServer keeps the stream open until its context is cancelled, like a pending
// quality test when the connection goes away.
type streamSessionHoldServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (s *streamSessionHoldServer) GetStartedAt(ctx context.Context, _ *emptypb.Empty) (*daemon.StartedAt, error) {
	return streamSessionStartedAt(ctx, nil)
}

func (s *streamSessionHoldServer) StartNetworkQualityTest(_ *daemon.NetworkQualityTestRequest, stream grpc.ServerStreamingServer[daemon.NetworkQualityTestProgress]) error {
	<-stream.Context().Done()
	return nil
}

// streamSessionErrorServer makes the receive loop end with a transport error and no final event:
// the session's terminal callback is OnError.
type streamSessionErrorServer struct {
	daemon.UnimplementedStartedServiceServer
}

func (s *streamSessionErrorServer) GetStartedAt(ctx context.Context, _ *emptypb.Empty) (*daemon.StartedAt, error) {
	return streamSessionStartedAt(ctx, nil)
}

func (s *streamSessionErrorServer) StartNetworkQualityTest(*daemon.NetworkQualityTestRequest, grpc.ServerStreamingServer[daemon.NetworkQualityTestProgress]) error {
	return status.Error(codes.Internal, "stream session regression failure")
}

type streamSessionCloseInResultHandler struct {
	session  chan *NetworkQualityTestSession
	done     chan struct{}
	closeErr chan error
}

func (h *streamSessionCloseInResultHandler) OnProgress(NetworkQualityProgress) {}

func (h *streamSessionCloseInResultHandler) OnResult(NetworkQualityResult) {
	session := <-h.session
	h.closeErr <- session.Close()
	close(h.done)
}

func (h *streamSessionCloseInResultHandler) OnError(string) {}

// TestStreamSessionCloseInsideOnResultDoesNotDeadlock is counterexample A1 as a regression: the
// handler closes its session from the terminal OnResult callback, and both the callback and
// Close() must return promptly.
func TestStreamSessionCloseInsideOnResultDoesNotDeadlock(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionFinalServer{})
	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() {
		_ = client.Disconnect()
	})

	handler := &streamSessionCloseInResultHandler{
		session:  make(chan *NetworkQualityTestSession, 1),
		done:     make(chan struct{}),
		closeErr: make(chan error, 1),
	}
	type startResult struct {
		session *NetworkQualityTestSession
		err     error
	}
	started := make(chan startResult, 1)
	go func() {
		session, startErr := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
		started <- startResult{session: session, err: startErr}
	}()

	var session *NetworkQualityTestSession
	select {
	case result := <-started:
		require.NoError(t, result.err)
		require.NotNil(t, result.session)
		session = result.session
	case <-time.After(5 * time.Second):
		t.Fatal("StartNetworkQualityTest did not return")
	}
	handler.session <- session

	select {
	case <-handler.done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock: handler OnResult is blocked in session.Close() waiting for closeDone; the receive loop must close closeDone before invoking the terminal callback")
	}
	select {
	case closeErr := <-handler.closeErr:
		require.NoError(t, closeErr)
	default:
		t.Fatal("OnResult must have reported the result of session.Close()")
	}
}

type streamSessionErrorRecorder struct {
	messages chan string
}

func (h *streamSessionErrorRecorder) OnProgress(NetworkQualityProgress) {}
func (h *streamSessionErrorRecorder) OnResult(NetworkQualityResult)     {}
func (h *streamSessionErrorRecorder) OnError(message string) {
	select {
	case h.messages <- message:
	default:
	}
}

// TestStreamSessionReportsConnectionLossOnDisconnect is counterexample A2 as a regression:
// Disconnect() cancels the parent context, which is not an explicit session.Close(); the pending
// session must deliver OnError instead of ending silently.
func TestStreamSessionReportsConnectionLossOnDisconnect(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionHoldServer{})
	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() {
		_ = client.Disconnect()
	})

	handler := &streamSessionErrorRecorder{messages: make(chan string, 1)}
	session, err := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
	require.NoError(t, err)
	require.NotNil(t, session)

	require.NoError(t, client.Disconnect())

	select {
	case message := <-handler.messages:
		require.Contains(t, message, "recv")
	case <-time.After(time.Second):
		t.Fatal("connection-loss callback missing: after the parent context was cancelled the handler saw neither OnError nor OnResult")
	}

	closed := make(chan error, 1)
	go func() {
		closed <- session.Close()
	}()
	select {
	case closeErr := <-closed:
		require.NoError(t, closeErr)
	case <-time.After(time.Second):
		t.Fatal("session.Close did not return after the connection was lost")
	}
}

// TestStreamSessionReportsConnectionLossOnDisconnectWithoutNotification pins the other half of the
// closeOnce rule: an explicit session.Close() claims the close state first, so the resulting Recv
// failure is the caller's own close and must stay silent.
func TestStreamSessionExplicitCloseStaysSilent(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionHoldServer{})
	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() {
		_ = client.Disconnect()
	})

	handler := &streamSessionErrorRecorder{messages: make(chan string, 1)}
	session, err := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
	require.NoError(t, err)

	closed := make(chan error, 1)
	go func() {
		closed <- session.Close()
	}()
	select {
	case closeErr := <-closed:
		require.NoError(t, closeErr)
	case <-time.After(2 * time.Second):
		t.Fatal("session.Close did not return")
	}
	select {
	case message := <-handler.messages:
		t.Fatalf("an explicitly closed session reported an error: %q", message)
	default:
	}
}

type streamSessionResultRecorder struct {
	done chan struct{}
}

func (h *streamSessionResultRecorder) OnProgress(NetworkQualityProgress) {}
func (h *streamSessionResultRecorder) OnResult(NetworkQualityResult) {
	close(h.done)
}
func (h *streamSessionResultRecorder) OnError(string) {}

// TestStreamSessionStandaloneReleasesItsOwnConnection pins the fork's lease rule for stream
// teardown: receiveStream must still release the standalone connection the session started on.
func TestStreamSessionStandaloneReleasesItsOwnConnection(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionFinalServer{})
	client := NewStandaloneCommandClient()
	t.Cleanup(func() {
		_ = client.Disconnect()
	})

	handler := &streamSessionResultRecorder{done: make(chan struct{})}
	_, err := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
	require.NoError(t, err)
	select {
	case <-handler.done:
	case <-time.After(2 * time.Second):
		t.Fatal("the standalone stream never reached OnResult")
	}
	require.Eventually(t, func() bool {
		return client.connectionForTest() == nil
	}, time.Second, time.Millisecond, "a finished standalone stream must release the connection it used")
}

type streamSessionCloseInErrorHandler struct {
	session chan *NetworkQualityTestSession
	done    chan struct{}
}

func (h *streamSessionCloseInErrorHandler) OnProgress(NetworkQualityProgress) {}
func (h *streamSessionCloseInErrorHandler) OnResult(NetworkQualityResult)     {}
func (h *streamSessionCloseInErrorHandler) OnError(string) {
	session := <-h.session
	_ = session.Close()
	close(h.done)
}

// TestStreamSessionCloseInsideOnErrorDoesNotDeadlock is the terminal-error sibling of A1: the
// close-before-callback order must hold for OnError too.
func TestStreamSessionCloseInsideOnErrorDoesNotDeadlock(t *testing.T) {
	startStreamSessionTestServer(t, &streamSessionErrorServer{})
	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(func() {
		_ = client.Disconnect()
	})

	handler := &streamSessionCloseInErrorHandler{
		session: make(chan *NetworkQualityTestSession, 1),
		done:    make(chan struct{}),
	}
	type startResult struct {
		session *NetworkQualityTestSession
		err     error
	}
	started := make(chan startResult, 1)
	go func() {
		session, startErr := client.StartNetworkQualityTest("https://stream-session.invalid/", "", false, 1, false, handler)
		started <- startResult{session: session, err: startErr}
	}()

	var session *NetworkQualityTestSession
	select {
	case result := <-started:
		require.NoError(t, result.err)
		require.NotNil(t, result.session)
		session = result.session
	case <-time.After(5 * time.Second):
		t.Fatal("StartNetworkQualityTest did not return")
	}
	handler.session <- session

	select {
	case <-handler.done:
	case <-time.After(2 * time.Second):
		t.Fatal("deadlock: handler OnError is blocked in session.Close() waiting for closeDone")
	}
}
