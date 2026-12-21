package e2e

import (
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"strconv"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sagernet/sing-box/adapter"
	"github.com/sagernet/sing/service"
	"github.com/stretchr/testify/require"
)

const chainUDPAssociationBoxConfig = `{
  "log": {"level": "%s"},
  "inbounds": [
    {"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": %d}
  ],
  "outbounds": [
    {"type": "socks", "tag": "via-a", "server": "127.0.0.1", "server_port": %d, "version": "5"},
    {"type": "socks", "tag": "via-b", "server": "127.0.0.1", "server_port": %d, "version": "5"},
    {"type": "loadbalance", "tag": "paths", "outbounds": ["via-a", "via-b"]},
    {"type": "socks", "tag": "exit", "server": "127.0.0.1", "server_port": %d, "version": "5", "detour": "paths"}
  ],
  "route": {
    "final": "exit"
  }
}`

const chainUDPAssociationUoTConfig = `{
  "log": {"level": "%s"},
  "inbounds": [
    {"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": %d}
  ],
  "outbounds": [
    {"type": "socks", "tag": "middle", "server": "127.0.0.1", "server_port": %d, "version": "5", "network": "tcp"},
    {"type": "selector", "tag": "inner", "outbounds": ["middle"]},
    {"type": "socks", "tag": "uot", "server": "127.0.0.1", "server_port": %d, "version": "5", "udp_over_tcp": {"enabled": true}, "detour": "inner"},
    {"type": "loadbalance", "tag": "outer", "outbounds": ["uot"]},
    {"type": "socks", "tag": "final", "server": "127.0.0.1", "server_port": %d, "version": "5", "detour": "outer"}
  ],
  "route": {
    "final": "final"
  }
}`

const chainUDPAssociationProviderConfig = `{
  "log": {"level": "%s"},
  "providers": [{
    "type": "remote", "tag": "p", "url": %s, "update_interval": "24h",
    "http_client": {"version": 1, "tls": {"enabled": true, "insecure": true}}
  }],
  "inbounds": [
    {"type": "socks", "tag": "socks-in", "listen": "127.0.0.1", "listen_port": %d}
  ],
  "outbounds": [
    {"type": "selector", "tag": "pick", "providers": ["p"]},
    {"type": "socks", "tag": "exit", "server": "127.0.0.1", "server_port": %d, "version": "5", "detour": "pick"}
  ],
  "route": {
    "final": "exit"
  }
}`

type chainUDPAssociation struct {
	control net.Conn
	relay   net.Conn
}

func openChainUDPAssociation(t *testing.T, proxyAddress string, targetHost string, targetPort uint16) *chainUDPAssociation {
	t.Helper()
	control := dialSocks5Command(t, proxyAddress, 0x03)
	require.NoError(t, control.SetDeadline(time.Time{}), "clear the handshake deadline on the UDP association control")
	relayAddress := control.RemoteAddr().String()
	if control.relayAddress.IsValid() {
		relayAddress = netip.AddrPortFrom(control.relayAddress.Addr().Unmap(), control.relayAddress.Port()).String()
	}
	raw, err := net.Dial("udp", relayAddress)
	require.NoError(t, err)
	framed := &socksUDPConn{
		Conn:        raw,
		destination: netip.AddrPortFrom(netip.MustParseAddr(targetHost), targetPort),
	}
	return &chainUDPAssociation{control: control, relay: framed}
}

func (c *chainUDPAssociation) close() {
	_ = c.relay.Close()
	_ = c.control.Close()
}

func proxyPathNetworks(flows []flowRecord) (tcp, udp int) {
	for _, flow := range flows {
		if flow.Inbound != "socks-in" {
			continue
		}
		switch flow.Network {
		case "tcp":
			tcp++
		case "udp":
			udp++
		}
	}
	return tcp, udp
}

// TestChainUDPAssociationPinsBothPathLegsAndContinuesLoadBalancing drives the
// complete product path: the downstream SOCKS5 outbound ("exit") is reached
// through the switchable "paths" loadbalance group; its control connection and
// UDP relay are therefore two dials through the same group.
//
// The upstream A and B Boxes are real SOCKS5 servers and report routed TCP/UDP
// flows. One complete association must produce one TCP flow and one UDP flow
// at the same upstream Box. The next independent association must rotate to the
// other Box, proving the scope is not sticky beyond the association setup.
func TestChainUDPAssociationPinsBothPathLegsAndContinuesLoadBalancing(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)

	aPort := freePort(t)
	bPort := freePort(t)
	exitPort := freePort(t)
	boxPort := freePort(t)
	aBox := startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, aPort))
	bBox := startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, bPort))
	_ = startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, exitPort))
	_ = startChain(t, fmt.Sprintf(chainUDPAssociationBoxConfig, chainLogLevel, boxPort, aPort, bPort, exitPort))
	boxAddress := fmt.Sprintf("127.0.0.1:%d", boxPort)

	first := openChainUDPAssociation(t, boxAddress, "127.0.0.1", echoPort)
	requireEchoUDP(t, first.relay, "association-1-through-A")
	first.close()

	firstFlows := aBox.tracker.waitForFlows(t, 2, 10*time.Second)
	firstTCP, firstUDP := proxyPathNetworks(firstFlows)
	require.Equal(t, 1, firstTCP, "the first association's outer TCP control must pass through A: %s", formatFlows(firstFlows))
	require.Equal(t, 1, firstUDP, "the first association's UDP relay must also pass through A: %s", formatFlows(firstFlows))
	bTCP, bUDP := proxyPathNetworks(bBox.tracker.snapshot())
	require.Zero(t, bTCP, "B must not receive any TCP leg of the first association")
	require.Zero(t, bUDP, "B must not receive any UDP leg of the first association")

	second := openChainUDPAssociation(t, boxAddress, "127.0.0.1", echoPort)
	requireEchoUDP(t, second.relay, "association-2-through-B")
	second.close()

	secondFlows := bBox.tracker.waitForFlows(t, 2, 10*time.Second)
	secondTCP, secondUDP := proxyPathNetworks(secondFlows)
	require.Equal(t, 1, secondTCP, "the next independent association must advance the group and use B for TCP: %s", formatFlows(secondFlows))
	require.Equal(t, 1, secondUDP, "the next independent association must use B for UDP as well: %s", formatFlows(secondFlows))
	afterTCP, afterUDP := proxyPathNetworks(aBox.tracker.snapshot())
	require.Equal(t, 1, afterTCP, "A must not receive the second association's TCP leg")
	require.Equal(t, 1, afterUDP, "A must not receive the second association's UDP leg")
	require.GreaterOrEqual(t, echo.packets.Load(), int64(2), "both datagrams must traverse the real loopback exit")
}

// TestChainUDPAssociationOuterNativeUDPThroughUoTAndTCPOnlyInnerGroup is the
// positive capability case: the outer native UDP association pins a UoT
// outbound, whose inner selector only ever receives TCP and whose member
// declares TCP only. A blanket "the pinned member must advertise TCP+UDP"
// check would reject this legal chain even though UoT carries the datagram over
// the TCP-only hop.
func TestChainUDPAssociationOuterNativeUDPThroughUoTAndTCPOnlyInnerGroup(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	middlePort := freePort(t)
	uotServerPort := freePort(t)
	finalServerPort := freePort(t)
	boxPort := freePort(t)
	_ = startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, middlePort))
	_ = startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, uotServerPort))
	_ = startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, finalServerPort))
	_ = startChain(t, fmt.Sprintf(chainUDPAssociationUoTConfig, chainLogLevel, boxPort, middlePort, uotServerPort, finalServerPort))

	association := openChainUDPAssociation(t, fmt.Sprintf("127.0.0.1:%d", boxPort), "127.0.0.1", echoPort)
	defer association.close()
	requireEchoUDP(t, association.relay, "native-udp-through-uot-and-tcp-only-inner")
	require.GreaterOrEqual(t, echo.packets.Load(), int64(1))
}

// TestChainUDPAssociationProviderReplacementKeepsPinnedGenerationUntilClose
// uses the real remote-provider replacement path. Once the returned
// association exists, the provider publishes a new object behind the selected
// p/node tag. The old generation is retired, but the established association
// must still exchange UDP through its pinned old object. Closing both
// association legs releases the scope lease and retires that generation; the
// next independent association uses the new generation.
func TestChainUDPAssociationProviderReplacementKeepsPinnedGenerationUntilClose(t *testing.T) {
	echo := startUDPEchoServer(t, "udp", "127.0.0.1:0")
	echoPort := uint16(echo.conn.LocalAddr().(*net.UDPAddr).Port)
	aPort := freePort(t)
	bPort := freePort(t)
	exitPort := freePort(t)
	boxPort := freePort(t)
	aBox := startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, aPort))
	bBox := startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, bPort))
	_ = startChain(t, fmt.Sprintf(detourSocksServerConfig, chainLogLevel, exitPort))

	providerBodyFor := func(port uint16) string {
		return fmt.Sprintf(`{"outbounds":[{"type":"socks","tag":"node","server":"127.0.0.1","server_port":%d,"version":"5"}]}`, port)
	}
	var providerBody atomic.Value
	providerBody.Store(providerBodyFor(aPort))
	providerServer := httptest.NewTLSServer(http.HandlerFunc(func(writer http.ResponseWriter, request *http.Request) {
		writer.Header().Set("Connection", "close")
		_, _ = io.WriteString(writer, providerBody.Load().(string))
	}))
	t.Cleanup(providerServer.Close)

	running := startChain(t, fmt.Sprintf(chainUDPAssociationProviderConfig, chainLogLevel, strconv.Quote(providerServer.URL), boxPort, exitPort))
	pickObject, loaded := running.instance.Outbound().Outbound("pick")
	require.True(t, loaded)
	pick, isGroup := pickObject.(adapter.OutboundGroup)
	require.True(t, isGroup)
	r22WaitGroupTags(t, pick, "p/node")
	providerManager := service.FromContext[adapter.ProviderManager](running.ctx)
	require.NotNil(t, providerManager)
	providerObject, loaded := providerManager.Get("p")
	require.True(t, loaded)
	updater, isUpdater := providerObject.(adapter.ProviderUpdater)
	require.True(t, isUpdater)
	require.NoError(t, r22UpdateProvider(t, updater))
	r22Wait(t, "provider node to become selected", func() bool { return pick.Selected("tcp") != nil })
	oldSelected := pick.Selected("tcp")
	require.Equal(t, "p/node", oldSelected.Tag())

	boxAddress := fmt.Sprintf("127.0.0.1:%d", boxPort)
	association := openChainUDPAssociation(t, boxAddress, "127.0.0.1", echoPort)
	requireEchoUDP(t, association.relay, "before-provider-replacement")
	firstFlows := aBox.tracker.waitForFlows(t, 2, 10*time.Second)
	firstTCP, firstUDP := proxyPathNetworks(firstFlows)
	require.Equal(t, 1, firstTCP)
	require.Equal(t, 1, firstUDP)
	bTCP, bUDP := proxyPathNetworks(bBox.tracker.snapshot())
	require.Zero(t, bTCP)
	require.Zero(t, bUDP)

	providerBody.Store(providerBodyFor(bPort))
	require.NoError(t, r22UpdateProvider(t, updater))
	r22Wait(t, "provider replacement to publish the new p/node object", func() bool {
		current := pick.Selected("tcp")
		return current != nil && current != oldSelected && current.Tag() == "p/node"
	})
	manager, supportsLease := running.instance.Outbound().(adapter.OutboundLeaseManager)
	require.True(t, supportsLease)
	oldLease, oldLeaseable := manager.AcquireOutbound(oldSelected)
	require.True(t, oldLeaseable, "the established association must keep its retired provider generation leaseable")
	oldLease()

	// Same association, after the old object was retired by the provider update.
	requireEchoUDP(t, association.relay, "after-provider-replacement-still-old")
	require.Equal(t, 2, aBox.tracker.count(), "the continued exchange must stay on the pinned old generation")
	require.Zero(t, bBox.tracker.count())

	association.close()
	r22Wait(t, "retired provider generation to close after the association closes", func() bool {
		lease, leaseable := manager.AcquireOutbound(oldSelected)
		if leaseable {
			lease()
		}
		return !leaseable
	})

	next := openChainUDPAssociation(t, boxAddress, "127.0.0.1", echoPort)
	requireEchoUDP(t, next.relay, "next-association-uses-new-generation")
	next.close()
	secondFlows := bBox.tracker.waitForFlows(t, 2, 10*time.Second)
	secondTCP, secondUDP := proxyPathNetworks(secondFlows)
	require.Equal(t, 1, secondTCP)
	require.Equal(t, 1, secondUDP)
	afterTCP, afterUDP := proxyPathNetworks(aBox.tracker.snapshot())
	require.Equal(t, 1, afterTCP)
	require.Equal(t, 1, afterUDP)
}
