package libbox

// OB12: the per-operation API version gate.
//
// `daemon.APIVersion` moved 4 -> 5 with the Tailscale re-authentication RPCs, and before this file
// nothing on the client side compared any version at all: `GetAPIVersion` existed and only tests
// called it. An operation introduced at 5 therefore met an old daemon as a gRPC UNIMPLEMENTED, which
// surfaces as "the installation is broken" rather than "these two halves do not match".
//
// These cases pin the two directions of the gate on a REAL gRPC connection, with a fake daemon whose
// only job is to report a version and count whether the operation was reached. The counter is what
// makes the refusal meaningful: an error alone would also be produced by a gate that ran AFTER the
// call, which is not a gate.

import (
	"context"
	"sync/atomic"
	"testing"

	"github.com/sagernet/sing-box/daemon"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
	"google.golang.org/protobuf/types/known/emptypb"
)

// versionedTailscaleService reports a chosen API version and records whether the guarded operation
// was reached.
type versionedTailscaleService struct {
	daemon.UnimplementedStartedServiceServer

	apiVersion    int32
	reached       atomic.Int32
	versionChecks atomic.Int32
}

func (s *versionedTailscaleService) GetVersion(context.Context, *emptypb.Empty) (*daemon.Version, error) {
	s.versionChecks.Add(1)
	return &daemon.Version{Version: "test", ApiVersion: s.apiVersion}, nil
}

func (s *versionedTailscaleService) TailscaleReauthenticate(context.Context, *daemon.TailscaleReauthenticateRequest) (*emptypb.Empty, error) {
	s.reached.Add(1)
	return &emptypb.Empty{}, nil
}

// TailscaleLogout is the control operation: it predates the version boundary, so the gate must not
// touch it. The fake has to serve it or the "not gated" assertion would fail for the wrong reason
// (an UNIMPLEMENTED answer instead of an ungated call).
func (s *versionedTailscaleService) TailscaleLogout(context.Context, *daemon.TailscaleLogoutRequest) (*emptypb.Empty, error) {
	return &emptypb.Empty{}, nil
}

func newVersionedTailscaleClient(t *testing.T, apiVersion int32) (*CommandClient, *versionedTailscaleService) {
	t.Helper()
	service := &versionedTailscaleService{apiVersion: apiVersion}
	address := bridgeTestServer(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, service)
	})
	return bridgeTestClient(t, address), service
}

// TestAnOperationNewerThanTheDaemonIsRefusedByVersion is the gate's refusal direction.
func TestAnOperationNewerThanTheDaemonIsRefusedByVersion(t *testing.T) {
	client, service := newVersionedTailscaleClient(t, APIVersionTailscaleReauthenticate-1)

	err := client.TailscaleReauthenticate("ts0")
	require.Error(t, err, "a daemon that predates the operation must not be asked for it")
	require.Contains(t, err.Error(), "requires API version 5",
		"the error must name the version the operation needs, not a gRPC status string: %v", err)
	require.Contains(t, err.Error(), "reports 4",
		"the error must name what the daemon reports, so the mismatch is legible: %v", err)
	require.Zero(t, service.reached.Load(),
		"the operation ran despite the gate: this is not a version gate, it is an error decoration")
	require.Equal(t, int32(1), service.versionChecks.Load(),
		"the gate must ask the daemon that would serve the call, exactly once")
}

// TestAnOperationTheDaemonCarriesIsAllowed is the other direction, and it is not redundant: a gate
// written with the comparison inverted passes the refusal case for the wrong reason.
func TestAnOperationTheDaemonCarriesIsAllowed(t *testing.T) {
	client, service := newVersionedTailscaleClient(t, APIVersionTailscaleReauthenticate)

	require.NoError(t, client.TailscaleReauthenticate("ts0"))
	require.Equal(t, int32(1), service.reached.Load(),
		"the operation must reach a daemon that reports the version it needs")
}

// TestTheGateIsPerOperationNotPerConnection pins the shape the decision chose: operations that
// predate the oldest supported daemon keep working against it, because only the operation that needs
// a newer API asks for one.
func TestTheGateIsPerOperationNotPerConnection(t *testing.T) {
	client, service := newVersionedTailscaleClient(t, 1)

	// `TailscaleLogout` predates the version boundary and must not be gated.
	require.NoError(t, client.TailscaleLogout("ts0"))
	require.Zero(t, service.versionChecks.Load(),
		"an operation older than the boundary asked for a version: the gate is not per-operation")

	// The API-5 operation on the same connection still refuses.
	require.Error(t, client.TailscaleReauthenticate("ts0"))
	require.Equal(t, int32(1), service.versionChecks.Load())
}
