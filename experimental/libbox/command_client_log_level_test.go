package libbox

import (
	"context"
	"errors"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

type logLevelStatusClient struct {
	grpc.ClientStream
	statuses chan *daemon.ServiceStatus
}

func (c *logLevelStatusClient) Recv() (*daemon.ServiceStatus, error) {
	status, ok := <-c.statuses
	if !ok {
		return nil, errors.New("status stream closed")
	}
	return status, nil
}

type logLevelServiceClient struct {
	daemon.StartedServiceClient
	statuses   chan *daemon.ServiceStatus
	levelCalls atomic.Int32
	level      int32
}

func (c *logLevelServiceClient) SubscribeServiceStatus(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (grpc.ServerStreamingClient[daemon.ServiceStatus], error) {
	return &logLevelStatusClient{statuses: c.statuses}, nil
}

func (c *logLevelServiceClient) GetDefaultLogLevel(ctx context.Context, in *emptypb.Empty, opts ...grpc.CallOption) (*daemon.DefaultLogLevel, error) {
	c.levelCalls.Add(1)
	return &daemon.DefaultLogLevel{Level: daemon.LogLevel(c.level)}, nil
}

type logLevelHandler struct {
	CommandClientHandler
	levels chan int32
}

func (h *logLevelHandler) SetDefaultLogLevel(level int32) {
	h.levels <- level
}

func TestCommandClientWaitsForServiceStatusBeforeReadingLogLevel(t *testing.T) {
	handler := &logLevelHandler{levels: make(chan int32, 4)}
	client := NewCommandClient(handler, &CommandClientOptions{})
	client.connectionGeneration.Store(1)
	serviceClient := &logLevelServiceClient{
		statuses: make(chan *daemon.ServiceStatus, 8),
		level:    42,
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	go client.watchDefaultLogLevel(serviceClient, ctx, 1)

	serviceClient.statuses <- &daemon.ServiceStatus{Status: daemon.ServiceStatus_IDLE}
	select {
	case <-handler.levels:
		require.FailNow(t, "an IDLE service must not produce a log level")
	case <-time.After(50 * time.Millisecond):
	}
	require.Zero(t, serviceClient.levelCalls.Load())

	serviceClient.statuses <- &daemon.ServiceStatus{Status: daemon.ServiceStatus_STARTED}
	require.Equal(t, int32(42), <-handler.levels)
	require.EqualValues(t, 1, serviceClient.levelCalls.Load())

	// A repeated STARTED/STARTING observation must not re-fetch the level.
	serviceClient.statuses <- &daemon.ServiceStatus{Status: daemon.ServiceStatus_STARTING}
	time.Sleep(50 * time.Millisecond)
	require.EqualValues(t, 1, serviceClient.levelCalls.Load())

	// A stop clears the fetched flag, so the next start refreshes the level.
	serviceClient.statuses <- &daemon.ServiceStatus{Status: daemon.ServiceStatus_STOPPING}
	serviceClient.statuses <- &daemon.ServiceStatus{Status: daemon.ServiceStatus_STARTED}
	require.Equal(t, int32(42), <-handler.levels)
	require.EqualValues(t, 2, serviceClient.levelCalls.Load())

	// Replacing the connection generation ends the watcher; a late status must not update the
	// new session's handler.
	client.connectionGeneration.Store(2)
	serviceClient.statuses <- &daemon.ServiceStatus{Status: daemon.ServiceStatus_STARTED}
	time.Sleep(50 * time.Millisecond)
	require.EqualValues(t, 2, serviceClient.levelCalls.Load())
}
