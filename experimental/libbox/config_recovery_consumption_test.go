package libbox

// CT03's libbox consumer: the recovery a failed start produced must be READ BACK through
// `CommandClient.GetLastConfigRecovery`, over a real gRPC connection, from the real daemon service
// that performed the recovery.
//
// # Why the existing bridge test was not this
//
// configuration_bridge_test.go starts a gRPC server that is a STUB: it returns a hand-written
// `"null"` recovery document, so it only proves the wire wrapper converts a document. The acceptance
// needs the recovery of an actual failed start to arrive at the libbox entry an Apple UI calls. This
// test uses the production pieces end to end:
//
//	real Box start (daemon.StartedService, ConfigRecoveryDirectory + RecoverToLastGood)
//	-> a config that builds starts and is committed as last-good
//	-> a config that parses but fails the build -> recovery to the stored document
//	-> real gRPC over loopback -> libbox.CommandClient.GetLastConfigRecovery()
//
// The recovery document is then compared with the service's own report, so the assertion is on the
// same event, not merely on "some JSON came back". The same client is also read BEFORE the failure,
// where the production answer is the JSON literal `null`; that is the contrast a consumer needs.

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter/certificate"
	"github.com/sagernet/sing-box/adapter/endpoint"
	"github.com/sagernet/sing-box/adapter/inbound"
	"github.com/sagernet/sing-box/adapter/outbound"
	boxprovider "github.com/sagernet/sing-box/adapter/provider"
	boxservice "github.com/sagernet/sing-box/adapter/service"
	"github.com/sagernet/sing-box/daemon"
	"github.com/sagernet/sing-box/dns"
	"github.com/sagernet/sing-box/dns/transport/local"
	"github.com/sagernet/sing/service/filemanager"

	"github.com/stretchr/testify/require"
	"google.golang.org/grpc"
)

const (
	recoveryGoodConfig = `{"log":{"level":"error"}}`
	// recoveryFailingConfig parses and then fails while the Box is built: its rule set is undeclared.
	// That is the failure recovery exists for (a parse rejection is refused before the running Box is
	// touched and is deliberately not a recovery).
	recoveryFailingConfig = `{"log":{"level":"error"},"route":{"rules":[{"rule_set":"missing","action":"reject"}]}}`
)

// startRecoveringDaemonForLibbox builds the production StartedService the way the daemon owner does:
// the same registries the Box needs, a private working directory for the cache file, and the last-good
// transaction enabled.
func startRecoveringDaemonForLibbox(t *testing.T, recoveryDirectory string) *daemon.StartedService {
	t.Helper()
	// Not t.TempDir(): the service opens a cache.db here and Windows cannot unlink an open file, which
	// would turn a passing test into a teardown failure.
	workingPath, err := os.MkdirTemp("", "sing-box-ct03-libbox-")
	require.NoError(t, err)
	t.Cleanup(func() { _ = os.RemoveAll(workingPath) })
	dnsRegistry := dns.NewTransportRegistry()
	local.RegisterTransport(dnsRegistry)
	boxContext := box.Context(context.Background(),
		inbound.NewRegistry(),
		outbound.NewRegistry(),
		boxprovider.NewRegistry(),
		endpoint.NewRegistry(),
		dnsRegistry,
		boxservice.NewRegistry(),
		certificate.NewRegistry(),
	)
	boxContext = filemanager.WithDefault(boxContext, workingPath, workingPath, -1, -1)
	service := daemon.NewStartedService(daemon.ServiceOptions{
		Context:                 boxContext,
		ConfigRecoveryDirectory: recoveryDirectory,
		RecoverToLastGood:       true,
	})
	t.Cleanup(service.Close)
	return service
}

func TestLibboxReadsTheRecoveryOfARealFailedStart(t *testing.T) {
	service := startRecoveringDaemonForLibbox(t, t.TempDir())
	require.NoError(t, service.StartOrReloadService(context.Background(), recoveryGoodConfig, nil))
	require.NotNil(t, service.Instance())

	address := bridgeTestServer(t, func(server *grpc.Server) {
		daemon.RegisterStartedServiceServer(server, service)
	})
	client := bridgeTestClient(t, address)

	// Before the failure: the daemon never recovered, and the production answer is the JSON literal
	// null (not an error and not an empty string).
	document, err := client.GetLastConfigRecovery()
	require.NoError(t, err)
	require.Equal(t, "null", document.Value,
		"a daemon that never recovered must answer the literal null through the libbox entry")

	// The failing start recovers to the stored last-good document, and the call succeeds because the
	// Box is running again.
	require.NoError(t, service.StartOrReloadService(context.Background(), recoveryFailingConfig, nil),
		"with recovery enabled the failed start comes back on the stored document")
	report := service.LastServiceChange()
	require.NotNil(t, report)
	require.Equal(t, daemon.ServiceChangeStatusRecovered, report.Status)

	document, err = client.GetLastConfigRecovery()
	require.NoError(t, err)
	require.NotNil(t, document)
	require.NotEqual(t, "null", document.Value,
		"the libbox entry returned no recovery after a failed start that did recover")

	var recovery daemon.ConfigRecoveryInfo
	require.NoError(t, json.Unmarshal([]byte(document.Value), &recovery),
		"the recovery document must be a ConfigRecoveryInfo: %s", document.Value)
	require.Equal(t, report.Plan.TargetRevision, recovery.FailedRevision,
		"the recovery names a different failed revision than the report of the same event")
	require.Equal(t, report.ActiveRevision, recovery.ActiveRevision,
		"the recovery names a different active revision than the report of the same event")
	require.NotEmpty(t, recovery.FailedRevision)
	require.NotEmpty(t, recovery.ActiveRevision)
	require.NotEqual(t, recovery.FailedRevision, recovery.ActiveRevision)
	require.NotEmpty(t, recovery.Error,
		"the recovery must carry the failure that caused it, or the UI cannot explain the fallback")
	require.False(t, recovery.Time.IsZero(),
		"the recovery must carry the instant it happened")
}
