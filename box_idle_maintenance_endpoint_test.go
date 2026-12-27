//go:build with_wireguard

package box_test

import (
	"context"
	"crypto/ecdh"
	"crypto/rand"
	"encoding/base64"
	"fmt"
	"testing"
	"time"

	box "github.com/sagernet/sing-box"
	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing-box/adapter/outbound"
	"github.com/sagernet/sing-box/include"
	"github.com/sagernet/sing-box/option"
	singjson "github.com/sagernet/sing/common/json"
	M "github.com/sagernet/sing/common/metadata"
	"github.com/stretchr/testify/require"
)

// A real Box with a real, built, idle heavy endpoint (WireGuard's userspace device): the automatic
// idle pass reaches it only through the deferred boundary request, because no endpoint type
// implements IdleConnectionReleaser. This is the new real-owner evidence for M04's heavy endpoint
// half: the ordinary L2 owner walk does not call any endpoint; after EndIdleWalk the walk-level
// boundary request asks the deferred budget to sweep, and the budget really evicts the idle heavy
// device. An active sibling flow stays round-tripping and the network generation does not move.
//
// This file needs with_wireguard so the production registry actually publishes the endpoint.
func TestRealBoxAutomaticIdleMaintenanceEvictsHeavyWireGuardEndpoint(t *testing.T) {
	clientKey, keyErr := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, keyErr)
	serverKey, keyErr := ecdh.X25519().GenerateKey(rand.Reader)
	require.NoError(t, keyErr)
	clientPrivate := base64.StdEncoding.EncodeToString(clientKey.Bytes())
	serverPublic := base64.StdEncoding.EncodeToString(serverKey.PublicKey().Bytes())

	echo := startIdleEchoServer(t)
	socksPort := int(freeTCPPorts(t, 1)[0])
	config := fmt.Sprintf(`{
  "log": {"disabled": true},
  "inbounds": [{"type":"socks","tag":"socks-in","listen":"127.0.0.1","listen_port":%d}],
  "outbounds": [{"type":"direct","tag":"direct"}],
  "endpoints": [{
    "type": "wireguard",
    "tag": "wg-heavy",
    "address": ["172.19.7.2/32"],
    "private_key": %q,
    "peers": [{
      "address": "127.0.0.1",
      "port": 51820,
      "public_key": %q,
      "allowed_ips": ["0.0.0.0/0"]
    }]
  }],
  "route": {"final":"direct"}
}`, socksPort, clientPrivate, serverPublic)
	ctx := include.Context(context.Background())
	options, decodeErr := singjson.UnmarshalExtendedContext[option.Options](ctx, []byte(config))
	require.NoError(t, decodeErr)
	instance, newErr := box.New(box.Options{Context: ctx, Options: options})
	require.NoError(t, newErr)
	t.Cleanup(func() { _ = instance.Close() })
	instance.SetIdleMaintenanceIntervalForTest(10 * time.Millisecond)
	require.NoError(t, instance.Start())

	endpoint, found := instance.Endpoint().Get("wg-heavy")
	require.True(t, found, "the production with_wireguard registry must publish the configured endpoint")
	expansion, isExpansion := endpoint.(outbound.DeferredExpansion)
	require.True(t, isExpansion, "the real WireGuard endpoint must implement DeferredExpansion, got %T", endpoint)
	// R2-03 Phase A: a lazyEligible WireGuard endpoint now starts cold (no Device, Expanded=false).
	// The realistic first demand is what builds the heavy Device this idle-maintenance test evicts.
	buildContext, cancelBuild := context.WithTimeout(context.Background(), 150*time.Millisecond)
	buildConn, buildErr := endpoint.DialContext(buildContext, "tcp", M.ParseSocksaddr("10.0.0.9:80"))
	cancelBuild()
	if buildConn != nil {
		_ = buildConn.Close()
	}
	_ = buildErr // no peer answers: only the demand/build is under test here
	require.Eventually(t, func() bool {
		observation := expansion.ExpansionObservation()
		// The device is built asynchronously: ExportExpanded can become true while its initial
		// dial is still in flight. Wait for that construction dial to settle before asserting the
		// idle baseline this test is about.
		return observation.Expanded && observation.Unit == outbound.ResidencyUnitHeavy && observation.Idle()
	}, 5*time.Second, 5*time.Millisecond,
		"the real userspace WireGuard device must be built, classified heavy, and idle after Start")
	before := expansion.ExpansionObservation()
	require.True(t, before.Idle(), "with no peer traffic and no return path it is idle: %+v", before)

	// The endpoint kind does not implement IdleConnectionReleaser (the shared owner-walk sees it as
	// reachable but not releasable). Prove the snapshot from the real Box before the automatic pass.
	reporter := serviceReporter(t, ctx)
	snapshot := reporter.ResidencySnapshot()
	require.GreaterOrEqual(t, snapshot.Endpoints.Reachable, 1)
	require.Zero(t, snapshot.Endpoints.Releasable,
		"the endpoint class is reachable but has no IdleConnectionReleaser capability; only the deferred boundary can reclaim it")

	manager, isManager := instance.Outbound().(*outbound.Manager)
	require.True(t, isManager)
	policy, armed := manager.DeferredReclaimPolicy()
	require.True(t, armed)
	policy.MaxExpandedPerUnit[outbound.ResidencyUnitHeavy] = 0
	policy.MinInterval = 0
	manager.SetDeferredReclaimPolicy(policy)

	resetCounter := instance.Network().(adapter.NetworkResetCounter)
	resetBefore := resetCounter.NetworkResetGeneration()

	active := idleDialSOCKS5(t, fmt.Sprintf("127.0.0.1:%d", socksPort), echo.address)
	idleEchoRoundTrip(t, active, "heavy-endpoint-sibling-before")
	idleWaitForCompletedAttempts(t, instance, 1)
	require.Eventually(t, func() bool {
		return !expansion.ExpansionObservation().Expanded
	}, 5*time.Second, 2*time.Millisecond,
		"the automatic walk's completed-walk boundary must reach the deferred budget and really release the idle heavy endpoint")
	require.Eventually(t, func() bool {
		stats := instance.IdleMaintenanceStats()
		return stats.LowYieldStreak == 0 && stats.DeferredEvictionsSeen >= 1
	}, 5*time.Second, 2*time.Millisecond,
		"the real heavy endpoint release must be observed as a provable yield")
	require.True(t, active != nil)
	idleEchoRoundTrip(t, active, "heavy-endpoint-sibling-after")
	require.Equal(t, resetBefore, resetCounter.NetworkResetGeneration())
}
