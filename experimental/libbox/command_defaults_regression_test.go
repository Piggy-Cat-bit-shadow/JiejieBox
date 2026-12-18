package libbox

import (
	"context"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// commandDefaultsTestServer is a current daemon for the log default field and an old daemon for
// the connection-events RPC (embedded Unimplemented).
type commandDefaultsTestServer struct {
	daemon.UnimplementedStartedServiceServer
	level *daemon.LogLevel
}

func (s *commandDefaultsTestServer) GetStartedAt(context.Context, *emptypb.Empty) (*daemon.StartedAt, error) {
	return &daemon.StartedAt{StartedAt: time.Now().Unix()}, nil
}

func (s *commandDefaultsTestServer) SubscribeLog(_ *emptypb.Empty, stream grpc.ServerStreamingServer[daemon.Log]) error {
	level := *s.level
	if err := stream.Send(&daemon.Log{
		Reset_:       true,
		DefaultLevel: &level,
		Messages:     []*daemon.Log_Message{{Level: daemon.LogLevel_INFO, Message: "defaults"}},
	}); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

type commandLogDefaultsHandler struct {
	countingHandler
	levels chan int32
}

func (h *commandLogDefaultsHandler) SetDefaultLogLevel(level int32) {
	select {
	case h.levels <- level:
	default:
	}
}

func TestCommandClientConsumesDefaultLogLevelFromLogMessage(t *testing.T) {
	level := daemon.LogLevel_DEBUG
	startStreamSessionTestServer(t, &commandDefaultsTestServer{level: &level})
	handler := &commandLogDefaultsHandler{
		countingHandler: countingHandler{connections: NewConnections()},
		levels:          make(chan int32, 4),
	}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandLog}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.Connect())

	select {
	case got := <-handler.levels:
		require.Equal(t, int32(level), got, "Log.DefaultLevel must reach handler.SetDefaultLogLevel")
	case <-time.After(2 * time.Second):
		t.Fatal("a current daemon's Log.DefaultLevel was ignored")
	}
}

func TestUnimplementedConnectionsDeliversReset(t *testing.T) {
	level := daemon.LogLevel_INFO
	startStreamSessionTestServer(t, &commandDefaultsTestServer{level: &level})
	connections := NewConnections()
	handler := &countingHandler{connections: connections}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandConnections}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.Connect())

	require.Eventually(t, func() bool {
		for _, batch := range handler.snapshot() {
			if batch.Reset {
				return true
			}
		}
		return false
	}, 2*time.Second, 10*time.Millisecond, "an old daemon without SubscribeConnections must clear a stale snapshot with Reset")
}
