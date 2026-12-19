package wireguard

import (
	"context"
	"encoding/hex"
	"net/netip"
	"testing"

	"github.com/sagernet/wireguard-go/conn"
	wgDevice "github.com/sagernet/wireguard-go/device"
	"github.com/stretchr/testify/require"
)

// TestPeerRouterTwoPeersReportDeviceMTUAndRoutePerPeerQueues is the Q02 path-MTU donor/consumer
// audit for WireGuard's peer router.
//
// WireGuard has one device-level MTU and no per-peer MTU field. setPeers creates one OutboundQueue
// per peer and never calls SetMTU, so every peer queue's effective MTU falls back to the device
// MTU. PathMTU(destination) takes the MemoryTun's Route-only fallback (there is no
// RouteByDestination on this router) and returns that same device MTU. This test measures the
// equality for two distinct peers, proves the packet route still selects distinct per-peer queues,
// and pins that a DESTINATION-only PathMTU lookup cannot be combined with a per-peer MTU unless the
// peer queues actually receive one (no WireGuard option can produce that today).
func TestPeerRouterTwoPeersReportDeviceMTUAndRoutePerPeerQueues(t *testing.T) {
	const deviceMTU = 1400
	ctx := context.Background()
	logger := &wgDevice.Logger{
		Verbosef: func(string, ...any) {},
		Errorf:   func(string, ...any) {},
	}
	peerA := mustGenerateKey(t)
	peerB := mustGenerateKey(t)
	devicePrivateKey := mustGenerateKey(t)
	config := "private_key=" + hex.EncodeToString(devicePrivateKey.Bytes()) + "\nreplace_peers=true\n" +
		"public_key=" + hex.EncodeToString(peerA.PublicKey().Bytes()) + "\nallowed_ip=10.1.0.2/32\n" +
		"public_key=" + hex.EncodeToString(peerB.PublicKey().Bytes()) + "\nallowed_ip=10.1.0.3/32\n"
	instance := wgDevice.NewDevice(ctx, newFramingTun(deviceMTU), conn.NewStdNetBind(nil), logger, 2)
	t.Cleanup(instance.Close)
	require.NoError(t, instance.IpcSet(config))
	require.NoError(t, instance.Up())

	router := newPeerRouter(DeviceOptions{
		MTU:     deviceMTU,
		Address: []netip.Prefix{netip.MustParsePrefix("10.1.0.1/24")},
	})
	t.Cleanup(func() { _ = router.close() })
	activeA, loaded := instance.LookupActivePeer(b31NoiseKey(peerA.PublicKey()))
	require.True(t, loaded)
	activeB, loaded := instance.LookupActivePeer(b31NoiseKey(peerB.PublicKey()))
	require.True(t, loaded)
	router.setPeers(instance.AllowedIPs(), []*wgDevice.Peer{activeA, activeB})

	routes := router.routes.Load()
	require.Len(t, routes.queues, 2)
	queueA := router.route(b31IPv4Packet("10.1.0.1", "10.1.0.2"))
	queueB := router.route(b31IPv4Packet("10.1.0.1", "10.1.0.3"))
	require.NotNil(t, queueA)
	require.NotNil(t, queueB)
	require.NotSame(t, queueA, queueB, "the packet route must select a distinct queue per peer")

	// Neither setPeers nor any endpoint option calls SetMTU on these per-peer queues, so both
	// report the device cap. This is the equality that makes the Route-only PathMTU fallback safe.
	require.Equal(t, uint32(deviceMTU), router.memoryTun.PathMTU(netip.MustParseAddr("10.1.0.2")))
	require.Equal(t, uint32(deviceMTU), router.memoryTun.PathMTU(netip.MustParseAddr("10.1.0.3")))
	require.Equal(t, uint32(deviceMTU), uint32(router.memoryTun.MTU()))

	// A dynamic device-MTU update moves the path result for both peers together. No flow cache is
	// exercised here; this is the queue/router input the ForwardStage reads at flow creation.
	router.memoryTun.UpdateMTU(1280)
	require.Equal(t, uint32(1280), router.memoryTun.PathMTU(netip.MustParseAddr("10.1.0.2")))
	require.Equal(t, uint32(1280), router.memoryTun.PathMTU(netip.MustParseAddr("10.1.0.3")))

	router.clearPeers()
	require.Nil(t, router.route(b31IPv4Packet("10.1.0.1", "10.1.0.2")))
	require.Equal(t, uint32(1280), router.memoryTun.PathMTU(netip.MustParseAddr("10.1.0.2")),
		"with no peer routes, PathMTU falls back to the default queue, still the device MTU")
}
