//go:build windows || (linux && !android)

package libbox

import (
	"net"
	"testing"

	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

type scriptedDesktopReportServer struct {
	rpc.UnimplementedDesktopServer
	request *rpc.ReportRequest
	files   []*rpc.ReportFile
}

func (s *scriptedDesktopReportServer) ReadReport(request *rpc.ReportRequest, stream rpc.Desktop_ReadReportServer) error {
	s.request = request
	for _, file := range s.files {
		if err := stream.Send(file); err != nil {
			return err
		}
	}
	return nil
}

func startDesktopReportClient(t *testing.T, implementation rpc.DesktopServer) *CommandClient {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	rpc.RegisterDesktopServer(server, implementation)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	connection, err := grpc.NewClient(listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	client := NewCommandClient(nil, CommandClientOptions{})
	t.Cleanup(client.closeConnection)
	client.grpcConn = connection
	client.grpcClient = &commandServiceClient{}
	return client
}

func TestCommandClientReadReportRequestsAndCoalescesSameNameChunks(t *testing.T) {
	implementation := &scriptedDesktopReportServer{
		files: []*rpc.ReportFile{
			{Name: "go.log", Content: []byte("first-")},
			{Name: "go.log", Content: []byte("second")},
			{Name: "metadata.json", Content: []byte("{}")},
			{Name: "metadata.json", Content: []byte("\n")},
			{Name: "go.log", Content: []byte("non-adjacent")},
			{Name: "crash.dmp", IsProfile: true},
			{Name: "crash.dmp", IsProfile: true},
		},
	}
	client := startDesktopReportClient(t, implementation)
	files, err := client.ReadReport(ReportCrash, "incident")
	require.NoError(t, err)

	require.NotNil(t, implementation.request)
	require.Equal(t, int32(ReportCrash), implementation.request.Kind)
	require.Equal(t, "incident", implementation.request.Name)
	require.True(t, implementation.request.FullContent, "the client must ask for the complete report")

	require.Equal(t, []ReportFile{
		{Name: "go.log", Content: []byte("first-second")},
		{Name: "metadata.json", Content: []byte("{}\n")},
		{Name: "go.log", Content: []byte("non-adjacent")},
		{Name: "crash.dmp", IsProfile: true},
	}, files)
}
