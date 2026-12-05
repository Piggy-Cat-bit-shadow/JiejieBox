//go:build with_clash_api

package libbox

// CT07's remaining half: a REAL gRPC stream loses one part of a REAL multi-part snapshot, and the
// client must resynchronise - not apply the half a baseline.
//
// # Why the existing fragment tests were not this
//
// connection_snapshot_fragment_test.go drives the client against a scripted `StartedServiceServer`
// that sends hand-written `ConnectionEvents`. That pins the assembly state machine, but nothing in
// the product actually builds those fragments there: no Box, no trafficcontrol.Manager, no real
// snapshot encoder. The acceptance asks for one real daemon + client exchange in which a part goes
// missing, and this file provides exactly that:
//
//	real Box (clash_api tagged) -> real daemon.StartedService -> real trafficcontrol.Manager
//	-> real multi-part snapshot through daemon.chunkConnectionEvents / sendConnectionSnapshot
//	-> real gRPC over a loopback TCP listener -> an injected loss of part 2
//	-> real libbox.CommandClient -> real Connections table
//
// The loss is injected at the transport boundary the daemon owns: the subscription wrapper drops one
// Send. Nothing in the client is stubbed, and nothing calls `Connections.ApplyEvents` directly.
//
// # What is asserted
//
//   - the snapshot really was split (parts > 1), so the injected loss is a loss in a group;
//   - the first subscription delivered NO baseline to the consumer (a partial group is discarded);
//   - the client opened a SECOND subscription over gRPC and the rebuilt snapshot converged to the
//     manager's retained closed window;
//   - the delivered batch is marked Resynced, so the platform can tell a repair from a connect;
//   - NeedsResync() is false afterwards: the repair completed rather than being reported as needed.

import (
	"context"
	"net"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

// bulkyRule makes every snapshot record large enough that the encoder has to split the baseline.
// The rule description is part of the wire Connection message (daemon.buildConnectionProto), so this
// is the same mechanism `daemon.TestALargeSnapshotIsSplitIntoBoundedParts` uses.
type bulkyRule struct {
	adapter.Rule
	description string
}

func (r *bulkyRule) String() string { return r.description }

// droppingSnapshotServer delegates to the real StartedService and drops one part of the FIRST
// subscription's snapshot group. The second subscription is left untouched: it is the client's
// repair.
type droppingSnapshotServer struct {
	daemon.StartedServiceServer

	access        sync.Mutex
	subscriptions int
	parts         uint32
	dropped       int
}

func (s *droppingSnapshotServer) SubscribeConnections(request *daemon.SubscribeConnectionsRequest, stream daemon.StartedService_SubscribeConnectionsServer) error {
	s.access.Lock()
	s.subscriptions++
	first := s.subscriptions == 1
	s.access.Unlock()
	if !first {
		return s.StartedServiceServer.SubscribeConnections(request, stream)
	}
	return s.StartedServiceServer.SubscribeConnections(request, &droppingPartStream{
		StartedService_SubscribeConnectionsServer: stream,
		server:   s,
		dropPart: 2,
	})
}

func (s *droppingSnapshotServer) recordGroup(parts uint32) {
	s.access.Lock()
	defer s.access.Unlock()
	if parts > s.parts {
		s.parts = parts
	}
}

func (s *droppingSnapshotServer) recordDrop() {
	s.access.Lock()
	defer s.access.Unlock()
	s.dropped++
}

func (s *droppingSnapshotServer) counts() (subscriptions int, parts uint32, dropped int) {
	s.access.Lock()
	defer s.access.Unlock()
	return s.subscriptions, s.parts, s.dropped
}

// droppingPartStream drops exactly one fragment of one group and forwards everything else.
type droppingPartStream struct {
	daemon.StartedService_SubscribeConnectionsServer
	server   *droppingSnapshotServer
	dropPart uint32
	dropped  bool
}

func (s *droppingPartStream) Send(events *daemon.ConnectionEvents) error {
	if events.SnapshotParts > 1 {
		s.server.recordGroup(events.SnapshotParts)
		if events.SnapshotPart == s.dropPart && !s.dropped {
			s.dropped = true
			s.server.recordDrop()
			return nil
		}
	}
	return s.StartedService_SubscribeConnectionsServer.Send(events)
}

func TestARealSnapshotLosingOnePartResyncsOverRealGRPC(t *testing.T) {
	service, manager := startSilentTailDaemon(t)
	daemonServer := &droppingSnapshotServer{StartedServiceServer: service}
	address := bridgeTestServer(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, daemonServer)
	})

	// A snapshot big enough to be split: 700 records with a 3 KiB rule description each are ~2 MiB
	// of encoded events against a 1 MiB fragment budget.
	outbound := testOutbound{}
	metadata := adapter.InboundContext{OutboundChain: []adapter.Outbound{outbound}}
	rule := &bulkyRule{description: strings.Repeat("r", 3000)}
	const records = 700
	for index := 0; index < records; index++ {
		clientConn, serverConn := net.Pipe()
		tracked := manager.RoutedConnection(context.Background(), clientConn, metadata, rule, outbound)
		require.NoError(t, tracked.Close())
		_ = serverConn.Close()
	}
	require.Len(t, manager.ClosedConnections(), records)

	connections := NewConnections()
	handler := &countingHandler{connections: connections}
	client := NewCommandClient(handler, &CommandClientOptions{commands: []int32{CommandConnections}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))

	// The client sees part 1, then part 3: a group with a hole must not become the table, so it
	// cancels the subscription and opens a new one.
	require.Eventually(t, func() bool {
		subscriptions, _, _ := daemonServer.counts()
		return subscriptions >= 2
	}, 15*time.Second, 5*time.Millisecond,
		"the client never resubscribed after a snapshot part was lost: the half-baseline was either "+
			"applied or reported as a terminal stream failure")

	require.Eventually(t, func() bool {
		closedIDs, _ := rowsByState(connections, ConnectionStateClosed)
		return len(closedIDs) == records
	}, 15*time.Second, 5*time.Millisecond,
		"the repair snapshot did not converge to the manager's retained closed window")

	subscriptions, parts, dropped := daemonServer.counts()
	t.Logf("real snapshot exchange: records=%d parts=%d dropped=%d subscriptions=%d batches=%d",
		records, parts, dropped, subscriptions, len(handler.snapshot()))
	require.Greater(t, parts, uint32(1),
		"the baseline was not split, so no part could have been lost: the injected loss proved nothing")
	require.Equal(t, 1, dropped, "exactly one snapshot part must have been dropped")
	require.Equal(t, 2, subscriptions, "exactly one repair subscription after the loss")
	require.False(t, connections.NeedsResync(),
		"the client still reports that a resync is needed after its repair snapshot converged")

	batches := handler.snapshot()
	require.Len(t, batches, 1,
		"the consumer must see ONE logical baseline: the partial group is never delivered")
	require.True(t, batches[0].Reset, "the repaired snapshot must arrive as a Reset")
	require.True(t, batches[0].Resynced,
		"the repaired snapshot must be marked Resynced so the platform can tell a repair from a connect")
	require.Len(t, batches[0].events, records,
		"the delivered baseline must carry the complete snapshot, not the fragments that arrived")
	require.Zero(t, batches[0].Dropped(),
		"a baseline must not claim losses it cannot prove")
}
