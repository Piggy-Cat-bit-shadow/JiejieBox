package main

import (
	"time"

	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing/common"
	E "github.com/sagernet/sing/common/exceptions"

	"github.com/spf13/cobra"
)

var commandAPIConnection = &cobra.Command{
	Use:   "connection",
	Short: "Manage connections",
}

func init() {
	commandAPIRoot.AddCommand(commandAPIConnection)
}

func fetchConnections(client daemon.StartedServiceClient) ([]*daemon.Connection, error) {
	stream, err := client.SubscribeConnections(globalCtx, &daemon.SubscribeConnectionsRequest{Interval: int64(time.Second)})
	if err != nil {
		return nil, err
	}
	return recvConnectionBaseline(stream)
}

// recvConnectionBaseline reads one complete Reset view from the subscription stream.
//
// A retained closed-connection window can exceed one gRPC message: the daemon splits such a
// snapshot into ordered snapshotPart(s) messages (part 1 carries reset=true, the last part
// completes the view). Consuming only the first message shows a prefix of the list, and a later
// `Recv` for the rate sample would read a snapshot fragment as if it were an increment.
func recvConnectionBaseline(stream daemon.StartedService_SubscribeConnectionsClient) ([]*daemon.Connection, error) {
	var connections []*daemon.Connection
	var snapshotParts, nextPart uint32
	for {
		events, err := stream.Recv()
		if err != nil {
			return nil, err
		}
		parts := events.GetSnapshotParts()
		if snapshotParts == 0 && parts <= 1 {
			connections = appendConnectionEvents(connections, events)
			break
		}
		if snapshotParts == 0 {
			snapshotParts = parts
			nextPart = 1
		} else if parts != snapshotParts {
			return nil, E.New("connection snapshot changed its part count: expected ", snapshotParts, ", got ", parts)
		}
		if events.GetSnapshotPart() != nextPart {
			return nil, E.New("connection snapshot part ", events.GetSnapshotPart(), " arrived where part ", nextPart, " was expected")
		}
		connections = appendConnectionEvents(connections, events)
		nextPart++
		if nextPart > snapshotParts {
			break
		}
	}
	common.SortBy(connections, func(it *daemon.Connection) int64 {
		return it.GetCreatedAt()
	})
	return connections, nil
}

func appendConnectionEvents(connections []*daemon.Connection, events *daemon.ConnectionEvents) []*daemon.Connection {
	return append(connections, common.FilterNotNil(common.Map(events.GetEvents(), func(it *daemon.ConnectionEvent) *daemon.Connection {
		return it.GetConnection()
	}))...)
}
