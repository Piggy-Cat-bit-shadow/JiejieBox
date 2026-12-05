//go:build windows

package main

// CT03's boxdd consumer: a failed start on the boxdd product path must leave the recovery visible
// through the daemon gRPC surface boxdd actually serves.
//
// # Why the existing boxdd evidence was not this
//
// product_config_rpcs_test.go talks to the real boxdd process over its documented development
// listener, but it only ever asserts that a FRESH daemon answers `null`: it never causes a recovery,
// because applying a configuration there goes through DesktopService, which needs the authenticated
// pipe. config_boot_input_test.go does cause real recoveries, but it asserts the in-process
// `LastConfigRecovery()` field, not what a consumer reads.
//
// This test joins the two halves on the product path:
//
//	desktopService.StartService (the real boxdd start path, including ConfigureConfigRecovery)
//	-> good document committed as last-good
//	-> failing document parses, fails the build, recovery to the stored document
//	-> daemon.StartedService.GetLastConfigRecovery over real gRPC, the same service instance
//	   boxdd registers with daemon.RegisterStartedServiceServer (server.go:95)
//
// The recovery document read back is compared with the service's own report, so this is the same
// event and not merely non-empty JSON.

import (
	"context"
	"encoding/json"
	"net"
	"testing"
	"time"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/grpc/credentials/insecure"
	"google.golang.org/protobuf/types/known/emptypb"
)

// startBoxddRecoveryRPC serves the given started service over a real loopback gRPC listener and
// returns a client for it. The service instance is the one the product owns.
func startBoxddRecoveryRPC(t *testing.T, service *daemon.StartedService) daemon.StartedServiceClient {
	t.Helper()
	listener, err := net.Listen("tcp", "127.0.0.1:0")
	require.NoError(t, err)
	server := grpc.NewServer()
	daemon.RegisterStartedServiceServer(server, service)
	go func() { _ = server.Serve(listener) }()
	t.Cleanup(func() {
		server.Stop()
		_ = listener.Close()
	})
	connection, err := grpc.NewClient(
		listener.Addr().String(),
		grpc.WithTransportCredentials(insecure.NewCredentials()),
	)
	require.NoError(t, err)
	t.Cleanup(func() { _ = connection.Close() })
	return daemon.NewStartedServiceClient(connection)
}

func TestBoxddServesTheRecoveryOfItsOwnStartPath(t *testing.T) {
	daemonInstance := newBootInputTestDaemon(t, t.TempDir())
	service := &desktopService{daemon: daemonInstance}
	serviceContext := contextWithPeer(bootInputTestUserID)

	_, err := service.StartService(serviceContext, &StartServiceRequest{ConfigContent: bootInputSaved})
	require.NoError(t, err)
	require.NotNil(t, daemonInstance.startedService.Instance())

	client := startBoxddRecoveryRPC(t, daemonInstance.startedService)
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	// Before the failure the surface answers the literal null: the contrast a consumer depends on.
	document, err := client.GetLastConfigRecovery(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	require.Equal(t, "null", document.Json,
		"a boxdd that never recovered must answer the literal null, not an error and not empty")

	// The next start's document parses and then fails the build; recovery puts the stored document
	// back and the product start path reports success.
	_, err = service.StartService(serviceContext, &StartServiceRequest{ConfigContent: bootInputFailing})
	require.NoError(t, err, "a recovery turns the failed start into a success")

	// The boxdd start path itself must have observed the recovery (this is the line the product logs
	// in startServiceLocked), and the consumer must read the SAME event over gRPC.
	info := daemonInstance.startedService.LastConfigRecovery()
	require.NotNil(t, info, "the boxdd start path did not record the recovery it performed")
	report := daemonInstance.startedService.LastServiceChange()
	require.NotNil(t, report)
	require.Equal(t, daemon.ServiceChangeStatusRecovered, report.Status)

	document, err = client.GetLastConfigRecovery(ctx, &emptypb.Empty{})
	require.NoError(t, err)
	require.NotNil(t, document)
	require.NotEqual(t, "null", document.Json,
		"the gRPC surface boxdd serves returned no recovery after a failed start that did recover")

	var recovery daemon.ConfigRecoveryInfo
	require.NoError(t, json.Unmarshal([]byte(document.Json), &recovery),
		"the recovery document must be a ConfigRecoveryInfo: %s", document.Json)
	require.Equal(t, report.Plan.TargetRevision, recovery.FailedRevision,
		"the recovery read over gRPC names a different failed revision than the product's own report")
	require.Equal(t, report.ActiveRevision, recovery.ActiveRevision,
		"the recovery read over gRPC names a different active revision than the product's own report")
	require.Equal(t, info.FailedRevision, recovery.FailedRevision)
	require.Equal(t, info.ActiveRevision, recovery.ActiveRevision)
	require.NotEmpty(t, recovery.Error,
		"the recovery must carry the failure that caused it, or the desktop UI cannot explain the fallback")
	require.False(t, recovery.Time.IsZero(), "the recovery must carry the instant it happened")
}
