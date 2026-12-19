package libbox

// The client must not glue a snapshot group together across the boundaries of the envelope:
// each part is a batch of ONE subscription and ONE Box instance, and a group has a bounded part
// count. These are the stream-level counterparts of the table's stale/resync classifier.

import (
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

// TestAnIncrementFromAReplacedInstanceForcesAResync: a delta carrying a different instanceId is
// not an increment of the table that was built from the old instance's baseline.
func TestAnIncrementFromAReplacedInstanceForcesAResync(t *testing.T) {
	daemonServer := &fragmentScriptDaemon{scripts: [][]*daemon.ConnectionEvents{
		{
			{InstanceId: "old", Sequence: 1, Reset_: true, Events: []*daemon.ConnectionEvent{newEvent("old")}},
			{InstanceId: "old", Sequence: 2, Events: []*daemon.ConnectionEvent{newEvent("old-2")}},
			{InstanceId: "new", Sequence: 3, Events: []*daemon.ConnectionEvent{newEvent("new-instance-delta")}},
		},
		{
			{InstanceId: "new", Sequence: 1, Reset_: true, Events: []*daemon.ConnectionEvent{newEvent("current")}},
			{InstanceId: "new", Sequence: 2, Events: []*daemon.ConnectionEvent{newEvent("after")}},
		},
	}}
	address := bridgeTestServer(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, daemonServer)
	})
	connections := NewConnections()
	handler := &resyncRecordingHandler{connections: connections}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandConnections}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))

	require.Eventually(t, func() bool { return daemonServer.made() >= 2 }, 5*time.Second, 5*time.Millisecond,
		"a delta from another instance must resubscribe")
	require.Eventually(t, func() bool {
		activeIDs, _ := rowsByState(connections, ConnectionStateActive)
		return len(activeIDs) == 2 && activeIDs[0] == "current" && activeIDs[1] == "after"
	}, 10*time.Second, 5*time.Millisecond, "the replacement instance's baseline and increment are the authority")
	require.Equal(t, 2, daemonServer.made())
	for _, batch := range handler.snapshotBatches() {
		require.NotContains(t, batchIDs(batch), "new-instance-delta",
			"an increment from the new instance before its baseline must not be delivered")
	}
}

// TestAnOutOfOrderSnapshotPartForcesAResync: part 3 arriving where part 2 is expected is a hole.
func TestAnOutOfOrderSnapshotPartForcesAResync(t *testing.T) {
	daemonServer := &fragmentScriptDaemon{scripts: [][]*daemon.ConnectionEvents{
		{
			fragmentBatch("i1", 1, 1, 3, true, "a"),
			fragmentBatch("i1", 3, 3, 3, false, "c"),
			fragmentBatch("i1", 2, 2, 3, false, "b"),
		},
		{{
			InstanceId: "i1", Sequence: 1, Reset_: true,
			Events: []*daemon.ConnectionEvent{newEvent("current")},
		}},
	}}
	address := bridgeTestServer(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, daemonServer)
	})
	connections := NewConnections()
	handler := &countingHandler{connections: connections}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandConnections}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))

	require.Eventually(t, func() bool { return daemonServer.made() >= 2 }, 5*time.Second, 5*time.Millisecond,
		"an out-of-order part must resubscribe")
	require.Eventually(t, func() bool {
		activeIDs, _ := rowsByState(connections, ConnectionStateActive)
		return len(activeIDs) == 1 && activeIDs[0] == "current"
	}, 10*time.Second, 5*time.Millisecond, "the partial group must never become a baseline")
	require.Equal(t, 2, daemonServer.made())
}

// TestASnapshotGroupOverThePartLimitForcesAResync: the part cap bounds what a malformed group can
// make the client buffer; exceeding it is refused immediately.
func TestASnapshotGroupOverThePartLimitForcesAResync(t *testing.T) {
	daemonServer := &fragmentScriptDaemon{scripts: [][]*daemon.ConnectionEvents{
		{
			fragmentBatch("i1", 1, 1, connectionSnapshotMaxParts+1, true, "a"),
		},
		{{
			InstanceId: "i1", Sequence: 1, Reset_: true,
			Events: []*daemon.ConnectionEvent{newEvent("current")},
		}},
	}}
	address := bridgeTestServer(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, daemonServer)
	})
	connections := NewConnections()
	handler := &countingHandler{connections: connections}
	client := NewCommandClient(handler, CommandClientOptions{Commands: []int32{CommandConnections}})
	t.Cleanup(func() { _ = client.Disconnect() })
	require.NoError(t, client.connect(dialTestServer(address)))

	require.Eventually(t, func() bool { return daemonServer.made() >= 2 }, 5*time.Second, 5*time.Millisecond,
		"a group above the part limit must resubscribe")
	require.Eventually(t, func() bool {
		activeIDs, _ := rowsByState(connections, ConnectionStateActive)
		return len(activeIDs) == 1 && activeIDs[0] == "current"
	}, 10*time.Second, 5*time.Millisecond, "the over-limit group must never be buffered or applied")
	require.Equal(t, 2, daemonServer.made())
}
