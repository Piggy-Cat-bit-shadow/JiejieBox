//go:build with_quic

package masque

import (
	"context"
	"net/netip"
	"testing"
	"time"

	"github.com/sagernet/sing-box/option"
	"github.com/sagernet/sing/common/json/badoption"
	M "github.com/sagernet/sing/common/metadata"
	N "github.com/sagernet/sing/common/network"

	"github.com/stretchr/testify/require"
)

// TestQ04SourceGrantsGatePreferredAddress uses the real option -> ServerEndpoint ->
// transport Server wiring. Alice has the explicit local grant and her advertisement
// enables routing/preference only inside it. Bob's advertisement for a prefix with
// no grant never makes PreferredAddress select this endpoint.
func TestQ04SourceGrantsGatePreferredAddress(t *testing.T) {
	requireHTTP3Client(t)
	echoPort := startCarrierEcho(t)
	router := &userCaptureCarrierRouter{users: make(chan string, 16)}
	endpoint, port := startQ04TwoUserServer(t, router, true)

	grantedAddress := netip.MustParseAddr("192.168.50.123")
	unauthorizedAddress := netip.MustParseAddr("192.168.60.123")
	require.False(t, endpoint.PreferredAddress(nil, grantedAddress),
		"the operator grant alone does not route until the identity advertises through it")

	alice := startQ04ClientAs(t, port, "alice", "alice-password", func(options *option.MASQUEClientEndpointOptions) {
		options.Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix("192.168.50.5/32")}
		options.AdvertiseRoutes = []netip.Prefix{netip.MustParsePrefix("192.168.50.0/24")}
	})
	waitQ04Configured(t, alice)
	require.Eventually(t, func() bool {
		return endpoint.PreferredAddress(nil, grantedAddress)
	}, 10*time.Second, 10*time.Millisecond,
		"alice's granted advertisement must make the endpoint preferred inside the grant")
	require.False(t, endpoint.PreferredAddress(nil, netip.MustParseAddr("192.168.51.123")),
		"preference must not extend beyond alice's local grant")

	bob := startQ04ClientAs(t, port, "bob", "bob-password", func(options *option.MASQUEClientEndpointOptions) {
		options.Address = badoption.Listable[netip.Prefix]{netip.MustParsePrefix("192.168.60.5/32")}
		options.AdvertiseRoutes = []netip.Prefix{netip.MustParsePrefix("192.168.60.0/24")}
	})
	waitQ04Configured(t, bob)
	destination := M.SocksaddrFrom(netip.MustParseAddr("10.42.0.1"), echoPort)
	dialCtx, cancel := context.WithTimeout(context.Background(), time.Second)
	_, err := bob.DialContext(dialCtx, N.NetworkTCP, destination)
	cancel()
	require.Error(t, err, "bob's source outside any grant must not establish a tunnel flow")
	require.False(t, endpoint.PreferredAddress(nil, unauthorizedAddress),
		"bob's ungranted route advertisement must not extend Contains/PreferredAddress")
}
