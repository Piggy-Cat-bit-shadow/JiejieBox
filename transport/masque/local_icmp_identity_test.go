package masque

import (
	"net/netip"
	"testing"

	"github.com/sagernet/sing-tun/gtcpip/header"
	"github.com/sagernet/sing/common/buf"

	"github.com/stretchr/testify/require"
)

// Local ICMP errors produced by Server.WritePacketBuffers have no trusted packet user: the
// server's outbound queue is filled by the local stack's PacketWriter, which carries buffers but
// no authenticated identity. Neither a matching session nor its address may be used to guess one;
// both the NoRoute and HopLimitExceeded paths must keep the local reply anonymous.
func TestServerLocalICMPStaysAnonymousWithoutPacketUser(t *testing.T) {
	for _, testCase := range []struct {
		name        string
		sessionUser string
	}{
		{name: "authenticated session", sessionUser: "alice"},
		{name: "anonymous session", sessionUser: ""},
	} {
		t.Run(testCase.name+"/NoRoute", func(t *testing.T) {
			server, handler := newServerAndHandlerForTest(t)
			peer := netip.MustParseAddr("198.18.0.2")
			session, _ := newServerSessionForTest(t, server, []netip.Addr{peer})
			session.user = testCase.sessionUser
			server.access.Lock()
			server.addresses = map[netip.Addr]*serverSession{peer: session}
			server.access.Unlock()

			source := netip.MustParseAddr("198.18.0.2")
			destination := netip.MustParseAddr("203.0.113.9")
			packet := buildIPv4PacketForTest(t, source, destination, 8)
			require.NoError(t, server.WritePacketBuffers([]*buf.Buffer{buf.As(packet)}, false))

			require.Len(t, handler.localDeliveries(), 1)
			require.Equal(t, []string{""}, handler.users)
		})

		t.Run(testCase.name+"/HopLimitExceeded", func(t *testing.T) {
			server, handler := newServerAndHandlerForTest(t)
			peer := netip.MustParseAddr("198.18.0.3")
			session, _ := newServerSessionForTest(t, server, []netip.Addr{peer})
			session.user = testCase.sessionUser
			source := netip.MustParseAddr("198.18.0.2")
			session.advertisedRoutes = []AddressRange{{
				Start:    source,
				End:      source,
				Protocol: 0,
			}}
			server.access.Lock()
			server.addresses = map[netip.Addr]*serverSession{peer: session}
			server.access.Unlock()

			packet := buildIPv4PacketForTest(t, source, peer, 8)
			packet[8] = 1 // TTL must be exhausted by decrementHopLimit.
			ipHeader := header.IPv4(packet)
			ipHeader.SetChecksum(0)
			ipHeader.SetChecksum(^ipHeader.CalculateChecksum())
			require.NoError(t, server.WritePacketBuffers([]*buf.Buffer{buf.As(packet)}, true))

			require.Len(t, handler.localDeliveries(), 1)
			require.Equal(t, []string{""}, handler.users)
		})
	}
}
