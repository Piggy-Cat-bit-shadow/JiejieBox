package main

import (
	"context"
	"net"
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
)

// fragmentConnectionDaemon sends one split baseline (the shape a retained closed window with large
// rule descriptions produces) followed by an ordinary delta batch for the rate columns.
type fragmentConnectionDaemon struct {
	daemon.UnimplementedStartedServiceServer
}

func fragmentConnectionEvent(id string) *daemon.ConnectionEvent {
	return &daemon.ConnectionEvent{
		Type:       daemon.ConnectionEventType_CONNECTION_EVENT_NEW,
		Id:         id,
		Connection: &daemon.Connection{Id: id},
	}
}

func (d *fragmentConnectionDaemon) SubscribeConnections(_ *daemon.SubscribeConnectionsRequest, stream daemon.StartedService_SubscribeConnectionsServer) error {
	if err := stream.Send(&daemon.ConnectionEvents{
		InstanceId: "instance-1", Sequence: 1, Reset_: true, SnapshotPart: 1, SnapshotParts: 2,
		Events: []*daemon.ConnectionEvent{fragmentConnectionEvent("a"), fragmentConnectionEvent("b")},
	}); err != nil {
		return err
	}
	if err := stream.Send(&daemon.ConnectionEvents{
		InstanceId: "instance-1", Sequence: 2, SnapshotPart: 2, SnapshotParts: 2,
		Events: []*daemon.ConnectionEvent{fragmentConnectionEvent("c"), fragmentConnectionEvent("d")},
	}); err != nil {
		return err
	}
	if err := stream.Send(&daemon.ConnectionEvents{
		InstanceId: "instance-1", Sequence: 3,
		Events: []*daemon.ConnectionEvent{{
			Type: daemon.ConnectionEventType_CONNECTION_EVENT_UPDATE,
			Id:   "c", UplinkDelta: 100, DownlinkDelta: 200,
		}},
	}); err != nil {
		return err
	}
	<-stream.Context().Done()
	return nil
}

func startFragmentConnectionClient(t *testing.T) daemon.StartedServiceClient {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	daemon.RegisterStartedServiceServer(server, &fragmentConnectionDaemon{})
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(server.Stop)

	connection, err := grpc.NewClient("passthrough:///"+listener.Addr().String(), grpc.WithTransportCredentials(insecure.NewCredentials()))
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })

	oldContext := globalCtx
	globalCtx = context.Background()
	t.Cleanup(func() { globalCtx = oldContext })
	return daemon.NewStartedServiceClient(connection)
}

func connectionIDs(connections []*daemon.Connection) []string {
	ids := make([]string, 0, len(connections))
	for _, connection := range connections {
		ids = append(ids, connection.GetId())
	}
	return ids
}

func TestFetchConnectionsAssemblesASplitSnapshot(t *testing.T) {
	client := startFragmentConnectionClient(t)
	connections, err := fetchConnections(client)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"a", "b", "c", "d"}, connectionIDs(connections),
		"a split baseline is one snapshot: every part has to be read before returning the list")
}

func TestFetchConnectionsAndRatesReadsPastTheSplitSnapshot(t *testing.T) {
	client := startFragmentConnectionClient(t)
	connections, rates, err := fetchConnectionsAndRates(client)
	require.NoError(t, err)
	require.ElementsMatch(t, []string{"a", "b", "c", "d"}, connectionIDs(connections),
		"every snapshot part is part of the initial connection list")
	require.Equal(t, connectionRate{uplink: 100, downlink: 200}, rates["c"],
		"the rate sample is the first ordinary batch after the complete baseline, not snapshot part 2")
}
