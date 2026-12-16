//go:build windows || (linux && !android)

package libbox

import (
	"context"
	"testing"
	"time"

	rpc "github.com/sagernet/sing-box/experimental/libbox/internal/desktop"

	"github.com/stretchr/testify/require"
)

// TestAFinishedDesktopCallCannotCloseANewerConnection mirrors the standalone call ownership rule
// for the desktop RPC entry point. A one-shot desktop call must release only the connection it
// actually ran on; the older call's cleanup must not close a connection another call installed
// while this call was still returning.
func TestAFinishedDesktopCallCannotCloseANewerConnection(t *testing.T) {
	implementation := &controlStubStartedService{}
	server := startControlServer(t, 0, implementation)
	t.Cleanup(server.stop)
	useControlServerPort(t, server.port)
	client := NewStandaloneCommandClient()

	entered := make(chan struct{})
	release := make(chan struct{})
	done := make(chan error, 1)
	go func() {
		_, err := callDesktopWithResult(client, func(context.Context, rpc.DesktopClient) (struct{}, error) {
			close(entered)
			<-release
			return struct{}{}, nil
		})
		done <- err
	}()
	select {
	case <-entered:
	case <-time.After(5 * time.Second):
		t.Fatal("the desktop call never started")
	}
	firstLease := client.currentLeaseForTest()
	require.NotZero(t, firstLease.epoch)

	// The old connection goes away while call one is still returning, and a newer call installs a
	// newer connection before call one's deferred cleanup runs.
	client.closeConnection()
	_, _, secondLease, err := client.getClientForCallWithLease()
	require.NoError(t, err)
	require.NotEqual(t, firstLease.epoch, secondLease.epoch)
	require.NotNil(t, client.connectionForTest())

	close(release)
	require.NoError(t, <-done)
	require.NotNil(t, client.connectionForTest(),
		"a finished desktop call must not close the connection a newer call is using")
	client.closeConnection()
}
