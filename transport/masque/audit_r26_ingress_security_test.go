package masque

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-tun/gtcpip/header"

	"github.com/stretchr/testify/require"
)

// TestAuditR26RouteAdvertisementCannotAuthorizeAKnownForeignSource drives the
// production serverSession ingress handler with two live registrations. A peer may
// advertise routes that describe destinations it is willing to carry traffic to;
// that statement does not transfer ownership of addresses assigned to another
// session or of the server's own gateway address. A wildcard advertisement must not
// turn either identity into an allowed packet source.
func TestAuditR26RouteAdvertisementCannotAuthorizeAKnownForeignSource(t *testing.T) {
	server := newTestServer(t, ServerOptions{
		Address: []netip.Prefix{netip.MustParsePrefix("198.18.0.1/24")},
	})
	probe := &ownershipProbeHandler{}
	server.handler = probe

	attackerAddress := netip.MustParseAddr("198.18.0.2")
	victimAddress := netip.MustParseAddr("198.18.0.3")
	attacker := tunnelSession(t, server, []netip.Addr{attackerAddress}, nil)
	victim := tunnelSession(t, server, []netip.Addr{victimAddress}, nil)
	registerSession(server, attacker)
	registerSession(server, victim)
	defer server.releaseSession(attacker)
	defer server.releaseSession(victim)

	// Feed the real wire parser a route covering both assigned client addresses, the
	// server gateway, and an otherwise-unowned address used for the static-source
	// positive control. The destination used below is outside this range, so the
	// packet has to be delivered to the local device rather than returned to a tunnel.
	// The route statement itself is valid; the defect is using it as source-address
	// authorization for identities the server already knows are not the peer's.
	payload := []byte{
		4, // IPv4 start 198.18.0.0
		198, 18, 0, 0,
		198, 18, 0, 255,
		0, // all protocols
	}
	routes, err := parseRoutes(payload)
	require.NoError(t, err)
	require.NoError(t, attacker.handleRouteAdvertisement(routes))

	for _, testCase := range []struct {
		name   string
		source netip.Addr
	}{
		{name: "another session's assigned address", source: victimAddress},
		{name: "the server's own gateway address", source: server.inet4Address},
	} {
		t.Run(testCase.name, func(t *testing.T) {
			before := probe.device
			packet := buildOwnershipIPv4Packet(testCase.source,
				netip.MustParseAddr("203.0.113.9"), uint8(header.TCPProtocolNumber), 64)
			attacker.handlePacket(ownedPacketBuffer(packet))

			require.Equal(t, before, probe.device,
				"a peer route advertisement must not make a known foreign or server-owned source deliverable")
			replies := drainQueuedPacketsUntil(t, attacker, 1)
			require.Len(t, replies, 1,
				"source policy rejection must return an ICMP error to the attacking session")
			require.Equal(t, uint8(header.ICMPv4ProtocolNumber), replies[0].protocol)
		})
	}

	// Preserve the legitimate site-to-site case: an otherwise unowned source in the
	// peer's advertised prefix remains admitted, and a packet from the session's own
	// assigned address remains admitted. This prevents a blanket removal of source
	// routing from passing the negative assertions above.
	unownedStaticSource := netip.MustParseAddr("198.18.0.44")
	before := probe.device
	attacker.handlePacket(ownedPacketBuffer(buildOwnershipIPv4Packet(unownedStaticSource,
		netip.MustParseAddr("203.0.113.10"), uint8(header.TCPProtocolNumber), 64)))
	attacker.handlePacket(ownedPacketBuffer(buildOwnershipIPv4Packet(attackerAddress,
		netip.MustParseAddr("203.0.113.11"), uint8(header.TCPProtocolNumber), 64)))
	require.Equal(t, before+2, probe.device,
		"the advertised-prefix static source and the session's own assigned source must still be admitted")
}
